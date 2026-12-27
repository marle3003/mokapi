package acceptance

import (
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/kafka"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/try"
	"net/http"
	"time"

	"github.com/stretchr/testify/require"
)

// answersQuickly is far below the 5s timeout of the get() calls in the fixtures: an answer that
// takes longer was a call that waited for its timeout.
const answersQuickly = 2 * time.Second

// ScriptCallsOwnApiSuite lets a script handler read another path of the same mock with the
// synchronous get() of mokapi/http, as a mock developer does to compose a response.
type ScriptCallsOwnApiSuite struct {
	BaseSuite
	baseUrl             string
	kafkaPort, mqttPort int
}

func (suite *ScriptCallsOwnApiSuite) SetupSuite() {
	httpPort := try.GetFreePort()
	suite.kafkaPort, suite.mqttPort = try.GetFreePort(), try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	dir := writeFixtures(suite.T(), "script-calls-own-api",
		map[string]int{"HTTP": httpPort, "KAFKA": suite.kafkaPort, "MQTT": suite.mqttPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	// every script registers its own ready route, each case uses scripts of its own
	for _, script := range []string{"on-http", "other", "faker-node", "fetch", "await", "kafka-a", "kafka-b", "mqtt-a", "mqtt-b"} {
		waitForReadyRoute(suite.T(), suite.baseUrl, "/sim/ready-"+script)
	}
	try.WaitFor(suite.T(), func() bool { return isListening(suite.kafkaPort) && isListening(suite.mqttPort) })
}

// call sends the request without retries, which would hide a hang, and returns the body of a
// 200 or 204 answer together with the time the answer took.
func (suite *ScriptCallsOwnApiSuite) call(method, path string) (body string, took time.Duration) {
	t := suite.T()
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest(method, suite.baseUrl+path, nil)
	require.NoError(t, err)

	start := time.Now()
	res, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	took = time.Since(start)

	require.Contains(t, []int{http.StatusOK, http.StatusNoContent}, res.StatusCode, string(b))
	return string(b), took
}

// TestHandlerReadsAnotherPathOfTheSameScript verifies that /outer answers with the answer of
// /inner, although the same script handles both and get() waits for the answer.
func (suite *ScriptCallsOwnApiSuite) TestHandlerReadsAnotherPathOfTheSameScript() {
	t := suite.T()
	waitForScript(t, suite.baseUrl)

	// try.GetRequest retries, which would hide a hang
	client := &http.Client{Timeout: 10 * time.Second}
	start := time.Now()
	res, err := client.Get(suite.baseUrl + "/outer")
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)

	require.Equal(t, http.StatusOK, res.StatusCode, string(body))
	require.JSONEq(t, `{"inner":{"name":"inner"}}`, string(body))
	require.Less(t, time.Since(start), 2*time.Second)
}

// TestScriptWithOnlyAnOnHttpHandlerReadsPathOfOtherScript verifies that the script gets the
// answer of another script, although its own on('http') handler runs for that request too.
func (suite *ScriptCallsOwnApiSuite) TestScriptWithOnlyAnOnHttpHandlerReadsPathOfOtherScript() {
	body, took := suite.call(http.MethodGet, "/via-on-http")

	require.JSONEq(suite.T(), `{"answer":{"name":"other"}}`, body)
	require.Less(suite.T(), took, answersQuickly)
}

// TestAnswerUsesCustomFakerNodeOfCallingScript verifies that the data that Mokapi generates for
// the called path contains what the faker node of the calling script returns.
func (suite *ScriptCallsOwnApiSuite) TestAnswerUsesCustomFakerNodeOfCallingScript() {
	body, took := suite.call(http.MethodGet, "/via-faker-node")

	require.JSONEq(suite.T(), `{"answer":{"tier":"gold"}}`, body)
	require.Less(suite.T(), took, answersQuickly)
}

// TestAsyncHandlerFetchesPathOfTheSameScript verifies that await fetch() reads a path that the
// same script handles.
func (suite *ScriptCallsOwnApiSuite) TestAsyncHandlerFetchesPathOfTheSameScript() {
	body, took := suite.call(http.MethodGet, "/via-fetch")

	require.JSONEq(suite.T(), `{"inner":{"name":"fetch-inner"}}`, body)
	require.Less(suite.T(), took, answersQuickly)
}

// TestSynchronousCallToHandlerWithAwaitFailsAtOnce verifies that get() throws an error that
// names await fetch() instead of waiting for its timeout, and that the called handler
// answers normally afterwards.
func (suite *ScriptCallsOwnApiSuite) TestSynchronousCallToHandlerWithAwaitFailsAtOnce() {
	t := suite.T()

	body, took := suite.call(http.MethodGet, "/via-await")

	require.Less(t, took, answersQuickly)
	require.Contains(t, body, "/awaits: a handler of this script uses await and can't finish while the script waits for the answer. Use await fetch(...) in an async handler")

	body, took = suite.call(http.MethodGet, "/awaits")

	require.JSONEq(t, `{"name":"awaits"}`, body)
	require.Less(t, took, answersQuickly)
}

// TestScriptsTriggerEachOtherOverKafka verifies that a produce, whose handler in another script
// produces to a topic that the first script handles, runs through to the last record.
func (suite *ScriptCallsOwnApiSuite) TestScriptsTriggerEachOtherOverKafka() {
	t := suite.T()

	_, took := suite.call(http.MethodPost, "/kafka/start")

	require.Less(t, took, answersQuickly)
	batch, _ := suite.cmd.App.Kafka.Get("Kafka Chain").Store.Topic("d").Partition(0).Read(0, 1000)
	require.Len(t, batch.Records, 1)
	require.Equal(t, `"seen by a"`, kafka.BytesToString(batch.Records[0].Value))
}

// TestScriptsTriggerEachOtherOverMqtt verifies that a publish, whose handler in another script
// publishes to a topic that the first script handles, reaches a subscriber of the last topic.
func (suite *ScriptCallsOwnApiSuite) TestScriptsTriggerEachOtherOverMqtt() {
	t := suite.T()
	subscriber := suite.subscribe("chain-subscriber", "chain/d")

	_, took := suite.call(http.MethodPost, "/mqtt/start")

	require.Less(t, took, answersQuickly)
	msg, err := subscriber.Recv()
	require.NoError(t, err)
	require.Equal(t, `"seen by a"`, string(msg.Payload.(*mqtt.PublishRequest).Data))
}

// subscribe returns an MQTT 5 client that is subscribed to topic and closed when the test ends.
func (suite *ScriptCallsOwnApiSuite) subscribe(clientId, topic string) *mqtttest.Client {
	t := suite.T()
	c := mqtttest.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.mqttPort))
	t.Cleanup(c.Close)
	c.Timeout = 3 * time.Second
	_, err := c.Send(&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{Protocol: "MQTT", Version: 5, CleanSession: true, KeepAlive: 60, ClientId: clientId},
	})
	require.NoError(t, err)
	_, err = c.Send(&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.SUBSCRIBE},
		Payload: &mqtt.SubscribeRequest{MessageId: 1, Topics: []mqtt.SubscribeTopic{{Name: topic, QoS: 0}}},
	})
	require.NoError(t, err)
	return c
}
