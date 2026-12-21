package openapi

import (
	"errors"
	"fmt"
	"sync"
)

// FeedRegistry keeps the open feeds of an API: streams that stay open after their handler
// returned and receive the items that scripts push with Send. It lives as long as the API, so the
// feeds survive a reload of scripts and specs.
type FeedRegistry struct {
	mu    sync.RWMutex
	feeds []*feed

	// sendMu makes concurrent calls of Send deliver their items in the same order to every feed
	sendMu sync.Mutex
}

func NewFeedRegistry() *FeedRegistry {
	return &FeedRegistry{}
}

// feed is an open stream together with the route and the path it was opened with.
type feed struct {
	stream *responseStream
	// route is the key of the path in the specification, e.g. /users/{userId}/events
	route string
	// path is the request path without server base path and query, e.g. /users/7/events
	path string

	closeOnce sync.Once
	done      chan struct{}
}

// close ends the feed, its request handler returns and closes the stream.
func (f *feed) close() {
	f.closeOnce.Do(func() { close(f.done) })
}

func (r *FeedRegistry) add(route, path string, stream *responseStream) *feed {
	f := &feed{stream: stream, route: route, path: path, done: make(chan struct{})}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.feeds = append(r.feeds, f)
	return f
}

func (r *FeedRegistry) remove(f *feed) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, other := range r.feeds {
		if other == f {
			r.feeds = append(r.feeds[:i:i], r.feeds[i+1:]...)
			return
		}
	}
}

// Send sends item to the open feeds of cfg that path addresses and returns how many received it.
// A path that is a template of cfg (/users/{userId}/events) addresses all feeds of that route,
// any other path (/users/7/events) only the feeds opened with exactly that path. The path is
// relative to the server base path. The item is validated and encoded for every feed before any
// feed receives it. Feeds whose client is gone are closed and not counted.
func (r *FeedRegistry) Send(cfg *Config, path string, item any) (int, error) {
	path = trimTrailingSlash(path)
	matches, err := r.addressedFeeds(cfg, path)
	if err != nil {
		return 0, err
	}

	r.sendMu.Lock()
	defer r.sendMu.Unlock()

	type encoded struct {
		b     []byte
		event HttpStreamEvent
	}
	items := make([]encoded, len(matches))
	for i, f := range matches {
		b, event, err := f.stream.prepare(item)
		if err != nil {
			return 0, err
		}
		items[i] = encoded{b, event}
	}

	count := 0
	for i, f := range matches {
		err := f.stream.write(items[i].b, items[i].event)
		if errors.Is(err, errStreamClosed) {
			r.remove(f)
			f.close()
			continue
		}
		count++
	}
	return count, nil
}

// addressedFeeds returns the open feeds that path addresses, see Send.
func (r *FeedRegistry) addressedFeeds(cfg *Config, path string) ([]*feed, error) {
	var isAddressed func(f *feed) bool
	if hasPath(cfg, path) {
		isAddressed = func(f *feed) bool { return f.route == path }
	} else if m, ok := findPath(path, cfg.Paths); ok {
		isAddressed = func(f *feed) bool { return f.route == m.route && f.path == path }
	} else {
		return nil, fmt.Errorf("no HTTP route matches %v in API '%v'", path, cfg.Info.Name)
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	var addressed []*feed
	for _, f := range r.feeds {
		if isAddressed(f) {
			addressed = append(addressed, f)
		}
	}
	return addressed, nil
}

// CloseUnlessIn closes the feeds whose route is not a path of cfg anymore.
func (r *FeedRegistry) CloseUnlessIn(cfg *Config) {
	r.closeIf(func(f *feed) bool {
		return !hasPath(cfg, f.route)
	})
}

// CloseAll closes all feeds, e.g. when the API is removed.
func (r *FeedRegistry) CloseAll() {
	r.closeIf(func(*feed) bool { return true })
}

func (r *FeedRegistry) closeIf(cond func(f *feed) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var open []*feed
	for _, f := range r.feeds {
		if cond(f) {
			f.close()
		} else {
			open = append(open, f)
		}
	}
	r.feeds = open
}

func hasPath(cfg *Config, route string) bool {
	if cfg.Paths == nil {
		return false
	}
	_, ok := cfg.Paths.Get(route)
	return ok
}

// HasRoute reports whether path is a route of cfg, either as template or as a concrete path.
func HasRoute(cfg *Config, path string) bool {
	path = trimTrailingSlash(path)
	if hasPath(cfg, path) {
		return true
	}
	_, ok := findPath(path, cfg.Paths)
	return ok
}
