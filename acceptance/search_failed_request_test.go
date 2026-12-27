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

	"github.com/stretchr/testify/require"
)

// SearchFailedRequestSuite searches the dashboard for a request that Mokapi could not answer, as a
// mock developer does who wants to know what happened to it.
type SearchFailedRequestSuite struct {
	BaseSuite
	baseUrl string
}

type searchAnswer struct {
	Results []struct {
		Type   string            `json:"type"`
		Title  string            `json:"title"`
		Params map[string]string `json:"params"`
		Event  *timelineEvent    `json:"event"`
	} `json:"results"`
	Facets map[string][]struct {
		Value string `json:"value"`
		Count int    `json:"count"`
	} `json:"facets"`
	Total int `json:"total"`
}

func (suite *SearchFailedRequestSuite) SetupSuite() {
	httpPort := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	dir := writeFixtures(suite.T(), "search-failed-request", map[string]int{"HTTP": httpPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Api.Search.InMemory = true
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
	// Acceptance suites run without the log hook. Here the log lines are stored as events, as in
	// a started Mokapi, because the search must not find a request twice.
	suite.cmd.App.EnableLogHook()

	waitForPort(suite.T(), fmt.Sprintf("127.0.0.1:%d", httpPort))
	// the handler of pets.js changes the generated response
	try.WaitFor(suite.T(), func() bool {
		res, err := http.Get(suite.baseUrl + "/pets/1")
		if err != nil {
			return false
		}
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		return strings.Contains(string(body), "Garfield")
	})
}

func (suite *SearchFailedRequestSuite) search(query url.Values) searchAnswer {
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/search/query?%s", suite.cfg.Api.Port, query.Encode()))
	suite.Require().NoError(err)
	defer func() { _ = res.Body.Close() }()
	suite.Require().Equal(http.StatusOK, res.StatusCode)
	var answer searchAnswer
	suite.Require().NoError(json.NewDecoder(res.Body).Decode(&answer))
	return answer
}

// TestFindFailedRequestByItsUrl sends a request to a path the spec doesn't define and searches for
// its URL. The result is a recorded one and has the status and the reason of the failure, while the
// documented 404 of /pets/{id} is only a definition without a status.
func (suite *SearchFailedRequestSuite) TestFindFailedRequestByItsUrl() {
	t := suite.T()
	failedUrl := suite.baseUrl + "/no-such-endpoint"
	try.Request(t, http.MethodGet, failedUrl, nil, nil, try.HasStatusCode(http.StatusNotFound))

	var answer searchAnswer
	try.WaitFor(t, func() bool {
		answer = suite.search(url.Values{"q": {failedUrl}, "group": {"recorded"}})
		return len(answer.Results) == 1
	})

	result := answer.Results[0]
	require.Equal(t, "Event", result.Type)
	require.Equal(t, "http", result.Event.Traits["namespace"])
	require.Equal(t, failedUrl, requestUrl(*result.Event))
	require.NotNil(t, result.Event.Failure)
	require.Equal(t, "404 Not Found", result.Event.Failure.Status)
	require.Contains(t, result.Event.Failure.Reason, "no matching endpoint found")

	defined := suite.search(url.Values{"q": {"pets"}, "group": {"defined"}})
	require.NotEmpty(t, defined.Results)
	for _, r := range defined.Results {
		require.Nil(t, r.Event, "a definition has no event, so no status: %s", r.Title)
	}
}

// recordedResults waits until the search has the event of the request and returns all recorded
// results for the query, so a second result for the same request can't be missed.
func (suite *SearchFailedRequestSuite) recordedResults(q string) searchAnswer {
	t := suite.T()
	var answer searchAnswer
	try.WaitFor(t, func() bool {
		answer = suite.search(url.Values{"q": {q}, "group": {"recorded"}})
		for _, r := range answer.Results {
			if r.Event != nil && r.Event.Traits["namespace"] == "http" {
				return true
			}
		}
		return false
	})
	return answer
}

// TestFindEachRequestOnce sends a successful and a failing request, as a test does, and searches
// for them. Each request is one recorded result, the failing one is found by the error of the script
// and the log entry of the script is found too.
func (suite *SearchFailedRequestSuite) TestFindEachRequestOnce() {
	t := suite.T()
	okUrl := suite.baseUrl + "/pets/2"
	failedUrl := suite.baseUrl + "/pets/13"
	try.Request(t, http.MethodGet, okUrl, nil, nil, try.HasStatusCode(http.StatusOK))
	try.Request(t, http.MethodGet, failedUrl, nil, nil, try.HasStatusCode(http.StatusOK)) // the throwing handler leaves the response

	ok := suite.recordedResults(okUrl)
	require.Len(t, ok.Results, 1)
	require.Equal(t, okUrl, requestUrl(*ok.Results[0].Event))

	failed := suite.recordedResults(failedUrl)
	require.Len(t, failed.Results, 1)

	byError := suite.recordedResults("shelter")
	require.Len(t, byError.Results, 1)
	require.Equal(t, failed.Results[0].Event.Id, byError.Results[0].Event.Id)
	require.Equal(t, failedUrl, requestUrl(*byError.Results[0].Event))

	var logEntry searchAnswer
	try.WaitFor(t, func() bool {
		logEntry = suite.search(url.Values{"q": {`"pet 2 requested"`}, "group": {"recorded"}})
		return len(logEntry.Results) > 0
	})
	for _, r := range logEntry.Results {
		require.Equal(t, "log", r.Event.Traits["type"], "only log entries of the script: %s", r.Title)
	}
	require.Contains(t, logEntry.Results[0].Event.Data["message"], "pet 2 requested")
}

// TestFindFailedRequestByItsError sends a request to a path the spec doesn't define and searches for
// the text of the error. Other tests of the suite fail with the same error, so the request is
// identified by its URL.
func (suite *SearchFailedRequestSuite) TestFindFailedRequestByItsError() {
	t := suite.T()
	failedUrl := suite.baseUrl + "/unknown-animal"
	try.Request(t, http.MethodGet, failedUrl, nil, nil, try.HasStatusCode(http.StatusNotFound))
	require.Len(t, suite.recordedResults(failedUrl).Results, 1)

	found := 0
	for _, r := range suite.recordedResults(`"no matching endpoint found"`).Results {
		require.Equal(t, "http", r.Event.Traits["namespace"], "not a request: %s", r.Title)
		if requestUrl(*r.Event) == failedUrl {
			found++
		}
	}
	require.Equal(t, 1, found)
}

// TestRequestIsNotAlsoALogEntry reads the events of the REST API: Mokapi's own lines about
// a request are only in the terminal.
func (suite *SearchFailedRequestSuite) TestRequestIsNotAlsoALogEntry() {
	t := suite.T()
	try.Request(t, http.MethodGet, suite.baseUrl+"/pets/3", nil, nil, try.HasStatusCode(http.StatusOK))
	try.Request(t, http.MethodGet, suite.baseUrl+"/no-such-endpoint", nil, nil, try.HasStatusCode(http.StatusNotFound))
	try.WaitFor(t, func() bool {
		for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"type": "log"}) {
			if strings.Contains(fmt.Sprint(e.Data["message"]), "pet 3 requested") {
				return true
			}
		}
		return false
	})

	for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"type": "log"}) {
		message := fmt.Sprint(e.Data["message"])
		require.NotContains(t, message, "processing HTTP", "log entry: %s", message)
		require.NotContains(t, message, "HTTP request failed", "log entry: %s", message)
		require.NotContains(t, message, "no matching endpoint", "log entry: %s", message)
	}
}
