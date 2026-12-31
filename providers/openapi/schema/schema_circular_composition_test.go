package schema_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/media"
	"mokapi/providers/openapi/schema"
	"mokapi/schema/json/parser"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A schema of an OpenAPI file that leads back to itself through allOf, anyOf or oneOf applies the same schema to the
// same value again. A request body and a response must not end Mokapi because of it: the value is checked as if the
// entry that leads back were not there. The paths are the ones of a request (parser with the converted schema, as
// MediaType.parseData does, whole and partial), a response in JSON and XML (Schema.Marshal) and an XML request
// (XmlParser).
//
// Each case runs in a process of its own, because a stack overflow ends the whole test binary. The name of the test
// isn't the start of another test and the names of the cases aren't the end of one another, the child process
// finds its case by it.
func TestRequestAndResponse_CircularComposition(t *testing.T) {
	const id = "    Pet: {type: object, required: [id], properties: {id: {type: integer}}}\n"
	testcases := []struct {
		name        string
		definitions string
		// valid is a value that is valid for the schema, invalid one that is not
		valid, invalid map[string]any
	}{
		{
			name:        "allOf lists itself",
			definitions: id + "    A: {allOf: [" + schemaRef("Pet") + ", " + schemaRef("A") + "]}\n",
			valid:       map[string]any{"id": 1},
			invalid:     map[string]any{"id": "x"},
		},
		{
			name:        "allOf lists itself first and has an own property",
			definitions: id + "    A: {type: object, properties: {name: {type: string}}, allOf: [" + schemaRef("A") + ", " + schemaRef("Pet") + "]}\n",
			valid:       map[string]any{"id": 1, "name": "x"},
			invalid:     map[string]any{"id": 1, "name": 2},
		},
		{
			name: "two schemas that are each other's allOf",
			definitions: id +
				"    A: {type: object, allOf: [" + schemaRef("Pet") + ", " + schemaRef("B") + "]}\n" +
				"    B: {type: object, properties: {name: {type: string}}, allOf: [" + schemaRef("A") + "]}\n",
			valid:   map[string]any{"id": 1, "name": "x"},
			invalid: map[string]any{"id": "x", "name": "x"},
		},
		{
			name:        "anyOf lists itself",
			definitions: id + "    A: {anyOf: [" + schemaRef("A") + ", " + schemaRef("Pet") + "]}\n",
			valid:       map[string]any{"id": 1},
			invalid:     map[string]any{"id": "x"},
		},
		{
			name:        "oneOf lists itself",
			definitions: id + "    A: {oneOf: [" + schemaRef("A") + ", " + schemaRef("Pet") + "]}\n",
			valid:       map[string]any{"id": 1},
			invalid:     map[string]any{"id": "x"},
		},
		{
			name: "allOf to oneOf and back",
			definitions: id +
				"    A: {allOf: [" + schemaRef("B") + "]}\n" +
				"    B: {oneOf: [" + schemaRef("A") + ", " + schemaRef("Pet") + "]}\n",
			valid:   map[string]any{"id": 1},
			invalid: map[string]any{"id": "x"},
		},
	}

	names := map[string]bool{}
	for _, tc := range testcases {
		name := strings.ReplaceAll(tc.name, " ", "_")
		for other := range names {
			require.False(t, strings.HasSuffix(other, name) || strings.HasSuffix(name, other),
				"%q and %q: the name of one ends the other, the child process would run both", tc.name, other)
		}
		names[name] = true
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			if !dynamictest.RunInChildProcess(t) {
				return
			}
			s := parseDocument(t, circleDocument(tc.definitions, "A")).Sub

			for _, partial := range []bool{false, true} {
				p := &parser.Parser{Schema: schema.ConvertToJsonSchema(s), ValidateAdditionalProperties: true, PartialObjects: partial}
				dynamictest.RequireEnds(t, func() {
					_, err := p.Parse(tc.valid)
					require.NoError(t, err, "request, partial %v", partial)
					_, err = p.Parse(tc.invalid)
					require.Error(t, err, "request, partial %v", partial)
				})
			}

			for _, contentType := range []string{"application/json", "application/xml"} {
				dynamictest.RequireEnds(t, func() {
					b, err := s.Marshal(tc.valid, media.ParseContentType(contentType))
					require.NoError(t, err, "response %v", contentType)
					require.NotEmpty(t, b)
					_, err = s.Marshal(tc.invalid, media.ParseContentType(contentType))
					require.Error(t, err, "response %v", contentType)
				})
			}

			dynamictest.RequireEnds(t, func() {
				_, err := schema.NewXmlParser(s).Parse("<data><id>1</id></data>")
				require.NoError(t, err, "xml request")
			})
		})
	}
}
