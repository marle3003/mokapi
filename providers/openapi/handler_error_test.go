package openapi

import (
	"context"
	"errors"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func TestWriteError(t *testing.T) {
	t.Run("headers of an HttpError are written", func(t *testing.T) {
		rr := httptest.NewRecorder()
		err := newMethodNotAllowedErrorf([]string{"GET", "PUT"}, "not allowed")

		writeError(rr, httptest.NewRequest(http.MethodPost, "http://localhost/foo", nil), err, "api")

		require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
		require.Equal(t, []string{"GET", "PUT"}, rr.Header().Values("Allow"))
	})

	t.Run("an error that is no HttpError is a server error", func(t *testing.T) {
		rr := httptest.NewRecorder()

		writeError(rr, httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil), errors.New("boom"), "api")

		require.Equal(t, http.StatusInternalServerError, rr.Code)
		require.Equal(t, "boom\n", rr.Body.String())
	})

	t.Run("a request without endpoint is counted without endpoint label", func(t *testing.T) {
		m := monitor.NewHttp()
		r := httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil)
		r = r.WithContext(monitor.NewHttpContext(context.Background(), m))

		writeError(httptest.NewRecorder(), r, errors.New("boom"), "api")

		require.Equal(t, float64(1), m.RequestErrorCounter.Sum(metrics.NewQuery(metrics.ByLabel("service", "api"), metrics.ByLabel("endpoint", ""))))
	})

	// no t.Parallel(): the logrus hook is global
	t.Run("an invalid request is logged at info", func(t *testing.T) {
		hook := test.NewGlobal()

		writeError(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil), newInvalidRequestErrorf("invalid %s", "request"), "api")

		require.Equal(t, logrus.InfoLevel, hook.LastEntry().Level)
	})

	t.Run("an invalid request answers a server error", func(t *testing.T) {
		rr := httptest.NewRecorder()

		writeError(rr, httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil), newInvalidRequestErrorf("invalid %s", "request"), "api")

		require.Equal(t, http.StatusInternalServerError, rr.Code)
	})

	t.Run("any other server error is logged at error", func(t *testing.T) {
		hook := test.NewGlobal()

		writeError(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil), errors.New("boom"), "api")

		require.Equal(t, logrus.ErrorLevel, hook.LastEntry().Level)
	})

	// the event of the request has the status and the error, so the line is only written to the log
	t.Run("the line of an invalid request is only written", func(t *testing.T) {
		hook := test.NewGlobal()

		writeError(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil), newInvalidRequestErrorf("invalid %s", "request"), "api")

		require.Equal(t, "HTTP request failed with status code 500: GET http://localhost/foo: invalid request", hook.LastEntry().Message)
		require.Equal(t, logrus.InfoLevel, hook.LastEntry().Level)
		require.True(t, events.IsLogOnly(hook.LastEntry()))
	})

	t.Run("the line of a server error is only written", func(t *testing.T) {
		hook := test.NewGlobal()

		writeError(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/foo", nil), errors.New("boom"), "api")

		require.Equal(t, "HTTP request failed with status code 500: GET http://localhost/foo: boom", hook.LastEntry().Message)
		require.Equal(t, logrus.ErrorLevel, hook.LastEntry().Level)
		require.True(t, events.IsLogOnly(hook.LastEntry()))
	})
}
