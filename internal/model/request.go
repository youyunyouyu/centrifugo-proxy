// Package model defines internal request/response types decoupled from gRPC proto.
package model

import (
	"time"
)

// ProxyType identifies the kind of proxy request.
type ProxyType string

const (
	TypeConnect                 ProxyType = "connect"
	TypeRefresh                 ProxyType = "refresh"
	TypeSubscribe               ProxyType = "subscribe"
	TypePublish                 ProxyType = "publish"
	TypeRPC                     ProxyType = "rpc"
	TypeSubRefresh              ProxyType = "sub_refresh"
	TypeSubscribeUnidirectional ProxyType = "subscribe_unidirectional"
	TypeSubscribeBidirectional  ProxyType = "subscribe_bidirectional"
	TypeNotifyCacheEmpty        ProxyType = "notify_cache_empty"
	TypeNotifyChannelState      ProxyType = "notify_channel_state"
	TypeMapPublish              ProxyType = "map_publish"
	TypeMapRemove               ProxyType = "map_remove"
	TypeSharedPollRefresh       ProxyType = "shared_poll_refresh"
)

// IsUnary returns true for standard unary RPC types.
func (t ProxyType) IsUnary() bool {
	switch t {
	case TypeConnect, TypeRefresh, TypeSubscribe, TypePublish, TypeRPC,
		TypeSubRefresh, TypeNotifyCacheEmpty, TypeNotifyChannelState,
		TypeMapPublish, TypeMapRemove, TypeSharedPollRefresh:
		return true
	default:
		return false
	}
}

// IsStream returns true for streaming RPC types.
func (t ProxyType) IsStream() bool {
	return t == TypeSubscribeUnidirectional || t == TypeSubscribeBidirectional
}

// ProxyRequest is the internal request model passed to handlers.
// It carries the common fields present across most proxy RPCs, plus
// proxy-type-specific fields accessed via the strongly-typed helpers.
type ProxyRequest struct {
	// Type identifies which proxy RPC this request is for.
	Type ProxyType

	// ClientID is the unique ID Centrifugo gave the connection.
	ClientID string

	// UserID is the connection's user ID (may be empty for anonymous).
	UserID string

	// Transport is the connection transport: "websocket", "sse", etc.
	Transport string

	// Protocol is the client protocol: "json", "protobuf".
	Protocol string

	// Encoding is the payload encoding: "json", "binary".
	Encoding string

	// Channel is the channel the operation targets (empty for Connect/RPC).
	Channel string

	// Data is the raw payload bytes from the client (may be nil).
	// Always prefer GetData() which handles both data and b64data sources.
	Data []byte

	// Meta is the connection meta (when include_connection_meta is enabled).
	Meta []byte

	// RawRequest is the original proto request struct for handlers that
	// need access to proxy-type-specific fields not modeled above.
	// Type-assert to *proxyproto.XxxRequest for direct field access.
	RawRequest any

	// Metadata carries optional cross-cutting values (e.g., auth headers).
	Metadata map[string]string
}

// NewProxyRequest creates a basic ProxyRequest with the given type.
func NewProxyRequest(typ ProxyType) *ProxyRequest {
	return &ProxyRequest{
		Type: typ,
	}
}

// WithMetadata sets the metadata map, creating it if nil.
func (r *ProxyRequest) WithMetadata(k, v string) *ProxyRequest {
	if r.Metadata == nil {
		r.Metadata = make(map[string]string)
	}
	r.Metadata[k] = v
	return r
}

// ProxyResponse is the internal response model returned by handlers.
type ProxyResponse struct {
	// Action tells the gRPC adapter how to respond.
	Action ResponseAction

	// Result is the handler-specific result value.
	// For most RPC types this is the "accept" result struct.
	// Type-assert to *proxyproto.XxxResult when building the proto response.
	Result any

	// Error is a business-level error to return to the client.
	Error *ErrorDetail

	// Disconnect tells Centrifugo to disconnect the client.
	Disconnect *DisconnectDetail
}

// ResponseAction controls how the gRPC adapter interprets a ProxyResponse.
type ResponseAction string

const (
	// ActionAccept means "accept the operation as proposed or with Result".
	ActionAccept ResponseAction = "accept"

	// ActionError means "reject with Error".
	ActionError ResponseAction = "error"

	// ActionDisconnect means "disconnect the client".
	ActionDisconnect ResponseAction = "disconnect"
)

// ErrorDetail describes a business-level error to return to the client.
// Mirrors proxyproto.Error semantics.
type ErrorDetail struct {
	Code      uint32 `json:"code"`
	Message   string `json:"message"`
	Temporary bool   `json:"temporary"`
}

// DisconnectDetail describes a disconnect reason.
// Mirrors proxyproto.Disconnect semantics.
type DisconnectDetail struct {
	Code   uint32 `json:"code"`
	Reason string `json:"reason"`
}

// Accept returns an "accept" response with the optional result.
func Accept(result any) *ProxyResponse {
	return &ProxyResponse{Action: ActionAccept, Result: result}
}

// AcceptOK returns an "accept" response without a result (empty accept).
func AcceptOK() *ProxyResponse {
	return &ProxyResponse{Action: ActionAccept}
}

// Reject returns an "error" response.
func Reject(code uint32, message string) *ProxyResponse {
	return &ProxyResponse{
		Action: ActionError,
		Error:  &ErrorDetail{Code: code, Message: message},
	}
}

// DisconnectClient returns a "disconnect" response.
func DisconnectClient(code uint32, reason string) *ProxyResponse {
	return &ProxyResponse{
		Action:     ActionDisconnect,
		Disconnect: &DisconnectDetail{Code: code, Reason: reason},
	}
}

// ---- ProxyType-specific request fields ----

// SubscribeFields exposes SubscribeRequest-specific fields.
type SubscribeFields struct {
	Token string
}

// RPCFields exposes RPCRequest-specific fields.
type RPCFields struct {
	Method string
}

// MapFields exposes MapPublishRequest-specific fields.
type MapFields struct {
	Key string
}

// TimestampField is the timestamp when the request entered the proxy.
// Populated by the gRPC adapter at conversion time.
func (r *ProxyRequest) Timestamp() time.Time {
	if t, ok := r.Metadata["_timestamp"]; ok {
		var tm time.Time
		_ = tm.UnmarshalText([]byte(t))
		return tm
	}
	return time.Now()
}
