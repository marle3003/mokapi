package openapi_test

import (
	"mokapi/providers/openapi"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOperation_EffectiveParameters(t *testing.T) {
	param := func(in openapi.Location, name string) *openapi.ParameterRef {
		return &openapi.ParameterRef{Value: &openapi.Parameter{Name: name, Type: in}}
	}
	names := func(params openapi.Parameters) []string {
		var result []string
		for _, p := range params {
			result = append(result, string(p.Value.Type)+":"+p.Value.Name)
		}
		return result
	}

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "path item first, then operation",
			test: func(t *testing.T) {
				o := &openapi.Operation{
					Path:       &openapi.Path{Parameters: openapi.Parameters{param("query", "a"), param("query", "b")}},
					Parameters: openapi.Parameters{param("query", "c")},
				}
				require.Equal(t, []string{"query:a", "query:b", "query:c"}, names(o.EffectiveParameters()))
			},
		},
		{
			name: "operation replaces parameter of path item at its position",
			test: func(t *testing.T) {
				override := param("query", "a")
				o := &openapi.Operation{
					Path:       &openapi.Path{Parameters: openapi.Parameters{param("query", "a"), param("query", "b")}},
					Parameters: openapi.Parameters{override},
				}
				result := o.EffectiveParameters()
				require.Equal(t, []string{"query:a", "query:b"}, names(result))
				require.Same(t, override, result[0])
			},
		},
		{
			name: "same name in another location is another parameter",
			test: func(t *testing.T) {
				o := &openapi.Operation{
					Path:       &openapi.Path{Parameters: openapi.Parameters{param("query", "id")}},
					Parameters: openapi.Parameters{param("header", "id"), param("cookie", "id")},
				}
				require.Equal(t, []string{"query:id", "header:id", "cookie:id"}, names(o.EffectiveParameters()))
			},
		},
		{
			name: "header names are compared without case",
			test: func(t *testing.T) {
				o := &openapi.Operation{
					Path:       &openapi.Path{Parameters: openapi.Parameters{param("header", "X-Token")}},
					Parameters: openapi.Parameters{param("header", "x-token")},
				}
				require.Equal(t, []string{"header:x-token"}, names(o.EffectiveParameters()))
			},
		},
		{
			name: "query and cookie names are compared with case",
			test: func(t *testing.T) {
				o := &openapi.Operation{
					Path:       &openapi.Path{Parameters: openapi.Parameters{param("query", "Event"), param("cookie", "Event")}},
					Parameters: openapi.Parameters{param("query", "event"), param("cookie", "event")},
				}
				require.Equal(t,
					[]string{"query:Event", "cookie:Event", "query:event", "cookie:event"},
					names(o.EffectiveParameters()))
			},
		},
		{
			name: "last duplicate within one list wins",
			test: func(t *testing.T) {
				last := param("query", "a")
				o := &openapi.Operation{Parameters: openapi.Parameters{param("query", "a"), last}}
				result := o.EffectiveParameters()
				require.Equal(t, []string{"query:a"}, names(result))
				require.Same(t, last, result[0])
			},
		},
		{
			name: "reference without value is left out",
			test: func(t *testing.T) {
				o := &openapi.Operation{
					Path:       &openapi.Path{Parameters: openapi.Parameters{nil, {}, param("query", "a")}},
					Parameters: openapi.Parameters{{}, nil, param("query", "b")},
				}
				require.Equal(t, []string{"query:a", "query:b"}, names(o.EffectiveParameters()))
			},
		},
		{
			name: "does not write into the slice of the path item",
			test: func(t *testing.T) {
				shared := make(openapi.Parameters, 1, 10)
				shared[0] = param("query", "a")
				o := &openapi.Operation{
					Path:       &openapi.Path{Parameters: shared},
					Parameters: openapi.Parameters{param("query", "b")},
				}

				result := o.EffectiveParameters()

				require.Equal(t, []string{"query:a", "query:b"}, names(result))
				require.Nil(t, shared[:2][1])
				require.Len(t, o.Path.Parameters, 1)
			},
		},
		{
			name: "no path",
			test: func(t *testing.T) {
				o := &openapi.Operation{Parameters: openapi.Parameters{param("query", "a")}}
				require.Equal(t, []string{"query:a"}, names(o.EffectiveParameters()))
			},
		},
		{
			name: "no parameters",
			test: func(t *testing.T) {
				require.Empty(t, (&openapi.Operation{}).EffectiveParameters())
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}
