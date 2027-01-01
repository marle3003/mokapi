package openapi_test

import (
	"mokapi/config/dynamic/dynamictest"
	"mokapi/media"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/schema/json/generator"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// A schema behind a reference decides like a schema defined in place.
func TestNegotiateContentType_RangeWithReferencedSchema(t *testing.T) {
	var cfg *openapi.Config
	err := yaml.Unmarshal([]byte(`
openapi: 3.0.3
info: { title: Test, version: 1.0.0 }
paths:
  /file:
    get:
      responses:
        '200':
          description: ok
          content:
            application/*: { schema: { $ref: '#/components/schemas/File' } }
  /pet:
    get:
      responses:
        '200':
          description: ok
          content:
            application/*: { schema: { $ref: '#/components/schemas/Pet' } }
components:
  schemas:
    File: { type: string, format: binary }
    Pet: { type: object }
`), &cfg)
	require.NoError(t, err)
	require.NoError(t, cfg.Parse(dynamictest.NewConfig(cfg), &dynamictest.Reader{}))
	response := func(path string) *openapi.Response {
		return cfg.Paths.Lookup(path).Value.Get.Responses.GetResponse(200)
	}

	ct, _, err := openapi.NegotiateContentType("*/*", response("/file"))
	require.NoError(t, err)
	require.Equal(t, "application", ct.Type)
	require.NotEqual(t, "application/json", ct.String())

	ct, _, err = openapi.NegotiateContentType("*/*", response("/pet"))
	require.NoError(t, err)
	require.Equal(t, "application/json", ct.String())
}

func TestContentTypeFromRequest(t *testing.T) {
	testcases := []struct {
		accept   string
		response *openapi.Response
		validate func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error)
	}{
		{
			accept:   "",
			response: openapitest.NewResponse(),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				// empty response should not get error
				require.Equal(t, media.Empty, ct)
				require.Nil(t, mt)
				require.Nil(t, err)
			},
		},
		{
			accept:   "text/plain",
			response: openapitest.NewResponse(),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				// empty response should not get error
				require.Equal(t, media.Empty, ct)
				require.Nil(t, mt)
				require.Nil(t, err)
			},
		},
		{
			accept:   "",
			response: openapitest.NewResponse(openapitest.WithContent("text/plain")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "text", ct.Type)
				require.Equal(t, "plain", ct.Subtype)
			},
		},
		{
			accept:   "text/plain",
			response: openapitest.NewResponse(openapitest.WithContent("text/plain")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "text", ct.Type)
				require.Equal(t, "plain", ct.Subtype)
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("text/plain")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "text", ct.Type)
				require.Equal(t, "plain", ct.Subtype)
			},
		},
		{
			accept:   "text/*",
			response: openapitest.NewResponse(openapitest.WithContent("text/plain")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "text", ct.Type)
				require.Equal(t, "plain", ct.Subtype)
			},
		},
		{
			accept:   "image/*",
			response: openapitest.NewResponse(openapitest.WithContent("text/plain")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.EqualError(t, err, "none of requests content type(s) are supported: \"image/*\"")
			},
		},
		{
			accept:   "image/*",
			response: openapitest.NewResponse(openapitest.WithContent("image/png")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "image", ct.Type)
				require.Equal(t, "png", ct.Subtype)
			},
		},
		{
			accept:   "image/png",
			response: openapitest.NewResponse(openapitest.WithContent("image/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "image/png", ct.String())
			},
		},
		{
			accept:   "image/*",
			response: openapitest.NewResponse(openapitest.WithContent("image/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "image/x-xbm", ct.String())
			},
		},
		{
			accept:   "image/*",
			response: openapitest.NewResponse(openapitest.WithContent("*/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "image/x-xbm", ct.String())
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("*/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "application/json", ct.String())
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "",
			response: openapitest.NewResponse(openapitest.WithContent("*/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "application/json", ct.String())
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "image/png",
			response: openapitest.NewResponse(openapitest.WithContent("*/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "image/png", ct.String())
			},
		},
		{
			accept:   "application/json;odata=verbose",
			response: openapitest.NewResponse(openapitest.WithContent("application/json")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "application/json", ct.String())
			},
		},
		{
			accept:   "application/json",
			response: openapitest.NewResponse(openapitest.WithContent("application/json;odata=verbose")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NotNil(t, ct)
				require.NotNil(t, mt)
				require.NoError(t, err)
				require.Equal(t, "application/json;odata=verbose", ct.String())
			},
		},
		{
			accept:   "",
			response: openapitest.NewResponse(openapitest.WithContent("application/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.NotNil(t, mt)
				require.Equal(t, "application", ct.Type)
				require.True(t, ct.IsPrecise(), ct.String())
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("application/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.NotNil(t, mt)
				require.Equal(t, "application", ct.Type)
				require.True(t, ct.IsPrecise(), ct.String())
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("font/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				// font has no known MIME type
				require.NoError(t, err)
				require.NotNil(t, mt)
				require.Equal(t, "font", ct.Type)
				require.True(t, ct.IsPrecise(), ct.String())
			},
		},
		{
			// axios
			accept:   "application/json, text/plain, */*",
			response: openapitest.NewResponse(openapitest.WithContent("application/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.NotNil(t, mt)
				require.Equal(t, "application/json", ct.String())
			},
		},
		{
			// a browser, */* is the only entry that matches
			accept:   "text/html, image/*, */*;q=0.8",
			response: openapitest.NewResponse(openapitest.WithContent("application/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.NotNil(t, mt)
				require.Equal(t, "application", ct.Type)
				require.True(t, ct.IsPrecise(), ct.String())
			},
		},
		{
			accept:   "*/*;q=0.8",
			response: openapitest.NewResponse(openapitest.WithContent("*/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.NotNil(t, mt)
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "",
			response: openapitest.NewResponse(openapitest.WithContent("application/*", openapitest.WithSchema(schematest.New("object")))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.Equal(t, "application/*", mt.ContentType.String())
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "application/*",
			response: openapitest.NewResponse(openapitest.WithContent("*/*", openapitest.WithSchema(schematest.New("object")))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.Equal(t, "*/*", mt.ContentType.String())
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("application/*")),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				// no schema, the value can be anything
				require.NoError(t, err)
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("application/*", openapitest.WithSchema(schematest.NewTypes([]string{"string", "object"})))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("application/*", openapitest.WithSchema(schematest.New("string")))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				// a string keeps the random type of the range
				require.NoError(t, err)
				require.True(t, ct.IsPrecise(), ct.String())
				require.Equal(t, "application", ct.Type)
				require.NotEqual(t, media.Default.Subtype, ct.Subtype)
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("application/*", openapitest.WithSchema(schematest.New("string", schematest.IsNullable(true))))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.NotEqual(t, media.Default.Subtype, ct.Subtype)
			},
		},
		{
			accept:   "*/*",
			response: openapitest.NewResponse(openapitest.WithContent("*/*", openapitest.WithSchema(schematest.New("string")))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				// the key */* is application/json for every schema
				require.NoError(t, err)
				require.Equal(t, media.Default.String(), ct.String())
			},
		},
		{
			accept:   "application/*",
			response: openapitest.NewResponse(openapitest.WithContent("*/*", openapitest.WithSchema(schematest.New("string")))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				require.NoError(t, err)
				require.Equal(t, "application", ct.Type)
				require.NotEqual(t, media.Default.Subtype, ct.Subtype)
			},
		},
		{
			accept:   "application/xml",
			response: openapitest.NewResponse(openapitest.WithContent("application/*", openapitest.WithSchema(schematest.New("object")))),
			validate: func(t *testing.T, ct media.ContentType, mt *openapi.MediaType, err error) {
				// a more specific Accept wins
				require.NoError(t, err)
				require.Equal(t, "application/xml", ct.String())
			},
		},
	}

	for _, testcase := range testcases {
		test := testcase
		t.Run(test.accept, func(t *testing.T) {
			media.SetFaker(11)
			generator.Seed(11)

			r := httptest.NewRequest("GET", "http://foo", nil)
			r.Header.Add("accept", test.accept)
			ct, mt, err := openapi.ContentTypeFromRequest(r, test.response)
			test.validate(t, ct, mt, err)
		})
	}
}
