package openapitest

import (
	"context"
	"mokapi/engine/common"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Feed is an open feed of a server-sent events API at GET /chat. Its HTTP log is published to the
// event handler while the feed is open.
type Feed struct {
	cfg      *openapi.Config
	registry *openapi.FeedRegistry
	cancel   context.CancelFunc
	done     chan struct{}
}

// keepOpenHandler opens the feed and closes opened when it is registered.
type keepOpenHandler struct{ opened chan struct{} }

func (h keepOpenHandler) EmitHttp(_ string, _ *common.HttpEventRequest, res *common.HttpEventResponse, _ ...common.HandlerObserver) []*common.Action {
	defer close(h.opened)
	_, err := res.Stream(common.HttpStreamOptions{KeepOpen: true})
	if err != nil {
		return []*common.Action{{Error: &common.Error{Message: err.Error()}}}
	}
	return nil
}

// OpenFeed opens a feed and returns once its handler has run. The feed is closed when the test ends.
func OpenFeed(t testing.TB, eh events.Handler) *Feed {
	t.Helper()
	item := schematest.New("object",
		schematest.WithProperty("data", schematest.New("string")),
		schematest.WithRequired("data"),
	)
	cfg := NewConfig("3.2",
		WithInfo("Feed", "", ""),
		WithPath("/chat", WithOperation(http.MethodGet,
			WithResponse(http.StatusOK, WithContent("text/event-stream", WithItemSchema(item))),
		)),
	)
	registry := openapi.NewFeedRegistry()
	handler := keepOpenHandler{opened: make(chan struct{})}
	h := openapi.NewHandler(cfg, handler, eh, openapi.WithFeeds(registry))

	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), "time", time.Now()))
	f := &Feed{cfg: cfg, registry: registry, cancel: cancel, done: make(chan struct{})}
	t.Cleanup(f.Close)
	r := httptest.NewRequest(http.MethodGet, "http://localhost/chat", nil).WithContext(ctx)
	go func() {
		defer close(f.done)
		h.ServeHTTP(httptest.NewRecorder(), r)
	}()
	<-handler.opened
	return f
}

// Send pushes an item to the feed and returns how many feeds received it.
func (f *Feed) Send(data string) int {
	n, err := f.registry.Send(f.cfg, "/chat", map[string]any{"data": data})
	if err != nil {
		panic(err)
	}
	return n
}

// Close disconnects the client and waits until the feed is closed.
func (f *Feed) Close() {
	f.cancel()
	<-f.done
}
