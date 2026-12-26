package runtime_test

import (
	"context"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/search"
	"mokapi/safe"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestIndex_Config(t *testing.T) {
	logrus.SetOutput(io.Discard)

	toConfig := func(c any) *dynamic.Config {
		cfg := dynamictest.NewConfig(c, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
		return cfg
	}

	testcases := []struct {
		name string
		test func(t *testing.T, app *runtime.App)
	}{
		{
			name: "Search by name",
			test: func(t *testing.T, app *runtime.App) {
				info := dynamictest.NewConfigInfo()
				info.Provider = "file"

				cfg := dynamictest.NewConfig(&openapi.Config{}, dynamictest.WithInfo(info), dynamictest.WithRaw([]byte(`{"name":"test"}`)))

				app.UpdateConfig(dynamic.ConfigEvent{
					Name:   "",
					Config: cfg,
					Event:  dynamic.Create,
				})
				var r search.Result
				var err error
				waitSearchIndex(t, func() bool {
					r, err = app.Search(search.Request{QueryText: "name", Limit: 10})
					require.NoError(t, err)
					return len(r.Results) == 1
				})
				require.Len(t, r.Results, 1)
				require.Equal(t,
					search.ResultItem{
						Type:      "Config",
						Domain:    "FILE",
						Title:     "file://foo.yml",
						Fragments: []string{"{&#34;<mark>name</mark>&#34;:&#34;test&#34;}"},
						Params: map[string]string{
							"type":   "config",
							"id":     "64613435-3062-6462-3033-316532633233",
							"source": "OpenAPI",
						},
					},
					r.Results[0])
			},
		},
		{
			name: "source of a config by its kind",
			test: func(t *testing.T, app *runtime.App) {
				for name, data := range map[string]any{"mailconfig": &mail.Config{}, "ldapconfig": &directory.Config{}} {
					app.UpdateConfig(dynamic.ConfigEvent{
						Config: dynamictest.NewConfig(data, dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("file://"+name+".yml"))), dynamictest.WithRaw([]byte(`{"name":"`+name+`"}`))),
						Event:  dynamic.Create,
					})
				}

				sourceOf := func(name string) string {
					var r search.Result
					waitSearchIndex(t, func() bool {
						var err error
						r, err = app.Search(search.Request{QueryText: name, Limit: 10})
						require.NoError(t, err)
						return len(r.Results) == 1
					})
					return r.Results[0].Params["source"]
				}
				require.Equal(t, "Mail", sourceOf("mailconfig"))
				require.Equal(t, "LDAP", sourceOf("ldapconfig"))
			},
		},
		{
			name: "kafka and http indexed",
			test: func(t *testing.T, app *runtime.App) {
				h := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(h))
				k := asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))
				_, err := app.Kafka.Add(toConfig(k), enginetest.NewEngine())
				require.NoError(t, err)

				var r search.Result
				waitSearchIndex(t, func() bool {
					r, err = app.Search(search.Request{QueryText: "foo", Limit: 10})
					require.NoError(t, err)
					return len(r.Results) == 2
				})
				require.Len(t, r.Results, 2)
			},
		},
		{
			name: "api:foo with operator",
			test: func(t *testing.T, app *runtime.App) {
				h := openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))
				app.Http.Add(toConfig(h))
				h = openapitest.NewConfig("3.0", openapitest.WithInfo("bar", "", ""))
				app.Http.Add(toConfig(h))
				k := asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))
				_, err := app.Kafka.Add(toConfig(k), enginetest.NewEngine())
				require.NoError(t, err)

				var r search.Result
				waitSearchIndex(t, func() bool {
					r, err = app.Search(search.Request{QueryText: "+api:foo", Limit: 10})
					require.NoError(t, err)
					return len(r.Results) == 2
				})
				require.Len(t, r.Results, 2)
				require.Equal(t, "foo", r.Results[0].Title)
				require.Equal(t, "foo", r.Results[1].Title)

				r, err = app.Search(search.Request{QueryText: "-api:foo", Limit: 10})
				require.NoError(t, err)
				require.Len(t, r.Results, 1)
				require.Equal(t, "bar", r.Results[0].Title)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := runtime.New(&static.Config{Api: static.Api{
				Search: static.Search{
					Enabled:  true,
					InMemory: true,
				}}}, &dynamictest.Reader{})

			pool := safe.NewPool(context.Background())
			app.Start(pool)
			defer pool.Stop()

			tc.test(t, app)
		})
	}
}
