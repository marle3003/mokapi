package parser

import (
	"fmt"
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
			exp: "Validation error count 1:\n\t- string 'a' is less than minimum of 3",
		},
		{
			name: "two error",
			err: Error{
				err: &ErrorList{
					fmt.Errorf("string 'a' is less than minimum of 3"),
					fmt.Errorf("item count 2 exceeds maximum count of 1"),
				},
			},
			exp: "Validation error count 2:\n\t- string 'a' is less than minimum of 3\n\t- item count 2 exceeds maximum count of 1",
		},
		{
			name: "error detail",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{
						Message: "",
						Field:   "foo",
						Errors:  ErrorList{fmt.Errorf("string 'a' is less than minimum of 3")},
					},
				},
			},
			exp: "Validation error count 1:\n\t- string 'a' is less than minimum of 3",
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
			exp: `["string 'a' is less than minimum of 3"]`,
		},
		{
			name: "two error",
			err: Error{
				err: &ErrorList{
					fmt.Errorf("string 'a' is less than minimum of 3"),
					fmt.Errorf("item count 2 exceeds maximum count of 1"),
				},
			},
			exp: `["string 'a' is less than minimum of 3","item count 2 exceeds maximum count of 1"]`,
		},
		{
			name: "error detail",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{
						Message: "",
						Field:   "foo",
						Errors:  ErrorList{fmt.Errorf("string 'a' is less than minimum of 3")},
					},
				},
			},
			exp: `["string 'a' is less than minimum of 3"]`,
		},
		{
			name: "message with a quote",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "maxLength", Message: `string 'a"b' is too long`},
				},
			},
			exp: `[{"schema":"#/maxLength","message":"string 'a\"b' is too long"}]`,
		},
		{
			name: "message with a backslash",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "pattern", Message: `string 'x' does not match regex pattern '^\d+$'`},
				},
			},
			exp: `[{"schema":"#/pattern","message":"string 'x' does not match regex pattern '^\\d+$'"}]`,
		},
		{
			name: "message with a newline",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "maxLength", Message: "string 'a\nb' is too long"},
				},
			},
			exp: `[{"schema":"#/maxLength","message":"string 'a\nb' is too long"}]`,
		},
		{
			name: "field with a quote",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: `a"b`, Message: "invalid type"},
				},
			},
			exp: `[{"schema":"#/a\"b","message":"invalid type"}]`,
		},
		{
			name: "plain error with a quote",
			err: Error{
				err: &ErrorList{
					fmt.Errorf(`string 'a"b' is too long`),
				},
			},
			exp: `["string 'a\"b' is too long"]`,
		},
		{
			name: "HTML characters are not escaped",
			err: Error{
				err: &ErrorList{
					&ErrorDetail{Field: "enum", Message: "value '<a>&' does not match"},
				},
			},
			exp: `[{"schema":"#/enum","message":"value '<a>&' does not match"}]`,
		},
		{
			name: "error composition without errors",
			err: Error{
				err: &ErrorComposition{Field: "anyOf", Message: "does not match any schemas"},
			},
			exp: `[{"schema":"#/anyOf","message":"does not match any schemas"}]`,
		},
		{
			name: "nested error composition",
			err: Error{
				err: &ErrorComposition{
					Field:   "anyOf",
					Message: `value 'a"b' does not match any schemas`,
					Errors: ErrorList{
						&ErrorComposition{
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
			exp: `[{"schema":"#/anyOf","message":"value 'a\"b' does not match any schemas","errors":[` +
				`{"schema":"#/anyOf/allOf","message":"does not match all schema","errors":[` +
				`{"schema":"#/anyOf/allOf/pattern","message":"does not match regex pattern '\\d'"},` +
				`"not \"a\""]}]}]`,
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

// errors which are not a validation error, e.g. a syntax error of the input
func TestMarshal_PlainError(t *testing.T) {
	require.Equal(t, `["invalid character '\\\"'"]`, Marshal(fmt.Errorf(`invalid character '\"'`)))
}

func TestError_Unwrap(t *testing.T) {
	inner := &ErrorDetail{Field: "maxLength"}

	require.Equal(t, inner, (&Error{err: inner}).Unwrap())

	var nilErr *Error
	require.NoError(t, nilErr.Unwrap())
}
