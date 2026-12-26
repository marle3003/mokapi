package api

import (
	"context"
	"encoding/json"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/search"
	"mokapi/safe"
	"mokapi/try"
	"net/http"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestHandler_SearchQuery(t *testing.T) {
	logrus.SetOutput(io.Discard)

	toConfig := func(c any) *dynamic.Config {
		cfg := dynamictest.NewConfig(c, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
		return cfg
	}

	testcases := []struct {
		name         string
		app          func() *runtime.App
		requestUrl   string
		responseBody string
		response     []try.ResponseCondition
	}{
		{
			name:       "empty search query",
			requestUrl: "/api/search/query",
			response: []try.ResponseCondition{
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(`{"results":[{"type":"HTTP","title":"foo","params":{"service":"foo","type":"http"}}],"facets":{"group":[{"value":"recorded","count":0},{"value":"defined","count":1},{"value":"files","count":0}],"protocol":[{"value":"http","count":1}],"type":[{"value":"HTTP","count":1}]},"total":1}`),
			},
			app: func() *runtime.App {
				app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{
					Enabled:  true,
					InMemory: true,
				}}}, &dynamictest.Reader{})

				cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(cfg))

				return app
			},
		},
		{
			name:       "search with query text",
			requestUrl: "/api/search/query?q=foo",
			response: []try.ResponseCondition{
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(`{"results":[{"type":"HTTP","title":"foo","fragments":["<mark>foo</mark>"],"params":{"service":"foo","type":"http"}}],"facets":{"group":[{"value":"recorded","count":0},{"value":"defined","count":1},{"value":"files","count":0}],"protocol":[{"value":"http","count":1}],"type":[{"value":"HTTP","count":1}]},"total":1}`),
			},
			app: func() *runtime.App {
				app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{
					Enabled:  true,
					InMemory: true,
				}}}, &dynamictest.Reader{})

				cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(cfg))

				return app
			},
		},
		{
			name:       "search with param",
			requestUrl: "/api/search/query?q=api=foo",
			response: []try.ResponseCondition{
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(`{"results":[{"type":"HTTP","title":"foo","fragments":["<mark>foo</mark>"],"params":{"service":"foo","type":"http"}}],"facets":{"group":[{"value":"recorded","count":0},{"value":"defined","count":1},{"value":"files","count":0}],"protocol":[{"value":"http","count":1}],"type":[{"value":"HTTP","count":1}]},"total":1}`),
			},
			app: func() *runtime.App {
				app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{
					Enabled:  true,
					InMemory: true,
				}}}, &dynamictest.Reader{})

				cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(cfg))
				cfg = openapitest.NewConfig("3.0", openapitest.WithInfo("bar", "", ""))
				app.Http.Add(toConfig(cfg))

				return app
			},
		},
		{
			name:       "limit is not a number",
			requestUrl: "/api/search/query?limit=foo",
			response: []try.ResponseCondition{
				try.HasStatusCode(400),
				try.HasHeader("Content-Type", "application/json"),
				try.HasBody(`{"message":"invalid query parameter 'limit': must be a number"}`),
			},
			app: func() *runtime.App {
				app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{
					Enabled:  true,
					InMemory: true,
				}}}, &dynamictest.Reader{})

				cfg := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(cfg))
				cfg = openapitest.NewConfig("3.0", openapitest.WithInfo("bar", "", ""))
				app.Http.Add(toConfig(cfg))

				return app
			},
		},
		{
			name:       "using facet type=Kafka should filter out HTTP (case insensitive)",
			requestUrl: "/api/search/query?q=foo&type=Kafka",
			response: []try.ResponseCondition{
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.AssertBody(func(t *testing.T, body string) {
					var result search.Result
					err := json.Unmarshal([]byte(body), &result)
					require.NoError(t, err)
					require.Len(t, result.Facets, 3)
					require.Equal(t, []search.FacetValue{{Value: "HTTP", Count: 1}, {Value: "Kafka", Count: 1}}, result.Facets["type"])
					require.Len(t, result.Results, 1)
					require.Equal(t, result.Results[0].Type, "Kafka")
				}),
			},
			app: func() *runtime.App {
				app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{
					Enabled:  true,
					InMemory: true,
				}}}, &dynamictest.Reader{})

				h := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(h))
				k := asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))
				_, err := app.Kafka.Add(toConfig(k), enginetest.NewEngine())
				require.NoError(t, err)

				return app
			},
		},
		{
			name:       "search with additional query parameter should not be used as facet",
			requestUrl: "/api/search/query?q=foo&refresh=20",
			response: []try.ResponseCondition{
				try.HasStatusCode(200),
				try.HasHeader("Content-Type", "application/json"),
				try.AssertBody(func(t *testing.T, body string) {
					var result search.Result
					err := json.Unmarshal([]byte(body), &result)
					require.NoError(t, err)
					require.Len(t, result.Facets, 3)
					require.Equal(t, []search.FacetValue{{Value: "HTTP", Count: 1}, {Value: "Kafka", Count: 1}}, result.Facets["type"])
					require.Len(t, result.Results, 2)
				}),
			},
			app: func() *runtime.App {
				app := runtime.New(&static.Config{Api: static.Api{Search: static.Search{
					Enabled:  true,
					InMemory: true,
				}}}, &dynamictest.Reader{})

				h := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(h))
				k := asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))
				_, err := app.Kafka.Add(toConfig(k), enginetest.NewEngine())
				require.NoError(t, err)

				return app
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			app := tc.app()
			pool := safe.NewPool(context.Background())
			app.Start(pool)
			defer func() {
				app.Stop()
				pool.Stop()
			}()

			h := New(app, static.Api{})

			try.Handler(t,
				http.MethodGet,
				tc.requestUrl,
				nil,
				"",
				h,
				tc.response...,
			)
		})
	}
}
