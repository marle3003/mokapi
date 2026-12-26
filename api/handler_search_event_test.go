package api_test

import (
	"context"
	"encoding/json"
	"io"
	"mokapi/api"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/search"
	"mokapi/safe"
	"mokapi/try"
	"net/http"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// newSearchApp returns a started app with search, a store for the events of the namespace and the
// handler of its API. The app stops with the test.
func newSearchApp(t *testing.T, namespace string) (*runtime.App, http.Handler) {
	t.Helper()
	logrus.SetOutput(io.Discard)

	app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{Enabled: true, InMemory: true}}}, &dynamictest.Reader{})
	app.Events.SetStore(10, events.NewTraits().WithNamespace(namespace))
	pool := safe.NewPool(context.Background())
	app.Start(pool)
	t.Cleanup(func() {
		app.Stop()
		pool.Stop()
	})
	return app, api.New(app, static.Api{})
}

func waitForResults(t *testing.T, app *runtime.App, total uint64) {
	t.Helper()
	require.Eventually(t, func() bool {
		r, err := app.Search(search.Request{Limit: 1})
		return err == nil && r.Total == total
	}, 2*time.Second, 20*time.Millisecond)
}

type searchAnswer struct {
	Results []map[string]any `json:"results"`
	Facets  map[string][]struct {
		Value string `json:"value"`
		Count int    `json:"count"`
	} `json:"facets"`
	Total int `json:"total"`
}

func getSearch(t *testing.T, h http.Handler, query string) searchAnswer {
	t.Helper()
	var answer searchAnswer
	try.Handler(t, http.MethodGet, "http://foo.api/api/search/query?"+query, nil, "", h,
		try.HasStatusCode(200),
		try.AssertBody(func(t *testing.T, body string) {
			require.NoError(t, json.Unmarshal([]byte(body), &answer))
		}))
	return answer
}

func TestHandler_Search_RecordedResult_HasItsEvent(t *testing.T) {
	app, h := newSearchApp(t, "kafka")
	evt, err := app.Events.PushEvent(&failableEvent{Name: "orders", failure: events.Rejected("invalid key")},
		events.NewTraits().WithNamespace("kafka"))
	require.NoError(t, err)
	waitForResults(t, app, 1)

	answer := getSearch(t, h, "group=recorded")

	require.Len(t, answer.Results, 1)
	result := answer.Results[0]
	require.Equal(t, evt.Id, result["params"].(map[string]any)["id"])
	event := result["event"].(map[string]any)
	require.Equal(t, evt.Id, event["id"])
	require.Equal(t, map[string]any{"namespace": "kafka"}, event["traits"])
	require.Equal(t, map[string]any{"name": "orders"}, event["data"])
	require.Equal(t, map[string]any{"status": "Rejected", "reason": "invalid key"}, event["failure"])
}

func TestHandler_Search_EventShowsFailureSetAfterIndexing(t *testing.T) {
	app, h := newSearchApp(t, "mail")
	data := &failableEvent{Name: "mail"}
	_, err := app.Events.PushEvent(data, events.NewTraits().WithNamespace("mail"))
	require.NoError(t, err)
	waitForResults(t, app, 1)
	data.failure = events.Rejected("mailbox full")

	answer := getSearch(t, h, "group=recorded")

	event := answer.Results[0]["event"].(map[string]any)
	require.Equal(t, map[string]any{"status": "Rejected", "reason": "mailbox full"}, event["failure"])
}

func TestHandler_Search_EventWithoutFailureHasNoFailure(t *testing.T) {
	app, h := newSearchApp(t, "kafka")
	_, err := app.Events.PushEvent(&failableEvent{Name: "orders"}, events.NewTraits().WithNamespace("kafka"))
	require.NoError(t, err)
	waitForResults(t, app, 1)

	answer := getSearch(t, h, "group=recorded")

	require.NotContains(t, answer.Results[0]["event"], "failure")
}

func TestHandler_Search_GroupAndProtocolFilter(t *testing.T) {
	app, h := newSearchApp(t, "kafka")
	_, err := app.Events.PushEvent(&failableEvent{Name: "orders"}, events.NewTraits().WithNamespace("kafka"))
	require.NoError(t, err)
	waitForResults(t, app, 1)

	require.Len(t, getSearch(t, h, "group=recorded&protocol=kafka").Results, 1)
	require.Len(t, getSearch(t, h, "GROUP=recorded").Results, 1, "names are case insensitive like q")
	require.Empty(t, getSearch(t, h, "group=defined").Results)
	require.Empty(t, getSearch(t, h, "group=recorded&protocol=http").Results)
	require.Empty(t, getSearch(t, h, "protocol=foo").Results, "an unknown protocol gives no results")
}

func TestHandler_Search_Facets(t *testing.T) {
	app, h := newSearchApp(t, "kafka")
	_, err := app.Events.PushEvent(&failableEvent{Name: "orders"}, events.NewTraits().WithNamespace("kafka"))
	require.NoError(t, err)
	waitForResults(t, app, 1)

	answer := getSearch(t, h, "")

	require.Equal(t, "recorded", answer.Facets["group"][0].Value)
	require.Equal(t, 1, answer.Facets["group"][0].Count)
	require.Equal(t, "kafka", answer.Facets["protocol"][0].Value)
	require.Contains(t, answer.Facets, "type", "the old parameter type stays until the dashboard no longer uses it")
}

func TestHandler_Search_Errors(t *testing.T) {
	newHandler := func(t *testing.T) http.Handler {
		_, h := newSearchApp(t, "kafka")
		return h
	}

	testcases := []struct {
		name   string
		query  string
		status int
		body   string
		app    func(t *testing.T) http.Handler
	}{
		{
			name:   "unknown group",
			query:  "group=foo",
			status: 400,
			body:   `{"message":"unknown group \"foo\""}`,
		},
		{
			name:   "unreadable query",
			query:  `q=name:"foo`,
			status: 400,
		},
		{
			name:   "limit is not a number",
			query:  "limit=foo",
			status: 400,
			body:   `{"message":"invalid query parameter 'limit': must be a number"}`,
		},
		{
			name:   "index is not a number, also if the limit is valid",
			query:  "index=foo&limit=5",
			status: 400,
			body:   `{"message":"invalid query parameter 'index': must be a number"}`,
		},
		{
			name:   "search is not enabled",
			query:  "q=foo",
			status: 400,
			body:   `{"message":"search is not enabled"}`,
			app: func(t *testing.T) http.Handler {
				return api.New(runtime.New(&static.Config{}, &dynamictest.Reader{}), static.Api{})
			},
		},
		{
			name:   "closed index is a server error",
			query:  "q=foo",
			status: 500,
			app: func(t *testing.T) http.Handler {
				app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{Enabled: true, InMemory: true}}}, &dynamictest.Reader{})
				pool := safe.NewPool(context.Background())
				app.Start(pool)
				pool.Stop()
				return api.New(app, static.Api{})
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			newApp := tc.app
			if newApp == nil {
				newApp = newHandler
			}
			conditions := []try.ResponseCondition{
				try.HasStatusCode(tc.status),
				try.HasHeader("Content-Type", "application/json"),
			}
			if tc.body != "" {
				conditions = append(conditions, try.HasBody(tc.body))
			}
			try.Handler(t, http.MethodGet, "http://foo.api/api/search/query?"+tc.query, nil, "", newApp(t), conditions...)
		})
	}
}
