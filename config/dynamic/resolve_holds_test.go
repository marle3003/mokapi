package dynamic

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

type holder struct {
	Components struct{} `json:"components"`
	Paths      *struct{}
	Schemas    map[string]string `json:"schemas,omitempty"`
	Tags       []string          `json:"tags"`
	Title      string            `json:"title"`
}

// wrapper is a value that can be a reference, like a SchemaRef
type wrapper struct {
	Value *holder
}

func TestHolds(t *testing.T) {
	testcases := []struct {
		name  string
		value any
		field string
		want  bool
	}{
		{name: "field with a structure", value: &holder{}, field: "components", want: true},
		{name: "field named like its tag, with options", value: &holder{}, field: "schemas", want: true},
		{name: "field without tag by the name of the field", value: &holder{}, field: "paths", want: true},
		{name: "list", value: &holder{}, field: "tags", want: false},
		{name: "text", value: &holder{}, field: "title", want: false},
		{name: "unknown name", value: &holder{}, field: "Pet", want: false},
		{name: "map takes any name", value: &map[string]string{}, field: "Pet", want: true},
		{name: "wrapper of a value", value: &wrapper{}, field: "components", want: true},
		{name: "wrapper, unknown name", value: &wrapper{}, field: "Pet", want: false},
		{name: "text as the whole data", value: new(string), field: "Pet", want: false},
		{name: "no data", value: nil, field: "Pet", want: false},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, holds(reflect.TypeOf(tc.value), tc.field))
		})
	}
}

func TestTypeHint(t *testing.T) {
	type target struct{}

	t.Run("a name of the structure of the referrer keeps its type", func(t *testing.T) {
		require.IsType(t, &holder{}, typeHint[*target]("/components/schemas/Pet", &holder{}))
	})
	t.Run("any other name has no type", func(t *testing.T) {
		require.IsType(t, &untyped{}, typeHint[*target]("/Pet", &holder{}))
	})
	t.Run("a pointer to a name of the referrer alone has no type", func(t *testing.T) {
		require.IsType(t, &untyped{}, typeHint[*target]("/components", &holder{}))
	})
	t.Run("a hint is a new value", func(t *testing.T) {
		referrer := &holder{Title: "x"}

		hint := typeHint[*target]("/components/schemas/Pet", referrer)

		require.NotSame(t, referrer, hint)
		require.Empty(t, hint.(*holder).Title)
	})
	t.Run("the whole file and an anchor have the type of the reference", func(t *testing.T) {
		require.Equal(t, (*target)(nil), typeHint[*target]("", &holder{}))
		require.Equal(t, (*target)(nil), typeHint[*target]("anchor", &holder{}))
	})
	t.Run("a fragment with a slash that is no pointer keeps the type of the referrer", func(t *testing.T) {
		require.IsType(t, &holder{}, typeHint[*target]("a/b", &holder{}))
	})
	t.Run("a referrer without data", func(t *testing.T) {
		require.Equal(t, (*target)(nil), typeHint[*target]("/Pet", nil))
	})
}
