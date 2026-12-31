package asyncapi3_test

import (
	"encoding/json"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/media"
	"mokapi/providers/asyncapi3"
	openapi "mokapi/providers/openapi/schema"
	avro "mokapi/schema/avro/schema"
	"mokapi/schema/json/schema"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestSchema_Marshal(t *testing.T) {
	testcases := []struct {
		name string
		s    *asyncapi3.SchemaRef
		json string
		yaml string
		test func(t *testing.T, json, yaml string, err error)
	}{
		{
			name: "ref",
			s: &asyncapi3.SchemaRef{
				Reference: dynamic.Reference[*asyncapi3.SchemaRef]{
					Ref: "/foo",
				},
			},
			test: func(t *testing.T, json, yaml string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"$ref":"/foo"}`, json)
				require.Equal(t, "$ref: /foo\n", yaml)
			},
		},
		{
			name: "value",
			s: &asyncapi3.SchemaRef{
				Value: &schema.Schema{Description: "foo"},
			},
			test: func(t *testing.T, json, yaml string, err error) {
				require.NoError(t, err)
				require.Equal(t, `{"description":"foo"}`, json)
				require.Equal(t, "description: foo\n", yaml)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			jb, err := json.Marshal(tc.s)
			if err != nil {
				tc.test(t, "", "", err)
			}
			yb, err := yaml.Marshal(tc.s)
			tc.test(t, string(jb), string(yb), err)
		})
	}
}

func TestSchemaRef_GetSchema_Avro(t *testing.T) {
	avroSchema := &avro.Schema{Type: []interface{}{"record"}, Name: "Order"}

	testcases := []struct {
		name     string
		ref      *asyncapi3.SchemaRef
		expected asyncapi3.Schema
	}{
		{
			name:     "avro ref",
			ref:      &asyncapi3.SchemaRef{Value: &asyncapi3.AvroRef{Schema: avroSchema}},
			expected: avroSchema,
		},
		{
			name: "avro ref in multi schema format",
			ref: &asyncapi3.SchemaRef{Value: &asyncapi3.MultiSchemaFormat{
				Schema: &asyncapi3.SchemaRef{Value: &asyncapi3.AvroRef{Schema: avroSchema}},
			}},
			expected: avroSchema,
		},
		{
			name: "multi schema format without schema",
			ref:  &asyncapi3.SchemaRef{Value: &asyncapi3.MultiSchemaFormat{}},
		},
		{
			name: "avro ref without schema",
			ref:  &asyncapi3.SchemaRef{Value: &asyncapi3.AvroRef{}},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := tc.ref.GetSchema()
			require.NoError(t, err)
			require.Equal(t, tc.expected, s)
		})
	}
}

func TestSchemaRef_Marshal_AvroRef(t *testing.T) {
	ref := &asyncapi3.SchemaRef{Value: &asyncapi3.AvroRef{Schema: &avro.Schema{Type: []interface{}{"string"}}}}

	b, err := ref.Marshal("foo", media.ParseContentType("avro/binary"))
	require.NoError(t, err)
	require.Equal(t, []byte{6, 'f', 'o', 'o'}, b)
}

type unsupportedSchema struct{}

func (unsupportedSchema) Parse(*dynamic.Config, dynamic.Reader) error { return nil }

func TestSchemaRef_JsonSchema(t *testing.T) {
	jsonString := &schema.Schema{Type: schema.Types{"string"}}

	testcases := []struct {
		name string
		ref  *asyncapi3.SchemaRef
		test func(t *testing.T, s *schema.Schema, err error)
	}{
		{
			name: "nil reference is an empty schema",
			ref:  nil,
			test: func(t *testing.T, s *schema.Schema, err error) {
				require.NoError(t, err)
				require.Equal(t, &schema.Schema{}, s)
			},
		},
		{
			name: "missing value is an empty schema",
			ref:  &asyncapi3.SchemaRef{},
			test: func(t *testing.T, s *schema.Schema, err error) {
				require.NoError(t, err)
				require.Equal(t, &schema.Schema{}, s)
			},
		},
		{
			name: "json schema is returned as is",
			ref:  &asyncapi3.SchemaRef{Value: jsonString},
			test: func(t *testing.T, s *schema.Schema, err error) {
				require.NoError(t, err)
				require.Same(t, jsonString, s)
			},
		},
		{
			name: "openapi schema is converted",
			ref: &asyncapi3.SchemaRef{Value: &asyncapi3.MultiSchemaFormat{
				Format: "application/vnd.oai.openapi;version=3.0.0",
				Schema: &asyncapi3.SchemaRef{Value: &openapi.Schema{Type: schema.Types{"string"}}},
			}},
			test: func(t *testing.T, s *schema.Schema, err error) {
				require.NoError(t, err)
				require.Equal(t, schema.Types{"string"}, s.Type)
			},
		},
		{
			name: "avro schema is converted",
			ref:  &asyncapi3.SchemaRef{Value: &asyncapi3.AvroRef{Schema: &avro.Schema{Type: []interface{}{"string"}}}},
			test: func(t *testing.T, s *schema.Schema, err error) {
				require.NoError(t, err)
				require.Equal(t, schema.Types{"string"}, s.Type)
			},
		},
		{
			name: "unsupported schema type returns error",
			ref:  &asyncapi3.SchemaRef{Value: unsupportedSchema{}},
			test: func(t *testing.T, s *schema.Schema, err error) {
				require.EqualError(t, err, "unsupported schema type: asyncapi3_test.unsupportedSchema")
				require.Nil(t, s)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := tc.ref.JsonSchema()
			tc.test(t, s, err)
		})
	}
}

func TestSchemaRef_ContentSchema(t *testing.T) {
	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(`
asyncapi: 3.0.0
info:
  title: foo
  version: '1.0'
channels:
  events:
    messages:
      event:
        payload:
          type: object
          properties:
            data:
              type: string
              contentMediaType: application/json
              contentSchema:
                $ref: '#/components/schemas/Chunk'
components:
  schemas:
    Chunk:
      type: object
      properties:
        content:
          type: string
`), &cfg))
	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))

	payload, err := cfg.Channels["events"].Value.Messages["event"].Value.Payload.JsonSchema()
	require.NoError(t, err)

	data := payload.Properties.Get("data")
	require.Equal(t, "application/json", data.ContentMediaType)
	require.Equal(t, "object", data.ContentSchema.Type.String())
	require.Equal(t, "string", data.ContentSchema.Properties.Get("content").Type.String())
}

func TestSchemaRef_Parse_ReportsAMistakeOfAReferencedSchema(t *testing.T) {
	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(`
asyncapi: 3.0.0
info:
  title: test
  version: '1'
channels:
  pets:
    messages:
      pet:
        payload:
          $ref: 'schemas.yaml#/Pet'
`), &cfg))
	// the file has no header, so its schemas are decoded from the text
	schemas := &dynamic.Config{
		Info: dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///schemas.yaml")),
		Raw:  []byte("Pet:\n  type: object\n  minLength: abc\n"),
	}
	reader := &dynamictest.Reader{Data: map[string]*dynamic.Config{"file:///schemas.yaml": schemas}}
	api := dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///api.yaml"))))

	err := cfg.Parse(api, reader)

	require.ErrorContains(t, err, "cannot unmarshal !!str `abc` into int")
	var se *dynamic.SourceError
	require.ErrorAs(t, err, &se)
	require.Equal(t, schemas.Info.Path(), se.Path)
	require.Equal(t, 3, se.Line)
}

// A schema of a file with a header that is found but fails to parse is kept together with its error.
func TestSchemaRef_Parse_KeepsTheValueOfAFailedReference(t *testing.T) {
	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(`
asyncapi: 3.0.0
info:
  title: test
  version: '1'
channels:
  pets:
    messages:
      pet:
        payload:
          $ref: '#/components/schemas/Pet'
components:
  schemas:
    Pet:
      type: object
      properties:
        owner:
          $ref: '#/components/schemas/Missing'
`), &cfg))
	api := dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file:///api.yaml"))))

	err := cfg.Parse(api, &dynamictest.Reader{})

	require.ErrorContains(t, err, "Missing")
	require.NotNil(t, cfg.Channels["pets"].Value.Messages["pet"].Value.Payload.Value)
}
