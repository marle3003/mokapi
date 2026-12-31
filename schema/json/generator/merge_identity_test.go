package generator

import (
	"mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
)

// An allOf is merged into a schema of its own. It must not be taken for one of its members, even if a member
// has an identity: a walk through the schemas would take the merged schema for a circle.
func TestIntersectSchemas_MergedSchemaIsNotItsFirstMember(t *testing.T) {
	first := &schema.Schema{Type: schema.Types{"object"}, AllOf: []*schema.Schema{{Description: "x"}}}
	first.SetIdentity("first")
	second := &schema.Schema{Description: "second"}
	second.SetIdentity("second")

	merged, err := intersectSchemas(first, second)

	require.NoError(t, err)
	require.NotEqual(t, first.Identity(), merged.Identity())
	require.NotEqual(t, second.Identity(), merged.Identity())
}

// The same schemas give the same identity when they are merged again, however often a schema is among them.
func TestIntersectSchema_Identity(t *testing.T) {
	a, b, c := &schema.Schema{}, &schema.Schema{}, &schema.Schema{}
	a.SetIdentity("a")
	b.SetIdentity("b")
	c.SetIdentity("c")
	merge := func(x, y *schema.Schema) *schema.Schema {
		r, err := newMerger().intersectSchema(x, y)
		require.NoError(t, err)
		return r
	}

	ab := merge(a, b)
	require.Equal(t, ab.Identity(), merge(a, b).Identity())
	require.Equal(t, ab.Identity(), merge(ab, a).Identity())
	require.Equal(t, ab.Identity(), merge(ab, b).Identity())
	require.Equal(t, ab.Identity(), merge(a, ab).Identity())
	require.NotEqual(t, a.Identity(), ab.Identity())
	require.NotEqual(t, ab.Identity(), merge(ab, c).Identity())
	require.Equal(t, merge(ab, c).Identity(), merge(a, merge(b, c)).Identity())
}
