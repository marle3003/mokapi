package generator

import (
	"mokapi/schema/json/schema/schematest"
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

func TestRandomFitting(t *testing.T) {
	candidates := []string{"Europe/Zurich", "Europe/Berlin", "Asia/Tokyo"}

	t.Run("no candidate fits", func(t *testing.T) {
		s := schematest.New("string", schematest.WithMaxLength(3))

		v, ok := randomFitting(s, candidates)

		require.False(t, ok)
		require.Empty(t, v)
	})

	t.Run("no candidates", func(t *testing.T) {
		_, ok := randomFitting(nil, nil)
		require.False(t, ok)
	})

	t.Run("without schema every candidate is possible", func(t *testing.T) {
		Seed(3)
		seen := map[string]struct{}{}
		for i := 0; i < 100; i++ {
			v, ok := randomFitting(nil, candidates)
			require.True(t, ok)
			seen[v] = struct{}{}
		}
		require.Len(t, seen, len(candidates))
	})

	t.Run("pattern filters candidates", func(t *testing.T) {
		Seed(3)
		s := schematest.New("string", schematest.WithPattern("^Europe/"))
		seen := map[string]struct{}{}
		for i := 0; i < 100; i++ {
			v, ok := randomFitting(s, candidates)
			require.True(t, ok)
			seen[v] = struct{}{}
		}
		require.Len(t, seen, 2)
		require.NotContains(t, seen, "Asia/Tokyo")
	})

	t.Run("maxLength filters candidates", func(t *testing.T) {
		s := schematest.New("string", schematest.WithMaxLength(10))
		for i := 0; i < 20; i++ {
			v, ok := randomFitting(s, candidates)
			require.True(t, ok)
			require.Equal(t, "Asia/Tokyo", v)
		}
	})

	t.Run("same seed gives the same pick", func(t *testing.T) {
		Seed(11)
		a, _ := randomFitting(nil, candidates)
		Seed(11)
		b, _ := randomFitting(nil, candidates)
		require.Equal(t, a, b)
	})
}
