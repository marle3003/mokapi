package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type FakerContextSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *FakerContextSuite) SetupSuite() {
	port := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://localhost:%d", port)
	dir := writeFixtures(suite.T(), "faker-context", map[string]int{"HTTP": port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

// TestPathIdIsOnlyEchoedIntoTheWrappedUser verifies that the path id ends up in data.id and not in
// the friends of the user.
func (suite *FakerContextSuite) TestPathIdIsOnlyEchoedIntoTheWrappedUser() {
	getJson(suite, "/wrapped/users/7000001", nil, func(t *testing.T, body string, v map[string]any) {
		data := v["data"].(map[string]any)
		require.Equal(t, float64(7000001), data["id"], body)
		for _, f := range data["friends"].([]any) {
			require.NotEqual(t, float64(7000001), f.(map[string]any)["id"], body)
		}
	})
}

// TestScriptReadsPathIdInNestedObjects verifies that a custom node still sees the path id in
// context.values inside friends[].
func (suite *FakerContextSuite) TestScriptReadsPathIdInNestedObjects() {
	suite.waitForScriptNode("ownerId")
	getJson(suite, "/owners/7000001", nil, func(t *testing.T, body string, v map[string]any) {
		friends := v["friends"].([]any)
		require.Len(t, friends, 3, body)
		for _, f := range friends {
			require.Equal(t, float64(7000001), f.(map[string]any)["ownerId"], body)
		}
	})
}

// waitForScriptNode waits until a script has added the node. Scripts are loaded asynchronously.
func (suite *FakerContextSuite) waitForScriptNode(name string) {
	suite.T().Helper()
	try.WaitFor(suite.T(), func() bool {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%v/api/faker/tree", suite.cfg.Api.Port))
		if err != nil {
			return false
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return strings.Contains(string(b), fmt.Sprintf(`"name":"%v"`, name))
	})
}

func getJson(suite *FakerContextSuite, path string, headers map[string]string, assert func(t *testing.T, body string, v map[string]any)) {
	try.GetRequest(suite.T(), suite.baseUrl+path, headers,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			var v map[string]any
			require.NoError(t, json.Unmarshal([]byte(body), &v), body)
			assert(t, body, v)
		}))
}
