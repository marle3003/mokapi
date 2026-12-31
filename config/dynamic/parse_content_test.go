package dynamic

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// headed is a type that a file declares with x-content-test: 1
type headed struct {
	Header string `yaml:"x-content-test" json:"x-content-test"`
}

func parseContentOf(t *testing.T, name, raw string) *Config {
	t.Helper()
	Register("x-content-test", AnyVersion, &headed{})
	c := &Config{Info: ConfigInfo{Url: &url.URL{Path: "/" + name}}, Raw: []byte(raw)}
	require.NoError(t, ParseAs(c, &untyped{}, &EmptyReader{}))
	return c
}

func TestParse_Content(t *testing.T) {
	testcases := []struct {
		name       string
		file, raw  string
		hasContent bool
	}{
		{name: "YAML without header", file: "pets.yaml", raw: "Pet:\n  type: object\n", hasContent: true},
		{name: "JSON without header", file: "pets.json", raw: `{"Pet": {"type": "object"}}`, hasContent: true},
		{name: "YAML without extension", file: "pets", raw: "Pet:\n  type: object\n", hasContent: true},
		{name: "JSON without extension", file: "pets", raw: `{"Pet": {"type": "object"}}`, hasContent: true},
		{name: "YAML with header", file: "pets.yaml", raw: "x-content-test: \"1\"\n"},
		{name: "JSON with header", file: "pets.json", raw: `{"x-content-test": "1"}`},
		{name: "header after other keys", file: "pets.json", raw: `{"Pet": {}, "x-content-test": "1"}`},
		{name: "script", file: "script.js", raw: "export default () => {}"},
		{name: "text", file: "pets.txt", raw: "hello world"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			c := parseContentOf(t, tc.file, tc.raw)

			if tc.hasContent {
				require.NotNil(t, c.content())
			} else {
				require.Nil(t, c.content())
			}
		})
	}
}

func TestParse_Content_IsTheTextOfTheFile(t *testing.T) {
	c := parseContentOf(t, "pets.yaml", "Pet:\n  type: object\n")

	node, err := c.content().at("/Pet/type")

	require.NoError(t, err)
	var typ string
	require.NoError(t, node.decode(&typ))
	require.Equal(t, "object", typ)
}

func TestParse_Content_OfTemplateIsTheRenderedText(t *testing.T) {
	c := parseContentOf(t, "pets.yaml.tmpl", "{{ \"Pet\" }}:\n  type: object\n")

	require.True(t, c.content().isTemplate)
	_, err := c.content().at("/Pet")
	require.NoError(t, err)
}

func TestParse_Content_FailedParseKeepsThatOfTheLastGoodVersion(t *testing.T) {
	c := parseContentOf(t, "pets.yaml", "Pet:\n  type: object\n")
	data, text := c.Data(), c.content()

	c.Raw = []byte("Pet: {\n")
	require.Error(t, ParseAs(c, &untyped{}, &EmptyReader{}))

	require.Same(t, data, c.Data())
	require.Same(t, text, c.content())
}

func TestParse_Content_ChangesWithTheVersion(t *testing.T) {
	c := parseContentOf(t, "pets.yaml", "Pet:\n  type: object\n")
	text := c.content()

	c.Raw = []byte("Pet:\n  type: string\n")
	require.NoError(t, ParseAs(c, &untyped{}, &EmptyReader{}))

	require.NotSame(t, text, c.content())
	node, err := c.content().at("/Pet/type")
	require.NoError(t, err)
	var typ string
	require.NoError(t, node.decode(&typ))
	require.Equal(t, "string", typ)
}

func TestParse_Content_StaysWhenAHookReplacesTheData(t *testing.T) {
	c := parseContentOf(t, "pets.yaml", "Pet:\n  type: object\n")
	text := c.content()

	c.SetData(&headed{})

	require.Same(t, text, c.content())
}

func TestParse_Content_IsPassedToTheViewOfAParse(t *testing.T) {
	c := parseContentOf(t, "pets.yaml", "Pet:\n  type: object\n")

	view := c.viewOf(c.Data(), c.content(), nil)

	require.Same(t, c.content(), view.content())
}
