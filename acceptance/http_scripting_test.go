package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	scriptedPetName = "Garfield"
	delayedPetId    = 5
)

// HttpScriptingSuite runs the spec and script of the HTTP scripting page (docs/http/scripting.md)
// unchanged and checks them with a real HTTP client, as a mock developer would.
// Every task of the script uses its own pet ID, because all tests share one Mokapi.
type HttpScriptingSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *HttpScriptingSuite) SetupSuite() {
	t := suite.T()
	httpPort := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)

	// the port is only known at runtime
	dir := t.TempDir()
	for _, file := range []string{"openapi.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("http-scripting", file))
		require.NoError(t, err)
		content = bytes.ReplaceAll(content, []byte("__HTTP__"), []byte(fmt.Sprint(httpPort)))
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	// without the script the mock answers /pet/12 with generated data
	try.WaitFor(t, func() bool {
		res, err := http.Get(suite.baseUrl + "/pet/12")
		if err != nil {
			return false
		}
		defer res.Body.Close()
		var pet map[string]any
		return json.NewDecoder(res.Body).Decode(&pet) == nil && pet["name"] == scriptedPetName
	})
}

func (suite *HttpScriptingSuite) getPet(id int, conditions ...try.ResponseCondition) {
	try.Request(suite.T(), http.MethodGet, fmt.Sprintf("%s/pet/%d", suite.baseUrl, id), nil, nil, conditions...)
}

func (suite *HttpScriptingSuite) postPet(pet string, conditions ...try.ResponseCondition) {
	try.Request(suite.T(), http.MethodPost, suite.baseUrl+"/pet",
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(pet), conditions...)
}

// asPet parses the body of a response and checks the fields the spec requires.
func asPet(t *testing.T, body string) map[string]any {
	t.Helper()
	var pet map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &pet), body)
	require.Contains(t, pet, "name")
	require.Contains(t, pet, "photoUrls")
	return pet
}

func hasPet(check func(t *testing.T, pet map[string]any)) try.ResponseCondition {
	return try.AssertBody(func(t *testing.T, body string) { check(t, asPet(t, body)) })
}

// TestSpecificResponseForOneId verifies that only pet 12 gets the scripted answer.
func (suite *HttpScriptingSuite) TestSpecificResponseForOneId() {
	suite.getPet(12, try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) {
		require.JSONEq(t, `{"id": 12, "name": "Garfield", "photoUrls": ["https://example.com/garfield.png"], "status": "available"}`, body)
	}))

	suite.getPet(13, try.HasStatusCode(http.StatusOK), hasPet(func(t *testing.T, pet map[string]any) {
		require.NotEqual(t, scriptedPetName, pet["name"])
	}))
}

// TestGeneratedResponseIsChangedPartly verifies that the script sets one field and
// leaves the rest of the generated pet.
func (suite *HttpScriptingSuite) TestGeneratedResponseIsChangedPartly() {
	suite.getPet(10, try.HasStatusCode(http.StatusOK), hasPet(func(t *testing.T, pet map[string]any) {
		require.Equal(t, "Bello", pet["name"])
	}))
}

// TestErrorStatusForSpecificRequest verifies that the script answers pet 999 with 404 and no body.
func (suite *HttpScriptingSuite) TestErrorStatusForSpecificRequest() {
	suite.getPet(999, try.HasStatusCode(http.StatusNotFound), try.HasBody(""))
}

// TestResponseIsDelayed verifies that the script holds back the response of one pet.
func (suite *HttpScriptingSuite) TestResponseIsDelayed() {
	start := time.Now()

	suite.getPet(delayedPetId, try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) { asPet(t, body) }))

	suite.GreaterOrEqual(time.Since(start), 1900*time.Millisecond, "the response must be delayed")
}

// TestStateAcrossRequests verifies that a pet created with POST is returned by the following GET.
func (suite *HttpScriptingSuite) TestStateAcrossRequests() {
	suite.getPet(42, try.HasStatusCode(http.StatusOK), hasPet(func(t *testing.T, pet map[string]any) {
		require.NotEqual(t, "Tom", pet["name"])
	}))

	const created = `{"id": 42, "name": "Tom", "photoUrls": []}`
	suite.postPet(created, try.HasStatusCode(http.StatusCreated))

	suite.getPet(42, try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) {
		require.JSONEq(t, created, body)
	}))
}

// TestMiddlewareAppliesToAllEndpoints verifies that use() sets the header on every response.
func (suite *HttpScriptingSuite) TestMiddlewareAppliesToAllEndpoints() {
	suite.getPet(13, try.HasStatusCode(http.StatusOK), try.HasHeader("Cache-Control", "no-store"))
	suite.getPet(999, try.HasStatusCode(http.StatusNotFound), try.HasHeader("Cache-Control", "no-store"))
	suite.postPet(`{"id": 43, "name": "Odie", "photoUrls": []}`,
		try.HasStatusCode(http.StatusCreated), try.HasHeader("Cache-Control", "no-store"))
}
