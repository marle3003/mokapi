package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	scriptedPetName = "Garfield"
	delayedPetId    = 5
)

// HttpScriptingSuite runs the spec and script of the HTTP scripting page (docs/http/scripting.md)
// unchanged and checks them with a real HTTP client, as a mock developer would.
// Every task of the script uses its own pet ID, because all tests share one Mokapi.
type HttpScriptingSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *HttpScriptingSuite) SetupSuite() {
	t := suite.T()
	httpPort := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)

	// the port is only known at runtime
	dir := writeFixtures(t, "http-scripting", map[string]int{"HTTP": httpPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	// without the script the mock answers /pet/12 with generated data
	try.WaitFor(t, func() bool {
		res, err := http.Get(suite.baseUrl + "/pet/12")
		if err != nil {
			return false
		}
		defer res.Body.Close()
		var pet map[string]any
		return json.NewDecoder(res.Body).Decode(&pet) == nil && pet["name"] == scriptedPetName
	})
}

func (suite *HttpScriptingSuite) getPet(id int, conditions ...try.ResponseCondition) {
	try.Request(suite.T(), http.MethodGet, fmt.Sprintf("%s/pet/%d", suite.baseUrl, id), nil, nil, conditions...)
}

func (suite *HttpScriptingSuite) postPet(pet string, conditions ...try.ResponseCondition) {
	try.Request(suite.T(), http.MethodPost, suite.baseUrl+"/pet",
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(pet), conditions...)
}

// asPet parses the body of a response and checks the fields the spec requires.
func asPet(t *testing.T, body string) map[string]any {
	t.Helper()
	var pet map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &pet), body)
	require.Contains(t, pet, "name")
	require.Contains(t, pet, "photoUrls")
	return pet
}

func hasPet(check func(t *testing.T, pet map[string]any)) try.ResponseCondition {
	return try.AssertBody(func(t *testing.T, body string) { check(t, asPet(t, body)) })
}

// TestSpecificResponseForOneId verifies that only pet 12 gets the scripted answer.
func (suite *HttpScriptingSuite) TestSpecificResponseForOneId() {
	suite.getPet(12, try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) {
		require.JSONEq(t, `{"id": 12, "name": "Garfield", "photoUrls": ["https://example.com/garfield.png"], "status": "available"}`, body)
	}))

	suite.getPet(13, try.HasStatusCode(http.StatusOK), hasPet(func(t *testing.T, pet map[string]any) {
		require.NotEqual(t, scriptedPetName, pet["name"])
	}))
}

// TestGeneratedResponseIsChangedPartly verifies that the script sets one field and
// leaves the rest of the generated pet.
func (suite *HttpScriptingSuite) TestGeneratedResponseIsChangedPartly() {
	suite.getPet(10, try.HasStatusCode(http.StatusOK), hasPet(func(t *testing.T, pet map[string]any) {
		require.Equal(t, "Bello", pet["name"])
	}))
}

// TestErrorStatusForSpecificRequest verifies that the script answers pet 999 with 404 and no body.
func (suite *HttpScriptingSuite) TestErrorStatusForSpecificRequest() {
	suite.getPet(999, try.HasStatusCode(http.StatusNotFound), try.HasBody(""))
}

// TestOnlyRejectedRequestIsAFailedEvent verifies that a developer finds the request Mokapi
// rejected among the failed events, but not the 404 the script returns on purpose.
func (suite *HttpScriptingSuite) TestOnlyRejectedRequestIsAFailedEvent() {
	t := suite.T()
	suite.getPet(999, try.HasStatusCode(http.StatusNotFound))
	try.Request(t, http.MethodGet, suite.baseUrl+"/no-such-endpoint", nil, nil, try.HasStatusCode(http.StatusNotFound))

	// the event of a request is stored when the handler returns, which can be after the response
	var scripted, rejected *timelineEvent
	try.WaitFor(t, func() bool {
		scripted, rejected = nil, nil
		for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "http"}) {
			switch requestUrl(e) {
			case suite.baseUrl + "/pet/999":
				scripted = &e
			case suite.baseUrl + "/no-such-endpoint":
				rejected = &e
			}
		}
		return scripted != nil && rejected != nil
	})

	require.Nil(t, scripted.Failure)
	require.NotNil(t, rejected.Failure)
	require.Equal(t, "404 Not Found", rejected.Failure.Status)
	require.Contains(t, rejected.Failure.Reason, "no matching endpoint found")

	var failed []string
	for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "http"}, url.Values{"failed": {"true"}}) {
		require.NotNil(t, e.Failure)
		failed = append(failed, requestUrl(e))
	}
	require.Contains(t, failed, suite.baseUrl+"/no-such-endpoint")
	require.NotContains(t, failed, suite.baseUrl+"/pet/999")
}

func requestUrl(e timelineEvent) string {
	request, _ := e.Data["request"].(map[string]any)
	u, _ := request["url"].(string)
	return u
}

// TestResponseIsDelayed verifies that the script holds back the response of one pet.
func (suite *HttpScriptingSuite) TestResponseIsDelayed() {
	start := time.Now()

	suite.getPet(delayedPetId, try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) { asPet(t, body) }))

	suite.GreaterOrEqual(time.Since(start), 1900*time.Millisecond, "the response must be delayed")
}

// TestStateAcrossRequests verifies that a pet created with POST is returned by the following GET.
func (suite *HttpScriptingSuite) TestStateAcrossRequests() {
	suite.getPet(42, try.HasStatusCode(http.StatusOK), hasPet(func(t *testing.T, pet map[string]any) {
		require.NotEqual(t, "Tom", pet["name"])
	}))

	const created = `{"id": 42, "name": "Tom", "photoUrls": []}`
	suite.postPet(created, try.HasStatusCode(http.StatusCreated))

	suite.getPet(42, try.HasStatusCode(http.StatusOK), try.AssertBody(func(t *testing.T, body string) {
		require.JSONEq(t, created, body)
	}))
}

// TestMiddlewareAppliesToAllEndpoints verifies that use() sets the header on every response.
func (suite *HttpScriptingSuite) TestMiddlewareAppliesToAllEndpoints() {
	suite.getPet(13, try.HasStatusCode(http.StatusOK), try.HasHeader("Cache-Control", "no-store"))
	suite.getPet(999, try.HasStatusCode(http.StatusNotFound), try.HasHeader("Cache-Control", "no-store"))
	suite.postPet(`{"id": 43, "name": "Odie", "photoUrls": []}`,
		try.HasStatusCode(http.StatusCreated), try.HasHeader("Cache-Control", "no-store"))
}

// TestTraceShowsEveryHandlerThatRan verifies that the event data of a request lists every handler
// that was called in call order, also those that changed nothing, plus the decisions of Mokapi.
func (suite *HttpScriptingSuite) TestTraceShowsEveryHandlerThatRan() {
	t := suite.T()
	suite.getPet(13, try.HasStatusCode(http.StatusOK))

	data := suite.eventData("/pet/13")

	// actions stays as before: only the handler that changed something is listed
	require.Len(t, data["actions"], 1)

	trace, ok := data["trace"].([]any)
	require.True(t, ok, "event data has no trace: %v", data)
	var kinds []string
	var handlers []map[string]any
	for _, s := range trace {
		step := s.(map[string]any)
		kinds = append(kinds, step["kind"].(string))
		if step["kind"] == "handler" {
			handlers = append(handlers, step)
		}
	}
	require.Contains(t, kinds, "status")
	require.Contains(t, kinds, "data")
	require.Equal(t, "response", kinds[len(kinds)-1])

	status := firstStep(trace, "status")
	require.Equal(t, "firstSuccess", status["reason"])
	require.Equal(t, float64(200), status["statusCode"])

	// five handlers of GET /pet/{petId} and the middleware, in registration order
	require.Len(t, handlers, 6)
	for _, h := range handlers[:5] {
		require.Empty(t, h["changes"], "handler %v", h)
		require.NotContains(t, h, "action")
	}
	// the response before the first handler is stored once, like the response of an action
	require.Contains(t, handlers[0]["before"], `"statusCode":200`)
	for _, h := range handlers[1:] {
		require.NotContains(t, h, "before")
	}
	use := handlers[5]
	require.Equal(t, float64(0), use["action"])
	require.Equal(t, []any{map[string]any{
		"path": "headers.Cache-Control",
		"kind": "added",
		"new":  `"no-store"`,
	}}, use["changes"])
}

func firstStep(trace []any, kind string) map[string]any {
	for _, s := range trace {
		if step := s.(map[string]any); step["kind"] == kind {
			return step
		}
	}
	return nil
}

// eventData returns the data of the dashboard event of the GET request for a path of /pet/{petId}.
func (suite *HttpScriptingSuite) eventData(path string) map[string]any {
	t := suite.T()
	t.Helper()
	all := suite.eventsData(path)
	if len(all) == 0 {
		t.Fatalf("no event for %s", path)
	}
	return all[0]
}

// eventsData returns the data of the dashboard events of the GET requests for a path of /pet/{petId}.
func (suite *HttpScriptingSuite) eventsData(path string) []map[string]any {
	t := suite.T()
	t.Helper()
	var page struct {
		Items []struct {
			Id   string `json:"id"`
			Data struct {
				Request struct {
					Url string `json:"url"`
				} `json:"request"`
			} `json:"data"`
		} `json:"items"`
	}
	suite.getJSON(fmt.Sprintf("http://127.0.0.1:%d/api/events?traits[namespace]=http&traits[path]=%s&size=1000",
		suite.cfg.Api.Port, url.QueryEscape("/pet/{petId}")), &page)
	var all []map[string]any
	for _, e := range page.Items {
		if strings.HasSuffix(e.Data.Request.Url, path) {
			var event struct {
				Data map[string]any `json:"data"`
			}
			suite.getJSON(fmt.Sprintf("http://127.0.0.1:%d/api/events/%s", suite.cfg.Api.Port, e.Id), &event)
			all = append(all, event.Data)
		}
	}
	return all
}

func (suite *HttpScriptingSuite) getJSON(url string, v any) {
	t := suite.T()
	t.Helper()
	res, err := http.Get(url)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode, url)
	require.NoError(t, json.NewDecoder(res.Body).Decode(v))
}

// TestDashboardOverrideReplacesScriptedStatus verifies that an override set through the dashboard
// REST API wins over the status a script handler sets, holds the response back and is gone after removal.
func (suite *HttpScriptingSuite) TestDashboardOverrideReplacesScriptedStatus() {
	t := suite.T()
	overrideUrl := fmt.Sprintf("http://127.0.0.1:%d/api/services/http/%s/override?%s", suite.cfg.Api.Port,
		url.PathEscape("Pet Store"), url.Values{"method": {"get"}, "path": {"/pet/{petId}"}}.Encode())
	removeOverride := func() {
		try.Request(t, http.MethodDelete, overrideUrl, nil, nil, try.HasStatusCode(http.StatusNoContent))
	}
	defer removeOverride()

	suite.getPet(999, try.HasStatusCode(http.StatusNotFound))

	try.Request(t, http.MethodPut, overrideUrl, map[string]string{"Content-Type": "application/json"},
		strings.NewReader(`{"statusCode":200,"delay":300}`), try.HasStatusCode(http.StatusOK))

	var operations []map[string]any
	suite.getJSON(fmt.Sprintf("http://127.0.0.1:%d/api/services/http/%s/operations?%s", suite.cfg.Api.Port,
		url.PathEscape("Pet Store"), url.Values{"method": {"get"}, "path": {"/pet/{petId}"}}.Encode()), &operations)
	require.Len(t, operations, 1)
	override, ok := operations[0]["override"].(map[string]any)
	require.True(t, ok, "operation has no override: %v", operations[0])
	require.Equal(t, float64(200), override["statusCode"])

	start := time.Now()
	// the response is the one of the spec: nothing the handlers set is left, and Mokapi adds no marker
	suite.getPet(999, try.HasStatusCode(http.StatusOK), try.HasHeader("Cache-Control", ""),
		try.HasHeader("Content-Type", "application/json"), hasPet(func(t *testing.T, pet map[string]any) {}))
	require.GreaterOrEqual(t, time.Since(start), 300*time.Millisecond, "the response must be delayed")

	overridden := 0
	for _, data := range suite.eventsData("/pet/999") {
		if data["override"] != nil {
			overridden++
			require.Equal(t, map[string]any{"statusCode": float64(200), "delay": float64(300)}, data["override"])
			assertOverrideTraceStep(t, data["trace"])
		}
	}
	require.Equal(t, 1, overridden, "the log of the overridden request must say so")

	removeOverride()
	suite.getPet(999, try.HasStatusCode(http.StatusNotFound), try.HasBody(""))
}

// assertOverrideTraceStep checks that the trace ends with the Override step followed by the
// Response step, and that the Override step lists what it changed of the script's response.
func assertOverrideTraceStep(t *testing.T, trace any) {
	t.Helper()
	steps, ok := trace.([]any)
	require.True(t, ok, "event has no trace: %v", trace)
	require.GreaterOrEqual(t, len(steps), 2)
	last := steps[len(steps)-1].(map[string]any)
	require.Equal(t, "response", last["kind"])
	step := steps[len(steps)-2].(map[string]any)
	require.Equal(t, "override", step["kind"])
	require.Equal(t, float64(200), step["statusCode"])
	require.Equal(t, float64(300), step["delay"])
	changes, _ := step["changes"].([]any)
	require.Contains(t, changes, map[string]any{"path": "statusCode", "kind": "changed", "old": "404", "new": "200"})
	var removed []any
	for _, c := range changes {
		if c.(map[string]any)["kind"] == "removed" {
			removed = append(removed, c.(map[string]any)["path"])
		}
	}
	require.Contains(t, removed, "headers.Cache-Control")
}
