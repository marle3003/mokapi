package schema_test

import (
	"mokapi/schema/json/schema"
	"mokapi/schema/json/schema/schematest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSchema_IsJsonContent(t *testing.T) {
	content := schematest.New("object")

	testcases := []struct {
		name string
		s    *schema.Schema
		exp  bool
	}{
		{name: "nil", s: nil, exp: false},
		{name: "json", s: schematest.New("string", schematest.WithContentMediaType("application/json"), schematest.WithContentSchema(content)), exp: true},
		{name: "json with parameter", s: schematest.New("string", schematest.WithContentMediaType("application/json; charset=utf-8"), schematest.WithContentSchema(content)), exp: true},
		{name: "+json media type", s: schematest.New("string", schematest.WithContentMediaType("application/vnd.api+json"), schematest.WithContentSchema(content)), exp: true},
		{name: "no contentSchema", s: schematest.New("string", schematest.WithContentMediaType("application/json")), exp: false},
		{name: "no media type", s: schematest.New("string", schematest.WithContentSchema(content)), exp: false},
		{name: "other media type", s: schematest.New("string", schematest.WithContentMediaType("text/plain"), schematest.WithContentSchema(content)), exp: false},
		{name: "content encoding", s: schematest.New("string", schematest.WithContentMediaType("application/json"), schematest.WithContentEncoding("base64"), schematest.WithContentSchema(content)), exp: false},
		{name: "not a string", s: schematest.New("object", schematest.WithContentMediaType("application/json"), schematest.WithContentSchema(content)), exp: false},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.exp, tc.s.IsJsonContent())
		})
	}
}
