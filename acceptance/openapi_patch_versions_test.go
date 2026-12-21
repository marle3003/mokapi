package acceptance

import (
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// OpenApiPatchVersionsSuite serves one fixture per OpenAPI version, each on its own port (baseUrls by version).
type OpenApiPatchVersionsSuite struct {
	BaseSuite
	baseUrls map[string]string
}

func (suite *OpenApiPatchVersionsSuite) SetupSuite() {
	ports := map[string]int{}
	suite.baseUrls = map[string]string{}
	for _, version := range []string{"3.1.2", "3.2.1", "3.2.7", "3.3.0"} {
		port := try.GetFreePort()
		ports["PORT_"+strings.ReplaceAll(version, ".", "_")] = port
		suite.baseUrls[version] = fmt.Sprintf("http://localhost:%d", port)
	}
	dir := writeFixtures(suite.T(), "openapi-patch-versions", ports)

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

// TestOpenApiPatchVersionsAreMocked verifies that documents using the latest patch releases
// of OpenAPI 3.1 and 3.2 are accepted and served instead of being rejected as unsupported.
func (suite *OpenApiPatchVersionsSuite) TestOpenApiPatchVersionsAreMocked() {
	for _, version := range []string{"3.1.2", "3.2.1", "3.2.7"} {
		suite.T().Run(version, func(t *testing.T) {
			try.GetRequest(t, suite.baseUrls[version]+"/hello", nil,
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
	try.GetRequest(suite.T(), suite.baseUrls["3.2.7"]+"/hello", nil, try.HasStatusCode(http.StatusOK))

	_, err := http.Get(suite.baseUrls["3.3.0"] + "/hello")
	assert.Error(suite.T(), err, "openapi 3.3.0 must not be mocked")
}
