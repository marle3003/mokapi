package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

type failingMarshaler struct{}

func (failingMarshaler) MarshalJSON() ([]byte, error) { return nil, errors.New("json failed") }
func (failingMarshaler) MarshalYAML() (any, error)    { return nil, errors.New("yaml failed") }

func TestWriteAsyncApi(t *testing.T) {
	unmarshalable := failingMarshaler{}

	t.Run("json", func(t *testing.T) {
		rr := httptest.NewRecorder()
		writeAsyncApi(rr, "json", map[string]string{"foo": "bar"})
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, "application/json", rr.Header().Get("Content-Type"))
		require.Equal(t, `{"foo":"bar"}`, rr.Body.String())
	})

	t.Run("yaml", func(t *testing.T) {
		rr := httptest.NewRecorder()
		writeAsyncApi(rr, "yaml", map[string]string{"foo": "bar"})
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, "application/yaml", rr.Header().Get("Content-Type"))
		require.Equal(t, "foo: bar\n", rr.Body.String())
	})

	t.Run("json encoding error", func(t *testing.T) {
		rr := httptest.NewRecorder()
		writeAsyncApi(rr, "json", unmarshalable)
		require.Equal(t, http.StatusInternalServerError, rr.Code)
		require.Contains(t, rr.Body.String(), "json failed")
	})

	t.Run("yaml encoding error", func(t *testing.T) {
		rr := httptest.NewRecorder()
		writeAsyncApi(rr, "yaml", unmarshalable)
		require.Equal(t, http.StatusInternalServerError, rr.Code)
		require.Contains(t, rr.Body.String(), "yaml failed")
	})

	t.Run("unknown extension keeps responding with an empty body", func(t *testing.T) {
		rr := httptest.NewRecorder()
		writeAsyncApi(rr, "xml", map[string]string{"foo": "bar"})
		require.Equal(t, http.StatusOK, rr.Code)
		require.Empty(t, rr.Body.String())
	})
}
