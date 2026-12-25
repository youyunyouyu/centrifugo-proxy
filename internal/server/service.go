package server

import (
	"context"
	"io"

	"centrifugo-proxy/internal/handler"
	"centrifugo-proxy/internal/model"
	"centrifugo-proxy/internal/proxy"
	"centrifugo-proxy/internal/proxyproto"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// truncateBytes returns at most n bytes from b — safe for logging large data payloads.
func truncateBytes(b []byte, n int) []byte {
	if len(b) <= n {
		return b
	}
	return append(b[:n:n], '.', '.', '.')
}

// ProxyService implements CentrifugoProxyServer by dispatching each RPC
// through the configured handler Dispatcher. Unary RPCs go through
// dispatcher.Dispatch directly; streaming RPCs maintain a receive loop and
// convert each incoming proto message to a ProxyRequest.
type ProxyService struct {
	proxyproto.UnimplementedCentrifugoProxyServer

	logger     *zap.Logger
	dispatcher handler.Dispatcher
}

// NewProxyService creates a new ProxyService wired to the given dispatcher.
func NewProxyService(dispatcher handler.Dispatcher, logger *zap.Logger) *ProxyService {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &ProxyService{dispatcher: dispatcher, logger: logger}
}

// Connect routes the request through the dispatcher.
func (s *ProxyService) Connect(ctx context.Context, req *proxyproto.ConnectRequest) (*proxyproto.ConnectResponse, error) {
	s.logger.Info("← Connect",
		zap.String("client", req.Client),
		zap.String("transport", req.Transport),
		zap.String("protocol", req.Protocol),
	)
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertConnect(req))
	if err != nil {
		s.logger.Error("✗ Connect error", zap.Error(err))
		return nil, err
	}
	s.logger.Info("→ Connect OK")
	return proxy.Connect(pr), nil
}

// Refresh routes the request through the dispatcher.
func (s *ProxyService) Refresh(ctx context.Context, req *proxyproto.RefreshRequest) (*proxyproto.RefreshResponse, error) {
	s.logger.Info("← Refresh", zap.String("client", req.Client))
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertRefresh(req))
	if err != nil {
		s.logger.Error("✗ Refresh error", zap.Error(err))
		return nil, err
	}
	s.logger.Info("→ Refresh OK")
	return proxy.Refresh(pr), nil
}

// Subscribe routes the request through the dispatcher.
func (s *ProxyService) Subscribe(ctx context.Context, req *proxyproto.SubscribeRequest) (*proxyproto.SubscribeResponse, error) {
	s.logger.Info("← Subscribe",
		zap.String("channel", req.Channel),
		zap.String("client", req.Client),
		zap.String("user", req.User),
	)
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertSubscribe(req))
	if err != nil {
		s.logger.Error("✗ Subscribe error", zap.Error(err))
		return nil, err
	}
	s.logger.Info("→ Subscribe OK")
	return proxy.Subscribe(pr), nil
}

// Publish routes the request through the dispatcher.
func (s *ProxyService) Publish(ctx context.Context, req *proxyproto.PublishRequest) (*proxyproto.PublishResponse, error) {
	s.logger.Info("← Publish",
		zap.String("channel", req.Channel),
		zap.String("client", req.Client),
		zap.String("user", req.User),
		zap.ByteString("data", truncateBytes(req.Data, 200)),
	)
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertPublish(req))
	if err != nil {
		s.logger.Error("✗ Publish error", zap.Error(err))
		return nil, err
	}
	s.logger.Info("→ Publish OK")
	return proxy.Publish(pr), nil
}

// RPC routes the request through the dispatcher.
func (s *ProxyService) RPC(ctx context.Context, req *proxyproto.RPCRequest) (*proxyproto.RPCResponse, error) {
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertRPC(req))
	if err != nil {
		return nil, err
	}
	return proxy.RPC(pr), nil
}

// SubRefresh routes the request through the dispatcher.
func (s *ProxyService) SubRefresh(ctx context.Context, req *proxyproto.SubRefreshRequest) (*proxyproto.SubRefreshResponse, error) {
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertSubRefresh(req))
	if err != nil {
		return nil, err
	}
	return proxy.SubRefresh(pr), nil
}

// MapPublish routes the request through the dispatcher.
func (s *ProxyService) MapPublish(ctx context.Context, req *proxyproto.MapPublishRequest) (*proxyproto.MapPublishResponse, error) {
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertMapPublish(req))
	if err != nil {
		return nil, err
	}
	return proxy.MapPublish(pr), nil
}

// MapRemove routes the request through the dispatcher.
func (s *ProxyService) MapRemove(ctx context.Context, req *proxyproto.MapRemoveRequest) (*proxyproto.MapRemoveResponse, error) {
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertMapRemove(req))
	if err != nil {
		return nil, err
	}
	return proxy.MapRemove(pr), nil
}

// NotifyCacheEmpty routes the request through the dispatcher.
func (s *ProxyService) NotifyCacheEmpty(ctx context.Context, req *proxyproto.NotifyCacheEmptyRequest) (*proxyproto.NotifyCacheEmptyResponse, error) {
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertNotifyCacheEmpty(req))
	if err != nil {
		return nil, err
	}
	return proxy.NotifyCacheEmpty(pr), nil
}

// NotifyChannelState routes the request through the dispatcher.
func (s *ProxyService) NotifyChannelState(ctx context.Context, req *proxyproto.NotifyChannelStateRequest) (*proxyproto.NotifyChannelStateResponse, error) {
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertNotifyChannelState(req))
	if err != nil {
		return nil, err
	}
	return proxy.NotifyChannelState(pr), nil
}

// SharedPollRefresh routes the request through the dispatcher.
func (s *ProxyService) SharedPollRefresh(ctx context.Context, req *proxyproto.SharedPollRefreshRequest) (*proxyproto.SharedPollRefreshResponse, error) {
	pr, err := s.dispatcher.Dispatch(ctx, proxy.ConvertSharedPollRefresh(req))
	if err != nil {
		return nil, err
	}
	return proxy.SharedPollRefresh(pr), nil
}

// ---- streaming RPCs ----

// SubscribeBidirectional handles a bidirectional subscription stream.
// First incoming message carries SubscribeRequest (subscription setup).
// Subsequent incoming messages carry Publication (client-side on-demand publish).
// Both are dispatched through the configured handler — this means a Publish
// handler wired to NATS will also forward on-demand stream publications.
func (s *ProxyService) SubscribeBidirectional(stream proxyproto.CentrifugoProxy_SubscribeBidirectionalServer) error {
	ctx := stream.Context()

	// Per-stream state gathered from the first SubscribeRequest.
	var (
		channel   string
		userID    string
		clientID  string
		transport string
		protocol  string
		encoding  string
	)

	for {
		if err := ctx.Err(); err != nil {
			return status.Error(codes.Canceled, err.Error())
		}

		msg, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		if msg.SubscribeRequest != nil {
			// First (and only) SubscribeRequest in this stream.
			sr := msg.SubscribeRequest
			channel, userID, clientID = sr.Channel, sr.User, sr.Client
			transport, protocol, encoding = sr.Transport, sr.Protocol, sr.Encoding

			pr := proxy.ConvertSubscribe(sr)
			pr.Type = model.TypeSubscribeBidirectional

			resp, err := s.dispatcher.Dispatch(ctx, pr)
			if err != nil {
				return err
			}
			// Send initial SubscribeResponse back to Centrifugo.
			if err := stream.Send(&proxyproto.StreamSubscribeResponse{
				SubscribeResponse: proxy.Subscribe(resp),
			}); err != nil {
				return err
			}
			continue
		}

		if msg.Publication != nil {
			// Client-side on-demand publish inside a bidirectional stream.
			// Reuse the SubscribeRequest context (channel/user/client) gathered above.
			pr := &model.ProxyRequest{
				Type:      model.TypePublish,
				Channel:   channel,
				UserID:    userID,
				ClientID:  clientID,
				Transport: transport,
				Protocol:  protocol,
				Encoding:  encoding,
				Data:      msg.Publication.Data,
				Metadata:  msg.Publication.Tags,
			}

			_, _ = s.dispatcher.Dispatch(ctx, pr)
			// Always send back an empty Publication — Centrifugo treats this as acks.
			if err := stream.Send(&proxyproto.StreamSubscribeResponse{
				Publication: &proxyproto.Publication{},
			}); err != nil {
				return err
			}
			continue
		}

		// Unknown message variant — keep stream alive but drop silently.
	}
}

// SubscribeUnidirectional handles a server-to-client subscription stream.
// First incoming message is SubscribeRequest; responses flow back as
// StreamSubscribeResponse (SubscribeResponse + optional downstream Publications).
func (s *ProxyService) SubscribeUnidirectional(req *proxyproto.SubscribeRequest, stream proxyproto.CentrifugoProxy_SubscribeUnidirectionalServer) error {
	pr := proxy.ConvertSubscribe(req)
	pr.Type = model.TypeSubscribeUnidirectional

	resp, err := s.dispatcher.Dispatch(stream.Context(), pr)
	if err != nil {
		return err
	}
	return stream.Send(&proxyproto.StreamSubscribeResponse{
		SubscribeResponse: proxy.Subscribe(resp),
	})
}
