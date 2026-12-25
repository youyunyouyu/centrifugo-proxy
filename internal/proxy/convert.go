// Package proxy provides gRPC ↔ internal model adaptation.
// It converts protobuf request/response types to the internal ProxyRequest/ProxyResponse
// model that handlers operate on, and back.
package proxy

import (
	"centrifugo-proxy/internal/model"
	"centrifugo-proxy/internal/proxyproto"
)

// ToInternal converts each proto request into the internal ProxyRequest model.
// These are thin conversions — the raw proto struct is always attached to RawRequest
// so handlers that need type-specific fields can type-assert directly.

func ConvertConnect(req *proxyproto.ConnectRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeConnect,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     "",
		Data:       req.Data,
		RawRequest: req,
	}
}

func ConvertRefresh(req *proxyproto.RefreshRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeRefresh,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     req.User,
		Meta:       req.Meta,
		RawRequest: req,
	}
}

func ConvertSubscribe(req *proxyproto.SubscribeRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeSubscribe,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     req.User,
		Channel:    req.Channel,
		Data:       req.Data,
		Meta:       req.Meta,
		RawRequest: req,
	}
}

func ConvertPublish(req *proxyproto.PublishRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypePublish,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     req.User,
		Channel:    req.Channel,
		Data:       req.Data,
		Meta:       req.Meta,
		RawRequest: req,
	}
}

func ConvertRPC(req *proxyproto.RPCRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeRPC,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     req.User,
		Data:       req.Data,
		Meta:       req.Meta,
		RawRequest: req,
	}
}

func ConvertSubRefresh(req *proxyproto.SubRefreshRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeSubRefresh,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     req.User,
		Channel:    req.Channel,
		Meta:       req.Meta,
		RawRequest: req,
	}
}

func ConvertMapPublish(req *proxyproto.MapPublishRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeMapPublish,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     req.User,
		Channel:    req.Channel,
		Data:       req.Data,
		Meta:       req.Meta,
		RawRequest: req,
	}
}

func ConvertMapRemove(req *proxyproto.MapRemoveRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeMapRemove,
		ClientID:   req.Client,
		Transport:  req.Transport,
		Protocol:   req.Protocol,
		Encoding:   req.Encoding,
		UserID:     req.User,
		Channel:    req.Channel,
		Meta:       req.Meta,
		RawRequest: req,
	}
}

func ConvertNotifyCacheEmpty(req *proxyproto.NotifyCacheEmptyRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeNotifyCacheEmpty,
		Channel:    req.Channel,
		RawRequest: req,
	}
}

func ConvertNotifyChannelState(req *proxyproto.NotifyChannelStateRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeNotifyChannelState,
		RawRequest: req,
	}
}

func ConvertSharedPollRefresh(req *proxyproto.SharedPollRefreshRequest) *model.ProxyRequest {
	return &model.ProxyRequest{
		Type:       model.TypeSharedPollRefresh,
		Channel:    req.Channel,
		RawRequest: req,
	}
}
