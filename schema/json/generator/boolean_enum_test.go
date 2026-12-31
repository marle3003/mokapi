package generator

import (
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

// The generator checks the value it has picked, so an enum that never matches fails the whole object.
func TestBooleanEnum(t *testing.T) {
	s := schematest.New("object",
		schematest.WithProperty("active", schematest.New("boolean", schematest.WithEnum([]interface{}{true}))),
		schematest.WithRequired("active"),
	)
	v, err := New(NewRequest(nil, s, nil))
	require.NoError(t, err)
	require.Equal(t, map[string]any{"active": true}, v)
}
