package native

import (
	"context"

	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/model"

	"go.uber.org/zap"
)

// DefaultHandler provides sensible default "accept" responses for every
// proxy RPC. It is the built-in native handler registered under "default".
// Phase 1's ProxyService default responses move here.
type DefaultHandler struct {
	logger *zap.Logger
}

// NewDefaultHandler creates a DefaultHandler.
func NewDefaultHandler(logger *zap.Logger) *DefaultHandler {
	return &DefaultHandler{logger: logger}
}

// Handle returns an "accept" response for every request type.
// The result field is intentionally nil — callers interpret this as
// "accept with default behavior" (empty result struct).
func (h *DefaultHandler) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	if h.logger != nil {
		h.logger.Debug("default handler invoked",
			zap.String("type", string(req.Type)),
			zap.String("channel", req.Channel),
			zap.String("user", req.UserID),
			zap.String("client", req.ClientID),
		)
	}

	switch req.Type {
	// Types that have a Result struct — callers should build it in the adapter.
	case model.TypeConnect:
		return model.Accept(nil), nil
	case model.TypeRefresh:
		return model.Accept(nil), nil
	case model.TypeSubscribe:
		return model.Accept(nil), nil
	case model.TypeSubRefresh:
		return model.Accept(nil), nil

	// Types where empty accept is sufficient (no Result struct).
	case model.TypePublish:
		return model.AcceptOK(), nil
	case model.TypeRPC:
		return model.AcceptOK(), nil
	case model.TypeMapPublish:
		return model.AcceptOK(), nil
	case model.TypeMapRemove:
		return model.AcceptOK(), nil
	case model.TypeNotifyCacheEmpty:
		return model.AcceptOK(), nil
	case model.TypeNotifyChannelState:
		return model.AcceptOK(), nil
	case model.TypeSharedPollRefresh:
		return model.AcceptOK(), nil

	default:
		// Unknown or stream types — accept as-is.
		return model.AcceptOK(), nil
	}
}

// Compile-time check that DefaultHandler satisfies handler.Handler.
var _ handler.Handler = (*DefaultHandler)(nil)
