package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/url"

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

	waitForPort(suite.T(), fmt.Sprintf("127.0.0.1:%d", httpPort))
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
