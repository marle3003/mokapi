package runtime_test

import (
	"context"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/search"
	"mokapi/safe"
	"mokapi/try"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIndex(t *testing.T) {
	cfg := &static.Config{}
	cfg.Api.Search.Enabled = true
	app := runtime.New(cfg, &dynamictest.Reader{})

	pool := safe.NewPool(context.Background())
	app.Start(pool)
	defer pool.Stop()

	trait := events.NewTraits().WithNamespace("test").WithName("Swagger Petstore")
	app.Events.SetStore(10, trait)
	err := app.Events.Push(&eventstest.Event{
		Name: "foo",
		Api:  "Swagger Petstore",
	}, trait)
	require.NoError(t, err)

	petStore := openapitest.NewConfig("3.0", openapitest.WithInfo("Swagger Petstore", "1.0", "This is a sample server Petstore server. You can find out more about Swagger at https://swagger.io"),
		openapitest.WithPath("/pet",
			openapitest.WithOperation("put",
				openapitest.WithOperationInfo("Update an existing pet.", "Update an existing pet by Id.", "updatePet", false),
			),
		),
	)
	app.Http.Add(dynamictest.NewConfig(petStore, dynamictest.WithInfo(dynamic.ConfigInfo{Url: try.MustUrl("petstore.yaml"), Provider: "NPM"})))

	result, err := app.Search(search.Request{
		QueryText: "api:Petstore",
		Index:     0,
		Limit:     10,
	})
	require.NoError(t, err)
	require.Len(t, result.Results, 4)
	require.Len(t, result.Facets, 2)
	require.NotContains(t, result.Facets, "type")
	require.Equal(t, []search.FacetValue{{Value: "recorded", Count: 1}, {Value: "defined", Count: 3}, {Value: "files", Count: 0}}, result.Facets["group"])

	// the type is still a field of the text, but no parameter and no facet
	result, err = app.Search(search.Request{
		QueryText: "api:Petstore +type:http",
		Index:     0,
		Limit:     10,
	})
	require.NoError(t, err)
	require.Len(t, result.Results, 3)
	require.Len(t, result.Facets, 2)
	require.NotContains(t, result.Facets, "type")
}
