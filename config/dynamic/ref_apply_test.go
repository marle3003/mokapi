package dynamic_test

import (
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"testing"

	"github.com/stretchr/testify/require"
)

// pointer is a value that takes what it needs from the value it refers to, like a schema takes the fields of
// its target. Applied is what it took, and Next is a value in it that is parsed first. NextPending tells that
// the Next of its target was pending when it took it.
type pointer struct {
	dynamic.Reference[*pointer]
	Name        string
	Applied     string
	Next        *pointer
	NextPending bool
}

func (p *pointer) Parse(config *dynamic.Config, reader dynamic.Reader) error {
	if p == nil {
		return nil
	}
	if p.Next != nil {
		if err := p.Next.Parse(config, reader); err != nil {
			return err
		}
	}
	if p.HasRef() {
		_, err := p.ResolveAndApply(config, reader, func(target *pointer, pending dynamic.Pending) {
			if target == nil {
				return
			}
			p.Applied = target.Name + target.Applied
			p.NextPending = target.Next != nil && pending(&target.Next.Reference)
		})
		return err
	}
	return nil
}

func refTo(ref string) *pointer {
	return &pointer{Reference: dynamic.Reference[*pointer]{Ref: ref}}
}

func TestReference_ResolveAndApply(t *testing.T) {
	t.Run("the target is applied at once if it is complete", func(t *testing.T) {
		data := &struct{ A, R *pointer }{A: &pointer{Name: "a"}, R: refTo("#/a")}

		require.NoError(t, data.R.Parse(dynamictest.NewConfig(data), &dynamictest.Reader{}))

		require.Equal(t, "a", data.R.Applied)
	})

	t.Run("a target that waits for its own target is applied when the circle is closed", func(t *testing.T) {
		// r refers to the name a, which refers to b. b refers to a again by the value in next.
		next := refTo("#/a")
		data := &struct{ A, B, R *pointer }{A: refTo("#/b"), B: &pointer{Name: "b", Next: next}, R: refTo("#/a")}

		require.NoError(t, data.R.Parse(dynamictest.NewConfig(data), &dynamictest.Reader{}))

		require.Equal(t, "b", data.A.Applied)
		require.True(t, data.A.NextPending, "the value in the circle waits for a while a takes b")
		require.Equal(t, "b", data.R.Applied)
		require.Equal(t, "b", next.Applied, "the value in the circle got what a has taken from b")
	})

	t.Run("nothing is applied if the reference can't be resolved", func(t *testing.T) {
		data := &struct{ R *pointer }{R: refTo("#/missing")}

		err := data.R.Parse(dynamictest.NewConfig(data), &dynamictest.Reader{})

		require.Error(t, err)
		require.Empty(t, data.R.Applied)
	})

	t.Run("references that only refer to each other have nothing to apply, and end", func(t *testing.T) {
		data := &struct{ A, B, R *pointer }{A: refTo("#/b"), B: refTo("#/a"), R: refTo("#/a")}

		dynamictest.RequireEnds(t, func() {
			require.NoError(t, data.R.Parse(dynamictest.NewConfig(data), &dynamictest.Reader{}))
		})

		require.Empty(t, data.R.Applied)
	})

	t.Run("a reference to the value that holds it ends", func(t *testing.T) {
		data := &struct{ X *pointer }{X: refTo("#/x")}

		dynamictest.RequireEnds(t, func() {
			require.NoError(t, data.X.Parse(dynamictest.NewConfig(data), &dynamictest.Reader{}))
		})
	})

	t.Run("a target without a reference or without a value", func(t *testing.T) {
		data := &struct {
			Text  string
			Empty *pointer
		}{Text: "text"}
		cfg := dynamictest.NewConfig(data)
		applied := false

		text := dynamic.Reference[string]{Ref: "#/text"}
		_, err := text.ResolveAndApply(cfg, &dynamictest.Reader{}, func(string, dynamic.Pending) { applied = true })
		require.NoError(t, err)
		require.True(t, applied)

		empty := refTo("#/empty")
		require.NoError(t, empty.Parse(cfg, &dynamictest.Reader{}))
		require.Empty(t, empty.Applied)
	})
}
