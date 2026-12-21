package acceptance

import (
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

type RequestUrlSuite struct {
	BaseSuite
	httpsUrl, httpUrl string
}

func (suite *RequestUrlSuite) SetupSuite() {
	httpsPort, httpPort := try.GetFreePort(), try.GetFreePort()
	suite.httpsUrl = fmt.Sprintf("https://localhost:%d", httpsPort)
	suite.httpUrl = fmt.Sprintf("http://localhost:%d", httpPort)
	dir := writeFixtures(suite.T(), "request-url",
		map[string]int{"HTTPS": httpsPort, "HTTP": httpPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

// TestScheme verifies that request.url in an event handler reflects the protocol
// the client used: https for a TLS server, http for a plain one.
func (suite *RequestUrlSuite) TestScheme() {
	waitForScript(suite.T(), suite.httpUrl)

	try.GetRequest(suite.T(), suite.httpsUrl+"/url", nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			assert.JSONEq(t, `{"scheme":"https","url":"https://localhost/url"}`, body)
		}))

	try.GetRequest(suite.T(), suite.httpUrl+"/url", nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			assert.JSONEq(t, `{"scheme":"http","url":"http://localhost/url"}`, body)
		}))
}
