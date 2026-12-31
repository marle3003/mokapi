package dynamic

import (
	"net/url"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

// A value that is decoded from the content of a file is an object of its own. The version of the file and
// the load remember it by its pointer and the type it is decoded into, apart from the values of the data.

type kindA struct{ Name string }
type kindB struct{ Name string }

func keyOf[T any](pointer string) valueKey {
	return valueKey{pointer: pointer, decoded: reflect.TypeFor[T]()}
}

func TestResolvedValues_OneNodeAsTwoTypes(t *testing.T) {
	version := newResolvedValues(nil, false, nil)
	a, b := &kindA{Name: "a"}, &kindB{Name: "b"}

	version.record(keyOf[*kindA]("/Pet"), a, nil, false)
	version.record(keyOf[*kindB]("/Pet"), b, nil, false)

	gotA, ok := version.completed(keyOf[*kindA]("/Pet"))
	require.True(t, ok)
	require.Same(t, a, gotA.node)
	gotB, ok := version.completed(keyOf[*kindB]("/Pet"))
	require.True(t, ok)
	require.Same(t, b, gotB.node)
	_, ok = version.completed(keyOf[*kindA]("/Cat"))
	require.False(t, ok)
}

func TestResolvedValues_DecodedValueIsNotTheValueOfTheData(t *testing.T) {
	version := newResolvedValues(nil, false, nil)
	version.record(keyOf[*kindA]("/Pet"), &kindA{}, nil, false)

	// a value of the data that lies in the node of the decoded value isn't completed by it
	_, _, found := version.covering("/Pet/properties/name")
	require.False(t, found)
	_, _, found = version.covering("/Pet")
	require.False(t, found)
	// and a value of the data above it has no completed part below
	require.False(t, version.hasCompletedBelow("/Pet"))
	require.False(t, version.hasCompletedBelow(""))
}

func TestResolvedValues_ValueOfTheDataStillCovers(t *testing.T) {
	version := newResolvedValues(nil, false, nil)
	version.record(valueKey{pointer: "/Pet"}, "node", nil, false)

	value, rest, found := version.covering("/Pet/properties/name")

	require.True(t, found)
	require.Equal(t, "node", value.node)
	require.Equal(t, "/properties/name", rest)
	require.True(t, version.hasCompletedBelow(""))
}

func TestResolvedValues_DecodedValueCanBecomePrivate(t *testing.T) {
	version := newResolvedValues(nil, false, nil)
	version.record(keyOf[*kindA]("/Pet"), &kindA{}, nil, false)

	version.markPrivate(keyOf[*kindA]("/Pet"))

	value, _ := version.completed(keyOf[*kindA]("/Pet"))
	require.True(t, value.private)
}

func TestResolving_DecodedKeyDoesNotCompleteANodeOfTheData(t *testing.T) {
	file := &Config{}
	typed := &kindA{Name: "typed"}
	data := map[string]any{"Pet": typed}
	res := NewResolving()
	res.resolutions[resolutionKey{file: file, fragment: "/Pet", typ: reflect.TypeFor[*kindA](), decoded: true}] = &resolution{finished: true}

	require.Empty(t, res.resolvedValuesOf(file, data))

	res.resolutions[resolutionKey{file: file, fragment: "/Pet", typ: reflect.TypeFor[*kindA]()}] = &resolution{finished: true}
	values := res.resolvedValuesOf(file, data)
	require.Len(t, values, 1)
	require.Same(t, typed, values[valueKey{pointer: "/Pet"}].node)
}

func TestResolving_PlanForDecoded(t *testing.T) {
	key := keyOf[*kindA]("/Pet")
	publishedFile := func(version *resolvedValues) *Config {
		c := &Config{Info: ConfigInfo{Url: &url.URL{Path: "/p.yaml"}}}
		c.data.Store(&dataBox{value: &untyped{}, scope: &Scope{}, resolved: version})
		return c
	}

	t.Run("a file of this load is decoded in place", func(t *testing.T) {
		file := publishedFile(newResolvedValues(nil, false, nil))
		res := NewResolving()
		res.parsed[file] = true

		require.Equal(t, parseInPlace, res.planForDecoded(file, key).access)
	})
	t.Run("data that no parse has published", func(t *testing.T) {
		file := publishedFile(nil)

		require.Equal(t, parseInPlace, NewResolving().planForDecoded(file, key).access)
	})
	t.Run("a private copy", func(t *testing.T) {
		file := publishedFile(newResolvedValues(nil, false, nil))
		file.private = true

		require.Equal(t, completePrivately, NewResolving().planForDecoded(file, key).access)
	})
	t.Run("a file that refers to a file of this load", func(t *testing.T) {
		file := publishedFile(newResolvedValues(nil, false, nil))
		other := &Config{Info: ConfigInfo{Url: &url.URL{Path: "/other.yaml"}}}
		AddRef(file, other)
		res := NewResolving()
		res.parsed[other] = true

		require.Equal(t, completePrivately, res.planForDecoded(file, key).access)
	})
	t.Run("a value that is completed is read", func(t *testing.T) {
		version := newResolvedValues(nil, false, nil)
		completed := &kindA{}
		version.record(key, completed, nil, false)

		p := NewResolving().planForDecoded(publishedFile(version), key)

		require.Equal(t, readCompleted, p.access)
		require.Same(t, completed, p.completed.node)
	})
	t.Run("a value that is private to its load is completed again", func(t *testing.T) {
		version := newResolvedValues(nil, false, nil)
		version.record(key, &kindA{}, nil, true)

		p := NewResolving().planForDecoded(publishedFile(version), key)

		require.Equal(t, completePrivately, p.access)
		require.Nil(t, p.version)
	})
	t.Run("a value that is new is completed for the version", func(t *testing.T) {
		version := newResolvedValues(nil, false, nil)

		p := NewResolving().planForDecoded(publishedFile(version), key)

		require.Equal(t, completeShared, p.access)
		require.Same(t, version, p.version)
	})
	t.Run("the same pointer with another type is new", func(t *testing.T) {
		version := newResolvedValues(nil, false, nil)
		version.record(keyOf[*kindB]("/Pet"), &kindB{}, nil, false)

		require.Equal(t, completeShared, NewResolving().planForDecoded(publishedFile(version), key).access)
	})
}
