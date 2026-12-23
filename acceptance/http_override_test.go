package acceptance

import (
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	overrideDelay = 500 * time.Millisecond
	// scriptedStatus is the status of the 404 handler of the user's script
	scriptedStatus = http.StatusNotFound
)

// HttpOverrideSuite compares the override of the dashboard with its script from "Show as script".
// GET /toys/{toyId} gets the override through the dashboard REST API. GET /pets/{petId} runs the
// script override-getPetById.js, exactly the file the dashboard generates for that override
// (503 after 500 ms, see webui/src/composables/http-override.test.ts). Both operations have the same
// responses and the same handler of the user's script.
type HttpOverrideSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *HttpOverrideSuite) SetupSuite() {
	t := suite.T()
	httpPort := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	dir := writeFixtures(t, "http-override", map[string]int{"HTTP": httpPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	// the scripts are loaded when the generated one answers 503
	try.GetRequest(t, suite.baseUrl+"/pets/1", nil, try.HasStatusCode(http.StatusServiceUnavailable))
}

// overrideToys sets the override of the dashboard on GET /toys/{toyId}, equal to the script, and returns
// the function that removes it.
func (suite *HttpOverrideSuite) overrideToys() (remove func()) {
	t := suite.T()
	overrideUrl := fmt.Sprintf("http://127.0.0.1:%d/api/services/http/Petstore/override?%s", suite.cfg.Api.Port,
		url.Values{"method": {"get"}, "path": {"/toys/{toyId}"}}.Encode())
	try.Request(t, http.MethodPut, overrideUrl, map[string]string{"Content-Type": "application/json"},
		strings.NewReader(fmt.Sprintf(`{"statusCode":503,"delay":%d}`, overrideDelay.Milliseconds())),
		try.HasStatusCode(http.StatusOK))
	return func() {
		try.Request(t, http.MethodDelete, overrideUrl, nil, nil, try.HasStatusCode(http.StatusNoContent))
	}
}

// get returns the status, the headers and the body of the response and how long it took.
func (suite *HttpOverrideSuite) get(path string) (status int, header http.Header, body string, elapsed time.Duration) {
	t := suite.T()
	start := time.Now()
	res, err := http.Get(suite.baseUrl + path)
	require.NoError(t, err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res.StatusCode, res.Header, string(b), time.Since(start)
}

// TestGeneratedScriptBehavesLikeOverride verifies that the script of "Show as script" answers
// like the override does: same status, same response of the spec, same delay.
func (suite *HttpOverrideSuite) TestGeneratedScriptBehavesLikeOverride() {
	t := suite.T()
	status, _, _, _ := suite.get("/toys/1")
	require.Equal(t, scriptedStatus, status, "the user's script answers 404 without an override")
	defer suite.overrideToys()()

	toyStatus, toyHeader, toyBody, toyElapsed := suite.get("/toys/1")
	petStatus, petHeader, petBody, petElapsed := suite.get("/pets/1")

	require.Equal(t, http.StatusServiceUnavailable, toyStatus)
	require.Equal(t, toyStatus, petStatus)
	require.Equal(t, toyBody, petBody)
	require.JSONEq(t, `{"message":"Service unavailable"}`, petBody)
	require.Equal(t, "120", petHeader.Get("Retry-After"))
	require.Equal(t, toyHeader.Get("Retry-After"), petHeader.Get("Retry-After"))
	require.Equal(t, toyHeader.Get("Content-Type"), petHeader.Get("Content-Type"))
	require.GreaterOrEqual(t, toyElapsed, overrideDelay)
	require.GreaterOrEqual(t, petElapsed, overrideDelay)
}

// TestOnlyOverrideIgnoresStopPropagation documents the one difference: a handler of the user's
// script that calls stopPropagation() stops the generated script but not the override.
func (suite *HttpOverrideSuite) TestOnlyOverrideIgnoresStopPropagation() {
	t := suite.T()
	defer suite.overrideToys()()

	toyStatus, _, _, _ := suite.get("/toys/7")
	petStatus, _, _, petElapsed := suite.get("/pets/7")

	require.Equal(t, http.StatusServiceUnavailable, toyStatus, "the override applies after stopPropagation()")
	require.Equal(t, scriptedStatus, petStatus, "the script is stopped by stopPropagation()")
	require.Less(t, petElapsed, overrideDelay)
}
