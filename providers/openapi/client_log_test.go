package openapi_test

import (
	"errors"
	"mokapi/providers/openapi"
	"mokapi/runtime/events"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewClientTraits(t *testing.T) {
	traits := openapi.NewClientTraits("script.js")

	require.Equal(t, "http", traits.GetNamespace())
	require.Equal(t, openapi.TypeClient, traits.Get("type"))
	require.Equal(t, "script.js", traits.GetName())
}

func TestNewClientLog(t *testing.T) {
	newRequest := func() *http.Request {
		u, _ := url.Parse("http://foo.bar/orders?id=1")
		return &http.Request{Method: http.MethodPost, URL: u, Header: http.Header{
			"Content-Type": {"application/json"},
			"X-Trace":      {"a", "b"},
		}}
	}

	t.Run("request and response", func(t *testing.T) {
		res := &http.Response{StatusCode: http.StatusCreated, Header: http.Header{"Content-Type": {"text/plain"}}}

		l := openapi.NewClientLog(newRequest(), []byte(`{"id":1}`), res, []byte("created"), 1500*time.Millisecond, nil)

		require.Equal(t, http.MethodPost, l.Request.Method)
		require.Equal(t, "http://foo.bar/orders?id=1", l.Request.Url)
		require.Equal(t, "application/json", l.Request.ContentType)
		require.Equal(t, `{"id":1}`, l.Request.Body)
		require.Len(t, l.Request.Parameters, 2, "headers are sorted by name")
		require.Equal(t, "Content-Type", l.Request.Parameters[0].Name)
		require.Equal(t, "header", l.Request.Parameters[0].Type)
		require.Equal(t, "a,b", *l.Request.Parameters[1].Raw)
		require.Equal(t, int64(1500), l.Duration)
		require.Equal(t, http.StatusCreated, l.Response.StatusCode)
		require.Equal(t, "created", l.Response.Body)
		require.Equal(t, 7, l.Response.Size)
		require.Empty(t, l.Error)
	})

	t.Run("failed request has the error and no response", func(t *testing.T) {
		l := openapi.NewClientLog(newRequest(), nil, nil, nil, time.Second, errors.New("connection refused"))

		require.Nil(t, l.Response)
		require.Equal(t, "connection refused", l.Error)
		require.Equal(t, &events.Failure{Status: "Not delivered", Reason: "connection refused"}, l.Failure())
	})
}
