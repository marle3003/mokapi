package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mokapi/api"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

// WebsocketScriptingSuite runs the script of the WebSocket scripting page
// (docs/websocket/scripting.md) unchanged and checks it with real WebSocket clients,
// as a mock developer would. Every test uses its own chat room, because all tests share one Mokapi.
type WebsocketScriptingSuite struct {
	BaseSuite
	httpPort, wsPort int
}

func (suite *WebsocketScriptingSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.wsPort = try.GetFreePort(), try.GetFreePort()
	ports := map[string]int{"HTTP": suite.httpPort, "WS": suite.wsPort}

	// the ports are only known at runtime
	dir := t.TempDir()
	for _, file := range []string{"asyncapi.yml", "openapi.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("websocket-scripting", file))
		require.NoError(t, err)
		for name, port := range ports {
			content = bytes.ReplaceAll(content, []byte("__"+name+"__"), []byte(fmt.Sprint(port)))
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	waitForScript(t, suite.httpBaseUrl())
	try.WaitFor(t, func() bool { return isListening(suite.wsPort) })
}

func (suite *WebsocketScriptingSuite) httpBaseUrl() string {
	return fmt.Sprintf("http://127.0.0.1:%d", suite.httpPort)
}

// request sends a JSON body to the mocked HTTP API.
func (suite *WebsocketScriptingSuite) request(method, path, body string, checks ...try.ResponseCondition) {
	try.Request(suite.T(), method, suite.httpBaseUrl()+path,
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(body), checks...)
}

// connect opens a connection that is closed when the test ends.
func (suite *WebsocketScriptingSuite) connect(path string) *websocket.Conn {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, fmt.Sprintf("http://127.0.0.1:%d%s", suite.wsPort, path), nil)
	suite.Require().NoError(err)
	suite.T().Cleanup(func() { _ = c.CloseNow() })
	return c
}

// dial connects a client. A client in a chat room gets the welcome message first,
// dial reads it so that tests see only the messages they provoke.
func (suite *WebsocketScriptingSuite) dial(path string) *websocket.Conn {
	c := suite.connect(path)
	if strings.HasPrefix(path, "/chat/") {
		suite.receive(c, time.Second)
	}
	return c
}

func (suite *WebsocketScriptingSuite) send(c *websocket.Conn, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	suite.Require().NoError(c.Write(ctx, websocket.MessageText, []byte(message)))
}

// receive returns the next message of the client within the timeout.
func (suite *WebsocketScriptingSuite) receive(c *websocket.Conn, timeout time.Duration) string {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	_, data, err := c.Read(ctx)
	suite.Require().NoError(err)
	return string(data)
}

// receiveJSON skips messages until one equals the expected JSON. The periodic job pushes
// generated updates to every client of /updates at any time.
func (suite *WebsocketScriptingSuite) receiveJSON(c *websocket.Conn, expected string, timeout time.Duration) {
	var want any
	suite.Require().NoError(json.Unmarshal([]byte(expected), &want))
	deadline := time.Now().Add(timeout)
	for {
		var got any
		suite.Require().NoError(json.Unmarshal([]byte(suite.receive(c, time.Until(deadline))), &got))
		if reflect.DeepEqual(want, got) {
			return
		}
	}
}

// neverReceives reads for half a second and fails if the unwanted message arrives. Other
// messages, such as the periodic updates, are tolerated.
func (suite *WebsocketScriptingSuite) neverReceives(c *websocket.Conn, unwanted string) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			suite.Require().ErrorIs(err, context.DeadlineExceeded)
			return
		}
		suite.Require().NotEqual(unwanted, string(data))
	}
}

// receivesNothing waits half a second and checks that no message arrives.
func (suite *WebsocketScriptingSuite) receivesNothing(c *websocket.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, _, err := c.Read(ctx)
	suite.Require().ErrorIs(err, context.DeadlineExceeded)
}

// TestWelcomeMessageOnConnect verifies that a new client gets the welcome message of its room.
func (suite *WebsocketScriptingSuite) TestWelcomeMessageOnConnect() {
	c := suite.connect("/chat/room-welcome")

	suite.JSONEq(`{"user":"server","text":"Welcome to room-welcome"}`, suite.receive(c, time.Second))
}

// TestReplyGoesOnlyToSender verifies that the answer to /ping reaches the sender and not
// the other client in the room.
func (suite *WebsocketScriptingSuite) TestReplyGoesOnlyToSender() {
	sender := suite.dial("/chat/room-reply")
	other := suite.dial("/chat/room-reply")

	suite.send(sender, `{"user":"alice","text":"/ping"}`)

	suite.JSONEq(`{"user":"server","text":"pong"}`, suite.receive(sender, time.Second))
	suite.receivesNothing(other)
}

// TestBroadcastStaysInTheRoom verifies that a chat message reaches all clients of its room
// and no client of another room.
func (suite *WebsocketScriptingSuite) TestBroadcastStaysInTheRoom() {
	alice := suite.dial("/chat/room-a")
	bob := suite.dial("/chat/room-a")
	carol := suite.dial("/chat/room-b")
	message := `{"user":"alice","text":"Hello everyone"}`

	suite.send(alice, message)

	suite.JSONEq(message, suite.receive(alice, time.Second))
	suite.JSONEq(message, suite.receive(bob, time.Second))
	suite.receivesNothing(carol)
}

// TestCloseTellsTheOtherClients verifies that the remaining clients are told when a client leaves.
func (suite *WebsocketScriptingSuite) TestCloseTellsTheOtherClients() {
	leaving := suite.dial("/chat/room-leave")
	staying := suite.dial("/chat/room-leave")

	suite.Require().NoError(leaving.Close(websocket.StatusNormalClosure, ""))

	suite.JSONEq(`{"user":"server","text":"Someone left room-leave"}`, suite.receive(staying, time.Second))
}

// TestPeriodicMessageArrives verifies that every() pushes a generated update that is valid for the channel.
func (suite *WebsocketScriptingSuite) TestPeriodicMessageArrives() {
	c := suite.dial("/updates")

	var update struct {
		Symbol string  `json:"symbol"`
		Price  float64 `json:"price"`
	}
	suite.Require().NoError(json.Unmarshal([]byte(suite.receive(c, 15*time.Second)), &update))
	suite.Contains([]string{"ACME", "INIT", "UMBR"}, update.Symbol)
	suite.GreaterOrEqual(update.Price, 1.0)
	suite.LessOrEqual(update.Price, 500.0)
}

// TestHttpRequestPushesMessage verifies that POST /updates pushes the body to the clients of /updates.
func (suite *WebsocketScriptingSuite) TestHttpRequestPushesMessage() {
	c := suite.dial("/updates")
	update := `{"symbol":"ACME","price":42.5}`

	suite.request(http.MethodPost, "/updates", update, try.HasStatusCode(http.StatusNoContent))

	suite.receiveJSON(c, update, time.Second)
}

// TestInvalidClientMessageClosesWith1003 verifies that a client that sends an invalid message
// is disconnected with close code 1003 and the validation error as reason.
func (suite *WebsocketScriptingSuite) TestInvalidClientMessageClosesWith1003() {
	c := suite.dial("/chat/room-invalid")

	suite.send(c, `{"user":"alice"}`)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _, err := c.Read(ctx)
	suite.Require().Error(err)
	suite.Equal(websocket.StatusUnsupportedData, websocket.CloseStatus(err))
	suite.Contains(err.Error(), "required properties are missing: text")
}

// TestInvalidMessageFromScriptThrows verifies that send() throws an error the script can catch
// for an invalid message, that no client receives it, and that the dashboard logs it as invalid.
func (suite *WebsocketScriptingSuite) TestInvalidMessageFromScriptThrows() {
	c := suite.dial("/updates")

	invalid := `{"symbol":"ACME"}`
	suite.request(http.MethodPost, "/updates", invalid,
		try.HasStatusCode(http.StatusUnprocessableEntity),
		try.BodyContains("required properties are missing"))

	suite.neverReceives(c, invalid)
	var logged []map[string]any
	for _, event := range suite.messageEvents() {
		if _, ok := event["validationErrors"]; !ok {
			continue
		}
		message, ok := event["message"].(map[string]any)
		suite.Require().True(ok, "message event without message: %v", event)
		value, ok := message["value"].(string)
		suite.Require().True(ok, "message event without value: %v", event)
		if value == invalid {
			logged = append(logged, event)
		}
	}
	suite.Require().Len(logged, 1)
	suite.NotEmpty(logged[0]["script"])
}

// TestInvalidMessageFromScriptThrowsError verifies that the exception of send() is an Error
// whose message is the validation text, like the one of reply().
func (suite *WebsocketScriptingSuite) TestInvalidMessageFromScriptThrowsError() {
	suite.dial("/updates")

	suite.request(http.MethodPost, "/sim/send-error", `{"symbol":"ACME"}`,
		try.HasStatusCode(http.StatusUnprocessableEntity),
		try.BodyContains("true: "),
		try.BodyContains("required properties are missing"))
}

// messageEvents returns the data of all message events of the websocket namespace.
func (suite *WebsocketScriptingSuite) messageEvents() []map[string]any {
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/events?traits[namespace]=websocket&traits[type]=message&size=1000", suite.cfg.Api.Port))
	suite.Require().NoError(err)
	defer res.Body.Close()
	var page api.EventPage
	suite.Require().NoError(json.NewDecoder(res.Body).Decode(&page))

	var all []map[string]any
	for _, e := range page.Items {
		data, ok := e.Data.(map[string]any)
		suite.Require().True(ok, "unexpected event data: %v", e.Data)
		all = append(all, data)
	}
	return all
}

// TestInvalidReplyInConnectHandlerThrows verifies that reply() throws an error the script can
// catch, so that the client gets the valid fallback message and the connection stays open.
func (suite *WebsocketScriptingSuite) TestInvalidReplyInConnectHandlerThrows() {
	c := suite.connect("/strict/reply")

	var got map[string]any
	suite.Require().NoError(json.Unmarshal([]byte(suite.receive(c, 2*time.Second)), &got))
	suite.Equal("ACME", got["symbol"])
	suite.Contains(got["caught"], "required properties are missing")
}

// TestInvalidClientSendInMessageHandlerThrows verifies that event.client.send() throws an error
// the script can catch, and that the connection stays usable afterwards.
func (suite *WebsocketScriptingSuite) TestInvalidClientSendInMessageHandlerThrows() {
	c := suite.connect("/strict/send")

	suite.send(c, `{"symbol":"INIT","price":10}`)
	suite.JSONEq(`{"symbol":"ACME","price":2}`, suite.receive(c, 2*time.Second))
	suite.send(c, `{"symbol":"INIT","price":10}`)
	suite.JSONEq(`{"symbol":"ACME","price":2}`, suite.receive(c, 2*time.Second))
}
