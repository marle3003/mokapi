package engine

import (
	"errors"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/callchain"
	"mokapi/engine/common"
	"mokapi/providers/openapi/openapitest"
	mokapiruntime "mokapi/runtime"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	r "github.com/stretchr/testify/require"
)

// A script that waits for a call sends its requests with a client that belongs to the call. A
// server of this process recognizes them by the address of the connection.

// callRecorder is a server that remembers the call of each request, like the HTTP server of Mokapi.
type callRecorder struct {
	m     sync.Mutex
	calls []*callchain.Call
}

func (c *callRecorder) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	c.m.Lock()
	c.calls = append(c.calls, callchain.FromAddress(req.RemoteAddr))
	c.m.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (c *callRecorder) seen() []*callchain.Call {
	c.m.Lock()
	defer c.m.Unlock()
	return append([]*callchain.Call(nil), c.calls...)
}

func newCall(t *testing.T) *callchain.Call {
	t.Helper()
	call, err := callchain.Begin("script")
	r.NoError(t, err)
	t.Cleanup(call.End)
	return call
}

func TestScriptHost_HttpClient_BelongsToACall(t *testing.T) {
	get := func(t *testing.T, url string, opts common.HttpClientOptions) error {
		req, _ := http.NewRequest(http.MethodGet, url, nil)
		res, err := newTestHost(nil).HttpClient(opts).Do(req)
		if err == nil {
			_ = res.Body.Close()
		}
		return err
	}

	t.Run("the server knows the connection", func(t *testing.T) {
		rec := &callRecorder{}
		server := httptest.NewServer(rec)
		defer server.Close()
		call := newCall(t)

		r.NoError(t, get(t, server.URL, common.HttpClientOptions{Call: call}))

		r.Equal(t, []*callchain.Call{call}, rec.seen())
	})

	t.Run("https", func(t *testing.T) {
		rec := &callRecorder{}
		server := httptest.NewTLSServer(rec)
		defer server.Close()
		call := newCall(t)

		r.NoError(t, get(t, server.URL, common.HttpClientOptions{Call: call, Insecure: true}))

		r.Equal(t, []*callchain.Call{call}, rec.seen())
	})

	t.Run("the connection after a redirect belongs to the call too", func(t *testing.T) {
		rec := &callRecorder{}
		target := httptest.NewServer(rec)
		defer target.Close()
		redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, target.URL, http.StatusTemporaryRedirect)
		}))
		defer redirect.Close()
		call := newCall(t)

		r.NoError(t, get(t, redirect.URL, common.HttpClientOptions{Call: call, MaxRedirects: 5}))

		r.Equal(t, []*callchain.Call{call}, rec.seen())
	})

	t.Run("a client without a call is unknown to the server", func(t *testing.T) {
		rec := &callRecorder{}
		server := httptest.NewServer(rec)
		defer server.Close()

		r.NoError(t, get(t, server.URL, common.HttpClientOptions{}))

		r.Equal(t, []*callchain.Call{nil}, rec.seen())
	})

	t.Run("no address is left after the call ended", func(t *testing.T) {
		server := httptest.NewServer(&callRecorder{})
		defer server.Close()
		call, err := callchain.Begin("script")
		r.NoError(t, err)

		r.NoError(t, get(t, server.URL, common.HttpClientOptions{Call: call}))
		call.End()

		r.Equal(t, 0, callchain.Size())
	})

	t.Run("a failing call ends the request at once", func(t *testing.T) {
		started := make(chan struct{})
		release := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			close(started)
			<-release
		}))
		defer server.Close()
		defer close(release)
		call := newCall(t)

		result := make(chan error, 1)
		go func() { result <- get(t, server.URL, common.HttpClientOptions{Call: call, Timeout: time.Minute}) }()
		<-started
		call.Fail(errors.New("boom"))

		select {
		case err := <-result:
			r.Error(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("the request did not end")
		}
	})
}

func TestScriptHost_Webhook_BelongsToACall(t *testing.T) {
	app := mokapiruntime.New(&static.Config{}, &dynamictest.Reader{})
	app.Http.Add(dynamictest.NewConfig(openapitest.NewConfig("3.1.0",
		openapitest.WithInfo("Petstore", "", ""),
		openapitest.WithWebhook("newPet",
			openapitest.WithOperation(http.MethodPost, openapitest.WithResponse(http.StatusOK)),
		),
	), dynamictest.WithInfo(dynamictest.NewConfigInfo(dynamictest.WithUrl("petstore.yml")))))
	sh := newTestHost(nil)
	sh.engine = &Engine{app: app}
	sh.sm = app.Events
	rec := &callRecorder{}
	server := httptest.NewServer(rec)
	defer server.Close()
	call := newCall(t)

	_, err := sh.Webhook("newPet", server.URL, common.WebhookArgs{}, common.HttpClientOptions{Call: call}, "")

	r.NoError(t, err)
	r.Equal(t, []*callchain.Call{call}, rec.seen())
}
