package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type PetStoreSuite struct {
	BaseSuite
	httpUrl, httpsUrl string
}

func (suite *PetStoreSuite) SetupSuite() {
	httpPort, httpsPort := try.GetFreePort(), try.GetFreePort()
	suite.httpUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	suite.httpsUrl = fmt.Sprintf("https://localhost:%d", httpsPort)
	dir := writeFixtures(suite.T(), "petstore",
		map[string]int{"HTTP": httpPort, "HTTPS": httpsPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	cfg.Api.Search.Enabled = true
	cfg.Api.Search.InMemory = true
	cfg.Api.Search.NumIndexWorker = 1
	suite.initCmd(cfg)

	waitForPort(suite.T(), fmt.Sprintf("127.0.0.1:%d", httpPort))
	waitForPort(suite.T(), fmt.Sprintf("localhost:%d", httpsPort))
}

func (suite *PetStoreSuite) TestApi() {
	suite.T().Run("CORS", func(t *testing.T) {
		try.GetRequest(t, fmt.Sprintf("http://127.0.0.1:%v", suite.cfg.Api.Port),
			nil,
			try.HasStatusCode(http.StatusOK),
			try.HasHeader("Access-Control-Allow-Origin", "*"))
	})

	suite.T().Run("get Swagger HTTP service", func(t *testing.T) {
		try.GetRequest(t, fmt.Sprintf("http://127.0.0.1:%v/api/services/http/Swagger%%20Petstore", suite.cfg.Api.Port),
			nil,
			try.HasStatusCode(http.StatusOK),
			try.BodyContains(`{"name":"Swagger Petstore","description":"This is a sample server Petstore server.  You can find out more about `),
			try.BodyMatch(`"configs":\[{"id":".*","url":".*\/openapi\.yml","provider":"file","time":".*"}\]`),
		)
	})
}

func (suite *PetStoreSuite) TestJsHttpHandler() {
	// ensure scripts are executed
	time.Sleep(4 * time.Second)
	try.GetRequest(suite.T(), suite.httpUrl+"/pet/2",
		map[string]string{"Accept": "application/json", "api_key": "123"},
		try.HasStatusCode(http.StatusNotFound),
		try.HasBody(""))

	try.GetRequest(suite.T(), suite.httpUrl+"/pet/3",
		map[string]string{"Accept": "application/json", "api_key": "123"},
		try.HasStatusCode(http.StatusNotFound),
		try.HasBody(""))

	try.GetRequest(suite.T(), suite.httpUrl+"/pet/4",
		map[string]string{"Accept": "application/json", "api_key": "123"},
		try.HasStatusCode(http.StatusInternalServerError),
		try.HasBody("HTTP body marshalling failed.\n\nBody: {}\n\n1 validation error:\n\t- /: required properties are missing: name, photoUrls (required)\n"))

	// use generated data but change pet's name
	try.GetRequest(suite.T(), suite.httpUrl+"/pet/5",
		map[string]string{"Accept": "application/json", "api_key": "123"},
		try.HasStatusCode(http.StatusOK),
		try.BodyContains(`"name":"Zoe"`))

	// test http metrics
	try.GetRequest(suite.T(), fmt.Sprintf("http://127.0.0.1:%d/api/metrics/http?path=/pet/{petId}", suite.cfg.Api.Port), nil,
		try.BodyContains(`http_requests_total{service=\"Swagger Petstore\",endpoint=\"/pet/{petId}\",method=\"GET\"}","value":4}`),
	)
}

func (suite *PetStoreSuite) TestNewJsHttpHandler() {
	time.Sleep(4 * time.Second)
	try.GetRequest(suite.T(), suite.httpUrl+"/pet/findByStatus?status=sold",
		map[string]string{"Accept": "application/json", "api_key": "123"},
		try.HasStatusCode(http.StatusOK),
		try.HasBody(`[{"name":"Zoe","photoUrls":[]}]`))
}

func (suite *PetStoreSuite) TestLuaFile() {
	// ensure scripts are executed
	time.Sleep(2 * time.Second)
	try.GetRequest(suite.T(), suite.httpUrl+"/pet/findByStatus?status=available&status=pending",
		map[string]string{"Accept": "application/json", "Authorization": "foo"},
		try.HasStatusCode(http.StatusOK),
		try.HasBody("[{\"name\":\"Gidget\",\"photoUrls\":[\"http://www.pets.com/gidget.png\"],\"status\":\"pending\"},{\"name\":\"Max\",\"photoUrls\":[\"http://www.pets.com/max.png\"],\"status\":\"available\"}]"))
}

func (suite *PetStoreSuite) TestGetOrderById() {
	seedGenerator(suite.T(), 11)

	try.GetRequest(suite.T(), suite.httpUrl+"/store/order/1",
		map[string]string{"Accept": "application/json"},
		try.HasStatusCode(http.StatusOK),
		try.HasBody(`{"petId":47057,"shipDate":"1995-11-16T10:19:08Z","status":"placed","complete":true}`))

	try.GetRequest(suite.T(), suite.httpsUrl+"/store/order/10",
		map[string]string{"Accept": "application/json"},
		try.HasStatusCode(http.StatusOK),
		// properties like id or petId are optional
		try.HasBody(`{"id":50660,"petId":89957,"quantity":53,"shipDate":"1981-01-14T21:14:21Z","complete":true}`))
}

func (suite *PetStoreSuite) TestInvalidRequestAnswersServerError() {
	// the specification defines a 400 for GET /store/order/{orderId}, so Mokapi's own error must
	// not use it. /pet/{petId} is avoided because TestJsHttpHandler counts its requests.
	suite.T().Run("invalid path parameter", func(t *testing.T) {
		try.GetRequest(t, suite.httpUrl+"/store/order/abc",
			map[string]string{"Accept": "application/json"},
			try.HasStatusCode(http.StatusInternalServerError),
			try.BodyContains("orderId"))
	})

	suite.T().Run("unsupported Content-Type", func(t *testing.T) {
		try.Request(t, http.MethodPost, suite.httpUrl+"/pet",
			map[string]string{"Content-Type": "text/plain"},
			strings.NewReader("hello"),
			try.HasStatusCode(http.StatusInternalServerError),
			try.BodyContains("Unsupported Content-Type: text/plain"))
	})

	suite.T().Run("unsupported Accept", func(t *testing.T) {
		try.GetRequest(t, suite.httpUrl+"/store/order/1",
			map[string]string{"Accept": "text/csv"},
			try.HasStatusCode(http.StatusInternalServerError),
			try.BodyContains("none of requests content type(s) are supported"))
	})
}

func (suite *PetStoreSuite) TestInvalidRequestReportsViolations() {
	const body = `{"name":"Cat","photoUrls":[1]}`
	try.Request(suite.T(), http.MethodPost, suite.httpUrl+"/pet",
		map[string]string{"Content-Type": "application/json"},
		strings.NewReader(body),
		try.HasStatusCode(http.StatusInternalServerError),
		try.HasHeader("Content-Type", "text/plain; charset=utf-8"),
		try.BodyContains("1 validation error:\n\t- /photoUrls/0: invalid type, expected string but got number (type)"))

	var violations any
	require.Eventually(suite.T(), func() bool {
		for _, e := range fetchEvents(suite.T(), suite.cfg.Api.Port, map[string]string{"namespace": "http", "name": "Swagger Petstore", "path": "/pet"}) {
			if request, ok := e.Data["request"].(map[string]any); ok && request["body"] == body {
				violations = e.Data["validationErrors"]
				return true
			}
		}
		return false
	}, 5*time.Second, 50*time.Millisecond)
	require.Equal(suite.T(), []any{map[string]any{
		"location": "request.body",
		"path":     "/photoUrls/0",
		"keyword":  "type",
		"message":  "invalid type, expected string but got number",
	}}, violations)
}

func (suite *PetStoreSuite) TestTls() {
	try.GetRequest(suite.T(), suite.httpsUrl+"/store/order/10",
		map[string]string{"Accept": "application/json"},
		try.HasStatusCode(http.StatusOK),
		try.IsTls("localhost"),
	)
}

func (suite *PetStoreSuite) TestEvents() {
	try.GetRequest(suite.T(), suite.httpUrl+"/user/bob",
		map[string]string{"Accept": "application/json"},
		try.HasStatusCode(http.StatusOK))

	try.GetRequest(suite.T(), fmt.Sprintf("http://127.0.0.1:%v/api/events?namespace=http&name=Swagger%%20Petstore&path=/user/{username}", suite.cfg.Api.Port),
		nil,
		try.HasStatusCode(http.StatusOK),
		try.BodyContains(fmt.Sprintf(`"url":"%s/user/bob"`, suite.httpUrl)))

	try.GetRequest(suite.T(), fmt.Sprintf("http://127.0.0.1:%v/api/search/query?q=type:event%%20event.traits.namespace=http", suite.cfg.Api.Port),
		nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			var data map[string]any
			err := json.Unmarshal([]byte(body), &data)
			assert.NoError(t, err)
			results := data["results"].([]any)
			assert.NotNil(t, results, "search result should contain results")
			assert.Greater(t, len(results), 0)
			evt, ok := results[0].(map[string]any)
			assert.True(t, ok, "event should be a map[string]any")
			assert.NotNil(t, evt)
			assert.Equal(t, "Event", evt["type"])
			assert.Equal(t, suite.httpUrl+"/user/bob", evt["title"])
			assert.Equal(t, "Swagger Petstore", evt["domain"])
			params := evt["params"].(map[string]any)
			assert.Len(t, params, 7)
			assert.Equal(t, "event", params["type"])
			assert.Equal(t, "http", params["traits.namespace"])
			assert.Equal(t, "Swagger Petstore", params["traits.name"])
			assert.Equal(t, "/user/{username}", params["traits.path"])
			assert.Equal(t, "GET", params["traits.method"])
			assert.Equal(t, "request", params["traits.type"])
			assert.Equal(t, "Swagger Petstore", params["traits.name"])
		}),
	)
}

// TestEvents_ResponseBody verifies that the dashboard event contains the body
// Mokapi sent, not only its size.
func (suite *PetStoreSuite) TestEvents_ResponseBody() {
	try.GetRequest(suite.T(), suite.httpUrl+"/user/alice",
		map[string]string{"Accept": "application/json"},
		try.HasStatusCode(http.StatusOK))

	try.GetRequest(suite.T(), fmt.Sprintf("http://127.0.0.1:%v/api/events?namespace=http&name=Swagger%%20Petstore&path=/user/{username}", suite.cfg.Api.Port),
		nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			var page struct {
				Items []struct {
					Data struct {
						Request struct {
							Url string `json:"url"`
						} `json:"request"`
						Response struct {
							Body string `json:"body"`
							Size int    `json:"size"`
						} `json:"response"`
					} `json:"data"`
				}
			}
			require.NoError(t, json.Unmarshal([]byte(body), &page))
			for _, e := range page.Items {
				if e.Data.Request.Url == suite.httpUrl+"/user/alice" {
					assert.Greater(t, e.Data.Response.Size, 0)
					assert.Len(t, e.Data.Response.Body, e.Data.Response.Size)
					return
				}
			}
			t.Fatal("event for /user/alice not found")
		}))
}

func (suite *PetStoreSuite) TestSearch_Paging() {
	time.Sleep(3 * time.Second)

	try.GetRequest(suite.T(), fmt.Sprintf("http://127.0.0.1:%v/api/search/query?q=api:%%22Swagger%%20Petstore%%22%%20type:http", suite.cfg.Api.Port),
		nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			var data map[string]any
			err := json.Unmarshal([]byte(body), &data)
			assert.NoError(t, err)
			assert.NotNil(t, data)

			assert.Equal(t, float64(35), data["total"])

			items := data["results"].([]any)
			assert.Len(t, items, 10)
			evt := items[0].(map[string]any)
			assert.Equal(t, "HTTP", evt["type"])
			assert.Equal(t, "Swagger Petstore", evt["title"])
			assert.NotContains(t, evt, "domain")
		}),
	)

	try.GetRequest(suite.T(), fmt.Sprintf("http://127.0.0.1:%v/api/search/query?q=api:%%22Swagger%%20Petstore%%22%%20type:http&index=1", suite.cfg.Api.Port),
		nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			var data map[string]any
			err := json.Unmarshal([]byte(body), &data)
			assert.NoError(t, err)
			assert.NotNil(t, data)

			assert.Equal(t, float64(35), data["total"])

			items := data["results"].([]any)
			assert.Len(t, items, 10)
			evt := items[0].(map[string]any)
			assert.Equal(t, "HTTP", evt["type"])
			assert.Equal(t, "/pet/{petId}", evt["title"])
			assert.Equal(t, "Swagger Petstore", evt["domain"])
		}),
	)
}

func (suite *PetStoreSuite) TestHealth() {
	try.GetRequest(suite.T(), fmt.Sprintf("http://127.0.0.1:%v/health", suite.cfg.Api.Port), nil,
		try.HasStatusCode(http.StatusOK),
		try.HasBody(`{"status":"healthy"}`),
	)
}
