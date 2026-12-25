// Package config provides configuration loading and management.
package config

import (
	"fmt"
	"time"

	"centrifugo-proxy/internal/model"
)

// HandlerMode identifies how a proxy interface is handled: native Go handler or HTTP backend.
type HandlerMode string

const (
	HandlerModeNative HandlerMode = "native"
	HandlerModeHTTP   HandlerMode = "http"
)

// NATS Mode / FailurePolicy — duplicated here to avoid config importing nats.
type NATSPublishMode string

const (
	NATSPublishModeCore      NATSPublishMode = "core"
	NATSPublishModeJetStream NATSPublishMode = "jetstream"
)

type NATSFailurePolicy string

const (
	NATSFailurePolicyReject NATSFailurePolicy = "reject"
	NATSFailurePolicyAllow  NATSFailurePolicy = "allow"
)

// HandlerEntry describes how one proxy interface is handled.
type HandlerEntry struct {
	// Mode is "native" or "http".
	Mode HandlerMode `yaml:"mode" mapstructure:"mode"`

	// Handler is the registered handler name to invoke.
	Handler string `yaml:"handler" mapstructure:"handler"`

	// Endpoint is the HTTP backend URL (only used when mode=http).
	Endpoint string `yaml:"endpoint" mapstructure:"endpoint"`

	// Timeout overrides the default per-request timeout (only used when mode=http).
	Timeout time.Duration `yaml:"timeout" mapstructure:"timeout"`

	// Headers are additional HTTP headers to send (only used when mode=http).
	Headers map[string]string `yaml:"headers" mapstructure:"headers"`
}

// ProxyConfig groups proxy-related configuration.
type ProxyConfig struct {
	// Handlers maps proxy type name to its handler entry.
	// Omitted entries fall back to the "default" registered native handler.
	Handlers map[model.ProxyType]HandlerEntry `yaml:"handlers" mapstructure:"handlers"`
}

// HandlerConfig is the internal typed map indexed by ProxyType string.
// Viper/mapstructure needs string keys for YAML — we convert on load.
type HandlerConfig struct {
	Handlers map[string]HandlerEntry `yaml:"handlers" mapstructure:"handlers"`
}

// Config holds all configuration for centrifugo-proxy.
type Config struct {
	// Service contains general service configuration.
	Service ServiceConfig `yaml:"service" mapstructure:"service"`

	// GRPC contains gRPC server configuration.
	GRPC GRPCConfig `yaml:"grpc" mapstructure:"grpc"`

	// Admin contains admin HTTP server configuration (Phase 1 placeholder).
	Admin AdminConfig `yaml:"admin" mapstructure:"admin"`

	// Observability contains observability configuration.
	Observability ObservabilityConfig `yaml:"observability" mapstructure:"observability"`

	// Proxy contains handler routing configuration.
	Proxy HandlerConfig `yaml:"proxy" mapstructure:"proxy"`

	// NATS contains NATS connection and publish settings.
	NATS NATSConfig `yaml:"nats" mapstructure:"nats"`
}

// ServiceConfig contains general service settings.
type ServiceConfig struct {
	Name                    string        `yaml:"name" mapstructure:"name"`
	Version                 string        `yaml:"version" mapstructure:"version"`
	GracefulShutdownTimeout time.Duration `yaml:"graceful_shutdown_timeout" mapstructure:"graceful_shutdown_timeout"`
}

// GRPCConfig contains gRPC server settings.
type GRPCConfig struct {
	Address        string `yaml:"address" mapstructure:"address"`
	MaxRecvMsgSize int    `yaml:"max_recv_msg_size_mb" mapstructure:"max_recv_msg_size_mb"`
	MaxSendMsgSize int    `yaml:"max_send_msg_size_mb" mapstructure:"max_send_msg_size_mb"`
}

// AdminConfig contains admin HTTP server settings (Phase 1 placeholder).
type AdminConfig struct {
	Enabled bool            `yaml:"enabled" mapstructure:"enabled"`
	Address string          `yaml:"address" mapstructure:"address"`
	CORS    AdminCORSConfig `yaml:"cors" mapstructure:"cors"`
}

// AdminCORSConfig controls cross-origin access to the Admin HTTP API.
// CORS is disabled when AllowedOrigins is empty.
type AdminCORSConfig struct {
	// AllowedOrigins lists exact origins ("http://localhost:5173") or "*".
	AllowedOrigins []string `yaml:"allowed_origins" mapstructure:"allowed_origins"`
	// AllowedMethods is returned for preflight requests.
	AllowedMethods []string `yaml:"allowed_methods" mapstructure:"allowed_methods"`
	// AllowedHeaders is returned for preflight requests.
	AllowedHeaders []string `yaml:"allowed_headers" mapstructure:"allowed_headers"`
	// ExposeHeaders is returned as Access-Control-Expose-Headers.
	ExposeHeaders []string `yaml:"expose_headers" mapstructure:"expose_headers"`
	// AllowCredentials allows cookies/auth on cross-origin requests.
	AllowCredentials bool `yaml:"allow_credentials" mapstructure:"allow_credentials"`
	// MaxAgeSeconds caches the preflight result in the browser.
	MaxAgeSeconds int `yaml:"max_age_seconds" mapstructure:"max_age_seconds"`
}

// ObservabilityConfig contains observability settings (Phase 1 placeholder).
type ObservabilityConfig struct {
	LogLevel       string `yaml:"log_level" mapstructure:"log_level"`
	MetricsEnabled bool   `yaml:"metrics_enabled" mapstructure:"metrics_enabled"`
	MetricsAddress string `yaml:"metrics_address" mapstructure:"metrics_address"`
}

// NATSConfig groups NATS-related settings.
type NATSConfig struct {
	Enabled    bool                 `yaml:"enabled" mapstructure:"enabled"`
	Servers    []string             `yaml:"servers" mapstructure:"servers"`
	Connection NATSConnectionConfig `yaml:"connection" mapstructure:"connection"`
	Publish    NATSPublishConfig    `yaml:"publish" mapstructure:"publish"`
	Routes     []NATSRouteConfig    `yaml:"routes" mapstructure:"routes"`
	Routing    NATSRoutingConfig    `yaml:"routing" mapstructure:"routing"`
}

// NATSRouteConfig is one routing rule entry (maps to router.Route but avoids
// config importing the router package).
type NATSRouteConfig struct {
	Name     string `yaml:"name" mapstructure:"name"`
	Enabled  bool   `yaml:"enabled" mapstructure:"enabled"`
	Source   string `yaml:"source" mapstructure:"source"`
	Priority int    `yaml:"priority" mapstructure:"priority"`
	Match    struct {
		Type    string `yaml:"type" mapstructure:"type"`
		Pattern string `yaml:"pattern" mapstructure:"pattern"`
	} `yaml:"match" mapstructure:"match"`
	Target struct {
		Subject string `yaml:"subject" mapstructure:"subject"`
	} `yaml:"target" mapstructure:"target"`
	ContinueOnMatch bool `yaml:"continue_on_match" mapstructure:"continue_on_match"`
}

// NATSRoutingConfig controls engine behaviour.
type NATSRoutingConfig struct {
	MaxFanout int  `yaml:"max_fanout" mapstructure:"max_fanout"`
	Dedupe    bool `yaml:"dedupe" mapstructure:"dedupe"`
}

// NATSConnectionConfig describes NATS connection options.
type NATSConnectionConfig struct {
	Name          string        `yaml:"name" mapstructure:"name"`
	Timeout       time.Duration `yaml:"timeout" mapstructure:"timeout"`
	ReconnectWait time.Duration `yaml:"reconnect_wait" mapstructure:"reconnect_wait"`
	MaxReconnects int           `yaml:"max_reconnects" mapstructure:"max_reconnects"`
	DrainTimeout  time.Duration `yaml:"drain_timeout" mapstructure:"drain_timeout"`
	UseJetStream  bool          `yaml:"use_jetstream" mapstructure:"use_jetstream"`
}

// NATSPublishConfig describes publisher options.
type NATSPublishConfig struct {
	Mode          NATSPublishMode   `yaml:"mode" mapstructure:"mode"`
	Timeout       time.Duration     `yaml:"timeout" mapstructure:"timeout"`
	FailurePolicy NATSFailurePolicy `yaml:"failure_policy" mapstructure:"failure_policy"`
}

// GetHandler returns the configured handler entry for the given proxy type.
// The second return value is false if no explicit configuration exists.
func (c *Config) GetHandler(typ model.ProxyType) (HandlerEntry, bool) {
	if c == nil || c.Proxy.Handlers == nil {
		return HandlerEntry{}, false
	}
	e, ok := c.Proxy.Handlers[string(typ)]
	return e, ok
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		Service: ServiceConfig{
			Name:                    "centrifugo-proxy",
			Version:                 "dev",
			GracefulShutdownTimeout: 5 * time.Second,
		},
		GRPC: GRPCConfig{
			Address:        ":9000",
			MaxRecvMsgSize: 32,
			MaxSendMsgSize: 32,
		},
		Admin: AdminConfig{
			Enabled: false,
			Address: ":9001",
			CORS: AdminCORSConfig{
				AllowedMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
				AllowedHeaders: []string{"Content-Type", "Authorization"},
				MaxAgeSeconds:  600,
			},
		},
		Observability: ObservabilityConfig{
			LogLevel:       "info",
			MetricsEnabled: false,
			MetricsAddress: ":9090",
		},
		Proxy: HandlerConfig{
			Handlers: map[string]HandlerEntry{},
		},
		NATS: NATSConfig{
			Enabled: false,
			Servers: []string{"nats://localhost:4222"},
			Connection: NATSConnectionConfig{
				Name:          "centrifugo-proxy",
				Timeout:       5 * time.Second,
				ReconnectWait: 2 * time.Second,
				MaxReconnects: -1,
			},
			Publish: NATSPublishConfig{
				Mode:          NATSPublishModeCore,
				Timeout:       2 * time.Second,
				FailurePolicy: NATSFailurePolicyReject,
			},
			Routes:  []NATSRouteConfig{},
			Routing: NATSRoutingConfig{MaxFanout: 10, Dedupe: true},
		},
	}
}

// Validate checks the configuration for errors.
func (c *Config) Validate() error {
	if c.GRPC.Address == "" {
		return ErrGRPCAddressEmpty
	}
	if c.Service.Name == "" {
		return ErrServiceNameEmpty
	}

	for typ, entry := range c.Proxy.Handlers {
		if err := validateHandlerEntry(model.ProxyType(typ), entry); err != nil {
			return err
		}
	}
	return nil
}

func validateHandlerEntry(typ model.ProxyType, entry HandlerEntry) error {
	if typ == "" {
		return fmt.Errorf("proxy handler entry has empty type key")
	}
	if entry.Mode != HandlerModeNative && entry.Mode != HandlerModeHTTP {
		return fmt.Errorf("proxy handler %s has unknown mode %q", typ, entry.Mode)
	}
	if entry.Handler == "" {
		return fmt.Errorf("proxy handler %s has no handler name", typ)
	}
	if entry.Mode == HandlerModeHTTP && entry.Endpoint == "" {
		return fmt.Errorf("proxy handler %s uses http mode but has no endpoint", typ)
	}
	return nil
}
