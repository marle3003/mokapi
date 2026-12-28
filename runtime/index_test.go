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
	"os"
	"path/filepath"
	"testing"
	"time"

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

func newIndexApp(search static.Search) *runtime.App {
	cfg := &static.Config{}
	cfg.Api.Search = search
	return runtime.New(cfg, &dynamictest.Reader{})
}

func waitUntilIndexIsReady(t *testing.T, app *runtime.App) runtime.SearchIndexStatus {
	t.Helper()
	var status runtime.SearchIndexStatus
	try.WaitFor(t, func() bool {
		status = app.SearchIndexStatus()
		return status.State != "building"
	})
	return status
}

func TestSearchIndexStatus(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		app := newIndexApp(static.Search{Enabled: false})
		app.Start(safe.NewPool(context.Background()))

		require.Equal(t, runtime.SearchIndexStatus{State: "off"}, app.SearchIndexStatus())
	})

	t.Run("building answers at once", func(t *testing.T) {
		app := newIndexApp(static.Search{Enabled: true, InMemory: true})
		pool := safe.NewPool(context.Background())
		defer pool.Stop()
		app.Start(pool)

		done := make(chan runtime.SearchIndexStatus, 1)
		go func() { done <- app.SearchIndexStatus() }()

		select {
		case status := <-done:
			require.Equal(t, "building", status.State)
			require.Nil(t, status.Documents)
			require.Nil(t, status.Bytes)
		case <-time.After(time.Second):
			t.Fatal("the status waits for the index")
		}
	})

	t.Run("building before it is started", func(t *testing.T) {
		app := newIndexApp(static.Search{Enabled: true})

		require.Equal(t, "building", app.SearchIndexStatus().State)
	})

	t.Run("ready on disk", func(t *testing.T) {
		dir := t.TempDir()
		app := newIndexApp(static.Search{Enabled: true, IndexPath: dir})
		pool := safe.NewPool(context.Background())
		defer pool.Stop()
		app.Start(pool)

		status := waitUntilIndexIsReady(t, app)

		require.Equal(t, "ready", status.State)
		require.Equal(t, filepath.Join(dir, "mokapi-bleve-index"), status.Location)
		require.False(t, status.InMemory)
		require.NotNil(t, status.Documents)
		require.Equal(t, uint64(0), *status.Documents, "no document is a number, not a missing value")
		require.NotNil(t, status.Bytes)
		require.Positive(t, *status.Bytes)
	})

	t.Run("ready in a temporary directory", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir())
		app := newIndexApp(static.Search{Enabled: true})
		pool := safe.NewPool(context.Background())
		defer pool.Stop()
		app.Start(pool)

		status := waitUntilIndexIsReady(t, app)

		require.Equal(t, "ready", status.State)
		require.DirExists(t, status.Location)
	})

	t.Run("in memory has no location and no size", func(t *testing.T) {
		app := newIndexApp(static.Search{Enabled: true, InMemory: true})
		pool := safe.NewPool(context.Background())
		defer pool.Stop()
		app.Start(pool)

		status := waitUntilIndexIsReady(t, app)

		require.Equal(t, "ready", status.State)
		require.True(t, status.InMemory)
		require.Empty(t, status.Location)
		require.NotNil(t, status.Documents)
		require.Nil(t, status.Bytes)
	})

	t.Run("documents", func(t *testing.T) {
		app := newIndexApp(static.Search{Enabled: true, InMemory: true})
		pool := safe.NewPool(context.Background())
		defer pool.Stop()
		app.Start(pool)
		waitUntilIndexIsReady(t, app)
		traits := events.NewTraits().WithNamespace("test").WithName("Shop")
		app.Events.SetStore(10, traits)
		require.NoError(t, app.Events.Push(&eventstest.Event{Name: "a", Api: "Shop"}, traits))

		try.WaitFor(t, func() bool {
			d := app.SearchIndexStatus().Documents
			return d != nil && *d == 1
		})
	})

	t.Run("failed with the reason", func(t *testing.T) {
		// an index path that is a file makes creating the index fail
		file := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(file, nil, 0600))
		app := newIndexApp(static.Search{Enabled: true, IndexPath: file})
		pool := safe.NewPool(context.Background())
		defer pool.Stop()
		app.Start(pool)

		status := waitUntilIndexIsReady(t, app)

		require.Equal(t, "failed", status.State)
		require.NotEmpty(t, status.Reason)
		require.Nil(t, status.Documents)
		require.Nil(t, status.Bytes)
	})

	t.Run("after closing", func(t *testing.T) {
		t.Setenv("TMPDIR", t.TempDir())
		app := newIndexApp(static.Search{Enabled: true})
		pool := safe.NewPool(context.Background())
		app.Start(pool)
		waitUntilIndexIsReady(t, app)
		pool.Stop()

		done := make(chan runtime.SearchIndexStatus, 1)
		go func() { done <- app.SearchIndexStatus() }()

		select {
		case status := <-done:
			require.Nil(t, status.Documents, "a closed index has no documents")
			require.Nil(t, status.Bytes)
		case <-time.After(time.Second):
			t.Fatal("the status waits for the closed index")
		}
	})
}
