package store_test

import (
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLogMessage_IndexFields(t *testing.T) {
	testcases := []struct {
		name    string
		message *store.LogValue
		want    string
	}{
		{name: "text", message: &store.LogValue{Value: "temperature 21"}, want: "temperature 21"},
		{name: "binary only", message: &store.LogValue{Binary: []byte("temperature 22")}, want: "temperature 22"},
		{name: "no message", message: nil, want: ""},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			l := &store.LogMessage{Topic: "sensors", Message: tc.message}

			require.Equal(t, map[string]any{"message": tc.want}, l.IndexFields())
		})
	}
}

func TestLogMessage_IndexFields_LargePayloadIsLimited(t *testing.T) {
	big := strings.Repeat("a", events.MaxIndexTextSize+1)

	l := &store.LogMessage{Message: &store.LogValue{Value: big, Binary: []byte(big)}}

	require.Len(t, l.IndexFields()["message"], events.MaxIndexTextSize)
}
