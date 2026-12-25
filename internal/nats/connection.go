// Package nats provides NATS connection management and a Publisher abstraction
// that supports both Core NATS and JetStream with a single interface.
package nats

import (
	"fmt"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

// Mode identifies which NATS backend mode a publisher uses.
type Mode string

const (
	ModeCore      Mode = "core"
	ModeJetStream Mode = "jetstream"
)

// FailurePolicy controls whether a NATS publish failure is fatal or ignored.
type FailurePolicy string

const (
	// FailurePolicyReject — publish failure causes Centrifugo to reject the message.
	FailurePolicyReject FailurePolicy = "reject"

	// FailurePolicyAllow — publish failure is logged but Centrifugo still accepts the message.
	FailurePolicyAllow FailurePolicy = "allow"
)

// Config describes NATS connection and publisher configuration.
type Config struct {
	// Enabled gates whether any NATS features are active.
	Enabled bool `yaml:"enabled" mapstructure:"enabled"`

	// Servers lists NATS server URLs (nats://host:port).
	Servers []string `yaml:"servers" mapstructure:"servers"`

	// Connection settings.
	Connection ConnectionConfig `yaml:"connection" mapstructure:"connection"`

	// Publish settings.
	Publish PublishConfig `yaml:"publish" mapstructure:"publish"`
}

// ConnectionConfig describes NATS connection options.
type ConnectionConfig struct {
	Name          string        `yaml:"name" mapstructure:"name"`
	Timeout       time.Duration `yaml:"timeout" mapstructure:"timeout"`
	ReconnectWait time.Duration `yaml:"reconnect_wait" mapstructure:"reconnect_wait"`
	MaxReconnects int           `yaml:"max_reconnects" mapstructure:"max_reconnects"`
	DrainTimeout  time.Duration `yaml:"drain_timeout" mapstructure:"drain_timeout"`
	UseJetStream  bool          `yaml:"use_jetstream" mapstructure:"use_jetstream"`
}

// PublishConfig describes publisher options.
type PublishConfig struct {
	Mode          Mode          `yaml:"mode" mapstructure:"mode"`
	Timeout       time.Duration `yaml:"timeout" mapstructure:"timeout"`
	FailurePolicy FailurePolicy `yaml:"failure_policy" mapstructure:"failure_policy"`
}

// DefaultConfig returns a sensible NATS config.
func DefaultConfig() Config {
	return Config{
		Enabled: false,
		Servers: []string{"nats://localhost:4222"},
		Connection: ConnectionConfig{
			Name:          "centrifugo-proxy",
			Timeout:       5 * time.Second,
			ReconnectWait: 2 * time.Second,
			MaxReconnects: -1,
		},
		Publish: PublishConfig{
			Mode:          ModeCore,
			Timeout:       2 * time.Second,
			FailurePolicy: FailurePolicyReject,
		},
	}
}

// Connection wraps a single *nats.Conn (and optional JetStream context) with
// lifecycle management and safe concurrent access.
type Connection struct {
	cfg    Config
	logger *zap.Logger

	mu        sync.RWMutex
	nc        *nats.Conn
	js        nats.JetStreamContext
	connected bool
}

// NewConnection creates a Connection without actually dialing yet.
// Call Connect() to establish the underlying NATS connection.
func NewConnection(cfg Config, logger *zap.Logger) *Connection {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Connection{
		cfg:    cfg,
		logger: logger,
	}
}

// Connect establishes the NATS connection. It blocks until connected or the
// per-connection timeout fires. Safe to call multiple times — subsequent calls
// are no-ops if already connected.
func (c *Connection) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected && c.nc != nil {
		return nil
	}

	if !c.cfg.Enabled {
		return fmt.Errorf("nats is disabled in config")
	}

	opts := []nats.Option{
		nats.Name(c.cfg.Connection.Name),
		nats.Timeout(c.cfg.Connection.Timeout),
		nats.ReconnectWait(c.cfg.Connection.ReconnectWait),
		nats.MaxReconnects(c.cfg.Connection.MaxReconnects),
		nats.DisconnectErrHandler(func(nc *nats.Conn, err error) {
			c.logger.Warn("nats disconnected", zap.Error(err))
		}),
		nats.ReconnectHandler(func(nc *nats.Conn) {
			c.logger.Info("nats reconnected", zap.String("server", nc.ConnectedUrl()))
		}),
	}

	nc, err := nats.Connect(c.serversString(), opts...)
	if err != nil {
		return fmt.Errorf("nats connect: %w", err)
	}
	c.nc = nc

	if c.cfg.Connection.UseJetStream || c.cfg.Publish.Mode == ModeJetStream {
		js, err := nc.JetStream()
		if err != nil {
			nc.Close()
			return fmt.Errorf("nats jetstream: %w", err)
		}
		c.js = js
	}

	c.connected = true
	c.logger.Info("nats connected",
		zap.Strings("servers", c.cfg.Servers),
		zap.String("mode", string(c.cfg.Publish.Mode)),
	)
	return nil
}

// Close drains and closes the NATS connection.
func (c *Connection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.nc == nil {
		return nil
	}

	timeout := c.cfg.Connection.DrainTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	if err := c.nc.Drain(); err != nil {
		c.logger.Warn("nats drain error", zap.Error(err))
	}
	c.nc.Close()
	c.nc = nil
	c.js = nil
	c.connected = false
	return nil
}

// IsConnected reports whether Connect() succeeded and Close() has not been called.
func (c *Connection) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connected && c.nc != nil
}

func (c *Connection) serversString() string {
	joined := ""
	for i, s := range c.cfg.Servers {
		if i > 0 {
			joined += ", "
		}
		joined += s
	}
	if joined == "" {
		joined = nats.DefaultURL
	}
	return joined
}

// RawConn returns the underlying *nats.Conn, or nil if not connected.
// Callers must not Close it directly; use Connection.Close() instead.
func (c *Connection) RawConn() *nats.Conn {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.nc
}

// JetStream returns the JetStream context if configured, otherwise nil.
func (c *Connection) JetStream() nats.JetStreamContext {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.js
}
