package dynamic

import (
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
				require.Equal(t, int64(9), err.(*SchemaError).Offset)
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
