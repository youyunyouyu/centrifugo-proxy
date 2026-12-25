// Package admin provides a minimal HTTP API for runtime control of
// centrifugo-proxy. The server is enabled only when config.admin.enabled=true
// and handles routes CRUD, health checks, and status inspection.
package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"centrifugo-proxy/internal/config"
	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/router"

	"go.uber.org/zap"
)

// Deps bundles the runtime dependencies the Admin server needs to operate.
// Using a struct avoids direct coupling between admin and server packages.
type Deps struct {
	Config    *config.Config
	Registry  handler.Registry
	Router    *router.Engine
	Version   string
	BuildTime string
}

// Server is the Admin HTTP server.
type Server struct {
	deps   Deps
	logger *zap.Logger

	mu      sync.Mutex
	httpSrv *http.Server
}

// NewServer creates an Admin HTTP server. Start() actually binds.
func NewServer(deps Deps, logger *zap.Logger) *Server {
	if logger == nil {
		logger = zap.NewNop()
	}

	s := &Server{deps: deps, logger: logger}
	s.httpSrv = &http.Server{
		Addr:              deps.Config.Admin.Address,
		Handler:           s.cors(s.mux()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	return s
}

// defaultCORSMaxAgeSeconds is used when admin.cors.max_age_seconds is unset.
const defaultCORSMaxAgeSeconds = 600

// cors wraps next with the cross-origin policy from admin.cors.
// It is a no-op (returns next unchanged) when no allowed origins are configured.
// Preflight (OPTIONS) requests are answered here, before the router mux would
// reject them with 405.
func (s *Server) cors(next http.Handler) http.Handler {
	cfg := s.deps.Config.Admin.CORS
	if len(cfg.AllowedOrigins) == 0 {
		return next
	}

	origins := make(map[string]struct{}, len(cfg.AllowedOrigins))
	allowAll := false
	for _, o := range cfg.AllowedOrigins {
		o = strings.TrimSpace(o)
		if o == "*" {
			allowAll = true
		}
		origins[o] = struct{}{}
	}

	allowMethods := strings.Join(cfg.AllowedMethods, ", ")
	allowHeaders := strings.Join(cfg.AllowedHeaders, ", ")
	exposeHeaders := strings.Join(cfg.ExposeHeaders, ", ")
	maxAge := cfg.MaxAgeSeconds
	if maxAge <= 0 {
		maxAge = defaultCORSMaxAgeSeconds
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}

		_, allowed := origins[origin]
		if !allowAll && !allowed {
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				writeErr(w, http.StatusForbidden, 403, "origin not allowed")
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		h := w.Header()
		if allowAll && !cfg.AllowCredentials {
			// "*" cannot be combined with credentials, see Fetch spec.
			h.Set("Access-Control-Allow-Origin", "*")
		} else {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
		}
		if cfg.AllowCredentials {
			h.Set("Access-Control-Allow-Credentials", "true")
		}
		if exposeHeaders != "" {
			h.Set("Access-Control-Expose-Headers", exposeHeaders)
		}

		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			h.Add("Vary", "Access-Control-Request-Method")
			h.Add("Vary", "Access-Control-Request-Headers")
			h.Set("Access-Control-Allow-Methods", allowMethods)
			h.Set("Access-Control-Allow-Headers", allowHeaders)
			h.Set("Access-Control-Max-Age", strconv.Itoa(maxAge))
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Server) mux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/status/handlers", s.handleHandlers)
	mux.HandleFunc("/status/routes", s.handleRoutesList)
	mux.HandleFunc("/api/admin/routes", s.handleRoutesCRUD)
	return mux
}

// Start binds the HTTP listener and serves in a goroutine.
// Returns immediately; see GracefulShutdown for stopping.
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	ln, err := net.Listen("tcp", s.deps.Config.Admin.Address)
	if err != nil {
		return fmt.Errorf("admin listen %s: %w", s.deps.Config.Admin.Address, err)
	}

	go func() {
		if err := s.httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.logger.Error("admin server serve error", zap.Error(err))
		}
	}()

	s.logger.Info("admin http server started", zap.String("address", s.deps.Config.Admin.Address))
	return nil
}

// GracefulShutdown stops the HTTP server with a timeout.
func (s *Server) GracefulShutdown() error {
	s.mu.Lock()
	srv := s.httpSrv
	s.mu.Unlock()

	if srv == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	return srv.Shutdown(ctx)
}

// ---- common ----

type apiResponse struct {
	Ok    bool    `json:"ok"`
	Data  any     `json:"data,omitempty"`
	Error *apiErr `json:"error,omitempty"`
}

type apiErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOK(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, apiResponse{Ok: true, Data: data})
}

func writeErr(w http.ResponseWriter, status int, code int, msg string) {
	writeJSON(w, status, apiResponse{Ok: false, Error: &apiErr{Code: code, Message: msg}})
}

// ---- handlers ----

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]string{"status": "ok"})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{
		"version":             s.deps.Version,
		"service":             s.deps.Config.Service.Name,
		"grpc_address":        s.deps.Config.GRPC.Address,
		"admin_address":       s.deps.Config.Admin.Address,
		"nats_enabled":        s.deps.Config.NATS.Enabled,
		"registered_handlers": s.deps.Registry.List(),
	})
}

func (s *Server) handleHandlers(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{
		"count": len(s.deps.Registry.List()),
		"names": s.deps.Registry.List(),
	})
}

func (s *Server) handleRoutesList(w http.ResponseWriter, r *http.Request) {
	if s.deps.Router == nil {
		writeOK(w, map[string]any{"routes": []router.Route{}})
		return
	}
	routes := s.deps.Router.Routes()
	writeOK(w, map[string]any{
		"count":  len(routes),
		"routes": routes,
	})
}

// handleRoutesCRUD dispatches GET / POST / PUT / DELETE on /api/admin/routes.
func (s *Server) handleRoutesCRUD(w http.ResponseWriter, r *http.Request) {
	if s.deps.Router == nil {
		writeErr(w, http.StatusServiceUnavailable, 503, "router not initialized")
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.handleRoutesList(w, r)
	case http.MethodPost:
		s.handleRouteCreate(w, r)
	case http.MethodPut:
		s.handleRouteUpdate(w, r)
	case http.MethodDelete:
		s.handleRouteDelete(w, r)
	default:
		writeErr(w, http.StatusMethodNotAllowed, 405, "method not allowed")
	}
}

func (s *Server) handleRouteCreate(w http.ResponseWriter, r *http.Request) {
	var route router.Route
	if err := json.NewDecoder(r.Body).Decode(&route); err != nil {
		writeErr(w, http.StatusBadRequest, 400, "invalid JSON: "+err.Error())
		return
	}
	if route.Name == "" {
		writeErr(w, http.StatusBadRequest, 400, "route name required")
		return
	}
	if !route.Enabled {
		route.Enabled = true // Admin API routes are enabled by default if omitted.
	}

	if err := s.deps.Router.AddRoute(route); err != nil {
		writeErr(w, http.StatusConflict, 409, err.Error())
		return
	}

	s.logger.Info("route added", zap.String("name", route.Name), zap.Int("priority", route.Priority))
	writeOK(w, route)
}

func (s *Server) handleRouteUpdate(w http.ResponseWriter, r *http.Request) {
	var route router.Route
	if err := json.NewDecoder(r.Body).Decode(&route); err != nil {
		writeErr(w, http.StatusBadRequest, 400, "invalid JSON: "+err.Error())
		return
	}
	if route.Name == "" {
		writeErr(w, http.StatusBadRequest, 400, "route name required")
		return
	}

	if err := s.deps.Router.UpdateRoute(route); err != nil {
		if _, ok := err.(router.ErrRouteNotFound); ok {
			writeErr(w, http.StatusNotFound, 404, err.Error())
			return
		}
		writeErr(w, http.StatusUnprocessableEntity, 422, err.Error())
		return
	}

	s.logger.Info("route updated", zap.String("name", route.Name), zap.Int("priority", route.Priority))
	writeOK(w, route)
}

func (s *Server) handleRouteDelete(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		// Fall back to first path segment if style is /api/admin/routes/{name}.
		// But since we're serving /api/admin/routes directly, accept ?name=
		writeErr(w, http.StatusBadRequest, 400, "route name query param required: ?name=...")
		return
	}

	if err := s.deps.Router.DeleteRoute(name); err != nil {
		if _, ok := err.(router.ErrRouteNotFound); ok {
			writeErr(w, http.StatusNotFound, 404, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, 500, err.Error())
		return
	}

	s.logger.Info("route deleted", zap.String("name", name))
	writeOK(w, map[string]string{"name": name, "status": "deleted"})
}
