package events_test

import (
	"encoding/json"
	"fmt"
	"mokapi/runtime/events"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewValidation(t *testing.T) {
	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "no error",
			test: func(t *testing.T) {
				require.Equal(t, events.Validation{}, events.NewValidation())
			},
		},
		{
			name: "every violation has the location of its error",
			test: func(t *testing.T) {
				v := events.NewValidation(
					events.LocatedError{Location: "request.query.limit", Err: invalid(t, `{"type": "integer"}`, `"a"`)},
					events.LocatedError{Location: "request.body", Err: fmt.Errorf("invalid json format")},
				)
				requireJSON(t, `{"validationErrors": [
					{"location": "request.query.limit", "path": "", "keyword": "type", "message": "invalid type, expected integer but got string"},
					{"location": "request.body", "message": "invalid json format"}
				]}`, v)
			},
		},
		{
			name: "20 violations are not cut",
			test: func(t *testing.T) {
				v := events.NewValidation(events.LocatedError{Err: invalidItems(t, 20)})

				require.Len(t, v.ValidationErrors, 20)
				require.Equal(t, 0, v.ValidationErrorCount)
			},
		},
		{
			name: "21 violations are cut to 20",
			test: func(t *testing.T) {
				v := events.NewValidation(events.LocatedError{Err: invalidItems(t, 21)})

				require.Len(t, v.ValidationErrors, 20)
				require.Equal(t, 21, v.ValidationErrorCount)
				require.Equal(t, "/19", *v.ValidationErrors[19].Path)
			},
		},
		{
			name: "the limit applies to all locations together",
			test: func(t *testing.T) {
				v := events.NewValidation(
					events.LocatedError{Location: "request.query.a", Err: invalidItems(t, 19)},
					events.LocatedError{Location: "request.query.b", Err: invalidItems(t, 3)},
				)

				require.Len(t, v.ValidationErrors, 20)
				require.Equal(t, 22, v.ValidationErrorCount)
				require.Equal(t, "request.query.b", v.ValidationErrors[19].Location)
			},
		},
		{
			name: "nested reasons are cut and the violation has their number",
			test: func(t *testing.T) {
				err := invalid(t, `{"allOf": [{"items": {"type": "string"}}]}`, items(21))

				v := events.NewValidation(events.LocatedError{Location: "request.body", Err: err})

				require.Equal(t, 0, v.ValidationErrorCount)
				require.Len(t, v.ValidationErrors, 1)
				require.Len(t, v.ValidationErrors[0].Errors, 20)
				require.Equal(t, 21, v.ValidationErrors[0].ErrorCount)
				require.Empty(t, v.ValidationErrors[0].Errors[0].Location)
			},
		},
		{
			name: "nested reasons that are not cut have no number",
			test: func(t *testing.T) {
				v := events.NewValidation(events.LocatedError{Err: invalid(t, `{"allOf": [{"type": "string"}]}`, `1`)})

				require.Len(t, v.ValidationErrors[0].Errors, 1)
				require.Equal(t, 0, v.ValidationErrors[0].ErrorCount)
			},
		},
		{
			name: "size counts the strings of all levels",
			test: func(t *testing.T) {
				path := "/a" // 2
				v := events.Validation{ValidationErrors: []events.ValidationError{{
					Location: "request.body", // 12
					Path:     &path,
					Keyword:  "allOf",                                                     // 5
					Message:  "no",                                                        // 2
					Errors:   []events.ValidationError{{Keyword: "type", Message: "bad"}}, // 4+3
				}, {Message: "x"}}}

				require.Equal(t, 12+2+5+2+4+3+1, v.ValidationSize())
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.test(t)
		})
	}
}

func invalid(t *testing.T, definition, value string) error {
	var s *schema.Schema
	require.NoError(t, json.Unmarshal([]byte(definition), &s))
	var data any
	require.NoError(t, json.Unmarshal([]byte(value), &data))

	_, err := (&parser.Parser{}).ParseWith(data, s)
	require.Error(t, err)
	return err
}

// invalidItems is an error with n violations.
func invalidItems(t *testing.T, n int) error {
	return invalid(t, `{"items": {"type": "string"}}`, items(n))
}

func items(n int) string {
	b, _ := json.Marshal(make([]int, n))
	return string(b)
}

func requireJSON(t *testing.T, expected string, v any) {
	b, err := json.Marshal(v)
	require.NoError(t, err)
	require.JSONEq(t, expected, string(b))
}
