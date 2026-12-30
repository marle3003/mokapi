package asyncapi3_test

import (
	"encoding/json"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/asyncapi3"
	jsonSchema "mokapi/schema/json/schema"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestMessage_UnmarshalJSON(t *testing.T) {
	testcases := []struct {
		name string
		data string
		test func(t *testing.T, cfg *asyncapi3.Message, err error)
	}{
		{
			name: "payload OpenAPI ref",
			data: `{ "payload": { "schemaFormat": "application/vnd.oai.openapi;version=3.0.0", "schema": { "$ref": "foo.json#foo" } }}`,
			test: func(t *testing.T, cfg *asyncapi3.Message, err error) {
				require.NoError(t, err)
				msf := cfg.Payload.Value.(*asyncapi3.MultiSchemaFormat)
				require.Equal(t, "application/vnd.oai.openapi;version=3.0.0", msf.Format)
				require.Equal(t, "foo.json#foo", msf.Schema.Ref)
			},
		},
		{
			name: "payload schema",
			data: `{ "payload": { "type": "string" }}`,
			test: func(t *testing.T, cfg *asyncapi3.Message, err error) {
				require.NoError(t, err)
				require.Equal(t, "string", cfg.Payload.Value.(*jsonSchema.Schema).Type.String())
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			var msg *asyncapi3.Message
			err := json.Unmarshal([]byte(tc.data), &msg)
			tc.test(t, msg, err)
		})
	}
}

func TestMessage_UnmarshalYAML(t *testing.T) {
	testcases := []struct {
		name string
		data string
		test func(t *testing.T, cfg *asyncapi3.Message, err error)
	}{
		{
			name: "payload OpenAPI ref",
			data: `
payload:
  schemaFormat: application/vnd.oai.openapi;version=3.0.0
  schema:
    $ref: 'foo.json#foo'
`,
			test: func(t *testing.T, cfg *asyncapi3.Message, err error) {
				require.NoError(t, err)
				msf := cfg.Payload.Value.(*asyncapi3.MultiSchemaFormat)
				require.Equal(t, "application/vnd.oai.openapi;version=3.0.0", msf.Format)
				require.NotNil(t, msf.Schema)
				require.Equal(t, "foo.json#foo", msf.Schema.Ref)
			},
		},
		{
			name: "payload schema",
			data: `
payload:
  type: string
`,
			test: func(t *testing.T, cfg *asyncapi3.Message, err error) {
				require.NoError(t, err)
				require.Equal(t, "string", cfg.Payload.Value.(*jsonSchema.Schema).Type.String())
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var msg *asyncapi3.Message
			err := yaml.Unmarshal([]byte(tc.data), &msg)
			tc.test(t, msg, err)
		})
	}
}

func TestMessage_Parse(t *testing.T) {
	testcases := []struct {
		name string
		cfg  *asyncapi3.Config
		test func(t *testing.T, cfg *asyncapi3.Config, err error)
	}{
		{
			name: "no content type set",
			cfg: &asyncapi3.Config{
				Operations: map[string]*asyncapi3.OperationRef{
					"foo": {Value: &asyncapi3.Operation{
						Messages: []*asyncapi3.MessageRef{
							{Value: &asyncapi3.Message{}},
						},
					}},
				},
			},
			test: func(t *testing.T, cfg *asyncapi3.Config, err error) {
				require.NoError(t, err)
				op := cfg.Operations["foo"]
				require.NotNil(t, op)
				require.Len(t, op.Value.Messages, 1)
				require.Equal(t, "application/json", op.Value.Messages[0].Value.ContentType)
			},
		},
		{
			name: "use defaultContentType",
			cfg: &asyncapi3.Config{
				DefaultContentType: "avro/binary",
				Operations: map[string]*asyncapi3.OperationRef{
					"foo": {Value: &asyncapi3.Operation{
						Messages: []*asyncapi3.MessageRef{
							{Value: &asyncapi3.Message{}},
						},
					}},
				},
			},
			test: func(t *testing.T, cfg *asyncapi3.Config, err error) {
				require.NoError(t, err)
				op := cfg.Operations["foo"]
				require.NotNil(t, op)
				require.Len(t, op.Value.Messages, 1)
				require.Equal(t, "avro/binary", op.Value.Messages[0].Value.ContentType)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := tc.cfg.Parse(dynamictest.NewConfig(tc.cfg), &dynamictest.Reader{})
			tc.test(t, tc.cfg, err)
		})
	}
}

func TestMessage_Marshal(t *testing.T) {
	testcases := []struct {
		name string
		s    *asyncapi3.MessageRef
		json string
		yaml string
		test func(t *testing.T, json, yaml string, err error)
	}{
		{
			name: "ref",
			s: &asyncapi3.MessageRef{
				Reference: dynamic.Reference[*asyncapi3.MessageRef]{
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
			s: &asyncapi3.MessageRef{
				Value: &asyncapi3.Message{
					Description: "foo",
				},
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

func TestMessageTrait_Marshal(t *testing.T) {
	testcases := []struct {
		name string
		s    *asyncapi3.MessageTraitRef
		json string
		yaml string
		test func(t *testing.T, json, yaml string, err error)
	}{
		{
			name: "ref",
			s: &asyncapi3.MessageTraitRef{
				Reference: dynamic.Reference[*asyncapi3.MessageTraitRef]{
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
			s: &asyncapi3.MessageTraitRef{
				Value: &asyncapi3.MessageTrait{
					Description: "foo",
				},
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

// schemasThatReferToEachOther is an AsyncAPI document whose message has a schema that leads to another schema
// and back.
const schemasThatReferToEachOther = `
asyncapi: 3.0.0
info: {title: nodes, version: '1'}
channels:
  nodes:
    address: nodes
    messages:
      node:
        payload: {$ref: '#/components/schemas/A'}
components:
  schemas:
    A: {type: object, properties: {id: {type: integer}, next: {$ref: '#/components/schemas/B'}}}
    B: {type: object, properties: {id: {type: integer}, next: {$ref: '#/components/schemas/A'}}}
`

func parseSchemasThatReferToEachOther(t *testing.T) *asyncapi3.Config {
	t.Helper()
	var cfg *asyncapi3.Config
	require.NoError(t, yaml.Unmarshal([]byte(schemasThatReferToEachOther), &cfg))
	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo())), &dynamictest.Reader{}))
	return cfg
}

// Schemas that refer to each other in a circle are complete at every depth, so a wrong value deep inside a
// message is found as well as one at the first level.
func TestMessage_ValidatePayloadOfSchemasThatReferToEachOther(t *testing.T) {
	msg := parseSchemasThatReferToEachOther(t).Channels["nodes"].Value.Messages["node"].Value

	// node returns the chain of nodes with the given ids, the first one is the outermost
	node := func(ids ...any) map[string]any {
		var n map[string]any
		for i := len(ids) - 1; i >= 0; i-- {
			next := n
			n = map[string]any{"id": ids[i]}
			if next != nil {
				n["next"] = next
			}
		}
		return n
	}

	require.NoError(t, msg.ValidatePayload(node(0, 1, 2, 3, 4, 5, 6)))
	for depth := 0; depth <= 5; depth++ {
		ids := []any{0, 1, 2, 3, 4, 5, 6}
		ids[depth] = "wrong"
		require.Error(t, msg.ValidatePayload(node(ids...)), "wrong id at depth %v", depth)
	}
}

// The configuration of an AsyncAPI file with schemas that refer to each other is merged with the one of
// another file of the same API, and exported for Bruno.
func TestConfig_SchemasThatReferToEachOtherAreWalked(t *testing.T) {
	cfg := parseSchemasThatReferToEachOther(t)

	t.Run("merge into an empty configuration", func(t *testing.T) {
		dynamictest.RequireEnds(t, func() {
			merged := &asyncapi3.Config{}
			merged.Patch(cfg)

			next := merged.Components.Schemas["A"].Value.(*jsonSchema.Schema).Properties.Get("next")
			require.NotNil(t, next.Properties.Get("next").Properties.Get("next").Properties.Get("id"))
		})
	})

	t.Run("merge with a file of the same API", func(t *testing.T) {
		dynamictest.RequireEnds(t, func() {
			merged := &asyncapi3.Config{}
			merged.Patch(cfg)
			merged.Patch(parseSchemasThatReferToEachOther(t))

			require.Contains(t, merged.Components.Schemas, "B")
		})
	})

	t.Run("export for Bruno", func(t *testing.T) {
		dynamictest.RequireEnds(t, func() {
			_, err := cfg.ExportBruno(asyncapi3.BrunoExportOptions{BaseUrl: "localhost"})

			require.NoError(t, err)
		})
	})
}
