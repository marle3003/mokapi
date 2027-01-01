package parser

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestError(t *testing.T) {
	testcases := []struct {
		name string
		err  Error
		exp  string
	}{
		{
			name: "one error",
			err: Error{
				err: &ErrorList{
					fmt.Errorf("string 'a' is less than minimum of 3"),
				},
			},
			exp: "1 validation error:\n\t- /: string 'a' is less than minimum of 3",
		},
		{
			name: "two error",
			err: Error{
				err: &ErrorList{
					fmt.Errorf("string 'a' is less than minimum of 3"),
					fmt.Errorf("item count 2 exceeds maximum count of 1"),
				},
			},
			exp: "2 validation errors:\n\t- /: string 'a' is less than minimum of 3\n\t- /: item count 2 exceeds maximum count of 1",
		},
		{
			name: "error detail",
			err: Error{
				err: &ErrorList{
					&locatedError{
						schema: "foo",
						err:    &ErrorList{fmt.Errorf("string 'a' is less than minimum of 3")},
					},
				},
			},
			exp: "1 validation error:\n\t- /: string 'a' is less than minimum of 3",
		},
		{
			name: "path and keyword",
			err: Error{
				err: &ErrorList{
					&locatedError{data: []string{"items", "2", "price"}, err: &ErrorDetail{Field: "type", Message: "invalid type"}},
					&ErrorDetail{Field: "valid", Message: "schema always fails validation"},
				},
			},
			exp: "2 validation errors:\n\t- /items/2/price: invalid type (type)\n\t- /: schema always fails validation",
		},
		{
			name: "nested reasons are indented and not counted",
			err: Error{
				err: &ErrorDetail{Field: "anyOf", Message: "does not match any schemas", Errors: ErrorList{
					&ErrorDetail{Field: "allOf", Message: "does not match all schema", Errors: ErrorList{
						&ErrorDetail{Field: "type", Message: "invalid type"},
					}},
				}},
			},
			exp: "1 validation error:\n\t- /: does not match any schemas (anyOf)\n\t\t- /: does not match all schema (allOf)\n\t\t\t- /: invalid type (type)",
		},
		{
			name: "20 violations are not cut",
			err:  Error{err: numberedErrors(20)},
			exp:  "20 validation errors:" + numberedLines("\t", 20),
		},
		{
			name: "21 violations are cut, the header has the full number",
			err:  Error{err: numberedErrors(21)},
			exp:  "21 validation errors:" + numberedLines("\t", 20) + "\n\t... and 1 more",
		},
		{
			name: "21 nested reasons are cut at their level",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "anyOf", Message: "does not match any schemas", Errors: *numberedErrors(21)},
					&ErrorDetail{Field: "type", Message: "invalid type"},
				},
			},
			exp: "2 validation errors:\n\t- /: does not match any schemas (anyOf)" + numberedLines("\t\t", 20) + "\n\t\t... and 1 more\n\t- /: invalid type (type)",
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := tc.err.Error()
			require.Equal(t, tc.exp, s)
		})
	}
}

func TestError_Marshal(t *testing.T) {
	testcases := []struct {
		name string
		err  Error
		exp  string
	}{
		{
			name: "one error",
			err: Error{
				err: &ErrorList{
					fmt.Errorf("string 'a' is less than minimum of 3"),
				},
			},
			exp: `[{"path":"","message":"string 'a' is less than minimum of 3"}]`,
		},
		{
			name: "two error",
			err: Error{
				err: &ErrorList{
					fmt.Errorf("string 'a' is less than minimum of 3"),
					fmt.Errorf("item count 2 exceeds maximum count of 1"),
				},
			},
			exp: `[{"path":"","message":"string 'a' is less than minimum of 3"},{"path":"","message":"item count 2 exceeds maximum count of 1"}]`,
		},
		{
			name: "error detail",
			err: Error{
				err: &ErrorList{
					&locatedError{
						schema: "foo",
						err:    &ErrorList{fmt.Errorf("string 'a' is less than minimum of 3")},
					},
				},
			},
			exp: `[{"path":"","message":"string 'a' is less than minimum of 3"}]`,
		},
		{
			name: "message with a quote",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "maxLength", Message: `string 'a"b' is too long`},
				},
			},
			exp: `[{"path":"","keyword":"maxLength","message":"string 'a\"b' is too long"}]`,
		},
		{
			name: "message with a backslash",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "pattern", Message: `string 'x' does not match regex pattern '^\d+$'`},
				},
			},
			exp: `[{"path":"","keyword":"pattern","message":"string 'x' does not match regex pattern '^\\d+$'"}]`,
		},
		{
			name: "message with a newline",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "maxLength", Message: "string 'a\nb' is too long"},
				},
			},
			exp: `[{"path":"","keyword":"maxLength","message":"string 'a\nb' is too long"}]`,
		},
		{
			name: "field with a quote",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: `a"b`, Message: "invalid type"},
				},
			},
			exp: `[{"path":"","keyword":"a\"b","message":"invalid type"}]`,
		},
		{
			name: "plain error with a quote",
			err: Error{
				err: &ErrorList{
					fmt.Errorf(`string 'a"b' is too long`),
				},
			},
			exp: `[{"path":"","message":"string 'a\"b' is too long"}]`,
		},
		{
			name: "HTML characters are not escaped",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "enum", Message: "value '<a>&' does not match"},
				},
			},
			exp: `[{"path":"","keyword":"enum","message":"value '<a>&' does not match"}]`,
		},
		{
			name: "error composition without errors",
			err: Error{
				err: &ErrorDetail{Field: "anyOf", Message: "does not match any schemas"},
			},
			exp: `[{"path":"","keyword":"anyOf","message":"does not match any schemas"}]`,
		},
		{
			name: "nested error composition",
			err: Error{
				err: &ErrorDetail{
					Field:   "anyOf",
					Message: `value 'a"b' does not match any schemas`,
					Errors: ErrorList{
						&ErrorDetail{
							Field:   "allOf",
							Message: "does not match all schema",
							Errors: ErrorList{
								&ErrorDetail{Field: "pattern", Message: `does not match regex pattern '\d'`},
								fmt.Errorf(`not "a"`),
							},
						},
					},
				},
			},
			exp: `[{"path":"","keyword":"anyOf","message":"value 'a\"b' does not match any schemas","errors":[` +
				`{"path":"","keyword":"allOf","message":"does not match all schema","errors":[` +
				`{"path":"","keyword":"pattern","message":"does not match regex pattern '\\d'"},` +
				`{"path":"","message":"not \"a\""}]}]}]`,
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tc.exp, Marshal(&tc.err))
		})
	}
}

// The limit is only for text and events.
func TestError_MarshalHasNoLimit(t *testing.T) {
	var violations []Violation
	require.NoError(t, json.Unmarshal([]byte(Marshal(&Error{err: numberedErrors(21)})), &violations))

	require.Len(t, violations, 21)
}

// errors which are not a validation error, e.g. a syntax error of the input
func TestMarshal_PlainError(t *testing.T) {
	require.Equal(t, `[{"message":"invalid character '\\\"'"}]`, Marshal(fmt.Errorf(`invalid character '\"'`)))
}

func TestError_Unwrap(t *testing.T) {
	inner := &ErrorDetail{Field: "maxLength"}

	require.Equal(t, inner, (&Error{err: inner}).Unwrap())

	var nilErr *Error
	require.NoError(t, nilErr.Unwrap())
}

func TestViolationsOf_PlainError(t *testing.T) {
	require.Equal(t, []Violation{{Message: "unexpected EOF"}}, ViolationsOf(fmt.Errorf("unexpected EOF")))
}

// an error without a position has no path in front of its message
func TestLines_WithoutPath(t *testing.T) {
	require.Equal(t, []string{"- unexpected EOF"}, lines([]Violation{{Message: "unexpected EOF"}}))
}

func numberedErrors(n int) *ErrorList {
	list := ErrorList{}
	for i := range n {
		list = append(list, fmt.Errorf("error %d", i))
	}
	return &list
}

func numberedLines(indent string, n int) string {
	var sb strings.Builder
	for i := range n {
		sb.WriteString(fmt.Sprintf("\n%s- /: error %d", indent, i))
	}
	return sb.String()
}
