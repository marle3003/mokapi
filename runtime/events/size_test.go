package events_test

import (
	"mokapi/runtime/events"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSizeOf(t *testing.T) {
	testcases := []struct {
		name  string
		value any
		size  int
	}{
		{"nil", nil, 0},
		{"empty string", "", 0},
		{"string", "foo", 3},
		{"bytes", []byte("hello"), 5},
		{"nil bytes", []byte(nil), 0},
		{"strings", []string{"a", "bcd"}, 4},
		{"nil map", map[string]string(nil), 0},
		{"empty map", map[string]any{}, 0},
		{"map of strings counts keys and values", map[string]string{"key": "value"}, 8},
		{"map of lists", map[string][]string{"key": {"a", "bc"}}, 6},
		{"nested maps", map[string]any{"a": map[string]any{"b": "value"}, "c": []any{"x", []byte("yz")}}, 1 + 1 + 5 + 1 + 1 + 2},
		{"values without bytes", map[string]any{"n": 1, "b": true, "f": 1.5, "nil": nil}, 1 + 1 + 1 + 3},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.size, events.SizeOf(tc.value))
		})
	}
}
