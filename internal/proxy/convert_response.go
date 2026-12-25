package proxy

import (
	"centrifugo-proxy/internal/model"
	"centrifugo-proxy/internal/proxyproto"
)

// ToProto converts an internal ProxyResponse to the appropriate proto response.
// Each RPC type has its own output shape, so we have one function per type.
// The general strategy is:
//
//   Accept with nil/any-nil Result → empty default accept response
//   Accept with typed Result      → that Result is set in the proto response
//   ActionError                    → Error populated
//   ActionDisconnect               → Disconnect populated

func applyErrorDisconnect(resp any, pr *model.ProxyResponse) {
	if pr == nil {
		return
	}
	switch r := resp.(type) {
	case *proxyproto.ConnectResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.RefreshResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.SubscribeResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.PublishResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.RPCResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.SubRefreshResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.MapPublishResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.MapRemoveResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
		if pr.Disconnect != nil {
			r.Disconnect = &proxyproto.Disconnect{Code: pr.Disconnect.Code, Reason: pr.Disconnect.Reason}
		}
	case *proxyproto.NotifyChannelStateResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
	case *proxyproto.SharedPollRefreshResponse:
		if pr.Error != nil {
			r.Error = &proxyproto.Error{Code: pr.Error.Code, Message: pr.Error.Message, Temporary: pr.Error.Temporary}
		}
	case *proxyproto.NotifyCacheEmptyResponse:
		// no error/disconnect field
	}
}

// Connect builds ConnectResponse from internal response.
func Connect(pr *model.ProxyResponse) *proxyproto.ConnectResponse {
	if pr == nil {
		return &proxyproto.ConnectResponse{Result: &proxyproto.ConnectResult{}}
	}
	resp := &proxyproto.ConnectResponse{}
	if r, ok := pr.Result.(*proxyproto.ConnectResult); ok && r != nil {
		resp.Result = r
	} else if pr.Action == model.ActionAccept {
		resp.Result = &proxyproto.ConnectResult{}
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// Refresh builds RefreshResponse.
func Refresh(pr *model.ProxyResponse) *proxyproto.RefreshResponse {
	if pr == nil {
		return &proxyproto.RefreshResponse{Result: &proxyproto.RefreshResult{}}
	}
	resp := &proxyproto.RefreshResponse{}
	if r, ok := pr.Result.(*proxyproto.RefreshResult); ok && r != nil {
		resp.Result = r
	} else if pr.Action == model.ActionAccept {
		resp.Result = &proxyproto.RefreshResult{}
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// Subscribe builds SubscribeResponse.
func Subscribe(pr *model.ProxyResponse) *proxyproto.SubscribeResponse {
	if pr == nil {
		return &proxyproto.SubscribeResponse{Result: &proxyproto.SubscribeResult{}}
	}
	resp := &proxyproto.SubscribeResponse{}
	if r, ok := pr.Result.(*proxyproto.SubscribeResult); ok && r != nil {
		resp.Result = r
	} else if pr.Action == model.ActionAccept {
		resp.Result = &proxyproto.SubscribeResult{}
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// Publish builds PublishResponse.
func Publish(pr *model.ProxyResponse) *proxyproto.PublishResponse {
	if pr == nil {
		return &proxyproto.PublishResponse{}
	}
	resp := &proxyproto.PublishResponse{}
	if r, ok := pr.Result.(*proxyproto.PublishResult); ok && r != nil {
		resp.Result = r
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// RPC builds RPCResponse.
func RPC(pr *model.ProxyResponse) *proxyproto.RPCResponse {
	if pr == nil {
		return &proxyproto.RPCResponse{}
	}
	resp := &proxyproto.RPCResponse{}
	if r, ok := pr.Result.(*proxyproto.RPCResult); ok && r != nil {
		resp.Result = r
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// SubRefresh builds SubRefreshResponse.
func SubRefresh(pr *model.ProxyResponse) *proxyproto.SubRefreshResponse {
	if pr == nil {
		return &proxyproto.SubRefreshResponse{Result: &proxyproto.SubRefreshResult{}}
	}
	resp := &proxyproto.SubRefreshResponse{}
	if r, ok := pr.Result.(*proxyproto.SubRefreshResult); ok && r != nil {
		resp.Result = r
	} else if pr.Action == model.ActionAccept {
		resp.Result = &proxyproto.SubRefreshResult{}
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// MapPublish builds MapPublishResponse.
func MapPublish(pr *model.ProxyResponse) *proxyproto.MapPublishResponse {
	if pr == nil {
		return &proxyproto.MapPublishResponse{}
	}
	resp := &proxyproto.MapPublishResponse{}
	if r, ok := pr.Result.(*proxyproto.MapPublishResult); ok && r != nil {
		resp.Result = r
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// MapRemove builds MapRemoveResponse.
func MapRemove(pr *model.ProxyResponse) *proxyproto.MapRemoveResponse {
	if pr == nil {
		return &proxyproto.MapRemoveResponse{}
	}
	resp := &proxyproto.MapRemoveResponse{}
	if r, ok := pr.Result.(*proxyproto.MapRemoveResult); ok && r != nil {
		resp.Result = r
	}
	applyErrorDisconnect(resp, pr)
	return resp
}

// NotifyCacheEmpty builds NotifyCacheEmptyResponse.
func NotifyCacheEmpty(pr *model.ProxyResponse) *proxyproto.NotifyCacheEmptyResponse {
	if pr == nil {
		return &proxyproto.NotifyCacheEmptyResponse{}
	}
	resp := &proxyproto.NotifyCacheEmptyResponse{}
	if r, ok := pr.Result.(*proxyproto.NotifyCacheEmptyResult); ok && r != nil {
		resp.Result = r
	}
	return resp
}

// NotifyChannelState builds NotifyChannelStateResponse.
func NotifyChannelState(pr *model.ProxyResponse) *proxyproto.NotifyChannelStateResponse {
	if pr == nil {
		return &proxyproto.NotifyChannelStateResponse{}
	}
	resp := &proxyproto.NotifyChannelStateResponse{}
	applyErrorDisconnect(resp, pr)
	if r, ok := pr.Result.(*proxyproto.NotifyChannelStateResult); ok && r != nil {
		resp.Result = r
	}
	return resp
}

// SharedPollRefresh builds SharedPollRefreshResponse.
func SharedPollRefresh(pr *model.ProxyResponse) *proxyproto.SharedPollRefreshResponse {
	if pr == nil {
		return &proxyproto.SharedPollRefreshResponse{}
	}
	resp := &proxyproto.SharedPollRefreshResponse{}
	applyErrorDisconnect(resp, pr)
	if r, ok := pr.Result.(*proxyproto.SharedPollRefreshResult); ok && r != nil {
		resp.Result = r
	}
	return resp
}
