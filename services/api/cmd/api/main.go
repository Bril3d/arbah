// Command api starts the Arbah multi-tenant commerce HTTP API server.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/analytics"
	"github.com/Bril3d/arbah/services/api/internal/modules/cart"
	"github.com/Bril3d/arbah/services/api/internal/modules/catalog"
	"github.com/Bril3d/arbah/services/api/internal/modules/delivery"
	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
	"github.com/Bril3d/arbah/services/api/internal/modules/inventory"
	"github.com/Bril3d/arbah/services/api/internal/modules/media"
	"github.com/Bril3d/arbah/services/api/internal/modules/onboarding"
	"github.com/Bril3d/arbah/services/api/internal/modules/orders"
	"github.com/Bril3d/arbah/services/api/internal/modules/payments"
	"github.com/Bril3d/arbah/services/api/internal/modules/pricing"
	"github.com/Bril3d/arbah/services/api/internal/modules/stores"
	"github.com/Bril3d/arbah/services/api/internal/modules/tenants"
	"github.com/Bril3d/arbah/services/api/internal/modules/themes"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
	"github.com/Bril3d/arbah/services/api/internal/platform/crypto"
	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/Bril3d/arbah/services/api/internal/platform/jobs"
	"github.com/Bril3d/arbah/services/api/internal/platform/logging"
	"github.com/Bril3d/arbah/services/api/internal/platform/mail"
	"github.com/Bril3d/arbah/services/api/internal/platform/metrics"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
	"github.com/Bril3d/arbah/services/api/internal/server"
)

const dbStartupTimeout = 5 * time.Second

type dbResource interface {
	server.ReadinessChecker
	Close()
}

type dbOpener func(ctx context.Context, cfg config.DatabaseConfig) (dbResource, error)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "run HTTP readiness probe against local API server and exit")
	cleanupCarts := flag.Bool("cleanup-carts", false, "delete expired guest shopping carts and exit")
	cleanupMedia := flag.Bool("cleanup-media", false, "delete abandoned staging media uploads and exit")
	cleanupMediaGrace := flag.Duration("cleanup-media-grace", 5*time.Minute, "grace period before claiming abandoned media staging objects")
	cleanupBatch := flag.Int("cleanup-batch", 1000, "maximum expired records processed per batch")
	flag.Parse()

	if *healthcheck {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := runHealthcheck(ctx, os.Getenv("HTTP_ADDR")); err != nil {
			fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *cleanupCarts {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := runCartCleanup(ctx, os.Stdout, *cleanupBatch); err != nil {
			fmt.Fprintf(os.Stderr, "cart cleanup failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if *cleanupMedia {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := runMediaCleanup(ctx, os.Stdout, *cleanupMediaGrace, *cleanupBatch); err != nil {
			fmt.Fprintf(os.Stderr, "media staging cleanup failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "api server exited with error: %v\n", err)
		os.Exit(1)
	}
}

func runHealthcheck(ctx context.Context, httpAddr string) error {
	addr := strings.TrimSpace(httpAddr)
	if addr == "" {
		addr = ":8080"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		port = "8080"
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
	return runWithDBOpener(ctx, out, openPostgresPool)
}

func runWithDBOpener(ctx context.Context, out io.Writer, openDB dbOpener) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := logging.New(out, cfg.LogLevel, cfg.Env)

	dbInitCtx, cancelDBInit := context.WithTimeout(ctx, dbStartupTimeout)
	defer cancelDBInit()

	dbRes, err := openDB(dbInitCtx, cfg.Database)
	if err != nil {
		logger.Error("failed to initialize postgresql pool", slog.String("error", err.Error()))
		return err
	}
	defer func() {
		dbRes.Close()
		logger.Info("postgresql pool closed")
	}()

	logger.Info("postgresql pool connected")

	metricsReg := metrics.New()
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
			logger.Warn("redis cache disabled due to configuration error; falling back to postgresql", slog.String("error", rErr.Error()))
			metricsReg.SetCacheUp(false)
		} else {
			cacheClient = rc
			defer func() {
				_ = rc.Close()
				logger.Info("redis client closed")
			}()
			pingCtx, pingCancel := context.WithTimeout(ctx, 2*time.Second)
			if pErr := rc.Ping(pingCtx); pErr != nil {
				logger.Warn("redis unreachable at startup; serving requests from postgresql", slog.String("error", pErr.Error()))
				metricsReg.SetCacheUp(false)
			} else {
				logger.Info("redis cache connected")
				metricsReg.SetCacheUp(true)
			}
			pingCancel()
			go func() {
				t := time.NewTicker(15 * time.Second)
				defer t.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-t.C:
						pCtx, pCancel := context.WithTimeout(ctx, 2*time.Second)
						metricsReg.SetCacheUp(rc.Ping(pCtx) == nil)
						pCancel()
					}
				}
			}()
		}
	}
	cacheHelper := cache.NewHelper(cacheClient, cfg.Redis.KeyPrefix, metricsReg)

	var tlsAskHandler http.HandlerFunc
	serverOpts := []server.Option{server.WithMetrics(metricsReg)}
	if pgDB, ok := dbRes.(*database.DB); ok {
		metricsReg.SetPoolStatsProvider(pgDB.Pool())
		jobsRepo, err := jobs.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize jobs repository", slog.Any("error", err))
			return err
		}
		repo, err := identity.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize identity repository", slog.Any("error", err))
			return err
		}
		var mailer mail.Mailer = mail.NewNoopMailer(logger)
		if cfg.Mail.Provider == "smtp" {
			smtpMailer, mErr := mail.NewSMTPMailer(mail.SMTPConfig{
				Host:        cfg.Mail.SMTPHost,
				Port:        cfg.Mail.SMTPPort,
				Username:    cfg.Mail.SMTPUser,
				Password:    cfg.Mail.SMTPPass,
				TLSMode:     cfg.Mail.SMTPTLSMode,
				FromAddress: cfg.Mail.FromAddress,
				FromName:    cfg.Mail.FromName,
				Timeout:     cfg.Mail.SMTPTimeout,
			})
			if mErr != nil {
				logger.Error("failed to initialize smtp mailer", slog.Any("error", mErr))
				return mErr
			}
			mailer = smtpMailer
			logger.Info("smtp mailer configured",
				slog.String("host", cfg.Mail.SMTPHost),
				slog.Int("port", cfg.Mail.SMTPPort),
				slog.String("tls_mode", cfg.Mail.SMTPTLSMode),
			)
		} else {
			logger.Warn("mail provider disabled; verification and reset emails will not be delivered")
		}

		identityHasher := identity.NewPasswordHasherWithLimit(nil, cfg.Auth.Argon2MaxConcurrent, 0)
		identitySvc, err := identity.NewService(repo, identityHasher, identity.ServiceConfig{
			SessionTTL:            cfg.Auth.SessionTTL,
			SessionActivityWindow: cfg.Auth.SessionActivityWindow,
			Mailer:                mailer,
			MailBaseURL:           cfg.Mail.BaseURL,
			Logger:                logger,
		})
		if err != nil {
			logger.Error("failed to initialize identity service", slog.Any("error", err))
			return err
		}
		csrfMgr := middleware.NewCSRFManager(
			cfg.Auth.CSRFCookieName,
			cfg.Auth.CSRFSecret,
			cfg.Auth.SessionCookieSecure,
			cfg.Auth.SessionTTL,
			cfg.CORS.AllowedOrigins,
		)
		rateLimiter := middleware.NewRateLimiter(cfg.Auth.RateLimitPerMinute, cfg.Auth.RateLimitBurst)
		authHandler, err := identity.NewHandler(
			identitySvc,
			identity.HandlerConfig{
				SessionCookieName:   cfg.Auth.SessionCookieName,
				SessionCookieSecure: cfg.Auth.SessionCookieSecure,
				SessionTTL:          cfg.Auth.SessionTTL,
			},
			csrfMgr,
			rateLimiter,
		)
		if err != nil {
			logger.Error("failed to initialize auth handler", slog.Any("error", err))
			return err
		}

		tenantsRepo, err := tenants.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize tenants repository", slog.Any("error", err))
			return err
		}
		tenantsSvc, err := tenants.NewService(tenantsRepo)
		if err != nil {
			logger.Error("failed to initialize tenants service", slog.Any("error", err))
			return err
		}
		tenantsHandler, err := tenants.NewHandler(tenantsSvc, identitySvc, csrfMgr, cfg.Auth.SessionCookieName)
		if err != nil {
			logger.Error("failed to initialize tenants handler", slog.Any("error", err))
			return err
		}

		onboardingRepo, err := onboarding.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize onboarding repository", slog.Any("error", err))
			return err
		}
		onboardingSvc, err := onboarding.NewService(onboardingRepo, identityHasher, onboarding.ServiceConfig{
			SessionTTL:         cfg.Auth.SessionTTL,
			PlatformBaseDomain: cfg.Domains.PlatformBaseDomain,
		})
		if err != nil {
			logger.Error("failed to initialize onboarding service", slog.Any("error", err))
			return err
		}
		onboardingSvc.SetVerificationHook(identitySvc.SendInitialVerificationEmail)
		onboardingHandler, err := onboarding.NewHandler(
			onboardingSvc,
			identitySvc,
			onboarding.HandlerConfig{
				SessionCookieName:   cfg.Auth.SessionCookieName,
				SessionCookieSecure: cfg.Auth.SessionCookieSecure,
				SessionTTL:          cfg.Auth.SessionTTL,
			},
			csrfMgr,
			middleware.NewRateLimiter(cfg.Auth.RateLimitPerMinute, cfg.Auth.RateLimitBurst),
		)
		if err != nil {
			logger.Error("failed to initialize onboarding handler", slog.Any("error", err))
			return err
		}

		storesRepo, err := stores.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize stores repository", slog.Any("error", err))
			return err
		}
		storesSvc, err := stores.NewService(storesRepo, stores.NewNetDNSResolver(), stores.ServiceConfig{
			VerificationTTL: cfg.Domains.VerificationTTL,
			CacheTTL:        cfg.Domains.PublicResolutionCacheTTL,
		})
		if err != nil {
			logger.Error("failed to initialize stores service", slog.Any("error", err))
			return err
		}
		storesSvc.SetCache(cacheHelper)
		tlsAskHandler = func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			domain := strings.TrimSpace(r.URL.Query().Get("domain"))
			if domain == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			askCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if _, err := storesSvc.ResolvePublicStore(askCtx, domain); err != nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
		}
		verifyLimiter := middleware.NewRateLimiter(cfg.Domains.VerifyRateLimitPerMinute, cfg.Domains.VerifyRateLimitBurst)
		storesHandler, err := stores.NewHandler(
			storesSvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			verifyLimiter,
			stores.HandlerConfig{
				SessionCookieName: cfg.Auth.SessionCookieName,
				TrustedProxies:    cfg.TrustedProxies,
			},
		)
		if err != nil {
			logger.Error("failed to initialize stores handler", slog.Any("error", err))
			return err
		}

		themesRepo, err := themes.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize themes repository", slog.Any("error", err))
			return err
		}
		themesSvc, err := themes.NewService(themesRepo, storesSvc, themes.ServiceConfig{
			CacheTTL: cfg.Domains.PublicResolutionCacheTTL,
		})
		if err != nil {
			logger.Error("failed to initialize themes service", slog.Any("error", err))
			return err
		}
		themesSvc.SetCache(cacheHelper, cfg.Cache.ThemeTTL)
		themesHandler, err := themes.NewHandler(
			themesSvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			themes.HandlerConfig{
				SessionCookieName: cfg.Auth.SessionCookieName,
				TrustedProxies:    cfg.TrustedProxies,
			},
		)
		if err != nil {
			logger.Error("failed to initialize themes handler", slog.Any("error", err))
			return err
		}

		catalogRepo, err := catalog.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize catalog repository", slog.Any("error", err))
			return err
		}
		catalogSvc, err := catalog.NewService(catalogRepo, storesSvc)
		if err != nil {
			logger.Error("failed to initialize catalog service", slog.Any("error", err))
			return err
		}
		catalogSvc.SetMediaPublicBaseURL(cfg.Storage.MediaPublicBaseURL)
		catalogSvc.SetCache(cacheHelper, catalog.CacheTTLs{
			CategoriesTTL:    cfg.Cache.CategoriesTTL,
			ProductDetailTTL: cfg.Cache.ProductDetailTTL,
			ProductListTTL:   cfg.Cache.ProductListTTL,
		})
		catalogHandler, err := catalog.NewHandler(
			catalogSvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			catalog.HandlerConfig{
				SessionCookieName: cfg.Auth.SessionCookieName,
				TrustedProxies:    cfg.TrustedProxies,
			},
		)
		if err != nil {
			logger.Error("failed to initialize catalog handler", slog.Any("error", err))
			return err
		}

		inventoryRepo, err := inventory.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize inventory repository", slog.Any("error", err))
			return err
		}
		inventorySvc, err := inventory.NewService(inventoryRepo)
		if err != nil {
			logger.Error("failed to initialize inventory service", slog.Any("error", err))
			return err
		}
		inventorySvc.SetCache(cacheHelper)
		inventoryHandler, err := inventory.NewHandler(
			inventorySvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			cfg.Auth.SessionCookieName,
		)
		if err != nil {
			logger.Error("failed to initialize inventory handler", slog.Any("error", err))
			return err
		}

		pricingRepo, err := pricing.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize pricing repository", slog.Any("error", err))
			return err
		}
		pricingSvc, err := pricing.NewService(pricingRepo, storesSvc)
		if err != nil {
			logger.Error("failed to initialize pricing service", slog.Any("error", err))
			return err
		}
		pricingHandler, err := pricing.NewHandler(
			pricingSvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			pricing.HandlerConfig{
				SessionCookieName: cfg.Auth.SessionCookieName,
				CartCookieName:    cfg.Cart.CookieName,
				TrustedProxies:    cfg.TrustedProxies,
			},
		)
		if err != nil {
			logger.Error("failed to initialize pricing handler", slog.Any("error", err))
			return err
		}

		cartRepo, err := cart.NewPostgresRepository(pgDB, cart.WithPricingEvaluator(pricingSvc))
		if err != nil {
			logger.Error("failed to initialize cart repository", slog.Any("error", err))
			return err
		}
		cartSvc, err := cart.NewService(cartRepo, storesSvc, cart.ServiceConfig{
			CartTTL:          cfg.Cart.TTL,
			CleanupRetention: cfg.Cart.CleanupRetention,
		})
		if err != nil {
			logger.Error("failed to initialize cart service", slog.Any("error", err))
			return err
		}
		pricingHandler.SetCartShippingMethodLookup(cartSvc)
		cartHandler, err := cart.NewHandler(cartSvc, cart.HandlerConfig{
			CartCookieName:   cfg.Cart.CookieName,
			CartCookieSecure: cfg.Cart.CookieSecure,
			CartTTL:          cfg.Cart.TTL,
			TrustedProxies:   cfg.TrustedProxies,
		})
		if err != nil {
			logger.Error("failed to initialize cart handler", slog.Any("error", err))
			return err
		}

		paymentsRepo, err := payments.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize payments repository", slog.Any("error", err))
			return err
		}
		paymentsReg, err := payments.NewProviderRegistry(payments.NewCODProvider())
		if err != nil {
			logger.Error("failed to initialize payments registry", slog.Any("error", err))
			return err
		}
		paymentsSvc, err := payments.NewService(paymentsRepo, storesSvc, paymentsReg)
		if err != nil {
			logger.Error("failed to initialize payments service", slog.Any("error", err))
			return err
		}
		paymentsHandler, err := payments.NewHandler(
			paymentsSvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			payments.HandlerConfig{
				SessionCookieName: cfg.Auth.SessionCookieName,
				TrustedProxies:    cfg.TrustedProxies,
			},
		)
		if err != nil {
			logger.Error("failed to initialize payments handler", slog.Any("error", err))
			return err
		}

		ordersRepo, err := orders.NewPostgresRepository(pgDB, orders.WithPaymentHook(paymentsSvc), orders.WithPricingHook(pricingSvc))
		if err != nil {
			logger.Error("failed to initialize orders repository", slog.Any("error", err))
			return err
		}
		ordersSvc, err := orders.NewService(ordersRepo, storesSvc, orders.ServiceConfig{
			Publisher: orders.NewLoggingEventPublisher(logger),
		})
		if err != nil {
			logger.Error("failed to initialize orders service", slog.Any("error", err))
			return err
		}
		ordersSvc.SetCache(cacheHelper)
		ordersLookupLimiter := middleware.NewRateLimiter(cfg.Orders.LookupRateLimitPerMinute, cfg.Orders.LookupRateLimitBurst)
		ordersHandler, err := orders.NewHandler(
			ordersSvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			ordersLookupLimiter,
			orders.HandlerConfig{
				SessionCookieName: cfg.Auth.SessionCookieName,
				CartCookieName:    cfg.Cart.CookieName,
				CartCookieSecure:  cfg.Cart.CookieSecure,
				TrustedProxies:    cfg.TrustedProxies,
			},
		)
		if err != nil {
			logger.Error("failed to initialize orders handler", slog.Any("error", err))
			return err
		}

		analyticsRepo, err := analytics.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize analytics repository", slog.Any("error", err))
			return err
		}
		analyticsSvc, err := analytics.NewService(analyticsRepo, analytics.WithLogger(logger))
		if err != nil {
			logger.Error("failed to initialize analytics service", slog.Any("error", err))
			return err
		}
		analyticsHandler, err := analytics.NewHandler(
			analyticsSvc,
			identitySvc,
			identitySvc,
			cfg.Auth.SessionCookieName,
		)
		if err != nil {
			logger.Error("failed to initialize analytics handler", slog.Any("error", err))
			return err
		}

		var deliverySealer crypto.Sealer = crypto.UnconfiguredSealer{}
		if cfg.Delivery.CredentialsKey != "" {
			legacyRaw := make(map[string][]byte, len(cfg.Delivery.LegacyKeys))
			for lid, b64 := range cfg.Delivery.LegacyKeys {
				rawKey, dErr := crypto.DecodeKeyBase64(b64)
				if dErr != nil {
					logger.Error("invalid DELIVERY_CREDENTIALS_LEGACY_KEYS entry", slog.String("key_id", lid), slog.Any("error", dErr))
					return dErr
				}
				legacyRaw[lid] = rawKey
			}
			primaryRaw, dErr := crypto.DecodeKeyBase64(cfg.Delivery.CredentialsKey)
			if dErr != nil {
				logger.Error("invalid DELIVERY_CREDENTIALS_KEY", slog.Any("error", dErr))
				return dErr
			}
			enc, eErr := crypto.NewAESGCMEncryptor(cfg.Delivery.CredentialsKeyID, primaryRaw, legacyRaw)
			if eErr != nil {
				logger.Error("invalid delivery encryption keyring", slog.Any("error", eErr))
				return eErr
			}
			deliverySealer = enc
		} else {
			logger.Warn("DELIVERY_CREDENTIALS_KEY not set; carrier credential encryption will fail closed")
		}
		deliveryRepo, err := delivery.NewPostgresRepository(pgDB)
		if err != nil {
			logger.Error("failed to initialize delivery repository", slog.Any("error", err))
			return err
		}
		deliveryReg, err := delivery.NewRegistry(delivery.DefaultProviders()...)
		if err != nil {
			logger.Error("failed to initialize delivery provider registry", slog.Any("error", err))
			return err
		}
		deliverySvc, err := delivery.NewService(deliveryRepo, deliveryReg, deliverySealer)
		if err != nil {
			logger.Error("failed to initialize delivery service", slog.Any("error", err))
			return err
		}
		deliverySvc.SetMetricsObserver(metricsReg)
		deliveryHandler, err := delivery.NewHandler(
			deliverySvc,
			identitySvc,
			identitySvc,
			csrfMgr,
			delivery.HandlerConfig{
				SessionCookieName: cfg.Auth.SessionCookieName,
				TrustedProxies:    cfg.TrustedProxies,
			},
		)
		if err != nil {
			logger.Error("failed to initialize delivery handler", slog.Any("error", err))
			return err
		}

		serverOpts = append(serverOpts,
			server.WithV1Routes(authHandler),
			server.WithV1Routes(tenantsHandler),
			server.WithV1Routes(onboardingHandler),
			server.WithV1Routes(storesHandler),
			server.WithV1Routes(themesHandler),
			server.WithV1Routes(catalogHandler),
			server.WithV1Routes(inventoryHandler),
			server.WithV1Routes(pricingHandler),
			server.WithV1Routes(cartHandler),
			server.WithV1Routes(ordersHandler),
			server.WithV1Routes(paymentsHandler),
			server.WithV1Routes(analyticsHandler),
			server.WithV1Routes(deliveryHandler),
		)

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
				logger.Error("failed to initialize object storage", slog.Any("error", err))
				return err
			}
			mediaRepo, err := media.NewPostgresRepository(pgDB)
			if err != nil {
				logger.Error("failed to initialize media repository", slog.Any("error", err))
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
				logger.Error("failed to initialize media service", slog.Any("error", err))
				return err
			}
			mediaSvc.SetJobEnqueuer(jobsRepo, cfg.Storage.OptimizationEnabled)
			mediaSvc.SetCache(cacheHelper)
			mediaSvc.SetMetricsObserver(metricsReg)
			mediaHandler, err := media.NewHandler(
				mediaSvc,
				identitySvc,
				identitySvc,
				csrfMgr,
				cfg.Auth.SessionCookieName,
			)
			if err != nil {
				logger.Error("failed to initialize media handler", slog.Any("error", err))
				return err
			}
			serverOpts = append(serverOpts, server.WithV1Routes(mediaHandler))
		}
	}

	srv, err := server.New(cfg, logger, dbRes, serverOpts...)
	if err != nil {
		logger.Error("failed to initialize http server", slog.Any("error", err))
		return err
	}

	if cfg.MetricsAddr != "" {
		metricsMux := http.NewServeMux()
		metricsMux.Handle("/metrics", metricsReg.Handler())
		if tlsAskHandler != nil {
			metricsMux.HandleFunc("/internal/tls-ask", tlsAskHandler)
		}
		metricsSrv := &http.Server{
			Addr:              cfg.MetricsAddr,
			Handler:           metricsMux,
			ReadHeaderTimeout: 3 * time.Second,
			ReadTimeout:       5 * time.Second,
			WriteTimeout:      5 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		metricsLn, err := net.Listen("tcp", cfg.MetricsAddr)
		if err != nil {
			logger.Error("failed to bind internal metrics listener", slog.String("addr", cfg.MetricsAddr), slog.String("error", err.Error()))
			return fmt.Errorf("listen metrics on %s: %w", cfg.MetricsAddr, err)
		}
		logger.Info("internal metrics server listening", slog.String("addr", metricsLn.Addr().String()))
		go func() {
			if serveErr := metricsSrv.Serve(metricsLn); serveErr != nil && serveErr != http.ErrServerClosed {
				logger.Error("metrics server error", slog.String("error", serveErr.Error()))
			}
		}()
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTPShutdownTimeout)
			defer cancel()
			_ = metricsSrv.Shutdown(shutdownCtx)
		}()
	}

	if err := srv.Run(ctx); err != nil {
		logger.Error("http server terminated with error", slog.Any("error", err))
		return err
	}

	return nil
}

func openPostgresPool(ctx context.Context, cfg config.DatabaseConfig) (dbResource, error) {
	return database.New(ctx, database.Config{
		URL:               cfg.URL,
		MaxConns:          cfg.MaxConns,
		MinConns:          cfg.MinConns,
		MaxConnLifetime:   cfg.MaxConnLifetime,
		MaxConnIdleTime:   cfg.MaxConnIdleTime,
		HealthCheckPeriod: cfg.HealthCheckPeriod,
	})
}

func runCartCleanup(ctx context.Context, out io.Writer, batchLimit int) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := logging.New(out, cfg.LogLevel, cfg.Env)

	dbRes, err := openPostgresPool(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer dbRes.Close()

	pgDB, ok := dbRes.(*database.DB)
	if !ok {
		return fmt.Errorf("unexpected database resource type %T", dbRes)
	}
	repo, err := cart.NewPostgresRepository(pgDB)
	if err != nil {
		return err
	}
	deleted, err := repo.CleanupExpiredCartsGlobal(ctx, cfg.Cart.CleanupRetention, batchLimit)
	if err != nil {
		return err
	}
	logger.Info("expired guest carts cleaned up", slog.Int64("deleted_count", deleted))
	return nil
}

func runMediaCleanup(ctx context.Context, out io.Writer, grace time.Duration, batchLimit int) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := logging.New(out, cfg.LogLevel, cfg.Env)
	if !cfg.Storage.IsConfigured() {
		return fmt.Errorf("object storage is not configured")
	}

	dbRes, err := openPostgresPool(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer dbRes.Close()

	pgDB, ok := dbRes.(*database.DB)
	if !ok {
		return fmt.Errorf("unexpected database resource type %T", dbRes)
	}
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
		return err
	}
	repo, err := media.NewPostgresRepository(pgDB)
	if err != nil {
		return err
	}
	svc, err := media.NewService(repo, objectStore, media.ServiceConfig{
		PresignTTL:       cfg.Storage.PresignTTL,
		MaxFileSizeBytes: cfg.Storage.MaxFileSizeBytes,
	})
	if err != nil {
		return err
	}
	res, err := svc.CleanupAbandonedStagingGlobal(ctx, grace, batchLimit)
	if err != nil {
		return err
	}
	logger.Info("abandoned media staging cleaned up",
		slog.Int("claimed", res.Claimed),
		slog.Int("deleted", res.Deleted),
		slog.Int("failed", res.Failed),
	)
	return nil
}
