package swagger_test

import (
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/providers/openapi"
	"mokapi/providers/swagger"
	"testing"
)

func TestConfig_Parse(t *testing.T) {
	var cfg *swagger.Config
	err := cfg.Parse(
		dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo())),
		&dynamictest.Reader{})
	require.NoError(t, err)

	cfg = &swagger.Config{
		Info: openapi.Info{Name: "foo"},
	}
	c := dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
	err = cfg.Parse(c, &dynamictest.Reader{})
	require.NoError(t, err)
	require.IsType(t, &openapi.Config{}, c.Data())
	require.Equal(t, "foo", cfg.Info.Name)
}

// The definitions of a Swagger file that refer to each other are converted and parsed as far as the
// properties go.
func TestConfig_Parse_DefinitionsThatReferToEachOther(t *testing.T) {
	const data = `swagger: '2.0'
info: {title: nodes}
paths:
  /nodes:
    get:
      responses:
        200:
          description: ok
          schema: {$ref: '#/definitions/A'}
definitions:
  A: {type: object, properties: {id: {type: string}, next: {$ref: '#/definitions/B'}}}
  B: {type: object, properties: {id: {type: string}, next: {$ref: '#/definitions/A'}}}
`
	var cfg *swagger.Config
	require.NoError(t, yaml.Unmarshal([]byte(data), &cfg))
	c := dynamictest.NewConfig(cfg, dynamictest.WithInfo(dynamictest.NewConfigInfo()))

	dynamictest.RequireEnds(t, func() {
		require.NoError(t, cfg.Parse(c, &dynamictest.Reader{}))

		s := c.Data().(*openapi.Config).Paths.Lookup("/nodes").Value.Get.Responses.GetResponse(200).Content["application/json"].Schema
		for depth := 0; depth <= 6; depth++ {
			require.NotNil(t, s, "no schema at depth %v", depth)
			require.NotNil(t, s.Properties.Get("id"), "the schema at depth %v has no properties", depth)
			s = s.Properties.Get("next")
		}
	})
}
