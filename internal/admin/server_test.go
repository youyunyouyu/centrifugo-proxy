package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/model"
	"centrifugo-proxy/internal/router"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newTestDeps(t *testing.T) Deps {
	t.Helper()

	registry := handler.NewRegistry()
	require.NoError(t, registry.Register("default", testHandler{}))

	engine, err := router.NewEngine([]router.Route{{
		Name:     "test-route",
		Enabled:  true,
		Source:   "publish",
		Priority: 100,
		Match:    router.Match{Type: router.MatchTypeTemplate, Pattern: "$device:{device_id}:event"},
		Target:   router.Target{Subject: "device.{device_id}.event"},
	}}, router.DefaultConfig())
	require.NoError(t, err)

	cfg := config.DefaultConfig()
	cfg.Admin.Enabled = true
	cfg.Admin.Address = "localhost:0" // let OS pick port

	return Deps{
		Config:    cfg,
		Registry:  registry,
		Router:    engine,
		Version:   "1.0.0-test",
		BuildTime: "2026-01-01",
	}
}

type testHandler struct{}

func (testHandler) Handle(ctx context.Context, req *model.ProxyRequest) (*model.ProxyResponse, error) {
	return model.AcceptOK(), nil
}

func newTestLogger() *zap.Logger {
	return zap.NewNop()
}

func TestAdminHealth(t *testing.T) {
	deps := newTestDeps(t)
	server := NewServer(deps, newTestLogger())

	// Bind to a fixed port for the test by modifying config after NewServer (hacky, but safe).
	deps.Config.Admin.Address = "localhost:19601"
	server = NewServer(deps, newTestLogger())

	require.NoError(t, server.Start())
	defer server.GracefulShutdown()

	time.Sleep(100 * time.Millisecond)

	resp, err := http.Get("http://localhost:19601/healthz")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	assert.Equal(t, true, body["ok"])
}

func TestAdminStatusAndHandlers(t *testing.T) {
	deps := newTestDeps(t)
	deps.Config.Admin.Address = "localhost:19602"
	server := NewServer(deps, newTestLogger())
	require.NoError(t, server.Start())
	defer server.GracefulShutdown()

	time.Sleep(100 * time.Millisecond)

	resp, err := http.Get("http://localhost:19602/status")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	resp2, err := http.Get("http://localhost:19602/status/handlers")
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)
}

func TestAdminRoutesCRUD(t *testing.T) {
	deps := newTestDeps(t)
	deps.Config.Admin.Address = "localhost:19603"
	server := NewServer(deps, newTestLogger())
	require.NoError(t, server.Start())
	defer server.GracefulShutdown()

	time.Sleep(100 * time.Millisecond)

	base := "http://localhost:19603/api/admin/routes"

	// Initial GET — has 1 seed route.
	resp, err := http.Get(base)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var listResp apiResponse
	_ = json.Unmarshal(body, &listResp)
	assert.Equal(t, float64(1), listResp.Data.(map[string]any)["count"])

	// POST — add a new route.
	payload := router.Route{
		Name:     "new-route",
		Enabled:  true,
		Source:   "map_publish",
		Priority: 50,
		Match:    router.Match{Type: router.MatchTypePrefix, Pattern: "$device:"},
		Target:   router.Target{Subject: "new.device.{channel}"},
	}
	b, _ := json.Marshal(payload)
	resp2, err := http.Post(base, "application/json", bytes.NewReader(b))
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)

	// POST duplicate → 409 Conflict.
	b2, _ := json.Marshal(payload)
	resp3, err := http.Post(base, "application/json", bytes.NewReader(b2))
	require.NoError(t, err)
	defer resp3.Body.Close()
	assert.Equal(t, http.StatusConflict, resp3.StatusCode)

	// PUT — update priority of new-route.
	payload.Priority = 200
	payload.ContinueOnMatch = true
	b3, _ := json.Marshal(payload)
	req, _ := http.NewRequest(http.MethodPut, base, bytes.NewReader(b3))
	req.Header.Set("Content-Type", "application/json")
	resp4, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp4.Body.Close()
	assert.Equal(t, http.StatusOK, resp4.StatusCode)

	// PUT missing → 404.
	missing := router.Route{Name: "ghost", Enabled: true, Match: router.Match{Type: router.MatchTypeExact, Pattern: "x"}, Target: router.Target{Subject: "y"}}
	b4, _ := json.Marshal(missing)
	req2, _ := http.NewRequest(http.MethodPut, base, bytes.NewReader(b4))
	req2.Header.Set("Content-Type", "application/json")
	resp5, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	defer resp5.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp5.StatusCode)

	// DELETE by name.
	req3, _ := http.NewRequest(http.MethodDelete, base+"?name=new-route", nil)
	resp6, err := http.DefaultClient.Do(req3)
	require.NoError(t, err)
	defer resp6.Body.Close()
	assert.Equal(t, http.StatusOK, resp6.StatusCode)

	// DELETE again → 404.
	req4, _ := http.NewRequest(http.MethodDelete, base+"?name=new-route", nil)
	resp7, err := http.DefaultClient.Do(req4)
	require.NoError(t, err)
	defer resp7.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp7.StatusCode)
}

func TestAdminMissingRouter(t *testing.T) {
	deps := newTestDeps(t)
	deps.Router = nil
	deps.Config.Admin.Address = "localhost:19604"
	server := NewServer(deps, newTestLogger())
	require.NoError(t, server.Start())
	defer server.GracefulShutdown()

	time.Sleep(100 * time.Millisecond)

	resp, err := http.Get("http://localhost:19604/api/admin/routes")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
}

func TestAdminCORS(t *testing.T) {
	deps := newTestDeps(t)
	deps.Config.Admin.Address = "localhost:19606"
	deps.Config.Admin.CORS.AllowedOrigins = []string{"http://localhost:5173"}
	server := NewServer(deps, newTestLogger())
	require.NoError(t, server.Start())
	defer server.GracefulShutdown()

	time.Sleep(100 * time.Millisecond)

	// Preflight from an allowed origin is answered with 204.
	req, _ := http.NewRequest(http.MethodOptions, "http://localhost:19606/api/admin/routes", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Equal(t, "http://localhost:5173", resp.Header.Get("Access-Control-Allow-Origin"))
	assert.Contains(t, resp.Header.Get("Access-Control-Allow-Methods"), "POST")
	assert.Equal(t, "600", resp.Header.Get("Access-Control-Max-Age"))

	// Simple request from an allowed origin carries the CORS header.
	req2, _ := http.NewRequest(http.MethodGet, "http://localhost:19606/healthz", nil)
	req2.Header.Set("Origin", "http://localhost:5173")
	resp2, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	defer resp2.Body.Close()
	assert.Equal(t, http.StatusOK, resp2.StatusCode)
	assert.Equal(t, "http://localhost:5173", resp2.Header.Get("Access-Control-Allow-Origin"))

	// Preflight from a disallowed origin is rejected.
	req3, _ := http.NewRequest(http.MethodOptions, "http://localhost:19606/api/admin/routes", nil)
	req3.Header.Set("Origin", "http://evil.example.com")
	req3.Header.Set("Access-Control-Request-Method", "DELETE")
	resp3, err := http.DefaultClient.Do(req3)
	require.NoError(t, err)
	defer resp3.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp3.StatusCode)
	assert.Empty(t, resp3.Header.Get("Access-Control-Allow-Origin"))
}

func TestAdminCORSDisabledByDefault(t *testing.T) {
	deps := newTestDeps(t)
	deps.Config.Admin.Address = "localhost:19607"
	server := NewServer(deps, newTestLogger())
	require.NoError(t, server.Start())
	defer server.GracefulShutdown()

	time.Sleep(100 * time.Millisecond)

	req, _ := http.NewRequest(http.MethodGet, "http://localhost:19607/healthz", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Access-Control-Allow-Origin"))
}

func TestAdminGracefulShutdown(t *testing.T) {
	deps := newTestDeps(t)
	deps.Config.Admin.Address = "localhost:19605"
	server := NewServer(deps, newTestLogger())
	require.NoError(t, server.Start())

	time.Sleep(100 * time.Millisecond)

	// Verify listener is alive.
	resp, err := http.Get("http://localhost:19605/healthz")
	require.NoError(t, err)
	resp.Body.Close()

	// Shutdown.
	require.NoError(t, server.GracefulShutdown())

	// Verify listener gone.
	_, err = http.Get("http://localhost:19605/healthz")
	assert.Error(t, err)
}

// unused helper to keep imports honest if needed
var _ = fmt.Sprintf
