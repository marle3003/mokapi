package openapi_test

import (
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// The events of requests that fail before an operation runs are stored like those of an
// operation, as events of the type request.
func TestHandler_ErrorEventsAreRequests(t *testing.T) {
	cfg := openapitest.NewConfig("3.0",
		openapitest.WithInfo("Pets", "", ""),
		openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodGet,
			openapitest.WithQueryParam("limit", true, openapitest.WithParamSchema(schematest.New("integer"))),
			openapitest.WithResponse(http.StatusOK),
		)),
	)
	testcases := []struct {
		name   string
		method string
		url    string
		status int
	}{
		{name: "no endpoint found", method: http.MethodGet, url: "http://localhost/unknown", status: http.StatusNotFound},
		{name: "method not allowed", method: http.MethodPost, url: "http://localhost/pets", status: http.StatusMethodNotAllowed},
		{name: "invalid parameter", method: http.MethodGet, url: "http://localhost/pets?limit=foo", status: http.StatusInternalServerError},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h := openapi.NewHandler(cfg, enginetest.NewEngine(), &events.StoreManager{})

			err := h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, tc.url, nil))

			require.NotNil(t, err)
			require.Equal(t, tc.status, err.StatusCode)
			require.Equal(t, "http", err.Traits.GetNamespace())
			require.Equal(t, "Pets", err.Traits.GetName())
			require.Equal(t, openapi.TypeRequest, err.Traits.Get("type"))
		})
	}
}
