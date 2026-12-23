// Package server configures the Gin HTTP engine, foundational middleware, health endpoints, and net/http server lifecycle.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/metrics"
	"github.com/gin-gonic/gin"
)

const (
	serviceName           = "arbah-api"
	maxReadHeaderTimeout  = 5 * time.Second
	readinessCheckTimeout = 2 * time.Second
	defaultMaxBodyBytes   = 1 << 20 // 1 MiB
)

// ReadinessChecker checks whether a required runtime dependency (such as PostgreSQL) is available.
type ReadinessChecker interface {
	Ping(ctx context.Context) error
}

// RouteRegistrar registers HTTP routes onto the versioned /api/v1 router group.
type RouteRegistrar interface {
	RegisterRoutes(v1 *gin.RouterGroup)
}

// Option customizes Server construction.
type Option func(*serverOptions)

type serverOptions struct {
	v1Registrars []RouteRegistrar
	metrics      *metrics.Registry
}

// WithV1Routes attaches a module's /api/v1 route registrar to the HTTP server.
func WithV1Routes(reg RouteRegistrar) Option {
	return func(o *serverOptions) {
		if reg != nil {
			o.v1Registrars = append(o.v1Registrars, reg)
		}
	}
}

// WithMetrics enables low-cardinality Prometheus metrics collection on the server middleware chain.
func WithMetrics(reg *metrics.Registry) Option {
	return func(o *serverOptions) {
		o.metrics = reg
	}
}

// HealthResponse represents the JSON payload returned by health check endpoints.
type HealthResponse struct {
	Status    string `json:"status"`
	Check     string `json:"check"`
	Service   string `json:"service"`
	RequestID string `json:"request_id,omitempty"`
}

// ErrorDetail describes a machine-readable API error without internal details.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse represents the standard JSON error envelope.
type ErrorResponse struct {
	Error     ErrorDetail `json:"error"`
	RequestID string      `json:"request_id,omitempty"`
}

// Server wraps the configured Gin engine and net/http.Server for lifecycle management.
type Server struct {
	engine          *gin.Engine
	httpServer      *http.Server
	logger          *slog.Logger
	shutdownTimeout time.Duration
}

// New constructs a Server with foundational middleware, health routes, and configured HTTP timeouts.
func New(cfg config.Config, logger *slog.Logger, dbChecker ReadinessChecker, opts ...Option) (*Server, error) {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	}

	var options serverOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	engine, err := newEngine(cfg, logger, dbChecker, options.v1Registrars, options.metrics)
	if err != nil {
		return nil, err
	}

	readHeaderTimeout := cfg.HTTPReadTimeout
	if readHeaderTimeout > maxReadHeaderTimeout {
		readHeaderTimeout = maxReadHeaderTimeout
	}

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           engine,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	return &Server{
		engine:          engine,
		httpServer:      httpSrv,
		logger:          logger,
		shutdownTimeout: cfg.HTTPShutdownTimeout,
	}, nil
}

// Handler returns the server's HTTP handler for in-process testing.
func (s *Server) Handler() http.Handler {
	return s.engine
}

// Engine returns the underlying Gin engine for route registration and testing.
func (s *Server) Engine() *gin.Engine {
	return s.engine
}

// Addr returns the configured HTTP bind address.
func (s *Server) Addr() string {
	return s.httpServer.Addr
}

// Timeouts returns the configured read, write, and idle HTTP server timeouts.
func (s *Server) Timeouts() (readTimeout, writeTimeout, idleTimeout time.Duration) {
	return s.httpServer.ReadTimeout, s.httpServer.WriteTimeout, s.httpServer.IdleTimeout
}

// Run binds the configured TCP address and serves HTTP requests until ctx is canceled.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.httpServer.Addr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve accepts connections on ln and performs a graceful shutdown when ctx is canceled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	s.logger.InfoContext(
		ctx,
		"http server listening",
		slog.String("addr", ln.Addr().String()),
	)

	errCh := make(chan error, 1)
	go func() {
		err := s.httpServer.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http server serve: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case serveErr := <-errCh:
		return serveErr
	case <-ctx.Done():
		s.logger.Info("http server shutting down gracefully")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
		defer cancel()

		shutdownErr := s.httpServer.Shutdown(shutdownCtx)
		serveErr := <-errCh

		if shutdownErr != nil {
			return errors.Join(fmt.Errorf("http server shutdown: %w", shutdownErr), serveErr)
		}
		if serveErr != nil {
			return serveErr
		}

		s.logger.Info("http server stopped")
		return nil
	}
}

func newEngine(cfg config.Config, logger *slog.Logger, dbChecker ReadinessChecker, v1Registrars []RouteRegistrar, metricsReg *metrics.Registry) (*gin.Engine, error) {
	switch cfg.Env {
	case "production", "staging":
		gin.SetMode(gin.ReleaseMode)
	case "test":
		gin.SetMode(gin.TestMode)
	default:
		gin.SetMode(gin.DebugMode)
	}

	engine := gin.New()
	if err := engine.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	enableHSTS := cfg.Env == "production" || cfg.Env == "staging"
	mws := []gin.HandlerFunc{
		middleware.RequestID(),
	}
	if metricsReg != nil {
		mws = append(mws, metricsReg.Middleware())
	}
	mws = append(mws,
		middleware.AccessLog(logger),
		middleware.Recovery(logger),
		middleware.SecurityHeadersWithOptions(enableHSTS),
		middleware.CORS(cfg.CORS.AllowedOrigins),
		middleware.MaxBodyBytes(defaultMaxBodyBytes),
	)
	engine.Use(mws...)

	engine.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error: ErrorDetail{
				Code:    "not_found",
				Message: "route not found",
			},
			RequestID: middleware.RequestIDFromGin(c),
		})
	})

	engine.GET("/health/live", liveHealthHandler())
	engine.GET("/health/ready", readyHealthHandler(logger, dbChecker, metricsReg))

	if len(v1Registrars) > 0 {
		v1 := engine.Group("/api/v1")
		for _, reg := range v1Registrars {
			reg.RegisterRoutes(v1)
		}
	}

	return engine, nil
}

func liveHealthHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, HealthResponse{
			Status:    "ok",
			Check:     "live",
			Service:   serviceName,
			RequestID: middleware.RequestIDFromGin(c),
		})
	}
}

func readyHealthHandler(logger *slog.Logger, dbChecker ReadinessChecker, metricsReg *metrics.Registry) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := middleware.RequestIDFromGin(c)
		if dbChecker == nil {
			if metricsReg != nil {
				metricsReg.RecordDBError()
			}
			logger.WarnContext(
				c.Request.Context(),
				"readiness check failed",
				slog.String("request_id", reqID),
				slog.String("dependency", "postgres"),
				slog.String("reason", "unconfigured"),
			)
			c.JSON(http.StatusServiceUnavailable, HealthResponse{
				Status:    "unavailable",
				Check:     "ready",
				Service:   serviceName,
				RequestID: reqID,
			})
			return
		}

		checkCtx, cancel := context.WithTimeout(c.Request.Context(), readinessCheckTimeout)
		defer cancel()

		if err := dbChecker.Ping(checkCtx); err != nil {
			if metricsReg != nil {
				metricsReg.RecordDBError()
			}
			logger.WarnContext(
				c.Request.Context(),
				"readiness check failed",
				slog.String("request_id", reqID),
				slog.String("dependency", "postgres"),
			)
			c.JSON(http.StatusServiceUnavailable, HealthResponse{
				Status:    "unavailable",
				Check:     "ready",
				Service:   serviceName,
				RequestID: reqID,
			})
			return
		}

		c.JSON(http.StatusOK, HealthResponse{
			Status:    "ok",
			Check:     "ready",
			Service:   serviceName,
			RequestID: reqID,
		})
	}
}
