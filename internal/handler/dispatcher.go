package handler

import (
	"context"
	"fmt"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/model"

	"go.uber.org/zap"
)

// ErrNoHandlerConfigured is returned when no handler is configured for a proxy type.
var ErrNoHandlerConfigured = fmt.Errorf("no handler configured")

// ErrHandlerNotFound is returned when a configured handler is not registered.
type ErrHandlerNotFound struct {
	TypeName string
	Handler  string
}

func (e *ErrHandlerNotFound) Error() string {
	return fmt.Sprintf("handler %q configured for %s is not registered", e.Handler, e.TypeName)
}

// DispatcherOption configures a dispatcher.
type DispatcherOption func(*dispatcher)

// WithLogger sets the dispatcher's logger.
func WithLogger(logger *zap.Logger) DispatcherOption {
	return func(d *dispatcher) { d.logger = logger }
}

// NewDispatcher creates a Dispatcher backed by the given config and registry.
func NewDispatcher(cfg *config.Config, registry Registry, opts ...DispatcherOption) Dispatcher {
	d := &dispatcher{
		cfg:      cfg,
		registry: registry,
		logger:   zap.NewNop(),
	}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

type dispatcher struct {
	cfg      *config.Config
	registry Registry
	logger   *zap.Logger
}

// Dispatch routes req to the configured handler for its ProxyType.
func (d *dispatcher) Dispatch(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("nil request")
	}

	entry, ok := d.cfg.GetHandler(req.Type)
	if !ok {
		// No explicit configuration — try "default" native handler.
		if h, ok := d.registry.Get("default"); ok {
			return h.Handle(ctx, req)
		}
		return nil, ErrNoHandlerConfigured
	}

	switch entry.Mode {
	case config.HandlerModeHTTP:
		// HTTP mode — the dispatcher itself does not invoke the HTTP client
		// directly. An HTTP transport handler (registered under entry.Handler)
		// must be in the registry.
		h, ok := d.registry.Get(entry.Handler)
		if !ok {
			return nil, &ErrHandlerNotFound{TypeName: string(req.Type), Handler: entry.Handler}
		}
		return h.Handle(ctx, req)

	case config.HandlerModeNative:
		h, ok := d.registry.Get(entry.Handler)
		if !ok {
			return nil, &ErrHandlerNotFound{TypeName: string(req.Type), Handler: entry.Handler}
		}
		return h.Handle(ctx, req)

	default:
		return nil, fmt.Errorf("unknown handler mode %q for %s", entry.Mode, req.Type)
	}
}
