package openapi

import (
	"mokapi/providers/openapi/schema"
	"mokapi/providers/openapi/schema/schematest"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func feedConfig(routes ...string) *Config {
	cfg := &Config{Info: Info{Name: "Shop API"}, Paths: &PathItems{}}
	for _, route := range routes {
		cfg.Paths.Set(route, &PathRef{Value: &Path{Path: route}})
	}
	return cfg
}

func chunkSchema() *schema.Schema {
	return schematest.New("object", schematest.WithProperty("index", schematest.New("integer")))
}

// openFeed registers an open JSONL feed and returns it with what its client received.
func openFeed(t *testing.T, reg *FeedRegistry, route, path string) (*feed, *httptest.ResponseRecorder) {
	t.Helper()
	s, rec := startTestStream(t, "application/jsonl", chunkSchema())
	return reg.add(route, path, s), rec
}

func TestFeedRegistry_Send(t *testing.T) {
	cfg := feedConfig("/users/{userId}/events", "/events", "/users/{userId}/orders")

	testcases := []struct {
		name string
		path string
		// received tells for the feeds user 7, user 8 and /events whether they get the item
		received [3]bool
	}{
		{name: "template reaches all feeds of the route", path: "/users/{userId}/events", received: [3]bool{true, true, false}},
		{name: "concrete path reaches the feeds with exactly that path", path: "/users/7/events", received: [3]bool{true, false, false}},
		{name: "path without parameters", path: "/events", received: [3]bool{false, false, true}},
		{name: "trailing slash is ignored", path: "/users/7/events/", received: [3]bool{true, false, false}},
		{name: "route without feeds", path: "/users/{userId}/orders", received: [3]bool{false, false, false}},
		{name: "concrete path without feeds", path: "/users/9/events", received: [3]bool{false, false, false}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			reg := NewFeedRegistry()
			_, user7 := openFeed(t, reg, "/users/{userId}/events", "/users/7/events")
			_, user8 := openFeed(t, reg, "/users/{userId}/events", "/users/8/events")
			_, all := openFeed(t, reg, "/events", "/events")

			count, err := reg.Send(cfg, tc.path, map[string]any{"index": 1})
			require.NoError(t, err)

			exp := 0
			for i, rec := range []*httptest.ResponseRecorder{user7, user8, all} {
				if tc.received[i] {
					exp++
					require.Equal(t, "{\"index\":1}\n", rec.Body.String(), "feed %d", i)
				} else {
					require.Empty(t, rec.Body.String(), "feed %d", i)
				}
			}
			require.Equal(t, exp, count)
		})
	}
}

func TestFeedRegistry_Send_UnknownRoute(t *testing.T) {
	reg := NewFeedRegistry()
	_, err := reg.Send(feedConfig("/events"), "/evnts", map[string]any{"index": 1})
	require.EqualError(t, err, "no HTTP route matches /evnts in API 'Shop API'")

	_, err = (&FeedRegistry{}).Send(&Config{Info: Info{Name: "Shop API"}}, "/events", nil)
	require.EqualError(t, err, "no HTTP route matches /events in API 'Shop API'")
}

func TestFeedRegistry_Send_InvalidItemReachesNoFeed(t *testing.T) {
	reg := NewFeedRegistry()
	_, jsonlRec := openFeed(t, reg, "/events", "/events")
	strict, strictRec := startTestStream(t, "application/jsonl", schematest.New("object",
		schematest.WithProperty("index", schematest.New("integer")),
		schematest.WithRequired("index")))
	reg.add("/events", "/events", strict)

	count, err := reg.Send(feedConfig("/events"), "/events", map[string]any{"other": 1})
	require.Error(t, err)
	require.Equal(t, 0, count)
	require.Empty(t, jsonlRec.Body.String())
	require.Empty(t, strictRec.Body.String())
}

func TestFeedRegistry_Send_ItemIsEncodedPerFeed(t *testing.T) {
	reg := NewFeedRegistry()
	sse := schematest.New("object", schematest.WithProperty("data", schematest.New("string")))
	s1, sseRec := startTestStream(t, "text/event-stream", sse)
	reg.add("/events", "/events", s1)
	s2, jsonlRec := startTestStream(t, "application/jsonl", sse)
	reg.add("/events", "/events", s2)

	count, err := reg.Send(feedConfig("/events"), "/events", map[string]any{"data": "hi"})
	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.Equal(t, "data: hi\n\n", sseRec.Body.String())
	require.Equal(t, "{\"data\":\"hi\"}\n", jsonlRec.Body.String())
}

func TestFeedRegistry_Send_GoneFeed(t *testing.T) {
	reg := NewFeedRegistry()
	gone, goneRec := openFeed(t, reg, "/events", "/events")
	_, openRec := openFeed(t, reg, "/events", "/events")
	gone.stream.Close()

	count, err := reg.Send(feedConfig("/events"), "/events", map[string]any{"index": 1})
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Empty(t, goneRec.Body.String())
	require.Equal(t, "{\"index\":1}\n", openRec.Body.String())
	requireClosed(t, gone)

	count, err = reg.Send(feedConfig("/events"), "/events", map[string]any{"index": 2})
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Len(t, reg.feeds, 1, "a gone feed is removed from the registry")
}

func TestFeedRegistry_Remove(t *testing.T) {
	reg := NewFeedRegistry()
	f, rec := openFeed(t, reg, "/events", "/events")
	reg.remove(f)

	count, err := reg.Send(feedConfig("/events"), "/events", map[string]any{"index": 1})
	require.NoError(t, err)
	require.Equal(t, 0, count)
	require.Empty(t, rec.Body.String())
}

func TestFeedRegistry_CloseUnlessIn(t *testing.T) {
	reg := NewFeedRegistry()
	kept, _ := openFeed(t, reg, "/events", "/events")
	removed, _ := openFeed(t, reg, "/users/{userId}/events", "/users/7/events")

	reg.CloseUnlessIn(feedConfig("/events", "/orders"))

	requireClosed(t, removed)
	requireOpen(t, kept)
	require.Len(t, reg.feeds, 1)

	reg.CloseUnlessIn(&Config{})
	requireClosed(t, kept)
}

func TestFeedRegistry_CloseAll(t *testing.T) {
	reg := NewFeedRegistry()
	f1, _ := openFeed(t, reg, "/events", "/events")
	f2, _ := openFeed(t, reg, "/users/{userId}/events", "/users/7/events")

	reg.CloseAll()
	reg.CloseAll() // closing twice is fine

	requireClosed(t, f1)
	requireClosed(t, f2)
	require.Empty(t, reg.feeds)
}

func TestFeedRegistry_ConcurrentSend(t *testing.T) {
	reg := NewFeedRegistry()
	cfg := feedConfig("/events")
	_, first := openFeed(t, reg, "/events", "/events")
	_, second := openFeed(t, reg, "/events", "/events")

	const senders, perSender = 8, 25
	var wg sync.WaitGroup
	for i := range senders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range perSender {
				count, err := reg.Send(cfg, "/events", map[string]any{"index": i*perSender + j})
				require.NoError(t, err)
				require.GreaterOrEqual(t, count, 2)
			}
		}()
	}
	// feeds come and go while items are sent
	for range 20 {
		f, _ := openFeed(t, reg, "/events", "/events")
		reg.remove(f)
	}
	wg.Wait()

	require.Equal(t, senders*perSender, strings.Count(first.Body.String(), "\n"))
	require.Equal(t, first.Body.String(), second.Body.String(), "every feed gets the items in the same order")
}

func requireClosed(t *testing.T, f *feed) {
	t.Helper()
	select {
	case <-f.done:
	default:
		require.Fail(t, "feed is not closed")
	}
}

func requireOpen(t *testing.T, f *feed) {
	t.Helper()
	select {
	case <-f.done:
		require.Fail(t, "feed is closed")
	default:
	}
}

func TestHasRoute(t *testing.T) {
	cfg := feedConfig("/users/{userId}/events", "/events")

	testcases := []struct {
		path string
		want bool
	}{
		{path: "/users/{userId}/events", want: true},
		{path: "/users/7/events", want: true},
		{path: "/events/", want: true},
		{path: "/evnts", want: false},
		{path: "/users/7", want: false},
	}

	for _, tc := range testcases {
		t.Run(tc.path, func(t *testing.T) {
			require.Equal(t, tc.want, HasRoute(cfg, tc.path))
		})
	}
}
