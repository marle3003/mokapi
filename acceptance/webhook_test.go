package acceptance

import (
	"bytes"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
