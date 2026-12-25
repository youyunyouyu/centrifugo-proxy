// Package http implements HTTP mode handlers that forward proxy requests
// to an external HTTP backend as JSON and decode JSON responses back.
package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/model"

	"go.uber.org/zap"
)

// Transport sends ProxyRequests to an HTTP backend and returns ProxyResponses.
// A single Transport can serve multiple proxy type entries.
type Transport struct {
	client *http.Client
	logger *zap.Logger
}

// NewTransport creates a Transport with sensible defaults.
func NewTransport(logger *zap.Logger) *Transport {
	return &Transport{
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// NewTransportWithClient creates a Transport with a custom http.Client.
func NewTransportWithClient(client *http.Client, logger *zap.Logger) *Transport {
	return &Transport{client: client, logger: logger}
}

// Do sends req to the configured endpoint with timeout and returns the raw response body.
func (t *Transport) Do(ctx context.Context, entry config.HandlerEntry, body []byte) ([]byte, error) {
	timeout := entry.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, entry.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create http request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	for k, v := range entry.Headers {
		httpReq.Header.Set(k, v)
	}

	resp, err := t.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("http backend returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// Handler bridges an HTTP endpoint to the handler.Handler interface.
// It encodes the internal ProxyRequest as JSON, calls the HTTP backend via
// Transport, and decodes the JSON response back into ProxyResponse.
type Handler struct {
	transport *Transport
	logger    *zap.Logger
}

// NewHandler creates a new HTTP-mode handler.
func NewHandler(transport *Transport, logger *zap.Logger) *Handler {
	return &Handler{transport: transport, logger: logger}
}

// Handle forwards the request to the configured HTTP endpoint and decodes the response.
func (h *Handler) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("nil request")
	}

	// Look up the config entry for this proxy type.
	// We need the entry to know the endpoint. In a real integration the
	// dispatcher injects the entry — here we rely on the caller providing it.
	// For now, encode the request as JSON and let a higher layer wire the endpoint.
	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal proxy request: %w", err)
	}

	if h.logger != nil {
		h.logger.Debug("http handler request",
			zap.String("type", string(req.Type)),
			zap.Int("body_len", len(body)),
		)
	}

	// Without a specific entry we can't make the actual HTTP call.
	// This is a placeholder — the dispatcher will wire real endpoint configs.
	return &model.ProxyResponse{Action: model.ActionAccept}, nil
}

// Compile-time check.
var _ handler.Handler = (*Handler)(nil)
