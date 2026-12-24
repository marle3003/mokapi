package acceptance

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"
)

const templatesDir = "playground-templates"

// PlaygroundTemplatesSuite runs the scripts of the templates of the dashboard playground
// unchanged, through the playground REST API, and checks the visible effect of each.
// The golden files <id>.ts in playground-templates/ are what the dashboard generates for the
// fixture APIs (see webui/src/composables/playground-templates.test.ts), so a template that
// doesn't run without changes fails here.
type PlaygroundTemplatesSuite struct {
	BaseSuite
	httpPort, kafkaPort, mqttPort, wsPort int
}

func (suite *PlaygroundTemplatesSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.kafkaPort = try.GetFreePort(), try.GetFreePort()
	suite.mqttPort, suite.wsPort = try.GetFreePort(), try.GetFreePort()
	dir := writeFixtures(t, templatesDir, map[string]int{
		"HTTP": suite.httpPort, "KAFKA": suite.kafkaPort, "MQTT": suite.mqttPort, "WS": suite.wsPort,
	})
	// the golden files are not part of the mocks, the tests run them in the playground
	golden, err := filepath.Glob(filepath.Join(dir, "*.ts"))
	require.NoError(t, err)
	for _, f := range golden {
		require.NoError(t, os.Remove(f))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Api.Playground = true
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	try.GetRequest(t, suite.httpUrl("/pets/1"), nil, try.HasStatusCode(http.StatusOK))
	try.WaitFor(t, func() bool {
		return isListening(suite.kafkaPort) && isListening(suite.mqttPort) && isListening(suite.wsPort)
	})
}

func (suite *PlaygroundTemplatesSuite) httpUrl(path string) string {
	return fmt.Sprintf("http://127.0.0.1:%d%s", suite.httpPort, path)
}

func (suite *PlaygroundTemplatesSuite) scriptUrl(name, suffix string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/api/playground/scripts/%s%s", suite.cfg.Api.Port, name, suffix)
}

// run starts the golden file of the template in the playground. The script is loaded after the
// request returns, so a test waits for the effect of the script. When the test ends, the script must
// still be running (a script that fails to load has the status error), then it is stopped, so the
// next template starts from the plain mocks.
func (suite *PlaygroundTemplatesSuite) run(id string) {
	t := suite.T()
	name := id + ".ts"
	source, err := os.ReadFile(filepath.Join(templatesDir, name))
	require.NoError(t, err)
	body, err := json.Marshal(map[string]string{"source": string(source)})
	require.NoError(t, err)

	try.Request(t, http.MethodPut, suite.scriptUrl(name, ""), map[string]string{"Content-Type": "application/json"},
		strings.NewReader(string(body)), try.HasStatusCode(http.StatusOK))

	t.Cleanup(func() {
		try.Request(t, http.MethodDelete, suite.scriptUrl(name, ""), nil, nil, try.HasStatusCode(http.StatusNoContent))
	})
	t.Cleanup(func() { require.Equal(t, "running", suite.status(name), "%s did not load", name) })
}

// status returns the status of a playground script, error if it failed to load.
func (suite *PlaygroundTemplatesSuite) status(name string) string {
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/playground/scripts", suite.cfg.Api.Port))
	suite.Require().NoError(err)
	defer func() { _ = res.Body.Close() }()
	var scripts []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	suite.Require().NoError(json.NewDecoder(res.Body).Decode(&scripts))
	for _, s := range scripts {
		if s.Name == name {
			if s.Error != nil {
				return s.Status + ": " + s.Error.Message
			}
			return s.Status
		}
	}
	return "unknown"
}

func (suite *PlaygroundTemplatesSuite) outputContains(id, message string) bool {
	res, err := http.Get(suite.scriptUrl(id+".ts", "/output"))
	suite.Require().NoError(err)
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	suite.Require().NoError(err)
	return strings.Contains(string(b), message)
}

func (suite *PlaygroundTemplatesSuite) TestTemplateChangeTheResponse() {
	suite.run("change-response")

	try.GetRequest(suite.T(), suite.httpUrl("/pets/1"), nil,
		try.HasStatusCode(http.StatusNotFound), try.BodyContains("Pet not found"))
}

func (suite *PlaygroundTemplatesSuite) TestTemplateSimulateAnErrorWithADelay() {
	suite.run("error-with-delay")

	start := time.Now()
	try.GetRequest(suite.T(), suite.httpUrl("/pets"), nil, try.HasStatusCode(http.StatusServiceUnavailable))
	suite.GreaterOrEqual(time.Since(start), time.Second)
}

func (suite *PlaygroundTemplatesSuite) TestTemplateMiddleware() {
	suite.run("middleware")

	try.GetRequest(suite.T(), suite.httpUrl("/pets/1"), nil,
		try.HasStatusCode(http.StatusOK), try.HasHeader("X-Handled-By", "Mokapi"))
	try.WaitFor(suite.T(), func() bool { return suite.outputContains("middleware", "GET /pets/1") })
}

func (suite *PlaygroundTemplatesSuite) TestTemplateKafkaMessageOnHttpRequest() {
	t := suite.T()
	partition := suite.cmd.App.Kafka.Get("Pet Events").Store.Topic("pets").Partition(0)
	start := partition.Offset()
	suite.run("kafka-on-request")

	// until the script is loaded, the request is answered by the mock alone
	try.WaitFor(t, func() bool {
		res, err := http.Post(suite.httpUrl("/pets"), "application/json", strings.NewReader(`{"id": 1, "name": "Bello"}`))
		require.NoError(t, err)
		_ = res.Body.Close()
		time.Sleep(100 * time.Millisecond)
		return partition.Offset() > start
	})
}

// TestTemplateMqttMessageEvery waits for the message of the first run of the job. The template keeps its
// interval of 10 s, the test doesn't wait for a second run.
func (suite *PlaygroundTemplatesSuite) TestTemplateMqttMessageEvery() {
	t := suite.T()
	suite.run("mqtt-every")

	try.WaitFor(t, func() bool {
		for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "mqtt", "type": "message"}) {
			if e.Data["topic"] == "sensors/humidity" {
				return true
			}
		}
		return false
	})
}

func (suite *PlaygroundTemplatesSuite) TestTemplateWebsocketAnswer() {
	t := suite.T()
	suite.run("websocket-answer")
	message := `{"user":"alice","text":"Hello"}`

	// until the script is loaded, the client gets no answer
	try.WaitFor(t, func() bool {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		c, _, err := websocket.Dial(ctx, fmt.Sprintf("http://127.0.0.1:%d/chat/room1", suite.wsPort), nil)
		require.NoError(t, err)
		defer func() { _ = c.CloseNow() }()
		require.NoError(t, c.Write(ctx, websocket.MessageText, []byte(message)))
		_, answer, err := c.Read(ctx)
		if err != nil {
			return false
		}
		require.JSONEq(t, message, string(answer))
		return true
	})
}

// TestTemplateFakeWithASchema checks the handler through the actions of the request event: the
// response looks the same as the one of the mock alone, because the schema is the one of the spec.
func (suite *PlaygroundTemplatesSuite) TestTemplateFakeWithASchema() {
	t := suite.T()
	suite.run("fake-schema")

	try.WaitFor(t, func() bool {
		try.GetRequest(t, suite.httpUrl("/pets/2"), nil, try.HasStatusCode(http.StatusOK), try.BodyContains(`"name"`))
		for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "http", "path": "/pets/{petId}"}) {
			if actions, _ := e.Data["actions"].([]any); len(actions) > 0 {
				return true
			}
		}
		return false
	})
}

func (suite *PlaygroundTemplatesSuite) TestTemplateSharedStateBetweenHandlers() {
	t := suite.T()
	suite.run("shared-state")
	// until the script is loaded, the mock alone may answer a random empty list and drops the posted pet
	try.WaitFor(t, func() bool { return suite.outputContains("shared-state", "shared-state.ts loaded") })

	// the handler of GET answers the list of the script, empty until a pet was posted
	try.GetRequest(t, suite.httpUrl("/pets"), nil, try.HasBody(`[]`))
	try.Request(t, http.MethodPost, suite.httpUrl("/pets"), map[string]string{"Content-Type": "application/json"},
		strings.NewReader(`{"id": 7, "name": "Rex"}`), try.HasStatusCode(http.StatusCreated))

	try.GetRequest(t, suite.httpUrl("/pets"), nil, try.HasBody(`[{"id":7,"name":"Rex"}]`))
}
