package server

import (
	"context"
	"testing"
	"time"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/handler/native"
	"centrifugo-proxy/internal/proxyproto"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func newTestConfig() *config.Config {
	cfg := config.DefaultConfig()
	cfg.GRPC.Address = ":0" // Let OS pick a port.
	cfg.Service.GracefulShutdownTimeout = 2 * time.Second
	return cfg
}

func newTestLogger() *zap.Logger {
	return zap.NewNop()
}

func newTestDispatcher(t *testing.T) handler.Dispatcher {
	t.Helper()
	cfg := config.DefaultConfig()
	logger := newTestLogger()

	registry := handler.NewRegistry()
	require.NoError(t, registry.Register("default", native.NewDefaultHandler(logger)))

	return handler.NewDispatcher(cfg, registry, handler.WithLogger(logger))
}

func TestNewGRPCServer(t *testing.T) {
	cfg := newTestConfig()
	logger := newTestLogger()

	srv, err := NewGRPCServer(cfg, logger)
	require.NoError(t, err)
	require.NotNil(t, srv)
	require.NotNil(t, srv.Registry())
}

func TestProxyServiceDefaultResponses(t *testing.T) {
	svc := NewProxyService(newTestDispatcher(t))
	require.NotNil(t, svc)

	ctx := context.Background()

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "Connect",
			call: func() error {
				resp, err := svc.Connect(ctx, &proxyproto.ConnectRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				assert.NotNil(t, resp.Result)
				return nil
			},
		},
		{
			name: "Refresh",
			call: func() error {
				resp, err := svc.Refresh(ctx, &proxyproto.RefreshRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				assert.NotNil(t, resp.Result)
				return nil
			},
		},
		{
			name: "Subscribe",
			call: func() error {
				resp, err := svc.Subscribe(ctx, &proxyproto.SubscribeRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				assert.NotNil(t, resp.Result)
				return nil
			},
		},
		{
			name: "Publish",
			call: func() error {
				resp, err := svc.Publish(ctx, &proxyproto.PublishRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				return nil
			},
		},
		{
			name: "RPC",
			call: func() error {
				resp, err := svc.RPC(ctx, &proxyproto.RPCRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				return nil
			},
		},
		{
			name: "SubRefresh",
			call: func() error {
				resp, err := svc.SubRefresh(ctx, &proxyproto.SubRefreshRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				assert.NotNil(t, resp.Result)
				return nil
			},
		},
		{
			name: "MapPublish",
			call: func() error {
				resp, err := svc.MapPublish(ctx, &proxyproto.MapPublishRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				return nil
			},
		},
		{
			name: "MapRemove",
			call: func() error {
				resp, err := svc.MapRemove(ctx, &proxyproto.MapRemoveRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				return nil
			},
		},
		{
			name: "NotifyCacheEmpty",
			call: func() error {
				resp, err := svc.NotifyCacheEmpty(ctx, &proxyproto.NotifyCacheEmptyRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				return nil
			},
		},
		{
			name: "NotifyChannelState",
			call: func() error {
				resp, err := svc.NotifyChannelState(ctx, &proxyproto.NotifyChannelStateRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				return nil
			},
		},
		{
			name: "SharedPollRefresh",
			call: func() error {
				resp, err := svc.SharedPollRefresh(ctx, &proxyproto.SharedPollRefreshRequest{})
				require.NoError(t, err)
				assert.NotNil(t, resp)
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NoError(t, tt.call())
		})
	}
}

func TestUnimplementedStreamRPCs(t *testing.T) {
	// Verify UnimplementedCentrifugoProxyServer returns correct codes.
	var unimpl proxyproto.UnimplementedCentrifugoProxyServer

	ctx := context.Background()
	_, err := unimpl.Connect(ctx, &proxyproto.ConnectRequest{})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.Unimplemented, st.Code())

	// Verify our ProxyService embeds Unimplemented by compilation check.
	_ = NewProxyService(newTestDispatcher(t))
}

func TestGRPCServerLifecycle(t *testing.T) {
	cfg := newTestConfig()
	cfg.GRPC.Address = "localhost:19543"
	logger := newTestLogger()

	srv, err := NewGRPCServer(cfg, logger)
	require.NoError(t, err)

	err = srv.Start()
	require.NoError(t, err)

	time.Sleep(100 * time.Millisecond)

	conn, err := grpc.Dial(cfg.GRPC.Address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	client := proxyproto.NewCentrifugoProxyClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Test Publish.
	resp, err := client.Publish(ctx, &proxyproto.PublishRequest{
		Channel: "test-channel",
		Data:    []byte("hello"),
	})
	require.NoError(t, err)
	assert.NotNil(t, resp)

	// Test Connect with explicit handler routing.
	cResp, err := client.Connect(ctx, &proxyproto.ConnectRequest{Client: "c1", Transport: "websocket"})
	require.NoError(t, err)
	assert.NotNil(t, cResp)
	assert.NotNil(t, cResp.Result)

	// Graceful shutdown.
	err = srv.GracefulShutdown()
	assert.NoError(t, err)
}
