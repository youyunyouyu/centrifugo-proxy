package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProxyTypeIsUnary(t *testing.T) {
	unary := []ProxyType{
		TypeConnect, TypeRefresh, TypeSubscribe,
		TypePublish, TypeRPC, TypeSubRefresh,
		TypeMapPublish, TypeMapRemove,
		TypeNotifyCacheEmpty, TypeNotifyChannelState,
		TypeSharedPollRefresh,
	}
	for _, t_ := range unary {
		assert.True(t, t_.IsUnary(), "expected %s to be unary", t_)
	}

	stream := []ProxyType{TypeSubscribeUnidirectional, TypeSubscribeBidirectional}
	for _, t_ := range stream {
		assert.False(t, t_.IsUnary(), "expected %s to NOT be unary", t_)
	}
}

func TestProxyTypeIsStream(t *testing.T) {
	stream := []ProxyType{TypeSubscribeUnidirectional, TypeSubscribeBidirectional}
	for _, t_ := range stream {
		assert.True(t, t_.IsStream(), "expected %s to be stream", t_)
	}

	unary := []ProxyType{
		TypeConnect, TypePublish, TypeRPC,
	}
	for _, t_ := range unary {
		assert.False(t, t_.IsStream(), "expected %s to NOT be stream", t_)
	}
}

func TestResponseHelpers(t *testing.T) {
	acc := Accept(nil)
	assert.Equal(t, ActionAccept, acc.Action)
	assert.Nil(t, acc.Result)

	accOK := AcceptOK()
	assert.Equal(t, ActionAccept, accOK.Action)

	err := Reject(400, "bad request")
	assert.Equal(t, ActionError, err.Action)
	assert.Equal(t, uint32(400), err.Error.Code)
	assert.Equal(t, "bad request", err.Error.Message)

	disc := DisconnectClient(4500, "kicked")
	assert.Equal(t, ActionDisconnect, disc.Action)
	assert.Equal(t, uint32(4500), disc.Disconnect.Code)
	assert.Equal(t, "kicked", disc.Disconnect.Reason)
}

func TestProxyRequestWithMetadata(t *testing.T) {
	req := NewProxyRequest(TypePublish)
	req.WithMetadata("key", "value")
	assert.Equal(t, "value", req.Metadata["key"])
}
