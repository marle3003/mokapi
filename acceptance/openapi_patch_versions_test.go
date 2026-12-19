package acceptance

import (
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

type OpenApiPatchVersionsSuite struct{ BaseSuite }

func (suite *OpenApiPatchVersionsSuite) SetupSuite() {
	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: "./openapi-patch-versions"}}
	suite.initCmd(cfg)
}

// TestOpenApiPatchVersionsAreMocked verifies that documents using the latest patch releases
// of OpenAPI 3.1 and 3.2 are accepted and served instead of being rejected as unsupported.
func (suite *OpenApiPatchVersionsSuite) TestOpenApiPatchVersionsAreMocked() {
	testdata := []struct {
		version string
		url     string
	}{
		{version: "3.1.2", url: "http://localhost:18120/hello"},
		{version: "3.2.1", url: "http://localhost:18121/hello"},
		{version: "3.2.7", url: "http://localhost:18122/hello"},
	}

	for _, tc := range testdata {
		suite.T().Run(tc.version, func(t *testing.T) {
			try.GetRequest(t, tc.url, nil,
				try.HasStatusCode(http.StatusOK),
				try.AssertBody(func(t *testing.T, body string) {
					assert.JSONEq(t, `{"message":"hello"}`, body)
				}))
		})
	}
}

// TestOpenApiUnknownMinorVersionIsNotMocked verifies that a document with a minor version
// Mokapi doesn't support is rejected, while a document with an unknown patch version is served.
func (suite *OpenApiPatchVersionsSuite) TestOpenApiUnknownMinorVersionIsNotMocked() {
	try.GetRequest(suite.T(), "http://localhost:18122/hello", nil, try.HasStatusCode(http.StatusOK))

	_, err := http.Get("http://localhost:18123/hello")
	assert.Error(suite.T(), err, "openapi 3.3.0 must not be mocked")
}
