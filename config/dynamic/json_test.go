package dynamic

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSchema_UnmarshalJSON(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "string",
			test: func(t *testing.T) {
				var s string
				err := UnmarshalJSON([]byte(`"foobar"`), &s)
				require.NoError(t, err)
				require.Equal(t, "foobar", s)
			},
		},
		{
			name: "int",
			test: func(t *testing.T) {
				var n int
				err := UnmarshalJSON([]byte(`123`), &n)
				require.NoError(t, err)
				require.Equal(t, 123, n)
			},
		},
		{
			name: "int8",
			test: func(t *testing.T) {
				var n int8
				err := UnmarshalJSON([]byte(`123`), &n)
				require.NoError(t, err)
				require.Equal(t, int8(123), n)
			},
		},
		{
			name: "int8 overflow",
			test: func(t *testing.T) {
				var n int8
				err := UnmarshalJSON([]byte(`1234567890`), &n)
				require.EqualError(t, err, "overflow number 1234567890")
			},
		},
		{
			name: "float32",
			test: func(t *testing.T) {
				var n float32
				err := UnmarshalJSON([]byte(`123`), &n)
				require.NoError(t, err)
				require.Equal(t, float32(123), n)
			},
		},
		{
			name: "float64",
			test: func(t *testing.T) {
				var n float64
				err := UnmarshalJSON([]byte(`123.5`), &n)
				require.NoError(t, err)
				require.Equal(t, 123.5, n)
			},
		},
		{
			name: "bool",
			test: func(t *testing.T) {
				var b bool
				err := UnmarshalJSON([]byte(`true`), &b)
				require.NoError(t, err)
				require.Equal(t, true, b)
			},
		},
		{
			name: "bool to interface",
			test: func(t *testing.T) {
				var v any
				err := UnmarshalJSON([]byte(`true`), &v)
				require.NoError(t, err)
				require.Equal(t, true, v)
			},
		},
		{
			name: "bool to string",
			test: func(t *testing.T) {
				var s string
				err := UnmarshalJSON([]byte(`true`), &s)
				require.EqualError(t, err, "expected type string, got boolean")
			},
		},
		{
			name: "array",
			test: func(t *testing.T) {
				var v []int
				err := UnmarshalJSON([]byte(`[1,2,3,4]`), &v)
				require.NoError(t, err)
				require.Equal(t, []int{1, 2, 3, 4}, v)
			},
		},
		{
			name: "map",
			test: func(t *testing.T) {
				v := map[string]string{}
				err := UnmarshalJSON([]byte(`{"name": "foo"}`), &v)
				require.NoError(t, err)
				require.Equal(t, map[string]string{"name": "foo"}, v)
			},
		},
		{
			name: "struct",
			test: func(t *testing.T) {
				var v struct {
					Name string
				}
				err := UnmarshalJSON([]byte(`{"name": "foo"}`), &v)
				require.NoError(t, err)
				require.Equal(t, "foo", v.Name)
			},
		},
		{
			name: "struct with tag",
			test: func(t *testing.T) {
				var v struct {
					X string `json:"name"`
				}
				err := UnmarshalJSON([]byte(`{"name": "foo"}`), &v)
				require.NoError(t, err)
				require.Equal(t, "foo", v.X)
			},
		},
		{
			name: "struct with syntax error",
			test: func(t *testing.T) {
				var v struct {
					X string `json:"name"`
				}
				err := UnmarshalJSON([]byte(`{"name": []}`), &v)
				require.EqualError(t, err, "schema error at field 'name': expected string, got array")
			},
		},
		{
			name: "skip string field",
			test: func(t *testing.T) {
				var v struct {
				}
				err := UnmarshalJSON([]byte(`{"name": ""}`), &v)
				require.NoError(t, err)
			},
		},
		{
			name: "skip array field",
			test: func(t *testing.T) {
				var v struct {
					Name string
				}
				err := UnmarshalJSON([]byte(`{"value": [ {"foo": "bar" }], "name": "foo"}`), &v)
				require.NoError(t, err)
				require.Equal(t, "foo", v.Name)
			},
		},
		{
			name: "skip struct field",
			test: func(t *testing.T) {
				var v struct {
					Name string
				}
				err := UnmarshalJSON([]byte(`{"value": {"foo": "bar" }, "name": "foo"}`), &v)
				require.NoError(t, err)
				require.Equal(t, "foo", v.Name)
			},
		},
		{
			name: "number to any",
			test: func(t *testing.T) {
				var v struct {
					Value any
				}
				err := UnmarshalJSON([]byte(`{"value": 12}`), &v)
				require.NoError(t, err)
				require.Equal(t, float64(12), v.Value)
			},
		},
		{
			name: "custom type string",
			test: func(t *testing.T) {
				type special string
				var v struct {
					Name special
				}
				err := UnmarshalJSON([]byte(`{"name": "foo"}`), &v)
				require.NoError(t, err)
				require.Equal(t, special("foo"), v.Name)
			},
		},
		{
			name: "interface with array",
			test: func(t *testing.T) {
				var v struct {
					Values any
				}
				err := UnmarshalJSON([]byte(`{"values": [1,2,3,4]}`), &v)
				require.NoError(t, err)
				require.Equal(t, []any{float64(1), float64(2), float64(3), float64(4)}, v.Values)
			},
		},
		{
			name: "interface with object",
			test: func(t *testing.T) {
				var v struct {
					Value any
				}
				err := UnmarshalJSON([]byte(`{"value": { "foo": "bar" }}`), &v)
				require.NoError(t, err)
				require.Equal(t, map[string]any{"foo": "bar"}, v.Value)
			},
		},
		{
			name: "map[string]string",
			test: func(t *testing.T) {
				v := make(map[string]string)
				err := UnmarshalJSON([]byte(`{"value": { "name": { "foo": "bar" } }}`), &v)
				require.Error(t, err)
				require.Equal(t, map[string]string{"value": ""}, v)
			},
		},
		{
			name: "map[string]string and bool value",
			test: func(t *testing.T) {
				v := make(map[string]string)
				err := UnmarshalJSON([]byte(`{"value": true}`), &v)
				require.EqualError(t, err, "schema error at field 'value': expected type string, got boolean")
				require.Equal(t, map[string]string{"value": ""}, v)
			},
		},
		{
			name: "string with null value",
			test: func(t *testing.T) {
				v := make(map[string]string)
				err := UnmarshalJSON([]byte(`{"value": null }`), &v)
				require.NoError(t, err)
				require.Equal(t, map[string]string{"value": ""}, v)
			},
		},
		{
			name: "struct with null value",
			test: func(t *testing.T) {
				type t1 struct{}
				v := map[string]*t1{}
				err := UnmarshalJSON([]byte(`{"value": null }`), &v)
				require.NoError(t, err)
				require.Equal(t, map[string]*t1{"value": nil}, v)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t)
		})
	}
}

// Like encoding/json: an empty JSON array is an empty slice, not nil. AsyncAPI 3.1
// distinguishes operation.messages: [] from an omitted field.
func TestUnmarshalJSON_EmptyArrayIsNotNil(t *testing.T) {
	var s struct {
		Omitted []string `json:"omitted"`
		Empty   []string `json:"empty"`
	}
	require.NoError(t, UnmarshalJSON([]byte(`{"empty": []}`), &s))
	require.Nil(t, s.Omitted)
	require.NotNil(t, s.Empty)
	require.Empty(t, s.Empty)
}

func TestUnmarshalJSON_Arrays(t *testing.T) {
	t.Run("null stays nil", func(t *testing.T) {
		var s struct {
			Items []string `json:"items"`
		}
		require.NoError(t, UnmarshalJSON([]byte(`{"items": null}`), &s))
		require.Nil(t, s.Items)
	})
	t.Run("nested empty arrays", func(t *testing.T) {
		var s struct {
			Items [][]string `json:"items"`
		}
		require.NoError(t, UnmarshalJSON([]byte(`{"items": [[]]}`), &s))
		require.Len(t, s.Items, 1)
		require.NotNil(t, s.Items[0])
		require.Empty(t, s.Items[0])
	})
	t.Run("non-empty array is unchanged", func(t *testing.T) {
		var s struct {
			Items []string `json:"items"`
		}
		require.NoError(t, UnmarshalJSON([]byte(`{"items": ["a", "b"]}`), &s))
		require.Equal(t, []string{"a", "b"}, s.Items)
	})
	t.Run("empty array in any stays an empty []any", func(t *testing.T) {
		var s struct {
			Items any `json:"items"`
		}
		require.NoError(t, UnmarshalJSON([]byte(`{"items": []}`), &s))
		require.Equal(t, []any{}, s.Items)
	})
}

// recordedJSON keeps the raw bytes it was given, so a test sees what the decoder handed to UnmarshalJSON.
type recordedJSON string

func (r *recordedJSON) UnmarshalJSON(b []byte) error {
	*r = recordedJSON(b)
	return nil
}

type arrayItem struct {
	A string `json:"a"`
	B bool   `json:"b"`
}

// requireSameAsEncodingJSON decodes input into T with encoding/json and with UnmarshalJSON
// and expects the same result. A panic fails only this case, not the whole run.
func requireSameAsEncodingJSON[T any](t *testing.T, input string) {
	t.Helper()

	var want T
	require.NoError(t, json.Unmarshal([]byte(input), &want))

	var got T
	var err error
	require.NotPanics(t, func() { err = UnmarshalJSON([]byte(input), &got) })
	require.NoError(t, err)
	require.Equal(t, want, got)
}

// null and booleans inside arrays are valid values of a nullable enum, an example or a default.
// A JSON array must give the same result as in encoding/json for every kind of target.
func TestUnmarshalJSON_NullAndBooleanInArray(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		// controls: pass without the fix
		{"any, strings and numbers", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `["a", 1, 2.5]`) }},
		{"[]string without null", func(t *testing.T) { requireSameAsEncodingJSON[[]string](t, `["a", "b"]`) }},
		{"[]bool", func(t *testing.T) { requireSameAsEncodingJSON[[]bool](t, `[true, false]`) }},
		{"[]*arrayItem without null", func(t *testing.T) { requireSameAsEncodingJSON[[]*arrayItem](t, `[{"a": "x"}]`) }},
		{"any, empty array in array", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `[[]]`) }},

		// array in an interface (newValueForToken)
		{"any, [true]", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `[true]`) }},
		{"any, [false]", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `[false]`) }},
		{"any, [null]", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `[null]`) }},
		{"any, string and null", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `["a", null]`) }},
		{"any, [[true]]", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `[[true]]`) }},
		{"any, [{a: [null]}]", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `[{"a": [null]}]`) }},
		{"any, object with [null]", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `{"b": [null]}`) }},
		{"any, mixed values", func(t *testing.T) {
			requireSameAsEncodingJSON[any](t, `[1, "x", true, null, [false], {"k": null, "l": [true]}]`)
		}},
		{"[]any, [true, null]", func(t *testing.T) { requireSameAsEncodingJSON[[]any](t, `[true, null]`) }},
		{"[]any, [null]", func(t *testing.T) { requireSameAsEncodingJSON[[]any](t, `[null]`) }},
		{"[]any, [true]", func(t *testing.T) { requireSameAsEncodingJSON[[]any](t, `[true]`) }},
		{"[][]any, [[null]]", func(t *testing.T) { requireSameAsEncodingJSON[[][]any](t, `[[null]]`) }},
		{"struct field any, [true]", func(t *testing.T) {
			requireSameAsEncodingJSON[struct{ Example any }](t, `{"example": [true]}`)
		}},
		{"struct field any, {b: [null]}", func(t *testing.T) {
			requireSameAsEncodingJSON[struct{ Default any }](t, `{"default": {"b": [null]}}`)
		}},
		{"map[string]any, [true]", func(t *testing.T) { requireSameAsEncodingJSON[map[string]any](t, `{"flags": [true]}`) }},

		// array of a typed slice (value gets the pointer to the new element)
		{"[]string, null", func(t *testing.T) { requireSameAsEncodingJSON[[]string](t, `["a", null]`) }},
		{"[]int, null", func(t *testing.T) { requireSameAsEncodingJSON[[]int](t, `[1, null, 3]`) }},
		{"[]bool, null", func(t *testing.T) { requireSameAsEncodingJSON[[]bool](t, `[true, null]`) }},
		{"[]*string, null", func(t *testing.T) { requireSameAsEncodingJSON[[]*string](t, `["a", null]`) }},
		{"[]*int, null", func(t *testing.T) { requireSameAsEncodingJSON[[]*int](t, `[null, 1]`) }},
		{"[]*arrayItem, null", func(t *testing.T) { requireSameAsEncodingJSON[[]*arrayItem](t, `[{"a": "x"}, null]`) }},
		{"[]arrayItem, null", func(t *testing.T) { requireSameAsEncodingJSON[[]arrayItem](t, `[{"a": "x"}, null]`) }},
		{"[]map[string]string, null", func(t *testing.T) { requireSameAsEncodingJSON[[]map[string]string](t, `[null]`) }},
		{"[][]string, null", func(t *testing.T) { requireSameAsEncodingJSON[[][]string](t, `[null, ["a"]]`) }},
		{"struct field []*arrayItem, [null]", func(t *testing.T) {
			requireSameAsEncodingJSON[struct{ Parameters []*arrayItem }](t, `{"parameters": [null]}`)
		}},
		{"[]recordedJSON, null and bool", func(t *testing.T) {
			requireSameAsEncodingJSON[[]recordedJSON](t, `[null, true, "a"]`)
		}},
		{"[]*recordedJSON, null and bool", func(t *testing.T) {
			requireSameAsEncodingJSON[[]*recordedJSON](t, `[null, true, "a"]`)
		}},
	}

	t.Parallel()
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t)
		})
	}
}

// requireSameAsEncodingJSONFrom is requireSameAsEncodingJSON for a target that already holds a value.
// initial is called twice, so both decoders start with their own copy.
func requireSameAsEncodingJSONFrom[T any](t *testing.T, initial func() T, input string) {
	t.Helper()

	want := initial()
	require.NoError(t, json.Unmarshal([]byte(input), &want))

	got := initial()
	var err error
	require.NotPanics(t, func() { err = UnmarshalJSON([]byte(input), &got) })
	require.NoError(t, err)
	require.Equal(t, want, got)
}

func TestUnmarshalJSON_NullAsDocument(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{"any", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `null`) }},
		{"[]string", func(t *testing.T) { requireSameAsEncodingJSON[[]string](t, `null`) }},
		{"map[string]string", func(t *testing.T) { requireSameAsEncodingJSON[map[string]string](t, `null`) }},
		{"*arrayItem", func(t *testing.T) { requireSameAsEncodingJSON[*arrayItem](t, `null`) }},
		{"arrayItem", func(t *testing.T) { requireSameAsEncodingJSON[arrayItem](t, `null`) }},
		{"string", func(t *testing.T) { requireSameAsEncodingJSON[string](t, `null`) }},
		{"int", func(t *testing.T) { requireSameAsEncodingJSON[int](t, `null`) }},
		{"any with value", func(t *testing.T) {
			requireSameAsEncodingJSONFrom(t, func() any { return "x" }, `null`)
		}},
		{"[]string with value", func(t *testing.T) {
			requireSameAsEncodingJSONFrom(t, func() []string { return []string{"a"} }, `null`)
		}},
		{"map with value", func(t *testing.T) {
			requireSameAsEncodingJSONFrom(t, func() map[string]string { return map[string]string{"a": "b"} }, `null`)
		}},
		{"*arrayItem with value", func(t *testing.T) {
			requireSameAsEncodingJSONFrom(t, func() *arrayItem { return &arrayItem{A: "x"} }, `null`)
		}},
		{"arrayItem with value", func(t *testing.T) {
			requireSameAsEncodingJSONFrom(t, func() arrayItem { return arrayItem{A: "x"} }, `null`)
		}},
		{"string with value", func(t *testing.T) {
			requireSameAsEncodingJSONFrom(t, func() string { return "x" }, `null`)
		}},
		{"recordedJSON", func(t *testing.T) { requireSameAsEncodingJSON[recordedJSON](t, `null`) }},
		{"invalid target nil", func(t *testing.T) {
			require.IsType(t, &json.InvalidUnmarshalError{}, UnmarshalJSON([]byte(`null`), nil))
		}},
		{"invalid target not a pointer", func(t *testing.T) {
			require.IsType(t, &json.InvalidUnmarshalError{}, UnmarshalJSON([]byte(`null`), "x"))
		}},
		{"invalid target nil pointer", func(t *testing.T) {
			var p *string
			require.IsType(t, &json.InvalidUnmarshalError{}, UnmarshalJSON([]byte(`null`), p))
		}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) { tc.test(t) })
	}
}

// Like encoding/json, the last value of a key wins and replaces the earlier one as a whole.
func TestUnmarshalJSON_DuplicateKeys(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{"map[string]any", func(t *testing.T) { requireSameAsEncodingJSON[map[string]any](t, `{"a": 1, "a": 2}`) }},
		{"map[string]any, second is null", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]any](t, `{"a": 1, "a": null}`)
		}},
		{"map[string]any, first is null", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]any](t, `{"a": null, "a": [true]}`)
		}},
		{"map[string]any, type changes", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]any](t, `{"a": {"x": 1}, "a": [1, 2], "a": "s"}`)
		}},
		{"map[string]any, objects are not merged", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]any](t, `{"a": {"x": 1, "y": 2}, "a": {"z": 3}}`)
		}},
		{"map[string]string", func(t *testing.T) { requireSameAsEncodingJSON[map[string]string](t, `{"a": "x", "a": "y"}`) }},
		{"map[string]string, second is null", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]string](t, `{"a": "x", "a": null}`)
		}},
		{"map[string][]int, second is shorter", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string][]int](t, `{"a": [1, 2, 3], "a": [4]}`)
		}},
		{"map[string]arrayItem", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]arrayItem](t, `{"k": {"a": "x", "b": true}, "k": {"a": "y"}}`)
		}},
		{"map[string]arrayItem, second is null", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]arrayItem](t, `{"k": {"a": "x", "b": true}, "k": null}`)
		}},
		{"map[string]*arrayItem", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]*arrayItem](t, `{"k": {"a": "x", "b": true}, "k": {"a": "y"}}`)
		}},
		{"map[string]*arrayItem, second is null", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]*arrayItem](t, `{"k": {"a": "x", "b": true}, "k": null}`)
		}},
		{"map[string]*arrayItem, first is null", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]*arrayItem](t, `{"k": null, "k": {"a": "y"}}`)
		}},
		{"nested in any", func(t *testing.T) {
			requireSameAsEncodingJSON[any](t, `{"o": {"k": 1, "k": 2}, "l": [{"k": 1, "k": null}]}`)
		}},
		{"nested in a struct field", func(t *testing.T) {
			requireSameAsEncodingJSON[struct{ M map[string]arrayItem }](t, `{"m": {"k": {"a": "x"}, "k": {"b": true}}}`)
		}},
		{"map in a map", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]map[string]int](t, `{"a": {"x": 1}, "a": {"y": 2}}`)
		}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) { tc.test(t) })
	}
}

func TestUnmarshalJSON_EmptyObjects(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{"any, [{}]", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `[{}]`) }},
		{"any, {}", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `{}`) }},
		{"any, nested", func(t *testing.T) { requireSameAsEncodingJSON[any](t, `{"a": {}, "b": [{}, {"c": {}}], "d": [[{}]]}`) }},
		{"[]any", func(t *testing.T) { requireSameAsEncodingJSON[[]any](t, `[{}, [], {"a": {}}]`) }},
		{"[]map[string]string", func(t *testing.T) { requireSameAsEncodingJSON[[]map[string]string](t, `[{}]`) }},
		{"[]map[string]string, mixed", func(t *testing.T) {
			requireSameAsEncodingJSON[[]map[string]string](t, `[{"a": "b"}, {}, null]`)
		}},
		{"[]map[string]any, nested", func(t *testing.T) {
			requireSameAsEncodingJSON[[]map[string]any](t, `[{"a": {}}, {}]`)
		}},
		{"[]arrayItem", func(t *testing.T) { requireSameAsEncodingJSON[[]arrayItem](t, `[{}]`) }},
		{"[]*arrayItem", func(t *testing.T) { requireSameAsEncodingJSON[[]*arrayItem](t, `[{}]`) }},
		{"map[string]map[string]string", func(t *testing.T) {
			requireSameAsEncodingJSON[map[string]map[string]string](t, `{"a": {}}`)
		}},
		{"struct field map", func(t *testing.T) {
			requireSameAsEncodingJSON[struct{ M map[string]string }](t, `{"m": {}}`)
		}},
		{"struct field any", func(t *testing.T) {
			requireSameAsEncodingJSON[struct{ Example any }](t, `{"example": {}}`)
		}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) { tc.test(t) })
	}
}
