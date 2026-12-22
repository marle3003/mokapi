package openapi_test

import (
	"mokapi/engine/enginetest"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/providers/openapi/schema/schematest"
	"mokapi/runtime/events"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

// A request that does not match the specification answers 500, so that Mokapi's own error never
// collides with a 4xx response of the specification. It is logged at INFO because it comes from
// the client, a problem in the mock itself (e.g. no response defined) is logged at ERROR.
// The tests use the global logrus hook and therefore do not run in parallel.
func TestHandler_InvalidRequest(t *testing.T) {
	jsonResponse := openapitest.WithResponse(200,
		openapitest.WithContent("application/json", openapitest.WithSchema(schematest.New("string"))))
	postConfig := func(opts ...openapitest.OperationOptions) *openapi.Config {
		return openapitest.NewConfig("3.0", openapitest.WithInfo("Pets", "", ""),
			openapitest.WithPath("/pets", openapitest.WithOperation(http.MethodPost,
				append([]openapitest.OperationOptions{
					openapitest.WithRequestBody("", true, openapitest.WithRequestContent("application/json",
						openapitest.WithSchema(schematest.New("object", schematest.WithProperty("name", schematest.New("string")), schematest.WithRequired("name"))))),
				}, opts...)...)))
	}
	post := func(contentType, accept, body string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/pets", strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		return r
	}
	getPet := func(accept string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "http://localhost/pets/1", nil)
		r.Header.Set("Accept", accept)
		return r
	}

	testcases := []struct {
		name      string
		cfg       *openapi.Config
		r         *http.Request
		message   string
		wantLevel logrus.Level
	}{
		{
			name:      "unsupported Content-Type",
			cfg:       postConfig(jsonResponse),
			r:         post("text/plain", "", "hello"),
			message:   "Unsupported Content-Type: text/plain",
			wantLevel: logrus.InfoLevel,
		},
		{
			name:      "unsupported Accept",
			cfg:       petConfig(jsonResponse),
			r:         getPet("text/csv"),
			message:   "none of requests content type(s) are supported",
			wantLevel: logrus.InfoLevel,
		},
		{
			name:      "invalid body",
			cfg:       postConfig(jsonResponse),
			r:         post("application/json", "", `{"age": 3}`),
			message:   "required properties are missing: name",
			wantLevel: logrus.InfoLevel,
		},
		{
			name:      "invalid body wins over unsupported Accept",
			cfg:       postConfig(jsonResponse),
			r:         post("application/json", "text/csv", `{"age": 3}`),
			message:   "required properties are missing: name",
			wantLevel: logrus.InfoLevel,
		},
		{
			name:      "no response defined is a problem of the mock",
			cfg:       petConfig(openapitest.WithResponse(404)),
			r:         getPet("application/json"),
			message:   "neither success response",
			wantLevel: logrus.ErrorLevel,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			hook := test.NewGlobal()
			rr := httptest.NewRecorder()
			m := &events.StoreManager{}
			m.SetStore(10, events.NewTraits().WithNamespace("http"))
			h := openapi.NewHandler(tc.cfg, enginetest.HttpEventHandlerFunc(nil), m)

			err := h.ServeHTTP(rr, tc.r)

			require.Nil(t, err)
			require.Equal(t, http.StatusInternalServerError, rr.Code)
			require.Contains(t, rr.Body.String(), tc.message)
			require.Equal(t, tc.wantLevel, hook.LastEntry().Level)
			require.Contains(t, hook.LastEntry().Message, tc.message)
		})
	}

	t.Run("invalid parameter", func(t *testing.T) {
		h := openapi.NewHandler(petConfig(jsonResponse), enginetest.HttpEventHandlerFunc(nil), &events.StoreManager{})

		err := h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://localhost/pets/abc", nil))

		require.NotNil(t, err)
		require.Equal(t, http.StatusInternalServerError, err.StatusCode)
		require.Contains(t, err.Message, "petId")
	})
}
