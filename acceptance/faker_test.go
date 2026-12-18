package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/url"
	"strings"
)

type fakerApiNode struct {
	Name        string         `json:"name"`
	Path        string         `json:"path"`
	Custom      bool           `json:"custom"`
	HasFakeFunc bool           `json:"hasFakeFunc"`
	Children    []fakerApiNode `json:"children"`
}

type fakerApiMatch struct {
	PropertyPath string   `json:"propertyPath"`
	Node         string   `json:"node"`
	Tokens       []string `json:"tokens"`
	Source       string   `json:"source"`
	Value        any      `json:"value"`
}

type fakerApiResult struct {
	Value   any             `json:"value"`
	Matches []fakerApiMatch `json:"matches"`
}

type FakerSuite struct{ BaseSuite }

func (suite *FakerSuite) SetupSuite() {
	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: "./faker"}}
	suite.initCmd(cfg)
}

func (suite *FakerSuite) apiUrl(path string) string {
	return fmt.Sprintf("http://127.0.0.1:%v%v", suite.cfg.Api.Port, path)
}

// waitForCustomNodes waits until the script has added its nodes. Scripts are loaded asynchronously.
func (suite *FakerSuite) waitForCustomNodes() fakerApiNode {
	suite.T().Helper()
	var root fakerApiNode
	try.WaitFor(suite.T(), func() bool {
		res, err := http.Get(suite.apiUrl("/api/faker/tree"))
		if err != nil {
			return false
		}
		defer res.Body.Close()
		if json.NewDecoder(res.Body).Decode(&root) != nil {
			return false
		}
		for _, c := range root.Children {
			if c.Name == "shipping" {
				return true
			}
		}
		return false
	})
	return root
}

func (suite *FakerSuite) explain(body string) (int, string) {
	res, err := http.Post(suite.apiUrl("/api/faker/fake"), "application/json", strings.NewReader(body))
	suite.Require().NoError(err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	suite.Require().NoError(err)
	return res.StatusCode, string(b)
}

func (suite *FakerSuite) mustExplain(body string) fakerApiResult {
	suite.T().Helper()
	suite.waitForCustomNodes()
	status, b := suite.explain(body)
	suite.Require().Equal(http.StatusOK, status, b)
	var result fakerApiResult
	suite.Require().NoError(json.Unmarshal([]byte(b), &result))
	return result
}

func (suite *FakerSuite) generateNode(path string) (int, string) {
	res, err := http.Get(suite.apiUrl("/api/faker/node/fake?path=" + url.QueryEscape(path)))
	suite.Require().NoError(err)
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	suite.Require().NoError(err)
	return res.StatusCode, string(b)
}

func (suite *FakerSuite) TestCustomNodeIsListedInTheTreeAsCustom() {
	root := suite.waitForCustomNodes()

	suite.Equal("root", root.Name)
	suite.Equal("/", root.Path)
	var billing, frequency *fakerApiNode
	for i, c := range root.Children {
		switch c.Name {
		case "billing":
			billing = &root.Children[i]
		case "frequency":
			frequency = &root.Children[i]
		}
	}
	suite.Require().NotNil(frequency)
	suite.True(frequency.Custom)
	suite.True(frequency.HasFakeFunc)
	suite.Equal("/frequency", frequency.Path)

	suite.Require().NotNil(billing)
	suite.True(billing.Custom)
	suite.False(billing.HasFakeFunc, "a grouping node has no fake function")
	suite.Require().Len(billing.Children, 1)
	suite.Equal("/billing/code", billing.Children[0].Path)
}

func (suite *FakerSuite) TestPropertyPathReportsCustomNodeTokensAndValue() {
	result := suite.mustExplain(`{"path": ["customerFrequency"]}`)

	suite.Equal("weekly", result.Value)
	suite.Equal([]fakerApiMatch{{
		PropertyPath: "customerFrequency",
		Node:         "/frequency",
		Tokens:       []string{"frequency"},
		Source:       "node",
		Value:        "weekly",
	}}, result.Matches)
}

func (suite *FakerSuite) TestGenerateByPathTellsNodesWithTheSameNameApart() {
	suite.waitForCustomNodes()

	tests := map[string]string{
		"/billing/code":  `"BILL-1"`,
		"/shipping/code": `"SHIP-1"`,
	}
	for path, expected := range tests {
		status, body := suite.generateNode(path)

		suite.Equal(http.StatusOK, status, path)
		suite.Equal(expected, body, path)
	}
}
