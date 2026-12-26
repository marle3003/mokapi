package websocket_test

import (
	"mokapi/providers/asyncapi3/websocket"
	"mokapi/runtime/events"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMessageLog_IndexFields(t *testing.T) {
	testcases := []struct {
		name    string
		message *websocket.LogValue
		want    string
	}{
		{name: "text", message: &websocket.LogValue{Value: "hello chat"}, want: "hello chat"},
		{name: "binary only", message: &websocket.LogValue{Binary: []byte("hello binary")}, want: "hello binary"},
		{name: "no message", message: nil, want: ""},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			l := &websocket.MessageLog{Channel: "chat", Message: tc.message}

			require.Equal(t, map[string]any{"message": tc.want}, l.IndexFields())
		})
	}
}

func TestMessageLog_IndexFields_LargePayloadIsLimited(t *testing.T) {
	big := strings.Repeat("a", events.MaxIndexTextSize+1)

	l := &websocket.MessageLog{Message: &websocket.LogValue{Value: big, Binary: []byte(big)}}

	require.Len(t, l.IndexFields()["message"], events.MaxIndexTextSize)
}
