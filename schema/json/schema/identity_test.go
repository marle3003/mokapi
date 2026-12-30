package schema_test

import (
	"mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSchema_SetIdentity(t *testing.T) {
	t.Run("two schemas with the same identity are the same", func(t *testing.T) {
		a := &schema.Schema{Type: schema.Types{"object"}}
		b := &schema.Schema{Type: schema.Types{"string"}}
		a.SetIdentity("source")
		b.SetIdentity("source")

		require.Equal(t, a.Identity(), b.Identity())
	})

	t.Run("different identities are different", func(t *testing.T) {
		a := &schema.Schema{}
		b := &schema.Schema{}
		a.SetIdentity("a")
		b.SetIdentity("b")

		require.NotEqual(t, a.Identity(), b.Identity())
	})

	t.Run("a clone keeps the identity", func(t *testing.T) {
		a := &schema.Schema{Properties: &schema.Schemas{}}
		a.Properties.Set("child", &schema.Schema{})
		a.Properties.Get("child").SetIdentity("child")

		c := a.Clone()

		require.NotSame(t, a.Properties.Get("child"), c.Properties.Get("child"))
		require.Equal(t, "child", c.Properties.Get("child").Identity())
	})

	t.Run("without an identity a schema is itself", func(t *testing.T) {
		a := &schema.Schema{}

		require.Same(t, a, a.Identity())
	})
}
