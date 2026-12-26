package events_test

import (
	"context"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/search"
	"mokapi/safe"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
)

func TestIndex_Http(t *testing.T) {

	testcases := []struct {
		name string
		test func(t *testing.T, app *runtime.App)
	}{
		{
			name: "Search by name",
			test: func(t *testing.T, app *runtime.App) {
				trait := events.NewTraits().WithNamespace("test")

				app.Events.SetStore(10, trait)
				err := app.Events.Push(&eventstest.Event{
					Name: "foo",
					Api:  "My API",
				}, trait)
				require.NoError(t, err)

				var r search.Result
				waitSearchIndex(t, func() bool {
					r, err = app.Search(search.Request{QueryText: "foo", Limit: 10})
					require.NoError(t, err)
					return len(r.Results) == 1
				})
				require.Len(t, r.Results, 1)

				require.Equal(t, "Event", r.Results[0].Type)
				require.Equal(t, "My API", r.Results[0].Domain)
				require.Equal(t, "foo", r.Results[0].Title)
				require.Equal(t, []string{"<mark>foo</mark>"}, r.Results[0].Fragments)
				require.Equal(t, "test", r.Results[0].Params["traits.namespace"])
				require.NotEmpty(t, r.Results[0].Params["id"])
			},
		},
		{
			name: "Search by type",
			test: func(t *testing.T, app *runtime.App) {
				trait := events.NewTraits().WithNamespace("test")

				app.Events.SetStore(10, trait)
				err := app.Events.Push(&eventstest.Event{
					Name: "foo",
					Api:  "My API",
				}, trait)
				require.NoError(t, err)

				var r search.Result
				waitSearchIndex(t, func() bool {
					r, err = app.Search(search.Request{QueryText: "type:event", Limit: 10})
					require.NoError(t, err)
					return len(r.Results) == 1
				})
				require.Len(t, r.Results, 1)

				require.Equal(t, "Event", r.Results[0].Type)
				require.Equal(t, "My API", r.Results[0].Domain)
				require.Equal(t, "foo", r.Results[0].Title)
				require.Empty(t, r.Results[0].Fragments)
				require.Equal(t, "test", r.Results[0].Params["traits.namespace"])
				require.NotEmpty(t, r.Results[0].Params["id"])
			},
		},
		{
			name: "Search by type without value",
			test: func(t *testing.T, app *runtime.App) {
				trait := events.NewTraits().WithNamespace("test")

				app.Events.SetStore(10, trait)
				err := app.Events.Push(&eventstest.Event{
					Name: "foo",
					Api:  "My API",
				}, trait)
				require.NoError(t, err)
				_, err = app.Search(search.Request{QueryText: "type:", Limit: 10})
				require.Error(t, err)
			},
		},
		{
			name: "when event is removed, it is also removed from index",
			test: func(t *testing.T, app *runtime.App) {
				trait := events.NewTraits().WithNamespace("test")

				app.Events.SetStore(1, trait)
				err := app.Events.Push(&eventstest.Event{
					Name: "foo",
					Api:  "My API",
				}, trait)
				require.NoError(t, err)

				err = app.Events.Push(&eventstest.Event{
					Name: "bar",
					Api:  "My API",
				}, trait)
				require.NoError(t, err)

				var r search.Result
				waitSearchIndex(t, func() bool {
					r, err = app.Search(search.Request{QueryText: "type:event", Limit: 10})
					require.NoError(t, err)
					if len(r.Results) == 0 {
						return false
					}
					return r.Results[0].Title == "bar"
				})
				require.Len(t, r.Results, 1)

				require.Equal(t, "Event", r.Results[0].Type)
				require.Equal(t, "My API", r.Results[0].Domain)
				require.Equal(t, "bar", r.Results[0].Title)
				require.Empty(t, r.Results[0].Fragments)
				require.Equal(t, "test", r.Results[0].Params["traits.namespace"])
				require.NotEmpty(t, r.Results[0].Params["id"])
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := runtime.New(
				&static.Config{
					Api: static.Api{
						Search: static.Search{
							Enabled:  true,
							InMemory: true,
						},
					},
				}, &dynamictest.Reader{})

			pool := safe.NewPool(context.Background())
			app.Start(pool)
			defer pool.Stop()

			tc.test(t, app)
		})
	}
}

func waitSearchIndex(t *testing.T, check func() bool) {
	deadline := time.Now().Add(2 * time.Second)

	for {
		if check() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("wait search index reached deadline")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func newSearchApp(t *testing.T) *runtime.App {
	app := runtime.New(
		&static.Config{Api: static.Api{Search: static.Search{Enabled: true, InMemory: true}}},
		&dynamictest.Reader{})
	pool := safe.NewPool(context.Background())
	app.Start(pool)
	t.Cleanup(pool.Stop)
	return app
}

func TestIndex_Time(t *testing.T) {
	app := newSearchApp(t)
	trait := events.NewTraits().WithNamespace("test")
	app.Events.SetStore(10, trait)

	// the two events are 1 µs apart, so only a date with nanoseconds tells them apart
	start := time.Date(2026, 12, 26, 10, 0, 0, 500, time.UTC)
	first, err := app.Events.PushFrom(events.Origin{Id: "first", Time: start}, &eventstest.Event{Name: "first"}, trait)
	require.NoError(t, err)
	_, err = app.Events.PushFrom(events.Origin{Id: "second", Time: start.Add(time.Microsecond)}, &eventstest.Event{Name: "second"}, trait)
	require.NoError(t, err)

	between := start.Add(500 * time.Nanosecond).Format(time.RFC3339Nano)
	var r search.Result
	waitSearchIndex(t, func() bool {
		r, err = app.Search(search.Request{QueryText: `_time:>"` + between + `"`, Limit: 10})
		require.NoError(t, err)
		return len(r.Results) == 1
	})
	require.Equal(t, "second", r.Results[0].Title)

	r, err = app.Search(search.Request{QueryText: "first", Limit: 10})
	require.NoError(t, err)
	require.Len(t, r.Results, 1)
	// the API keeps returning RFC3339
	require.Equal(t, first.Time.UTC().Format(time.RFC3339), r.Results[0].Time)
}

func TestIndex_ResetStoresRemovesEventsFromIndex(t *testing.T) {
	app := newSearchApp(t)
	removed := events.NewTraits().WithNamespace("test").WithName("removed")
	kept := events.NewTraits().WithNamespace("test").WithName("kept")
	app.Events.SetStore(10, removed)
	app.Events.SetStore(10, kept)
	require.NoError(t, app.Events.Push(&eventstest.Event{Name: "gone", Api: "removed"}, removed))
	require.NoError(t, app.Events.Push(&eventstest.Event{Name: "stays", Api: "kept"}, kept))
	waitSearchIndex(t, func() bool {
		r, err := app.Search(search.Request{QueryText: "type:event", Limit: 10})
		require.NoError(t, err)
		return len(r.Results) == 2
	})

	app.Events.ResetStores(removed)

	waitSearchIndex(t, func() bool {
		r, err := app.Search(search.Request{QueryText: "type:event", Limit: 10})
		require.NoError(t, err)
		return len(r.Results) == 1
	})
	r, err := app.Search(search.Request{QueryText: "type:event", Limit: 10})
	require.NoError(t, err)
	require.Equal(t, "stays", r.Results[0].Title)
}

func TestIndexText(t *testing.T) {
	require.Equal(t, "hello", events.IndexText("hello"))

	long := strings.Repeat("a", events.MaxIndexTextSize+10)
	require.Len(t, events.IndexText(long), events.MaxIndexTextSize)

	// the cut must not split a character
	multibyte := strings.Repeat("a", events.MaxIndexTextSize-1) + "€"
	cut := events.IndexText(multibyte)
	require.True(t, utf8.ValidString(cut))
	require.Len(t, cut, events.MaxIndexTextSize-1)
}

func TestIndexPayload(t *testing.T) {
	require.Equal(t, "text", events.IndexPayload("text", []byte("bytes")))
	require.Equal(t, "bytes", events.IndexPayload("", []byte("bytes")))
	require.Equal(t, "", events.IndexPayload("", nil))
	require.Len(t, events.IndexPayload(strings.Repeat("a", events.MaxIndexTextSize+1), nil), events.MaxIndexTextSize)
}
