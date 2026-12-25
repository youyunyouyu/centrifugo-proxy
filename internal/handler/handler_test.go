package handler

import (
	"context"
	"testing"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func testLogger() *zap.Logger {
	return zap.NewNop()
}

// defaultMockHandler always accepts. Avoids importing handler/native to prevent
// a test import cycle (native imports handler, handler_test imports native).
type defaultMockHandler struct{}

func (defaultMockHandler) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	return model.AcceptOK(), nil
}

func newDefault() Handler { return defaultMockHandler{} }

func TestRegistryRegisterGetList(t *testing.T) {
	r := NewRegistry()

	err := r.Register("default", newDefault())
	require.NoError(t, err)

	h, ok := r.Get("default")
	assert.True(t, ok)
	assert.NotNil(t, h)

	_, ok = r.Get("nonexistent")
	assert.False(t, ok)

	names := r.List()
	assert.Contains(t, names, "default")
}

func TestRegistryDuplicate(t *testing.T) {
	r := NewRegistry()

	err := r.Register("dup", newDefault())
	require.NoError(t, err)

	err = r.Register("dup", newDefault())
	assert.ErrorIs(t, err, ErrHandlerAlreadyExists)
}

func TestRegistryNilHandler(t *testing.T) {
	r := NewRegistry()
	err := r.Register("x", nil)
	assert.Error(t, err)
}

func TestRegistryEmptyName(t *testing.T) {
	r := NewRegistry()
	err := r.Register("", newDefault())
	assert.Error(t, err)
}

func TestDispatcherDefaultFallback(t *testing.T) {
	cfg := config.DefaultConfig()

	registry := NewRegistry()
	require.NoError(t, registry.Register("default", newDefault()))

	d := NewDispatcher(cfg, registry, WithLogger(testLogger()))

	req := model.NewProxyRequest(model.TypePublish)
	req.ClientID = "c1"
	req.Channel = "test"

	resp, err := d.Dispatch(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, model.ActionAccept, resp.Action)
}

func TestDispatcherConfiguredHandler(t *testing.T) {
	cfg := config.DefaultConfig()

	registry := NewRegistry()
	require.NoError(t, registry.Register("default", newDefault()))

	called := make(map[model.ProxyType]int)
	for _, typ := range []model.ProxyType{model.TypeConnect, model.TypeRefresh, model.TypePublish} {
		require.NoError(t, registry.Register(string(typ), HandlerFunc(func(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
			called[req.Type]++
			return model.AcceptOK(), nil
		})))

		cfg.Proxy.Handlers[string(typ)] = config.HandlerEntry{
			Mode:    config.HandlerModeNative,
			Handler: string(typ),
		}
	}

	d := NewDispatcher(cfg, registry, WithLogger(testLogger()))

	for _, typ := range []model.ProxyType{model.TypeConnect, model.TypeRefresh, model.TypePublish} {
		req := model.NewProxyRequest(typ)
		_, err := d.Dispatch(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, 1, called[typ])
	}
}

func TestDispatcherHandlerNotFound(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Proxy.Handlers["publish"] = config.HandlerEntry{
		Mode:    config.HandlerModeNative,
		Handler: "missing",
	}

	registry := NewRegistry() // nothing registered

	d := NewDispatcher(cfg, registry, WithLogger(testLogger()))

	req := model.NewProxyRequest(model.TypePublish)
	_, err := d.Dispatch(context.Background(), req)
	require.Error(t, err)
	var nf *ErrHandlerNotFound
	assert.ErrorAs(t, err, &nf)
}

func TestDispatcherNoConfigAndNoDefault(t *testing.T) {
	cfg := config.DefaultConfig()

	registry := NewRegistry() // nothing registered

	d := NewDispatcher(cfg, registry, WithLogger(testLogger()))

	req := model.NewProxyRequest(model.TypePublish)
	_, err := d.Dispatch(context.Background(), req)
	assert.ErrorIs(t, err, ErrNoHandlerConfigured)
}

func TestDispatcherNilRequest(t *testing.T) {
	cfg := config.DefaultConfig()

	registry := NewRegistry()
	require.NoError(t, registry.Register("default", newDefault()))

	d := NewDispatcher(cfg, registry, WithLogger(testLogger()))

	_, err := d.Dispatch(context.Background(), nil)
	assert.Error(t, err)
}

func TestHandlerFunc(t *testing.T) {
	called := false
	f := HandlerFunc(func(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
		called = true
		return model.AcceptOK(), nil
	})

	_, err := f.Handle(context.Background(), model.NewProxyRequest(model.TypePublish))
	require.NoError(t, err)
	assert.True(t, called)
}
