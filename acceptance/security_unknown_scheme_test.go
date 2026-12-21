package acceptance

import (
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"

	"github.com/stretchr/testify/assert"
	"testing"
)

type SecurityUnknownSchemeSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *SecurityUnknownSchemeSuite) SetupSuite() {
	port := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://localhost:%d", port)
	dir := writeFixtures(suite.T(), "security-unknown-scheme", map[string]int{"HTTP": port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

// TestRequirementWithoutScheme verifies that a security requirement naming a scheme that is not
// declared in components.securitySchemes is skipped and the mocked response is served.
func (suite *SecurityUnknownSchemeSuite) TestRequirementWithoutScheme() {
	for _, path := range []string{"/global", "/operation"} {
		try.GetRequest(suite.T(), suite.baseUrl+path, nil,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(func(t *testing.T, body string) {
				assert.Equal(t, "ok", body)
			}))
	}
}
