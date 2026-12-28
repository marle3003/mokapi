package websocket_test

import (
	"mokapi/engine/common"
	"mokapi/providers/asyncapi3/websocket"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMessageLog_Size(t *testing.T) {
	t.Run("message, client, validation errors and handler logs", func(t *testing.T) {
		l := &websocket.MessageLog{
			Channel:          "chat",                                                                             // 4
			Message:          &websocket.LogValue{Value: "hello", Binary: []byte("hello")},                       // 10
			MessageId:        "m1",                                                                               // 2
			Direction:        websocket.Receive,                                                                  // 7
			Client:           websocket.ClientLog{Id: "c1", Query: map[string]any{"a": "b"}, Address: "1.2.3.4"}, // 2+2+7
			Api:              "Chat",                                                                             // 4
			ValidationErrors: map[string]string{"m1": "invalid"},                                                 // 2+7
			Script:           "chat.js",                                                                          // 7
		}
		l.SetActions([]*common.Action{{Error: &common.Error{Message: "boom"}}}) // 4
		require.Equal(t, 4+10+2+7+11+4+9+7+4, l.Size())
	})

	t.Run("message without payload", func(t *testing.T) {
		require.Equal(t, len("chat"), (&websocket.MessageLog{Channel: "chat"}).Size())
	})

	t.Run("is safe while the handler sets the actions", func(t *testing.T) {
		l := &websocket.ConnectLog{Channel: "chat"}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				l.SetActions([]*common.Action{{Parameters: []string{"abc"}}})
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = l.Size()
			}
		}()
		wg.Wait()
		require.Equal(t, len("chat")+3, l.Size())
	})
}

func TestConnectLog_Size(t *testing.T) {
	l := &websocket.ConnectLog{Type: "connect", Channel: "chat", Api: "Chat", Client: websocket.ClientLog{Server: "srv"}}
	l.SetActions([]*common.Action{{Logs: []common.Log{{Level: "info", Message: "x"}}}})
	require.Equal(t, 7+4+4+3+5, l.Size())
}

func TestCloseLog_Size(t *testing.T) {
	l := &websocket.CloseLog{
		Type: "close", Channel: "chat", Reason: "bye", ClosedBy: "client", Api: "Chat",
		Client:  websocket.ClientLog{Header: map[string]any{"h": "v"}},
		Actions: []*common.Action{{Error: &common.Error{Message: "boom"}}},
	}
	require.Equal(t, 5+4+3+6+4+2+4, l.Size())
}
