package service_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/engine/callchain"
	"mokapi/providers/openapi"
	"mokapi/runtime/events"
	"mokapi/server/cert"
	"mokapi/server/service"
	"mokapi/try"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// A request that a script sent to its own mock is part of the call the script waits for. The
// server tells by the address of the connection and lets the goroutine of the request work for
// the call, so the event loop can find it.

// callSpy remembers the call of the goroutine that serves a request.
type callSpy struct {
	m     sync.Mutex
	calls []*callchain.Call
}

func (s *callSpy) handler() *testHandler {
	return &testHandler{f: func(rw http.ResponseWriter, r *http.Request) *openapi.HttpError {
		s.m.Lock()
		defer s.m.Unlock()
		s.calls = append(s.calls, callchain.Current())
		rw.WriteHeader(http.StatusOK)
		return nil
	}}
}

func (s *callSpy) seen() []*callchain.Call {
	s.m.Lock()
	defer s.m.Unlock()
	return append([]*callchain.Call(nil), s.calls...)
}

func newSpiedServer(t *testing.T, spy *callSpy) (s *service.HttpServer, port string) {
	t.Helper()
	logrus.SetOutput(io.Discard)
	port = fmt.Sprintf("%v", try.GetFreePort())
	s = service.NewHttpServer(port, &events.StoreManager{})
	require.NoError(t, s.AddOrUpdate(&service.HttpService{
		Url:     mustParseUrl("http://localhost"),
		Handler: spy.handler(),
		Name:    "foo",
	}))
	return s, port
}

func requestFrom(remoteAddr string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "http://localhost/", nil)
	req.RemoteAddr = remoteAddr
	return req
}

func TestHttpServer_RequestOfACall(t *testing.T) {
	t.Run("the goroutine works for the call while the handler runs", func(t *testing.T) {
		spy := &callSpy{}
		s, _ := newSpiedServer(t, spy)
		call, err := callchain.Begin("script")
		require.NoError(t, err)
		call.NoteAddress("127.0.0.1:50100")

		s.ServeHTTP(httptest.NewRecorder(), requestFrom("127.0.0.1:50100"))

		require.Equal(t, []*callchain.Call{call}, spy.seen())
		// only the address is left, the goroutine is free again
		require.Nil(t, callchain.Current())
		call.End()
		require.Equal(t, 0, callchain.Size())
	})

	t.Run("an unrelated request has no call", func(t *testing.T) {
		spy := &callSpy{}
		s, _ := newSpiedServer(t, spy)
		call, err := callchain.Begin("script")
		require.NoError(t, err)
		defer call.End()
		call.NoteAddress("127.0.0.1:50100")

		s.ServeHTTP(httptest.NewRecorder(), requestFrom("127.0.0.1:50101"))

		require.Equal(t, []*callchain.Call{nil}, spy.seen())
	})

	t.Run("the request of a call that has ended has no call", func(t *testing.T) {
		spy := &callSpy{}
		s, _ := newSpiedServer(t, spy)
		call, err := callchain.Begin("script")
		require.NoError(t, err)
		call.NoteAddress("127.0.0.1:50100")
		call.End()

		s.ServeHTTP(httptest.NewRecorder(), requestFrom("127.0.0.1:50100"))

		require.Equal(t, []*callchain.Call{nil}, spy.seen())
	})

	t.Run("the goroutine is free again after a handler panicked", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		s := service.NewHttpServer(fmt.Sprintf("%v", try.GetFreePort()), &events.StoreManager{})
		require.NoError(t, s.AddOrUpdate(&service.HttpService{
			Url: mustParseUrl("http://localhost"),
			Handler: &testHandler{f: func(http.ResponseWriter, *http.Request) *openapi.HttpError {
				panic("boom")
			}},
			Name: "foo",
		}))
		call, err := callchain.Begin("script")
		require.NoError(t, err)
		call.NoteAddress("127.0.0.1:50100")

		require.PanicsWithValue(t, "boom", func() {
			s.ServeHTTP(httptest.NewRecorder(), requestFrom("127.0.0.1:50100"))
		})

		require.Nil(t, callchain.Current())
		call.End()
		require.Equal(t, 0, callchain.Size())
	})
}

// noteLocalAddress makes the client tell the call about its connections, like the HTTP client of
// a script does.
func noteLocalAddress(call *callchain.Call) *http.Client {
	dialer := &net.Dialer{}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = nil
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, addr)
		if err == nil {
			call.NoteAddress(conn.LocalAddr().String())
		}
		return conn, err
	}
	return &http.Client{Transport: transport}
}

func TestHttpServer_RequestOfACallOverTheNetwork(t *testing.T) {
	t.Run("http", func(t *testing.T) {
		spy := &callSpy{}
		s, port := newSpiedServer(t, spy)
		require.NoError(t, s.Start())
		defer s.Stop()
		call, err := callchain.Begin("script")
		require.NoError(t, err)
		defer call.End()

		res, err := noteLocalAddress(call).Get("http://localhost:" + port + "/")

		require.NoError(t, err)
		_ = res.Body.Close()
		require.Equal(t, []*callchain.Call{call}, spy.seen())
	})

	t.Run("https", func(t *testing.T) {
		logrus.SetOutput(io.Discard)
		certStore, err := cert.NewStore(&static.Config{})
		require.NoError(t, err)
		port := fmt.Sprintf("%v", try.GetFreePort())
		s := service.NewHttpServerTls(port, certStore, &events.StoreManager{})
		spy := &callSpy{}
		require.NoError(t, s.AddOrUpdate(&service.HttpService{Url: mustParseUrl("https://localhost"), Handler: spy.handler(), Name: "foo"}))
		require.NoError(t, s.Start())
		defer s.Stop()
		call, err := callchain.Begin("script")
		require.NoError(t, err)
		defer call.End()
		client := noteLocalAddress(call)
		client.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true}

		res, err := client.Get("https://localhost:" + port + "/")

		require.NoError(t, err)
		_ = res.Body.Close()
		require.Equal(t, []*callchain.Call{call}, spy.seen())
	})

	t.Run("a redirect to the own API belongs to the call", func(t *testing.T) {
		spy := &callSpy{}
		s, port := newSpiedServer(t, spy)
		require.NoError(t, s.AddOrUpdate(&service.HttpService{
			Url: mustParseUrl("http://localhost/redirect"),
			Handler: &testHandler{f: func(rw http.ResponseWriter, r *http.Request) *openapi.HttpError {
				http.Redirect(rw, r, "/", http.StatusTemporaryRedirect)
				return nil
			}},
			Name: "redirect",
		}))
		require.NoError(t, s.Start())
		defer s.Stop()
		call, err := callchain.Begin("script")
		require.NoError(t, err)
		defer call.End()

		res, err := noteLocalAddress(call).Get("http://localhost:" + port + "/redirect")

		require.NoError(t, err)
		_ = res.Body.Close()
		require.Equal(t, []*callchain.Call{call}, spy.seen())
	})
}
