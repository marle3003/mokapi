package generator

import (
	"mokapi/sortedmap"
	"testing"

	"github.com/stretchr/testify/require"
)

func newLocationRequest() *Request {
	return &Request{Context: newContext()}
}

func TestLocationRecord(t *testing.T) {
	t.Run("no location before a consumer ran", func(t *testing.T) {
		r := newLocationRequest()

		require.Nil(t, existingLocation(r))
		require.False(t, r.Context.Has(locationKey))
	})

	t.Run("locationOf picks a country and stores its code", func(t *testing.T) {
		Seed(1)
		r := newLocationRequest()

		c := locationOf(r)

		require.NotNil(t, c)
		require.Equal(t, c.code, r.Context.Value(locationKey))
		require.Same(t, c, existingLocation(r))
	})

	t.Run("location is sticky within one request", func(t *testing.T) {
		Seed(1)
		r := newLocationRequest()

		first := locationOf(r)
		for i := 0; i < 20; i++ {
			require.Same(t, first, locationOf(r))
		}
	})

	t.Run("an unknown code in the context is replaced by a known country", func(t *testing.T) {
		r := newLocationRequest()
		r.Context.Values[locationKey] = "XX"

		require.Nil(t, existingLocation(r))
		c := locationOf(r)
		require.NotNil(t, c)
		require.Equal(t, c.code, r.Context.Value(locationKey))
	})

	t.Run("same seed gives the same country", func(t *testing.T) {
		Seed(42)
		a := locationOf(newLocationRequest())
		Seed(42)
		b := locationOf(newLocationRequest())

		require.Same(t, a, b)
	})

	t.Run("nested snapshot inherits the country", func(t *testing.T) {
		r := newLocationRequest()
		parent := locationOf(r)

		r.Context.Snapshot()
		defer r.Context.Restore()

		require.Same(t, parent, locationOf(r))
	})

	t.Run("country picked in a nested level is discarded on Restore", func(t *testing.T) {
		r := newLocationRequest()

		r.Context.Snapshot()
		locationOf(r)
		r.Context.Restore()

		require.Nil(t, existingLocation(r))
	})

	t.Run("countries are all picked eventually", func(t *testing.T) {
		Seed(7)
		seen := map[string]struct{}{}
		for i := 0; i < 500; i++ {
			seen[locationOf(newLocationRequest()).code] = struct{}{}
		}
		require.Len(t, seen, len(countries))
	})
}

func TestHasLocationConsumer(t *testing.T) {
	fakesOf := func(nodes ...*Node) *sortedmap.LinkedHashMap[string, *faker] {
		m := &sortedmap.LinkedHashMap[string, *faker]{}
		for i, n := range nodes {
			m.Set(string(rune('a'+i)), &faker{node: n})
		}
		return m
	}

	require.True(t, hasLocationConsumer(fakesOf(&Node{Name: "x"}, &Node{Name: "city", DependsOn: []string{locationKey}})))
	require.False(t, hasLocationConsumer(fakesOf(&Node{Name: "x"}, nil, &Node{Name: "y", DependsOn: []string{"firstname"}})))
	require.False(t, hasLocationConsumer(fakesOf()))
}
