package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/stretchr/testify/require"
)

// SearchReloadSuite checks that the dashboard search follows the files on disk: what a rewritten
// file no longer defines and what a deleted file defined is not found anymore. Every scenario has
// its own service, so they do not influence each other.
type SearchReloadSuite struct {
	BaseSuite
	dir      string
	httpPort int
}

func (suite *SearchReloadSuite) SetupSuite() {
	suite.httpPort = try.GetFreePort()
	suite.dir = suite.T().TempDir()
	suite.writeSpec("rewritten.yml", "Rewritten Service", "/alpha", "/bravo")
	suite.writeSpec("deleted.yml", "Deleted Service", "/gamma")

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Api.Search.InMemory = true
	cfg.Providers.File.Directories = []static.FileConfig{{Path: suite.dir}}
	suite.initCmd(cfg)
}

// writeSpec writes an OpenAPI file with a path for each name in paths.
func (suite *SearchReloadSuite) writeSpec(file, title string, paths ...string) {
	spec := fmt.Sprintf("openapi: 3.0.0\ninfo:\n  title: %s\n  version: 1.0.0\nservers:\n  - url: http://127.0.0.1:%d\npaths:\n", title, suite.httpPort)
	for _, p := range paths {
		spec += fmt.Sprintf("  %s:\n    get:\n      responses:\n        '200':\n          description: ok\n", p)
	}
	suite.Require().NoError(os.WriteFile(filepath.Join(suite.dir, file), []byte(spec), 0o600))
}

// searchTotal is the number of results the dashboard search API returns for text.
func (suite *SearchReloadSuite) searchTotal(text string) int {
	u := fmt.Sprintf("http://127.0.0.1:%d/api/search/query?q=%s", suite.cfg.Api.Port, url.QueryEscape(text))
	res, err := http.Get(u)
	suite.Require().NoError(err)
	defer res.Body.Close()
	suite.Require().Equal(http.StatusOK, res.StatusCode)
	body, err := io.ReadAll(res.Body)
	suite.Require().NoError(err)

	var result struct {
		Total int `json:"total"`
	}
	suite.Require().NoError(json.Unmarshal(body, &result))
	return result.Total
}

func (suite *SearchReloadSuite) waitUntilFound(text string) {
	suite.T().Helper()
	try.WaitFor(suite.T(), func() bool { return suite.searchTotal(text) > 0 })
}

// TestPathRemovedFromFileIsNotFound rewrites a file without one of its paths. The remaining path is
// still found, the removed one is not. The new path "reloaded" shows that the reload reached the
// search.
func (suite *SearchReloadSuite) TestPathRemovedFromFileIsNotFound() {
	suite.waitUntilFound("alpha")
	suite.waitUntilFound("bravo")

	suite.writeSpec("rewritten.yml", "Rewritten Service", "/alpha", "/reloaded")
	suite.waitUntilFound("reloaded")

	require.Greater(suite.T(), suite.searchTotal("alpha"), 0)
	require.Equal(suite.T(), 0, suite.searchTotal("bravo"), "search still finds the removed path")
}

// TestDeletedFileIsNotFound deletes the file of a service. Neither the service, its paths nor the
// file itself are found afterwards.
func (suite *SearchReloadSuite) TestDeletedFileIsNotFound() {
	suite.waitUntilFound("gamma")

	suite.Require().NoError(os.Remove(filepath.Join(suite.dir, "deleted.yml")))
	// the service is gone from the runtime as soon as the delete event is processed
	try.WaitFor(suite.T(), func() bool { return suite.cmd.App.Http.Get("Deleted Service") == nil })
	suite.writeSpec("marker.yml", "Marker Service", "/marker")
	suite.waitUntilFound("marker")

	require.Equal(suite.T(), 0, suite.searchTotal("gamma"), "search still finds the deleted file")
}
