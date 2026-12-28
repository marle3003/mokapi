package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
)

// ConfigErrorsSuite checks what a mock developer sees in the dashboard REST API when files can't be
// loaded. Every scenario has its own files, so they do not influence each other.
type ConfigErrorsSuite struct {
	BaseSuite
	dir      string
	httpPort int
}

// configEntry is a file as listed by GET /api/configs.
type configEntry struct {
	Id    string    `json:"id"`
	Url   string    `json:"url"`
	Time  time.Time `json:"time"`
	Error *struct {
		Message     string    `json:"message"`
		Line        int       `json:"line"`
		ActiveSince time.Time `json:"activeSince"`
	} `json:"error"`
}

func (suite *ConfigErrorsSuite) SetupSuite() {
	suite.httpPort = try.GetFreePort()
	suite.dir = writeFixtures(suite.T(), "./config_errors", map[string]int{"HTTP": suite.httpPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: suite.dir}}
	suite.initCmd(cfg)
}

func (suite *ConfigErrorsSuite) apiUrl(path string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/api/configs%s", suite.cfg.Api.Port, path)
}

func (suite *ConfigErrorsSuite) serviceUrl(path string) string {
	return fmt.Sprintf("http://127.0.0.1:%d%s", suite.httpPort, path)
}

// findConfig returns the listed file with the given name, nil if it is not listed.
func (suite *ConfigErrorsSuite) findConfig(file string) *configEntry {
	res, err := http.Get(suite.apiUrl(""))
	if err != nil {
		return nil
	}
	defer res.Body.Close()

	var list []configEntry
	if err = json.NewDecoder(res.Body).Decode(&list); err != nil {
		return nil
	}
	for _, c := range list {
		if strings.HasSuffix(c.Url, "/"+file) {
			return &c
		}
	}
	return nil
}

// waitForConfig waits until file is listed and fulfills ready.
func (suite *ConfigErrorsSuite) waitForConfig(file string, ready func(c *configEntry) bool) *configEntry {
	suite.T().Helper()
	var found *configEntry
	try.WaitFor(suite.T(), func() bool {
		found = suite.findConfig(file)
		return found != nil && ready(found)
	})
	return found
}

func (suite *ConfigErrorsSuite) waitForError(file string) *configEntry {
	suite.T().Helper()
	return suite.waitForConfig(file, func(c *configEntry) bool { return c.Error != nil })
}

func (suite *ConfigErrorsSuite) waitForBody(path, body string) {
	suite.T().Helper()
	try.WaitFor(suite.T(), func() bool {
		res, err := http.Get(suite.serviceUrl(path))
		if err != nil {
			return false
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b) == body
	})
}

func (suite *ConfigErrorsSuite) readFile(file string) string {
	b, err := os.ReadFile(filepath.Join(suite.dir, file))
	suite.Require().NoError(err)
	return string(b)
}

func (suite *ConfigErrorsSuite) writeFile(file, content string) {
	suite.Require().NoError(os.WriteFile(filepath.Join(suite.dir, file), []byte(content), 0o600))
}

func (suite *ConfigErrorsSuite) TestSpecificationBrokenAtStartIsListedWithError() {
	t := suite.T()
	c := suite.waitForError("broken-at-start.yaml")

	require.NotEmpty(t, c.Error.Message)
	require.Positive(t, c.Error.Line)
	require.Zero(t, c.Error.ActiveSince, "there is no version in use")
	try.GetRequest(t, suite.apiUrl("/"+c.Id+"/data"), nil,
		try.HasStatusCode(http.StatusOK),
		try.BodyContains("title: Broken At Start"),
	)
}

func (suite *ConfigErrorsSuite) TestServiceKeepsOldVersionOfBrokenSpecification() {
	t := suite.T()
	suite.waitForBody("/orders/a", "a")
	suite.waitForBody("/orders/b", "b")
	before := suite.waitForConfig("orders-a.yaml", func(*configEntry) bool { return true })
	require.Nil(t, before.Error)

	suite.writeFile("orders-a.yaml", suite.readFile("orders-a.yaml")+"  /broken: [\n")

	c := suite.waitForError("orders-a.yaml")
	require.NotEmpty(t, c.Error.Message)
	require.Positive(t, c.Error.Line)
	require.True(t, before.Time.Equal(c.Error.ActiveSince), "active since %v, expected %v", c.Error.ActiveSince, before.Time)
	suite.waitForBody("/orders/a", "a")

	suite.writeFile("orders-b.yaml", strings.ReplaceAll(suite.readFile("orders-b.yaml"), "const: b", "const: changed"))

	suite.waitForBody("/orders/b", "changed")
	suite.waitForBody("/orders/a", "a")
}

func (suite *ConfigErrorsSuite) TestFailedScriptIsListedAndKeepsItsHandlers() {
	t := suite.T()
	c := suite.waitForError("failing-script.js")

	require.Contains(t, c.Error.Message, "setup failed")
	require.Zero(t, c.Error.ActiveSince, "a script has no old version")
	suite.waitForBody("/script/a", "from script")
}

func (suite *ConfigErrorsSuite) TestOnlyUsedFilesAreListed() {
	t := suite.T()
	// the last file of the folder is listed, so the others have been read
	suite.waitForConfig("zz-last-api.yaml", func(*configEntry) bool { return true })

	require.Nil(t, suite.findConfig("README.md"))
	require.Nil(t, suite.findConfig("tsconfig.json"))
}

func (suite *ConfigErrorsSuite) TestFixedSpecificationHasNoError() {
	suite.waitForError("fixed.yaml")

	suite.writeFile("fixed.yaml", strings.ReplaceAll(suite.readFile("fixed.yaml"), "/a: [", "/a: {}"))

	suite.waitForConfig("fixed.yaml", func(c *configEntry) bool { return c.Error == nil })
}

func (suite *ConfigErrorsSuite) TestDeletedSpecificationIsGone() {
	suite.waitForError("deleted.yaml")

	suite.Require().NoError(os.Remove(filepath.Join(suite.dir, "deleted.yaml")))

	try.WaitFor(suite.T(), func() bool { return suite.findConfig("deleted.yaml") == nil })
}
