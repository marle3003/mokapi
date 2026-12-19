package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/runtime/metrics"
	"mokapi/try"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// receivedWebhook is what the receiver of the webhook got.
type receivedWebhook struct {
	method      string
	requestURI  string
	cookie      string
	signature   string
	contentType string
	body        string
}

// WebhookSuite runs the spec and script of the webhook page (docs/http/webhooks.md) and checks
// them with a receiver that records the webhook. The page shows fixed ports, the test replaces
// the placeholders __HTTP__ and __RECEIVER__ because the ports are only known at runtime.
type WebhookSuite struct {
	BaseSuite
	baseUrl  string
	received chan receivedWebhook
}

func (suite *WebhookSuite) SetupSuite() {
	t := suite.T()

	suite.received = make(chan receivedWebhook, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		suite.received <- receivedWebhook{
			method:      r.Method,
			requestURI:  r.RequestURI,
			cookie:      r.Header.Get("Cookie"),
			signature:   r.Header.Get("X-Signature"),
			contentType: r.Header.Get("Content-Type"),
			body:        string(b),
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(receiver.Close)

	httpPort := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)

	// the ports are only known at runtime
	dir := t.TempDir()
	for _, file := range []string{"openapi.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("webhook", file))
		require.NoError(t, err)
		content = bytes.ReplaceAll(content, []byte("__HTTP__"), []byte(fmt.Sprint(httpPort)))
		content = bytes.ReplaceAll(content, []byte("__RECEIVER__"), []byte(receiver.URL))
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	// without the script the mock answers /pets with generated data and sends no webhook,
	// so the receiver shows that the script is active
	try.WaitFor(t, func() bool {
		res, err := http.Post(suite.baseUrl+"/pets", "application/json", nil)
		if err != nil {
			return false
		}
		_ = res.Body.Close()
		select {
		case <-suite.received:
			return true
		default:
			return false
		}
	})
}

// TestScriptSendsWebhookAfterRequest verifies that a request to /pets makes the script send the
// webhook with query, cookie, header and body as defined in the spec, and that the script gets
// the status code of the receiver.
func (suite *WebhookSuite) TestScriptSendsWebhookAfterRequest() {
	try.Request(suite.T(), http.MethodPost, suite.baseUrl+"/pets", nil, nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			require.JSONEq(t, `{"webhookStatus": 202}`, body)
		}))

	got := <-suite.received
	suite.Equal(http.MethodPost, got.method)
	suite.Equal("/hooks?source=mokapi&event=created", got.requestURI)
	suite.Equal("session=abc", got.cookie)
	suite.Equal("sig", got.signature)
	suite.Equal("application/json", got.contentType)
	suite.JSONEq(`{"id": 1}`, got.body)
}

// TestWebhookCallIsLoggedAsEvent verifies that a webhook sent by the script is shown in the
// dashboard: the API lists the webhook and the call is an event with the script that sent it.
func (suite *WebhookSuite) TestWebhookCallIsLoggedAsEvent() {
	t := suite.T()
	eventsUrl := fmt.Sprintf("http://127.0.0.1:%d/api/events?traits[namespace]=http&traits[webhook]=newPet", suite.cfg.Api.Port)
	before := suite.webhookEvents(eventsUrl).Total

	try.Request(t, http.MethodPost, suite.baseUrl+"/pets", nil, nil, try.HasStatusCode(http.StatusOK))
	<-suite.received

	var page webhookEventPage
	try.WaitFor(t, func() bool {
		page = suite.webhookEvents(eventsUrl)
		return page.Total == before+1
	})
	e := page.Items[0]
	suite.Equal("Petstore", e.Traits["name"])
	suite.Equal("newPet", e.Traits["webhook"])
	suite.Equal("POST", e.Traits["method"])
	suite.Contains(e.Data.Request.Url, "/hooks?source=mokapi&event=created")
	suite.Equal(http.StatusAccepted, e.Data.Response.StatusCode)
	// like the script of a Kafka message, the event refers to the config of the script by its id
	try.GetRequest(t, fmt.Sprintf("http://127.0.0.1:%d/api/configs/%s", suite.cfg.Api.Port, e.Data.Script), nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			var c struct {
				Url string `json:"url"`
			}
			require.NoError(t, json.Unmarshal([]byte(body), &c))
			require.True(t, strings.HasSuffix(c.Url, "script.js"), c.Url)
		}))

	try.GetRequest(t, fmt.Sprintf("http://127.0.0.1:%d/api/services/http/Petstore", suite.cfg.Api.Port), nil,
		try.HasStatusCode(http.StatusOK),
		try.AssertBody(func(t *testing.T, body string) {
			var info struct {
				Webhooks []struct {
					Name string `json:"name"`
				} `json:"webhooks"`
			}
			require.NoError(t, json.Unmarshal([]byte(body), &info))
			require.Len(t, info.Webhooks, 1)
			require.Equal(t, "newPet", info.Webhooks[0].Name)
		}))
}

// TestWebhookCallIsNotCountedAsRequest verifies that the HTTP request metrics count the incoming
// request to /pets but not the webhook the script sends because of it.
func (suite *WebhookSuite) TestWebhookCallIsNotCountedAsRequest() {
	requests := suite.cmd.App.Monitor.Http.RequestCounter
	before := requests.Sum(metrics.NewQuery())

	try.Request(suite.T(), http.MethodPost, suite.baseUrl+"/pets", nil, nil, try.HasStatusCode(http.StatusOK))
	<-suite.received

	suite.Equal(before+1, requests.Sum(metrics.NewQuery()))
}

type webhookEventPage struct {
	Total int `json:"total"`
	Items []struct {
		Traits map[string]string `json:"traits"`
		Data   struct {
			Request struct {
				Url string `json:"url"`
			} `json:"request"`
			Response struct {
				StatusCode int `json:"statusCode"`
			} `json:"response"`
			Script string `json:"script"`
		} `json:"data"`
	} `json:"items"`
}

func (suite *WebhookSuite) webhookEvents(url string) webhookEventPage {
	suite.T().Helper()
	res, err := http.Get(url)
	suite.Require().NoError(err)
	defer func() { _ = res.Body.Close() }()
	var page webhookEventPage
	suite.Require().NoError(json.NewDecoder(res.Body).Decode(&page))
	return page
}
