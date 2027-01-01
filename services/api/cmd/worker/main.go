// Command worker executes durable PostgreSQL-backed background jobs for Arbah,
// including asynchronous responsive WebP media processing.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/modules/delivery"
	"github.com/Bril3d/arbah/services/api/internal/modules/media"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
	"github.com/Bril3d/arbah/services/api/internal/platform/crypto"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/jobs"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/platform/metrics"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
)

const workerDBStartupTimeout = 5 * time.Second

type cachedJobStats struct {
	stats atomic.Pointer[metrics.JobQueueStats]
}

func (c *cachedJobStats) Store(s jobs.QueueMetrics) {
	v := metrics.JobQueueStats{
		Pending:    s.Pending,
		Processing: s.Processing,
		Failed:     s.Failed,
		DeadLetter: s.DeadLetter,
	}
	c.stats.Store(&v)
}

func (c *cachedJobStats) Stats() metrics.JobQueueStats {
	if p := c.stats.Load(); p != nil {
		return *p
	}
	return metrics.JobQueueStats{}
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe local worker health endpoint and exit")
	flag.Parse()

	if *healthcheck {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := runHealthcheck(ctx, os.Getenv("WORKER_METRICS_ADDR")); err != nil {
			fmt.Fprintf(os.Stderr, "worker healthcheck failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "worker exited with error: %v\n", err)
		os.Exit(1)
	}
}

func runHealthcheck(ctx context.Context, metricsAddr string) error {
	addr := strings.TrimSpace(metricsAddr)
	if addr == "" {
		addr = ":9092"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		port = "9092"
	}

	target := "http://127.0.0.1:" + port + "/health/ready"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return nil
}

func run(ctx context.Context, out io.Writer) error {
	cfg, err := config.LoadWorker()
	if err != nil {
		return err
	}

	logger := logging.New(out, cfg.LogLevel, cfg.Env)

	dbInitCtx, cancelDBInit := context.WithTimeout(ctx, workerDBStartupTimeout)
	defer cancelDBInit()

	pgDB, err := database.New(dbInitCtx, database.Config{
		URL:               cfg.Database.URL,
		MaxConns:          cfg.Database.MaxConns,
		MinConns:          cfg.Database.MinConns,
		MaxConnLifetime:   cfg.Database.MaxConnLifetime,
		MaxConnIdleTime:   cfg.Database.MaxConnIdleTime,
		HealthCheckPeriod: cfg.Database.HealthCheckPeriod,
	})
	if err != nil {
		logger.Error("worker failed to initialize postgresql pool", slog.String("error", err.Error()))
		return err
	}
	defer func() {
		pgDB.Close()
		logger.Info("worker postgresql pool closed")
	}()

	metricsReg := metrics.New()
	metricsReg.SetPoolStatsProvider(pgDB.Pool())

	var cacheClient cache.Cache = cache.NoopCache{}
	if cfg.Redis.Enabled {
		rc, rErr := cache.NewRedisCache(cache.RedisConfig{
			URL:          cfg.Redis.URL,
			DialTimeout:  cfg.Redis.DialTimeout,
			ReadTimeout:  cfg.Redis.ReadTimeout,
			WriteTimeout: cfg.Redis.WriteTimeout,
			PoolSize:     cfg.Redis.PoolSize,
			MinIdleConns: cfg.Redis.MinIdleConns,
		})
		if rErr != nil {
			logger.Warn("worker redis cache disabled; invalidation skipped", slog.String("error", rErr.Error()))
			metricsReg.SetCacheUp(false)
		} else {
			cacheClient = rc
			defer func() { _ = rc.Close() }()
			pCtx, pCancel := context.WithTimeout(ctx, 2*time.Second)
			metricsReg.SetCacheUp(rc.Ping(pCtx) == nil)
			pCancel()
		}
	}
	cacheHelper := cache.NewHelper(cacheClient, cfg.Redis.KeyPrefix, metricsReg)

	jobsRepo, err := jobs.NewPostgresRepository(pgDB)
	if err != nil {
		return err
	}

	worker, err := jobs.NewWorker(jobsRepo, jobs.WorkerConfig{
		Concurrency:    cfg.Worker.Concurrency,
		PollInterval:   cfg.Worker.PollInterval,
		LeaseDuration:  cfg.Worker.LeaseDuration,
		RecoveryPeriod: cfg.Worker.RecoveryPeriod,
		Observer:       metricsReg,
		Logger:         logger,
	})
	if err != nil {
		return err
	}

	if cfg.Storage.IsConfigured() {
		objectStore, err := storage.NewS3Storage(ctx, storage.S3Config{
			Endpoint:        cfg.Storage.Endpoint,
			PresignEndpoint: cfg.Storage.PresignEndpoint,
			PublicBaseURL:   cfg.Storage.PublicBaseURL,
			Bucket:          cfg.Storage.Bucket,
			Region:          cfg.Storage.Region,
			AccessKeyID:     cfg.Storage.AccessKeyID,
			SecretAccessKey: cfg.Storage.SecretAccessKey,
			UsePathStyle:    cfg.Storage.UsePathStyle,
			PresignTTL:      cfg.Storage.PresignTTL,
		})
		if err != nil {
			logger.Error("worker failed to initialize object storage", slog.String("error", err.Error()))
			return err
		}
		mediaRepo, err := media.NewPostgresRepository(pgDB)
		if err != nil {
			return err
		}
		mediaSvc, err := media.NewService(mediaRepo, objectStore, media.ServiceConfig{
			PresignTTL:                cfg.Storage.PresignTTL,
			MaxFileSizeBytes:          cfg.Storage.MaxFileSizeBytes,
			MaxConcurrentVerification: cfg.Storage.OptimizationMaxConcurrent,
			PublicMediaBaseURL:        cfg.Storage.MediaPublicBaseURL,
			Optimization: &media.OptimizationOptions{
				Enabled: cfg.Storage.OptimizationEnabled,
				Quality: cfg.Storage.OptimizationWebPQuality,
			},
		})
		if err != nil {
			return err
		}
		mediaSvc.SetCache(cacheHelper)
		mediaSvc.SetMetricsObserver(metricsReg)

		if err := worker.Register(media.JobTypeMediaOptimize, mediaSvc.ProcessMediaOptimizeJob); err != nil {
			return err
		}
		logger.Info("registered background job handler", slog.String("job_type", media.JobTypeMediaOptimize))
	} else {
		logger.Warn("object storage not configured; media.optimize handler not registered")
	}

	// Register durable delivery tracking sync handler and periodic scheduler.
	var deliverySchedDone chan struct{}
	if cfg.Delivery.CredentialsKey != "" {
		legacyRaw := make(map[string][]byte, len(cfg.Delivery.LegacyKeys))
		for lid, b64 := range cfg.Delivery.LegacyKeys {
			rawKey, dErr := crypto.DecodeKeyBase64(b64)
			if dErr != nil {
				logger.Error("worker invalid DELIVERY_CREDENTIALS_LEGACY_KEYS entry", slog.String("key_id", lid), slog.Any("error", dErr))
				return dErr
			}
			legacyRaw[lid] = rawKey
		}
		primaryRaw, dErr := crypto.DecodeKeyBase64(cfg.Delivery.CredentialsKey)
		if dErr != nil {
			logger.Error("worker invalid DELIVERY_CREDENTIALS_KEY", slog.Any("error", dErr))
			return dErr
		}
		sealer, sErr := crypto.NewAESGCMEncryptor(cfg.Delivery.CredentialsKeyID, primaryRaw, legacyRaw)
		if sErr != nil {
			logger.Error("worker invalid delivery encryption keyring", slog.Any("error", sErr))
			return sErr
		}
		deliveryRepo, err := delivery.NewPostgresRepository(pgDB)
		if err != nil {
			return err
		}
		deliveryReg, err := delivery.NewRegistry(delivery.DefaultProviders()...)
		if err != nil {
			return err
		}
		deliverySvc, err := delivery.NewService(deliveryRepo, deliveryReg, sealer)
		if err != nil {
			return err
		}
		deliverySvc.SetMetricsObserver(metricsReg)
		if err := worker.Register(delivery.JobTypeTrackingSync, deliverySvc.ProcessTrackingSyncJob); err != nil {
			return err
		}
		logger.Info("registered background job handler", slog.String("job_type", delivery.JobTypeTrackingSync))

		deliverySchedDone = make(chan struct{})
		go func() {
			defer close(deliverySchedDone)
			enqueueDue := func() {
				qCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				due, dErr := deliverySvc.ListShipmentsDueForTracking(qCtx, 30*time.Minute, 50)
				if dErr != nil {
					logger.Warn("delivery tracking scheduler query failed", slog.String("error", dErr.Error()))
					return
				}
				bucket := time.Now().UTC().Truncate(15 * time.Minute).Format("200601021504")
				for _, item := range due {
					payload, _ := json.Marshal(delivery.TrackingSyncJobPayload{
						TenantID:      item.TenantID,
						StoreID:       item.StoreID,
						ShipmentID:    item.ShipmentID,
						IntegrationID: item.IntegrationID,
					})
					_, _, _ = jobsRepo.Enqueue(qCtx, jobs.EnqueueInput{
						TenantID:       item.TenantID,
						StoreID:        item.StoreID,
						Type:           delivery.JobTypeTrackingSync,
						Payload:        payload,
						IdempotencyKey: fmt.Sprintf("track:%s:%s", item.ShipmentID, bucket),
						MaxAttempts:    4,
					})
				}
			}
			t := time.NewTicker(5 * time.Minute)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					enqueueDue()
				}
			}
		}()
	} else {
		logger.Warn("DELIVERY_CREDENTIALS_KEY not set; delivery.tracking_sync handler not registered")
	}

	queueStats := &cachedJobStats{}
	metricsReg.SetJobQueueStatsProvider(queueStats)
	statsDone := make(chan struct{})
	go func() {
		defer close(statsDone)
		update := func() {
			qCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			if s, err := jobsRepo.Metrics(qCtx); err == nil {
				queueStats.Store(s)
			}
		}
		update()
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				update()
			}
		}
	}()

	if cfg.Worker.MetricsAddr != "" {
		mux := http.NewServeMux()
		mux.Handle("/metrics", metricsReg.Handler())
		mux.HandleFunc("/health/live", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		})
		mux.HandleFunc("/health/ready", func(w http.ResponseWriter, r *http.Request) {
			if !worker.IsRunning() {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"starting"}`))
				return
			}
			pCtx, pCancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer pCancel()
			if err := pgDB.Ping(pCtx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"db_unavailable"}`))
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ready"}`))
		})
		srv := &http.Server{
			Addr:              cfg.Worker.MetricsAddr,
			Handler:           mux,
			ReadHeaderTimeout: 3 * time.Second,
			ReadTimeout:       5 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		ln, err := net.Listen("tcp", cfg.Worker.MetricsAddr)
		if err != nil {
			return fmt.Errorf("listen worker metrics on %s: %w", cfg.Worker.MetricsAddr, err)
		}
		logger.Info("worker internal health/metrics listening", slog.String("addr", ln.Addr().String()))
		go func() {
			if serveErr := srv.Serve(ln); serveErr != nil && serveErr != http.ErrServerClosed {
				logger.Error("worker metrics server error", slog.String("error", serveErr.Error()))
			}
		}()
		defer func() {
			shCtx, cancel := context.WithTimeout(context.Background(), cfg.Worker.ShutdownTimeout)
			defer cancel()
			_ = srv.Shutdown(shCtx)
		}()
	}

	logger.Info("background worker starting",
		slog.Int("concurrency", cfg.Worker.Concurrency),
		slog.Duration("poll_interval", cfg.Worker.PollInterval),
		slog.Duration("lease_duration", cfg.Worker.LeaseDuration),
	)

	if err := worker.Run(ctx); err != nil {
		return err
	}
	<-statsDone
	if deliverySchedDone != nil {
		<-deliverySchedDone
	}
	logger.Info("background worker stopped cleanly")
	return nil
}
