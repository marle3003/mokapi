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

func TestError_Unwrap(t *testing.T) {
	inner := &ErrorDetail{Field: "maxLength"}

	require.Equal(t, inner, (&Error{err: inner}).Unwrap())

	var nilErr *Error
	require.NoError(t, nilErr.Unwrap())
}
