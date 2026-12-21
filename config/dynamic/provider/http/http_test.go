package http

import (
	"context"
	"encoding/pem"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/config/tls"
	"mokapi/safe"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func TestProvider_Start(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		init func() (static.HttpProvider, *httptest.Server)
		test func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error)
	}{
		{
			name: "invalid url",
			init: func() (static.HttpProvider, *httptest.Server) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

				cfg := static.HttpProvider{
					Urls: []string{":80"},
				}

				return cfg, server
			},
			test: func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error) {
				require.NoError(t, err)
				require.Equal(t, "invalid url: parse \":80\": missing protocol scheme", hook.LastEntry().Message)
			},
		},
		{
			name: "invalid poll interval",
			init: func() (static.HttpProvider, *httptest.Server) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

				cfg := static.HttpProvider{
					Urls:         []string{server.URL},
					PollInterval: ":8",
				}

				return cfg, server
			},
			test: func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error) {
				require.EqualError(t, err, "unable to parse interval \":8\": time: invalid duration \":8\"")
			},
		},
		{
			name: "not status OK",
			init: func() (static.HttpProvider, *httptest.Server) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(400)
				}))

				cfg := static.HttpProvider{
					Urls: []string{server.URL},
				}

				return cfg, server
			},
			test: func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error) {
				require.NoError(t, err)
				time.Sleep(1 * time.Second)
				require.Equal(t, fmt.Sprintf("request to %v failed: received non-ok response code: 400", url), hook.LastEntry().Message)
			},
		},
		{
			name: "update file",
			init: func() (static.HttpProvider, *httptest.Server) {
				content := [][]byte{[]byte("foobar"), []byte("success")}
				i := 0

				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusOK)
					w.Write(content[i])
					i++
				}))

				cfg := static.HttpProvider{
					Urls:         []string{server.URL},
					PollInterval: "3s",
				}

				return cfg, server
			},
			test: func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error) {
				require.NoError(t, err)
				timeout := time.After(time.Second)
				var modTime time.Time
				select {
				case e := <-ch:
					require.Equal(t, url, e.Config.Info.Url.String())
					require.Equal(t, "foobar", string(e.Config.Raw))
					modTime = e.Config.Info.Time
				case <-timeout:
					t.Fatal("timeout while waiting for http event")
					return
				}
				timeout = time.After(6 * time.Second)
				select {
				case e := <-ch:
					require.Equal(t, url, e.Config.Info.Url.String())
					require.Equal(t, "success", string(e.Config.Raw))
					require.True(t, e.Config.Info.Time.After(modTime), "time of update must be after")
				case <-timeout:
					t.Fatal("timeout while waiting for http event")
					return
				}
			},
		},
		{
			name: "poll timeout reached",
			init: func() (static.HttpProvider, *httptest.Server) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					time.Sleep(6 * time.Second)
				}))

				cfg := static.HttpProvider{
					Urls:         []string{server.URL},
					PollInterval: "30s",
				}

				return cfg, server
			},
			test: func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error) {
				require.NoError(t, err)
				time.Sleep(6 * time.Second)
				require.Equal(t, fmt.Sprintf("request to %v failed: request has timed out", url), hook.LastEntry().Message)
			},
		},
		{
			name: "change poll timeout to 2s",
			init: func() (static.HttpProvider, *httptest.Server) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					time.Sleep(4 * time.Second)
				}))

				cfg := static.HttpProvider{
					Urls:         []string{server.URL},
					PollTimeout:  "2s",
					PollInterval: "30s",
				}

				return cfg, server
			},
			test: func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error) {
				require.NoError(t, err)
				time.Sleep(3 * time.Second)
				require.Equal(t, fmt.Sprintf("request to %v failed: request has timed out", url), hook.LastEntry().Message)
			},
		},
		{
			name: "content type",
			init: func() (static.HttpProvider, *httptest.Server) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte("foo: bar"))
				}))

				cfg := static.HttpProvider{
					Urls: []string{server.URL},
				}

				return cfg, server
			},
			test: func(t *testing.T, url string, ch chan dynamic.ConfigEvent, hook *test.Hook, err error) {
				require.NoError(t, err)
				c := <-ch
				require.Equal(t, "foo: bar", string(c.Config.Raw))
				require.Equal(t, "application/json", c.Config.Info.ContentType)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			hook := test.NewGlobal()

			cfg, server := tc.init()
			defer server.Close()

			pool := safe.NewPool(context.Background())
			defer pool.Stop()
			p := New(cfg)
			ch := make(chan dynamic.ConfigEvent)
			err := p.Start(ch, pool)

			tc.test(t, cfg.Urls[0], ch, hook, err)
		})
	}
}

func TestNew(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		test func(t *testing.T)
	}{
		{
			name: "invalid root CA",
			test: func(t *testing.T) {
				logrus.SetOutput(io.Discard)
				hook := test.NewGlobal()

				New(static.HttpProvider{Ca: "foo"})

				require.Equal(t, "failed to use CA certification for http provider: failed to parse CA cert: x509: malformed certificate", hook.LastEntry().Message)
			},
		},
		{
			name: "invalid proxy URL",
			test: func(t *testing.T) {
				logrus.SetOutput(io.Discard)
				hook := test.NewGlobal()

				New(static.HttpProvider{Proxy: ":8000"})

				require.Equal(t, "invalid proxy url :8000: parse \":8000\": missing protocol scheme", hook.LastEntry().Message)
			},
		},
		{
			name: "invalid poll timeout",
			test: func(t *testing.T) {
				logrus.SetOutput(io.Discard)
				hook := test.NewGlobal()

				New(static.HttpProvider{PollTimeout: ":3"})

				require.Equal(t, "invalid poll timeout argument ':3', using default: time: invalid duration \":3\"", hook.LastEntry().Message)
				require.Equal(t, logrus.WarnLevel, hook.LastEntry().Level)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			tc.test(t)
		})
	}
}

func TestProxy(t *testing.T) {
	logrus.SetOutput(io.Discard)
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "GET", r.Method, "CONNECT is only used with https")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("foo"))
	}))
	defer server.Close()

	pool := safe.NewPool(context.Background())
	defer pool.Stop()

	ch := make(chan dynamic.ConfigEvent)
	p := New(static.HttpProvider{
		Urls:  []string{"http://foo.bar"},
		Proxy: server.URL,
	})
	err := p.Start(ch, pool)
	require.NoError(t, err)

	timeout := time.After(500 * time.Millisecond)
	var configs []*dynamic.Config
Loop:
	for {
		select {
		case e := <-ch:
			configs = append(configs, e.Config)
		case <-timeout:
			break Loop
		}
	}

	require.Equal(t, []byte("foo"), configs[0].Raw)
}

func TestTlsWithCA(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("foo"))
	}))
	defer server.Close()

	config := static.HttpProvider{
		Urls: []string{server.URL},
		Ca:   tls.FileOrContent(server.TLS.Certificates[0].Certificate[0]),
	}

	pool := safe.NewPool(context.Background())
	defer pool.Stop()

	ch := make(chan dynamic.ConfigEvent)
	p := New(config)
	err := p.Start(ch, pool)
	require.NoError(t, err)

	timeout := time.After(500 * time.Millisecond)
	var configs []*dynamic.Config
Loop:
	for {
		select {
		case e := <-ch:
			configs = append(configs, e.Config)
		case <-timeout:
			break Loop
		}
	}

	require.Equal(t, []byte("foo"), configs[0].Raw)
}

func TestTlsWithPemCA(t *testing.T) {
	t.Parallel()

	server := newTlsServer(t)
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(caFile, serverCertPem(server), 0600))

	configs := fetchConfigs(t, static.HttpProvider{
		Urls: []string{server.URL},
		Ca:   tls.FileOrContent(caFile),
	})

	require.NotEmpty(t, configs, "config must be fetched with a PEM encoded CA file")
	require.Equal(t, []byte("foo"), configs[0].Raw)
}

func TestTlsWithPemCABundle(t *testing.T) {
	t.Parallel()

	server := newTlsServer(t)
	other := newTlsServer(t)
	bundle := append(serverCertPem(other), serverCertPem(server)...)
	caFile := filepath.Join(t.TempDir(), "bundle.pem")
	require.NoError(t, os.WriteFile(caFile, bundle, 0600))

	configs := fetchConfigs(t, static.HttpProvider{
		Urls: []string{server.URL},
		Ca:   tls.FileOrContent(caFile),
	})

	require.NotEmpty(t, configs, "server certificate must be trusted although it is not the first in the bundle")
	require.Equal(t, []byte("foo"), configs[0].Raw)
}

func TestTlsWithInlinePemCA(t *testing.T) {
	t.Parallel()

	server := newTlsServer(t)

	configs := fetchConfigs(t, static.HttpProvider{
		Urls: []string{server.URL},
		Ca:   tls.FileOrContent(serverCertPem(server)),
	})

	require.NotEmpty(t, configs, "config must be fetched with PEM content as CA")
	require.Equal(t, []byte("foo"), configs[0].Raw)
}

func TestTlsWithInvalidCA(t *testing.T) {
	logrus.SetOutput(io.Discard)
	hook := test.NewGlobal()

	server := newTlsServer(t)

	configs := fetchConfigs(t, static.HttpProvider{
		Urls: []string{server.URL},
		Ca:   tls.FileOrContent("not a certificate"),
	})

	require.Empty(t, configs, "invalid CA must not be trusted")
	var messages []string
	for _, e := range hook.AllEntries() {
		messages = append(messages, e.Message)
	}
	require.Contains(t, messages, "failed to use CA certification for http provider: failed to parse CA cert: x509: malformed certificate")
}

func newTlsServer(t *testing.T) *httptest.Server {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("foo"))
	}))
	t.Cleanup(server.Close)
	return server
}

func serverCertPem(server *httptest.Server) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.TLS.Certificates[0].Certificate[0]})
}

// fetchConfigs starts a provider and collects the configs it reads within a short time.
func fetchConfigs(t *testing.T, config static.HttpProvider) []*dynamic.Config {
	pool := safe.NewPool(context.Background())
	defer pool.Stop()

	ch := make(chan dynamic.ConfigEvent)
	p := New(config)
	require.NoError(t, p.Start(ch, pool))

	timeout := time.After(500 * time.Millisecond)
	var configs []*dynamic.Config
	for {
		select {
		case e := <-ch:
			configs = append(configs, e.Config)
		case <-timeout:
			return configs
		}
	}
}

func TestTlsWithSkipCertVerification(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("foo"))
	}))
	defer server.Close()

	config := static.HttpProvider{
		Urls:          []string{server.URL},
		TlsSkipVerify: true,
	}

	pool := safe.NewPool(context.Background())
	defer pool.Stop()

	ch := make(chan dynamic.ConfigEvent)
	p := New(config)
	err := p.Start(ch, pool)
	require.NoError(t, err)

	timeout := time.After(500 * time.Millisecond)
	var configs []*dynamic.Config
Loop:
	for {
		select {
		case e := <-ch:
			configs = append(configs, e.Config)
		case <-timeout:
			break Loop
		}
	}

	require.Equal(t, []byte("foo"), configs[0].Raw)
}

func TestTlsWithCertError(t *testing.T) {
	logrus.SetOutput(io.Discard)

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("foo"))
	}))
	defer server.Close()

	config := static.HttpProvider{
		Urls: []string{server.URL},
	}

	pool := safe.NewPool(context.Background())
	defer pool.Stop()

	hook := test.NewGlobal()

	ch := make(chan dynamic.ConfigEvent)
	p := New(config)
	err := p.Start(ch, pool)
	require.NoError(t, err)

	timeout := time.After(500 * time.Millisecond)
	var configs []*dynamic.Config
Loop:
	for {
		select {
		case e := <-ch:
			configs = append(configs, e.Config)
		case <-timeout:
			break Loop
		}
	}

	require.Len(t, configs, 0)
	require.Equal(t, logrus.ErrorLevel, hook.LastEntry().Level)
	require.Equal(t,
		fmt.Sprintf(`request to https://%v failed: Get "https://%v": tls: failed to verify certificate: x509: certificate signed by unknown authority`,
			server.Listener.Addr(),
			server.Listener.Addr()),
		hook.LastEntry().Message)
}

// serveContent serves the current value of content on every path.
func serveContent(t *testing.T, content *atomic.Value) *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(content.Load().(string)))
	}))
	t.Cleanup(server.Close)
	return server
}

func startPolling(t *testing.T, urls ...string) (*Provider, chan dynamic.ConfigEvent) {
	pool := safe.NewPool(context.Background())
	t.Cleanup(pool.Stop)

	ch := make(chan dynamic.ConfigEvent)
	p := New(static.HttpProvider{Urls: urls, PollInterval: "10ms"})
	require.NoError(t, p.Start(ch, pool))
	return p, ch
}

func nextEvent(t *testing.T, ch chan dynamic.ConfigEvent) dynamic.ConfigEvent {
	select {
	case e := <-ch:
		return e
	case <-time.After(2 * time.Second):
		require.FailNow(t, "timeout waiting for config event")
		return dynamic.ConfigEvent{}
	}
}

func requireNoEvent(t *testing.T, ch chan dynamic.ConfigEvent) {
	select {
	case e := <-ch:
		require.FailNow(t, "unexpected config event", "%v %v", e.Event, e.Name)
	case <-time.After(100 * time.Millisecond):
	}
}

// A $ref to a URL is read by the config watcher while the poll loop iterates the known files.
func TestProvider_ReadWhilePolling(t *testing.T) {
	logrus.SetOutput(io.Discard)
	var content atomic.Value
	content.Store("foo: bar")
	server := serveContent(t, &content)

	p, ch := startPolling(t, server.URL)
	go func() {
		for range ch {
		}
	}()

	for i := 0; i < 200; i++ {
		u, err := url.Parse(fmt.Sprintf("%v/ref-%d", server.URL, i))
		require.NoError(t, err)
		c, err := p.Read(u)
		require.NoError(t, err)
		require.NotNil(t, c)
	}
}

// A URL that was first read via Read is polled afterwards. It was already
// delivered to the reader, so the poll reports only later changes (as update).
func TestProvider_ReadUrlIsPolledAfterwards(t *testing.T) {
	logrus.SetOutput(io.Discard)
	var content atomic.Value
	content.Store("foo: bar")
	server := serveContent(t, &content)

	p, ch := startPolling(t, server.URL+"/main")
	require.Equal(t, dynamic.Create, nextEvent(t, ch).Event)

	ref, err := url.Parse(server.URL + "/ref")
	require.NoError(t, err)
	c, err := p.Read(ref)
	require.NoError(t, err)
	require.Equal(t, dynamic.SourceReference, c.SourceType)
	requireNoEvent(t, ch)

	content.Store("foo: changed")
	var names []string
	for len(names) < 2 {
		e := nextEvent(t, ch)
		require.Equal(t, dynamic.Update, e.Event)
		names = append(names, e.Name)
	}
	require.ElementsMatch(t, []string{server.URL + "/main", server.URL + "/ref"}, names)
}

// Read of a URL the provider already polls returns no config while the content
// is unchanged and does not disturb the events of the poll loop.
func TestProvider_ReadPolledUrl(t *testing.T) {
	logrus.SetOutput(io.Discard)
	var content atomic.Value
	content.Store("foo: bar")
	server := serveContent(t, &content)

	p, ch := startPolling(t, server.URL)
	e := nextEvent(t, ch)
	require.Equal(t, dynamic.Create, e.Event)
	require.Equal(t, server.URL, e.Name)

	u, err := url.Parse(server.URL)
	require.NoError(t, err)
	for i := 0; i < 50; i++ {
		c, err := p.Read(u)
		require.NoError(t, err)
		require.Nil(t, c)
	}
	requireNoEvent(t, ch)

	content.Store("foo: changed")
	e = nextEvent(t, ch)
	require.Equal(t, dynamic.Update, e.Event)
	require.Equal(t, server.URL, e.Name)
	requireNoEvent(t, ch)
}
