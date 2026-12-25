// Package native_nats provides native Go handlers that forward proxy requests
// to NATS subjects. When a router engine is configured, subjects come from the
// configured routing rules; otherwise a safe default is used.
package native_nats

import (
	"context"
	"encoding/json"
	"fmt"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/model"
	"centrifugo-proxy/internal/nats"
	"centrifugo-proxy/internal/router"

	"go.uber.org/zap"
)

// Publisher is the narrow contract we need from nats.Publisher.
type Publisher = nats.Publisher

// Router is the narrow contract we need from router.Engine.
type Router interface {
	Subjects(req *model.ProxyRequest) ([]string, []router.MatchResult)
}

// NATSHandler bundles publisher + optional router + shared publish logic.
// PublishHandler / MapPublishHandler / MapRemoveHandler all embed one.
type NATSHandler struct {
	publisher Publisher
	cfg       config.NATSPublishConfig
	logger    *zap.Logger
	router    Router
}

// NewNATSHandler creates a NATSHandler without a router.
func NewNATSHandler(publisher Publisher, cfg config.NATSPublishConfig, logger *zap.Logger) *NATSHandler {
	return &NATSHandler{publisher: publisher, cfg: cfg, logger: logger}
}

// WithRouter attaches a router engine. Returns itself for chaining.
func (h *NATSHandler) WithRouter(r Router) *NATSHandler {
	h.router = r
	return h
}

// PublishToSubjects publishes body to each subject in subjects. Handles failure_policy.
func (h *NATSHandler) PublishToSubjects(ctx context.Context, subjects []string, body []byte) error {
	for _, subject := range subjects {
		h.logger.Debug("nats publish to subject",
			zap.String("subject", subject),
			zap.String("body", string(body)),
		)
		if err := h.publisher.Publish(ctx, subject, body); err != nil {
			h.logger.Warn("nats publish failed",
				zap.String("subject", subject),
				zap.String("failure_policy", string(h.cfg.FailurePolicy)),
				zap.Error(err),
			)
			if h.cfg.FailurePolicy == config.NATSFailurePolicyReject {
				return fmt.Errorf("nats publish failed: %w", err)
			}
			// allow — log and continue publishing remaining subjects.
		}
	}
	return nil
}

// ResolveSubjects produces the target subjects for req using the router if
// configured, otherwise a single default subject.
func (h *NATSHandler) ResolveSubjects(req *model.ProxyRequest, defaultSuffix string) []string {
	if h.router != nil {
		subjects, _ := h.router.Subjects(req)
		if len(subjects) > 0 {
			return subjects
		}
	}
	return []string{defaultSubject(req.Channel, defaultSuffix)}
}

// PublishHandler forwards Publish RPCs to NATS subjects resolved by the router.
type PublishHandler struct{ *NATSHandler }

// NewPublishHandler creates a PublishHandler.
func NewPublishHandler(publisher Publisher, cfg config.NATSPublishConfig, logger *zap.Logger) *PublishHandler {
	return &PublishHandler{NATSHandler: NewNATSHandler(publisher, cfg, logger)}
}

// WithRouter attaches a router engine. Returns itself for chaining.
func (h *PublishHandler) WithRouter(r Router) *PublishHandler {
	h.NATSHandler.router = r
	return h
}

// Handle implements handler.Handler.
func (h *PublishHandler) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	return h.handle(ctx, req, "publish")
}

// MapPublishHandler forwards MapPublish RPCs to NATS.
type MapPublishHandler struct{ *NATSHandler }

// NewMapPublishHandler creates a MapPublishHandler.
func NewMapPublishHandler(publisher Publisher, cfg config.NATSPublishConfig, logger *zap.Logger) *MapPublishHandler {
	return &MapPublishHandler{NATSHandler: NewNATSHandler(publisher, cfg, logger)}
}

// WithRouter attaches a router engine. Returns itself for chaining.
func (h *MapPublishHandler) WithRouter(r Router) *MapPublishHandler {
	h.NATSHandler.router = r
	return h
}

// Handle implements handler.Handler.
func (h *MapPublishHandler) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	return h.handle(ctx, req, "map_publish")
}

// MapRemoveHandler forwards MapRemove RPCs to NATS.
type MapRemoveHandler struct{ *NATSHandler }

// NewMapRemoveHandler creates a MapRemoveHandler.
func NewMapRemoveHandler(publisher Publisher, cfg config.NATSPublishConfig, logger *zap.Logger) *MapRemoveHandler {
	return &MapRemoveHandler{NATSHandler: NewNATSHandler(publisher, cfg, logger)}
}

// WithRouter attaches a router engine. Returns itself for chaining.
func (h *MapRemoveHandler) WithRouter(r Router) *MapRemoveHandler {
	h.NATSHandler.router = r
	return h
}

// Handle implements handler.Handler.
func (h *MapRemoveHandler) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	return h.handle(ctx, req, "map_remove")
}

// shared handler body.
func (h *NATSHandler) handle(ctx context.Context, req *model.ProxyRequest, suffix string) (*model.ProxyResponse, error) {
	if req == nil {
		return model.Reject(400, "nil request"), nil
	}

	body, err := encodeRequest(req)
	if err != nil {
		return nil, err
	}

	subjects := h.ResolveSubjects(req, suffix)
	if err := h.PublishToSubjects(ctx, subjects, body); err != nil {
		return model.Reject(500, err.Error()), nil
	}

	return model.AcceptOK(), nil
}

// defaultSubject builds a safe fallback subject.
func defaultSubject(channel, source string) string {
	if channel == "" {
		channel = "unknown"
	}
	return fmt.Sprintf("centrifugo.%s.%s", source, channel)
}

// encodeRequest serialises the ProxyRequest to JSON for NATS.
func encodeRequest(req *model.ProxyRequest) ([]byte, error) {
	envelope := struct {
		Type      model.ProxyType   `json:"type"`
		ClientID  string            `json:"client_id,omitempty"`
		UserID    string            `json:"user_id,omitempty"`
		Channel   string            `json:"channel,omitempty"`
		Transport string            `json:"transport,omitempty"`
		Protocol  string            `json:"protocol,omitempty"`
		Encoding  string            `json:"encoding,omitempty"`
		Data      []byte            `json:"data,omitempty"`
		Meta      []byte            `json:"meta,omitempty"`
		Metadata  map[string]string `json:"metadata,omitempty"`
	}{
		Type:      req.Type,
		ClientID:  req.ClientID,
		UserID:    req.UserID,
		Channel:   req.Channel,
		Transport: req.Transport,
		Protocol:  req.Protocol,
		Encoding:  req.Encoding,
		Data:      req.Data,
		Meta:      req.Meta,
		Metadata:  req.Metadata,
	}
	return json.Marshal(envelope)
}

var (
	_ handler.Handler = (*PublishHandler)(nil)
	_ handler.Handler = (*MapPublishHandler)(nil)
	_ handler.Handler = (*MapRemoveHandler)(nil)
)
