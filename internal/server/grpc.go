// Package server provides gRPC server implementation and lifecycle management.
package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"centrifugo-proxy/internal/admin"
	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/handler/native"
	native_nats "centrifugo-proxy/internal/handler/native_nats"
	"centrifugo-proxy/internal/nats"
	"centrifugo-proxy/internal/observability"
	"centrifugo-proxy/internal/proxyproto"
	"centrifugo-proxy/internal/router"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Version / BuildTime are injected at build time via -ldflags.
var (
	Version   = "dev"
	BuildTime = "unknown"
)

// GRPCServer wraps a gRPC server with centrifugo-proxy specific lifecycle management.
type GRPCServer struct {
	cfg    *config.Config
	logger *zap.Logger

	metrics *observability.Metrics

	registry   handler.Registry
	dispatcher handler.Dispatcher
	engine     *router.Engine

	natsConn    *nats.Connection
	natsPub     nats.Publisher
	natsEnabled bool

	admin *admin.Server

	grpc     *grpc.Server
	listener net.Listener

	metricsHTTP *http.Server
	metricsLn   net.Listener
}

// NewGRPCServer creates a new gRPC server with the handler registry pre-wired
// with the built-in "default" native handler and, when enabled, NATS handlers.
func NewGRPCServer(cfg *config.Config, logger *zap.Logger) (*GRPCServer, error) {
	if logger == nil {
		logger = zap.NewNop()
	}

	// Initialize metrics if enabled.
	var m *observability.Metrics
	if cfg.Observability.MetricsEnabled {
		m = observability.NewMetrics()
		logger.Info("prometheus metrics registered")
	}

	grpcOpts := []grpc.ServerOption{
		grpc.Creds(insecure.NewCredentials()),
	}
	// Wrap with unary interceptor for metrics + timing.
	grpcOpts = append(grpcOpts, grpc.UnaryInterceptor(unaryInterceptor(m, logger)))

	if cfg.GRPC.MaxRecvMsgSize > 0 {
		grpcOpts = append(grpcOpts, grpc.MaxRecvMsgSize(cfg.GRPC.MaxRecvMsgSize*1024*1024))
	}
	if cfg.GRPC.MaxSendMsgSize > 0 {
		grpcOpts = append(grpcOpts, grpc.MaxSendMsgSize(cfg.GRPC.MaxSendMsgSize*1024*1024))
	}

	grpcSrv := grpc.NewServer(grpcOpts...)

	registry := handler.NewRegistry()
	if err := registry.Register("default", native.NewDefaultHandler(logger)); err != nil {
		return nil, fmt.Errorf("register default handler: %w", err)
	}
	logger.Debug("registered default handler")

	server := &GRPCServer{
		cfg:      cfg,
		logger:   logger,
		metrics:  m,
		registry: registry,
		grpc:     grpcSrv,
	}

	// Initialize NATS if enabled — connections are opened lazily on Start().
	if cfg.NATS.Enabled {
		server.natsEnabled = true
		server.natsConn = nats.NewConnection(toNATSConfig(cfg.NATS), logger)
		server.natsPub = nats.NewPublisher(toNATSPublishConfig(cfg.NATS.Publish), server.natsConn, logger)

		// The engine is always created when NATS is enabled — even with zero
		// static routes — so that the Admin API can add routes at runtime.
		routes := make([]router.Route, len(cfg.NATS.Routes))
		for i, r := range cfg.NATS.Routes {
			routes[i] = router.Route{
				Name:            r.Name,
				Enabled:         r.Enabled,
				Source:          r.Source,
				Priority:        r.Priority,
				Match:           router.Match{Type: router.MatchType(r.Match.Type), Pattern: r.Match.Pattern},
				Target:          router.Target{Subject: r.Target.Subject},
				ContinueOnMatch: r.ContinueOnMatch,
			}
		}
		routingCfg := router.Config{MaxFanout: cfg.NATS.Routing.MaxFanout, Dedupe: cfg.NATS.Routing.Dedupe}
		var err error
		server.engine, err = router.NewEngine(routes, routingCfg)
		if err != nil {
			return nil, fmt.Errorf("build routing engine: %w", err)
		}
		logger.Info("routing engine built", zap.Int("rules", len(server.engine.Routes())))

		if err := registry.Register("nats_publish",
			native_nats.NewPublishHandler(server.natsPub, cfg.NATS.Publish, logger).WithRouter(server.engine)); err != nil {
			return nil, fmt.Errorf("register nats_publish: %w", err)
		}
		if err := registry.Register("nats_map_publish",
			native_nats.NewMapPublishHandler(server.natsPub, cfg.NATS.Publish, logger).WithRouter(server.engine)); err != nil {
			return nil, fmt.Errorf("register nats_map_publish: %w", err)
		}
		if err := registry.Register("nats_map_remove",
			native_nats.NewMapRemoveHandler(server.natsPub, cfg.NATS.Publish, logger).WithRouter(server.engine)); err != nil {
			return nil, fmt.Errorf("register nats_map_remove: %w", err)
		}
		logger.Info("nats handlers registered",
			zap.String("mode", string(cfg.NATS.Publish.Mode)),
			zap.String("policy", string(cfg.NATS.Publish.FailurePolicy)),
			zap.Bool("has_router", server.engine != nil),
		)
	}

	server.dispatcher = handler.NewDispatcher(cfg, registry, handler.WithLogger(logger))

	svc := NewProxyService(server.dispatcher, logger)
	proxyproto.RegisterCentrifugoProxyServer(grpcSrv, svc)

	// Admin server is created always (even when disabled) so handlers wiring works.
	// Start() will skip actually listening when cfg.admin.enabled is false.
	server.admin = admin.NewServer(admin.Deps{
		Config:    cfg,
		Registry:  registry,
		Router:    server.engine,
		Version:   Version,
		BuildTime: BuildTime,
	}, logger)

	return server, nil
}

// Registry returns the handler registry for runtime registration of additional handlers.
func (s *GRPCServer) Registry() handler.Registry { return s.registry }

// Engine returns the routing engine (nil if NATS not enabled).
func (s *GRPCServer) Engine() *router.Engine { return s.engine }

// Start starts the gRPC listener and, when enabled, NATS connection, Admin HTTP server and Metrics server.
func (s *GRPCServer) Start() error {
	if s.natsEnabled {
		if err := s.natsConn.Connect(); err != nil {
			return fmt.Errorf("nats connect: %w", err)
		}
		if s.metrics != nil {
			s.metrics.NATSConnected.Set(1)
		}
	}

	if s.cfg.Admin.Enabled && s.admin != nil {
		if err := s.admin.Start(); err != nil {
			s.logger.Warn("admin server start failed", zap.Error(err))
			// Admin failure is non-fatal — gRPC continues.
		}
	}

	if s.cfg.Observability.MetricsEnabled && s.metrics != nil {
		if err := s.startMetricsServer(); err != nil {
			s.logger.Warn("metrics server start failed", zap.Error(err))
			// Non-fatal.
		}
	}

	ln, err := net.Listen("tcp", s.cfg.GRPC.Address)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", s.cfg.GRPC.Address, err)
	}
	s.listener = ln

	go func() {
		if err := s.grpc.Serve(ln); err != nil {
			s.logger.Error("gRPC server serve error", zap.Error(err))
		}
	}()

	return nil
}

func (s *GRPCServer) startMetricsServer() error {
	addr := s.cfg.Observability.MetricsAddress
	if addr == "" {
		addr = ":9090"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	s.metricsHTTP = &http.Server{Handler: mux}
	s.metricsLn = ln
	go func() {
		if err := s.metricsHTTP.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.logger.Error("metrics server serve error", zap.Error(err))
		}
	}()
	s.logger.Info("prometheus metrics server started", zap.String("address", addr))
	return nil
}

// GracefulShutdown stops gRPC → Admin HTTP → Metrics → NATS gracefully.
func (s *GRPCServer) GracefulShutdown() error {
	timeout := s.cfg.Service.GracefulShutdownTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	done := make(chan struct{})
	go func() {
		s.grpc.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		s.logger.Warn("graceful shutdown timed out, forcing stop")
		s.grpc.Stop()
	}

	if s.admin != nil {
		if err := s.admin.GracefulShutdown(); err != nil {
			s.logger.Warn("admin shutdown error", zap.Error(err))
		}
	}

	if s.metricsHTTP != nil {
		sctx, scancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer scancel()
		if err := s.metricsHTTP.Shutdown(sctx); err != nil {
			s.logger.Warn("metrics shutdown error", zap.Error(err))
		}
	}

	if s.natsEnabled && s.natsConn != nil {
		if err := s.natsConn.Close(); err != nil {
			s.logger.Warn("nats close error", zap.Error(err))
		} else {
			s.logger.Info("nats connection closed")
		}
		if s.metrics != nil {
			s.metrics.NATSConnected.Set(0)
		}
	}

	return nil
}

// ForceStop stops everything immediately.
func (s *GRPCServer) ForceStop() {
	s.grpc.Stop()
	if s.natsEnabled && s.natsConn != nil {
		_ = s.natsConn.Close()
	}
	if s.admin != nil {
		_ = s.admin.GracefulShutdown()
	}
	if s.metricsHTTP != nil {
		_ = s.metricsHTTP.Close()
	}
}

// ---- gRPC metrics interceptor ----

func unaryInterceptor(m *observability.Metrics, logger *zap.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)
		dur := time.Since(start)

		if m != nil {
			method := methodName(info.FullMethod)
			if m.GRPCRequestDuration != nil {
				m.GRPCRequestDuration.WithLabelValues(method).Observe(dur.Seconds())
			}
			result := "ok"
			if err != nil {
				result = "error"
			}
			if m.GRPCRequestsTotal != nil {
				m.GRPCRequestsTotal.WithLabelValues(method, result).Inc()
			}
		}
		if logger != nil {
			logger.Debug("grpc request",
				zap.String("method", info.FullMethod),
				zap.Duration("duration", dur),
				zap.Error(err),
			)
		}
		return resp, err
	}
}

// methodName extracts the last path segment from a full gRPC method.
// e.g. "/centrifugo.proxy.Proxy/Publish" → "Publish".
func methodName(full string) string {
	for i := len(full) - 1; i >= 0; i-- {
		if full[i] == '/' {
			return full[i+1:]
		}
	}
	return full
}

// ---- helpers ----

func toNATSConfig(c config.NATSConfig) nats.Config {
	mode := nats.ModeCore
	if c.Publish.Mode == config.NATSPublishModeJetStream || c.Connection.UseJetStream {
		mode = nats.ModeJetStream
	}
	fp := nats.FailurePolicyReject
	if c.Publish.FailurePolicy == config.NATSFailurePolicyAllow {
		fp = nats.FailurePolicyAllow
	}
	return nats.Config{
		Enabled: c.Enabled,
		Servers: c.Servers,
		Connection: nats.ConnectionConfig{
			Name:          c.Connection.Name,
			Timeout:       c.Connection.Timeout,
			ReconnectWait: c.Connection.ReconnectWait,
			MaxReconnects: c.Connection.MaxReconnects,
			DrainTimeout:  c.Connection.DrainTimeout,
			UseJetStream:  c.Connection.UseJetStream,
		},
		Publish: nats.PublishConfig{
			Mode:          mode,
			Timeout:       c.Publish.Timeout,
			FailurePolicy: fp,
		},
	}
}

func toNATSPublishConfig(c config.NATSPublishConfig) nats.PublishConfig {
	mode := nats.ModeCore
	if c.Mode == config.NATSPublishModeJetStream {
		mode = nats.ModeJetStream
	}
	fp := nats.FailurePolicyReject
	if c.FailurePolicy == config.NATSFailurePolicyAllow {
		fp = nats.FailurePolicyAllow
	}
	return nats.PublishConfig{Mode: mode, Timeout: c.Timeout, FailurePolicy: fp}
}
