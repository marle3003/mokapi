package dynamic

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// thing stands for what a reference needs, e.g. a schema.
type thing struct {
	Type      string `yaml:"type" json:"type"`
	MinLength *int   `yaml:"minLength" json:"minLength"`
}

func newTestContent(t *testing.T, name, text string) *content {
	t.Helper()
	return newContent("/"+name, []byte(text), false, strings.HasSuffix(name, ".json"))
}

func typeAt(t *testing.T, c *content, pointer string) string {
	t.Helper()
	node, err := c.at(pointer)
	require.NoError(t, err, pointer)
	v, err := decodeNode[*thing](c, node)
	require.NoError(t, err, pointer)
	return v.Type
}

func TestContent_At(t *testing.T) {
	yamlText := `
Pet:
  type: object
  properties:
    name:
      type: string
a/b:
  type: slash
a~b:
  type: tilde
$defs:
  Dog:
    type: dog
`
	jsonText := `{
  "Pet": {"type": "object", "properties": {"name": {"type": "string"}}},
  "a/b": {"type": "slash"},
  "a~b": {"type": "tilde"},
  "$defs": {"Dog": {"type": "dog"}}
}`

	for name, text := range map[string]string{"pets.yaml": yamlText, "pets.json": jsonText} {
		t.Run(name, func(t *testing.T) {
			c := newTestContent(t, name, text)

			require.Equal(t, "object", typeAt(t, c, "/Pet"))
			require.Equal(t, "string", typeAt(t, c, "/Pet/properties/name"))
			require.Equal(t, "slash", typeAt(t, c, "/a~1b"))
			require.Equal(t, "tilde", typeAt(t, c, "/a~0b"))
			require.Equal(t, "dog", typeAt(t, c, "/$defs/Dog"))
		})
	}
}

func TestContent_At_WholeFile(t *testing.T) {
	c := newTestContent(t, "pet.yaml", "type: object\n")

	require.Equal(t, "object", typeAt(t, c, ""))
}

func TestContent_At_Errors(t *testing.T) {
	for name, text := range map[string]string{"pets.yaml": "Pet:\n  type: object\n", "pets.json": `{"Pet": {"type": "object"}}`} {
		t.Run(name, func(t *testing.T) {
			c := newTestContent(t, name, text)

			_, err := c.at("/Cat")
			require.EqualError(t, err, "path element 'Cat' not found")

			_, err = c.at("/Pet/properties")
			require.EqualError(t, err, "path element 'properties' not found")
		})
	}
}

func TestContent_At_SyntaxError(t *testing.T) {
	c := newTestContent(t, "pets.yaml", "Pet: {\n")

	_, err := c.at("/Pet")

	require.Error(t, err)
}

func TestContent_At_AliasesAndMergeKeys(t *testing.T) {
	c := newTestContent(t, "pets.yaml", `
base: &base
  Pet:
    type: object
copy: *base
merged:
  <<: *base
  Cat:
    type: cat
list:
  <<: [*base, {Dog: {type: dog}}]
`)

	require.Equal(t, "object", typeAt(t, c, "/copy/Pet"))
	require.Equal(t, "object", typeAt(t, c, "/merged/Pet"))
	require.Equal(t, "cat", typeAt(t, c, "/merged/Cat"))
	require.Equal(t, "object", typeAt(t, c, "/list/Pet"))
	require.Equal(t, "dog", typeAt(t, c, "/list/Dog"))
}

func TestContent_Decode_Null(t *testing.T) {
	for name, text := range map[string]string{"pets.yaml": "Pet:\n", "pets.json": `{"Pet": null}`} {
		t.Run(name, func(t *testing.T) {
			c := newTestContent(t, name, text)
			node, err := c.at("/Pet")
			require.NoError(t, err)

			_, err = decodeNode[*thing](c, node)

			require.EqualError(t, err, "value is null")
		})
	}
}

func TestContent_Decode_EmptyFile(t *testing.T) {
	c := newTestContent(t, "pets.yaml", "")

	_, err := c.at("/Pet")
	require.EqualError(t, err, "path element 'Pet' not found")

	node, err := c.at("")
	require.NoError(t, err)
	_, err = decodeNode[*thing](c, node)
	require.EqualError(t, err, "value is null")
}

func TestContent_Decode_InterfaceHasNoType(t *testing.T) {
	c := newTestContent(t, "pets.yaml", "Pet:\n  type: object\n")
	node, err := c.at("/Pet")
	require.NoError(t, err)

	_, err = decodeNode[any](c, node)

	require.True(t, errors.Is(err, ErrTypeUnknown))
}

func TestContent_DuplicateNames(t *testing.T) {
	// YAML: a duplicate is an error of the file, untyped reports it when the file is loaded.
	// JSON: like the decoder of encoding/json, the last one wins.
	c := newTestContent(t, "pets.json", `{"Pet": {"type": "first"}, "Pet": {"type": "last"}}`)

	require.Equal(t, "last", typeAt(t, c, "/Pet"))
}

func TestContent_Decode_PositionIsRelativeToTheFile(t *testing.T) {
	testcases := []struct {
		name         string
		text         string
		line, column int
	}{
		{
			name: "pets.yaml",
			text: "A: 1\n\nPet:\n  type: object\n  minLength: abc\n",
			line: 5,
		},
		{
			name: "pets.json",
			text: "{\n  \"A\": 1,\n  \"Pet\": {\n    \"type\": \"object\",\n    \"minLength\": \"abc\"\n  }\n}",
			line: 5, column: 18,
		},
		{
			name: "multi-byte.json",
			text: "{\n  \"A\": 1,\n\"ä\": 1, \"Pet\": {\"minLength\": \"abc\"}}",
			line: 3, column: 31,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestContent(t, tc.name, tc.text)
			node, err := c.at("/Pet")
			require.NoError(t, err)

			_, err = decodeNode[*thing](c, node)

			var se *SourceError
			require.True(t, errors.As(err, &se), "%v", err)
			require.Equal(t, "/"+tc.name, se.Path)
			require.Equal(t, tc.line, se.Line)
			require.Equal(t, tc.column, se.Column)
		})
	}
}

func TestContent_Decode_TemplateHasNoPosition(t *testing.T) {
	c := newContent("/pets.yaml.tmpl", []byte("Pet:\n  minLength: abc\n"), true, false)
	node, err := c.at("/Pet")
	require.NoError(t, err)

	_, err = decodeNode[*thing](c, node)

	var se *SourceError
	require.True(t, errors.As(err, &se), "%v", err)
	require.Equal(t, "/pets.yaml.tmpl", se.Path)
	require.Zero(t, se.Line)
}

func TestContent_Id(t *testing.T) {
	require.Equal(t, "http://x.org/a", newTestContent(t, "a.yaml", "$id: http://x.org/a\ntype: object\n").id())
	require.Equal(t, "http://x.org/a", newTestContent(t, "a.json", `{"$id": "http://x.org/a"}`).id())
	require.Empty(t, newTestContent(t, "a.yaml", "type: object\n").id())
	require.Empty(t, newTestContent(t, "a.yaml", "$id: [1]\n").id())
}

func TestUntyped_ReportsMistakesOfTheFile(t *testing.T) {
	testcases := []struct {
		name string
		text string
	}{
		{name: "duplicate.yaml", text: "Pet: {type: string}\nPet: {type: object}\n"},
		{name: "list.yaml", text: "- a\n"},
		{name: "syntax.yaml", text: "Pet: {\n"},
		{name: "syntax.json", text: `{"Pet": `},
		{name: "list.json", text: `["a"]`},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if strings.HasSuffix(tc.name, ".json") {
				err = UnmarshalJSON([]byte(tc.text), &untyped{})
			} else {
				err = yaml.Unmarshal([]byte(tc.text), &untyped{})
			}

			require.Error(t, err)
		})
	}
}

func TestUntyped_AcceptsNames(t *testing.T) {
	require.NoError(t, yaml.Unmarshal([]byte("Pet:\n  type: object\ndescription: text\ntags: [a, b]\n"), &untyped{}))
	require.NoError(t, UnmarshalJSON([]byte(`{"Pet": {"type": "object"}, "tags": ["a"]}`), &untyped{}))
}
