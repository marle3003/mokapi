package openapi_test

import (
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHandler_Monitor(t *testing.T) {
	jsonResponse := openapitest.WithResponse(200,
		openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))))
	serve := func(cfg *openapi.Config, r *http.Request) (*monitor.Http, *openapi.HttpError, *httptest.ResponseRecorder) {
		m := monitor.NewHttp()
		r = r.WithContext(monitor.NewHttpContext(r.Context(), m))
		rr := httptest.NewRecorder()
		err := openapi.NewHandler(cfg, enginetest.HttpEventHandlerFunc(nil), &events.StoreManager{}).ServeHTTP(rr, r)
		return m, err, rr
	}
	pet := func(path string) *http.Request {
		return httptest.NewRequest(http.MethodGet, "http://localhost"+path, nil)
	}
	byEndpoint := metrics.NewQuery(metrics.ByLabel("endpoint", "/pets/{petId}"))
	withoutEndpoint := metrics.NewQuery(metrics.ByLabel("endpoint", ""))

	t.Run("a request is counted for its endpoint", func(t *testing.T) {
		m, err, rr := serve(petConfig(jsonResponse), pet("/pets/1"))

		require.Nil(t, err)
		require.Equal(t, http.StatusOK, rr.Code)
		require.Equal(t, float64(1), m.RequestCounter.Sum(byEndpoint))
		require.Equal(t, float64(0), m.RequestErrorCounter.Sum(byEndpoint))
		require.Greater(t, m.LastRequest.Value(byEndpoint), float64(0))
	})

	t.Run("an error of the response is counted for its endpoint", func(t *testing.T) {
		r := pet("/pets/1")
		r.Header.Set("Accept", "text/csv")

		m, _, rr := serve(petConfig(jsonResponse), r)

		require.Equal(t, http.StatusInternalServerError, rr.Code)
		require.Equal(t, float64(1), m.RequestCounter.Sum(byEndpoint))
		require.Equal(t, float64(1), m.RequestErrorCounter.Sum(byEndpoint))
	})

	t.Run("no matching endpoint is counted as request and as error of the service when it is recorded", func(t *testing.T) {
		m, err, _ := serve(petConfig(jsonResponse), pet("/unknown"))

		require.NotNil(t, err)
		require.Equal(t, http.StatusNotFound, err.StatusCode)
		err.Record()
		require.Equal(t, float64(1), m.RequestCounter.Sum(metrics.NewQuery()))
		require.Equal(t, float64(1), m.RequestErrorCounter.Sum(metrics.NewQuery()))
		require.Equal(t, float64(1), m.RequestCounter.Sum(withoutEndpoint))
		require.Equal(t, float64(1), m.RequestErrorCounter.Sum(withoutEndpoint))
	})

	t.Run("method not allowed is counted as request and as error of the service when it is recorded", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/pets/1", nil)

		m, err, _ := serve(petConfig(jsonResponse), r)

		require.NotNil(t, err)
		require.Equal(t, http.StatusMethodNotAllowed, err.StatusCode)
		err.Record()
		require.Equal(t, float64(1), m.RequestCounter.Sum(metrics.NewQuery()))
		require.Equal(t, float64(1), m.RequestErrorCounter.Sum(metrics.NewQuery()))
		require.Equal(t, float64(1), m.RequestCounter.Sum(withoutEndpoint))
		require.Equal(t, float64(1), m.RequestErrorCounter.Sum(withoutEndpoint))
	})

	t.Run("an invalid parameter is counted as request and as error for its operation when it is recorded", func(t *testing.T) {
		m, err, _ := serve(petConfig(jsonResponse), pet("/pets/abc"))

		require.NotNil(t, err)
		err.Record()
		require.Equal(t, float64(1), m.RequestCounter.Sum(byEndpoint))
		require.Equal(t, float64(1), m.RequestErrorCounter.Sum(byEndpoint))
	})

	t.Run("method not allowed keeps its Allow header", func(t *testing.T) {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/pets/1", nil)

		_, err, _ := serve(petConfig(jsonResponse), r)

		require.NotNil(t, err)
		require.Equal(t, http.StatusMethodNotAllowed, err.StatusCode)
		require.Equal(t, []string{"GET"}, err.Header["Allow"])
	})
}

func TestHandler_ResponseHeaders(t *testing.T) {
	serve := func(opts ...openapitest.ResponseOptions) (*httptest.ResponseRecorder, []openapi.TraceStep) {
		cfg := petConfig(openapitest.WithResponse(200, append([]openapitest.ResponseOptions{
			openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))),
		}, opts...)...))
		return serveTraced(t, cfg, httptest.NewRequest(http.MethodGet, "http://localhost/pets/1", nil), nil)
	}

	t.Run("header is generated from its schema", func(t *testing.T) {
		rr, _ := serve(openapitest.WithResponseHeader("X-Total", "", schematest.New("integer", schematest.WithMinimum(5), schematest.WithMaximum(5))))

		require.Equal(t, "5", rr.Header().Get("X-Total"))
	})

	t.Run("header that is not resolved is skipped", func(t *testing.T) {
		rr, trace := serve(openapitest.UseResponseHeaderRef("X-Total", &openapi.HeaderRef{}))

		require.Equal(t, http.StatusOK, rr.Code)
		require.Empty(t, rr.Header().Get("X-Total"))
		require.Equal(t, openapi.TraceResponse, trace[len(trace)-1].Kind)
		require.Empty(t, trace[len(trace)-1].Error)
	})

	t.Run("header that can not be generated ends the trace with the response", func(t *testing.T) {
		rr, trace := serve(openapitest.WithResponseHeader("X-Total", "",
			schematest.New("integer", schematest.WithMinimum(10), schematest.WithMaximum(1))))

		require.Equal(t, http.StatusInternalServerError, rr.Code)
		last := trace[len(trace)-1]
		require.Equal(t, openapi.TraceResponse, last.Kind)
		require.Contains(t, last.Error, "set response header 'X-Total' failed")
	})
}
