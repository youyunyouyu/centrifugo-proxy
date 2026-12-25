package native

import (
	"context"
	"testing"

	"centrifugo-proxy/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func testLogger() *zap.Logger {
	return zap.NewNop()
}

func TestDefaultHandlerAcceptsAllTypes(t *testing.T) {
	h := NewDefaultHandler(testLogger())

	types := []model.ProxyType{
		model.TypeConnect, model.TypeRefresh, model.TypeSubscribe,
		model.TypePublish, model.TypeRPC, model.TypeSubRefresh,
		model.TypeMapPublish, model.TypeMapRemove,
		model.TypeNotifyCacheEmpty, model.TypeNotifyChannelState,
		model.TypeSharedPollRefresh,
	}

	for _, typ := range types {
		t.Run(string(typ), func(t *testing.T) {
			req := model.NewProxyRequest(typ)
			req.ClientID = "c1"
			req.UserID = "u1"
			req.Channel = "ch"

			resp, err := h.Handle(context.Background(), req)
			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, model.ActionAccept, resp.Action)
		})
	}
}
