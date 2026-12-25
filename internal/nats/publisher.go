package nats

import (
	"context"
	"fmt"
	"time"

	"github.com/nats-io/nats.go"
	"go.uber.org/zap"
)

// PublishOption modifies a single Publish call.
type PublishOption func(*PublishOptions)

// PublishOptions carries per-call overrides.
type PublishOptions struct {
	Timeout time.Duration
	Headers nats.Header
}

// WithTimeout overrides the default publish timeout.
func WithTimeout(d time.Duration) PublishOption {
	return func(o *PublishOptions) { o.Timeout = d }
}

// WithHeaders sets message headers.
func WithHeaders(h nats.Header) PublishOption {
	return func(o *PublishOptions) { o.Headers = h }
}

// Publisher abstracts over Core NATS and JetStream so higher layers don't care.
type Publisher interface {
	// Publish sends data to subject with optional options.
	Publish(ctx context.Context, subject string, data []byte, opts ...PublishOption) error

	// Close releases resources. Safe to call multiple times.
	Close() error

	// Mode reports the underlying mode.
	Mode() Mode
}

// NewPublisher returns a Publisher configured from cfg, using conn as the transport.
func NewPublisher(cfg PublishConfig, conn *Connection, logger *zap.Logger) Publisher {
	if logger == nil {
		logger = zap.NewNop()
	}
	switch cfg.Mode {
	case ModeJetStream:
		return newJetStreamPublisher(conn, cfg, logger)
	default:
		return newCorePublisher(conn, cfg, logger)
	}
}

// corePublisher implements Publisher on top of Core NATS.
type corePublisher struct {
	conn   *Connection
	cfg    PublishConfig
	logger *zap.Logger
}

func newCorePublisher(conn *Connection, cfg PublishConfig, logger *zap.Logger) *corePublisher {
	return &corePublisher{conn: conn, cfg: cfg, logger: logger}
}

func (p *corePublisher) Mode() Mode { return ModeCore }

func (p *corePublisher) Publish(ctx context.Context, subject string, data []byte, opts ...PublishOption) error {
	nc := p.conn.RawConn()
	if nc == nil {
		return fmt.Errorf("nats publisher not connected")
	}

	options := &PublishOptions{Timeout: p.cfg.Timeout}
	for _, o := range opts {
		o(options)
	}

	var err error
	if options.Headers != nil {
		err = nc.PublishMsg(&nats.Msg{Subject: subject, Data: data, Header: options.Headers})
	} else {
		err = nc.Publish(subject, data)
	}

	if err != nil {
		p.logger.Warn("nats publish failed",
			zap.String("subject", subject),
			zap.Error(err),
		)
		return fmt.Errorf("core nats publish: %w", err)
	}
	return nil
}

func (p *corePublisher) Close() error { return nil }

// jetStreamPublisher implements Publisher on top of JetStream.
type jetStreamPublisher struct {
	conn   *Connection
	cfg    PublishConfig
	logger *zap.Logger
}

func newJetStreamPublisher(conn *Connection, cfg PublishConfig, logger *zap.Logger) *jetStreamPublisher {
	return &jetStreamPublisher{conn: conn, cfg: cfg, logger: logger}
}

func (p *jetStreamPublisher) Mode() Mode { return ModeJetStream }

func (p *jetStreamPublisher) Publish(ctx context.Context, subject string, data []byte, opts ...PublishOption) error {
	js := p.conn.JetStream()
	if js == nil {
		return fmt.Errorf("nats jetstream not initialized")
	}

	options := &PublishOptions{Timeout: p.cfg.Timeout}
	for _, o := range opts {
		o(options)
	}

	jsOpts := []nats.PubOpt{}
	if options.Timeout > 0 {
		jsOpts = append(jsOpts, nats.AckWait(options.Timeout))
	}

	var msg *nats.Msg
	if options.Headers != nil {
		msg = &nats.Msg{Subject: subject, Data: data, Header: options.Headers}
	} else {
		msg = &nats.Msg{Subject: subject, Data: data}
	}

	_, err := js.PublishMsg(msg, jsOpts...)
	if err != nil {
		p.logger.Warn("nats jetstream publish failed",
			zap.String("subject", subject),
			zap.Error(err),
		)
		return fmt.Errorf("jetstream publish: %w", err)
	}
	return nil
}

func (p *jetStreamPublisher) Close() error { return nil }
