package acceptance

import (
	"bytes"
	"fmt"
	"mokapi/config/static"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
)

// MqttScriptingSuite runs the script of the MQTT scripting page (docs/mqtt/scripting.md)
// unchanged and checks it with real MQTT 5 clients, as a mock developer would.
// Every task of the script uses its own topic, because all tests share one Mokapi.
type MqttScriptingSuite struct {
	BaseSuite
	httpPort, mqttPort int
	nextMessageId      uint16
}

func (suite *MqttScriptingSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.mqttPort = try.GetFreePort(), try.GetFreePort()
	ports := map[string]int{"HTTP": suite.httpPort, "MQTT": suite.mqttPort}

	// the ports are only known at runtime
	dir := t.TempDir()
	for _, file := range []string{"asyncapi.yml", "openapi.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("mqtt-scripting", file))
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

	waitForScript(t, suite.baseUrl())
	try.WaitFor(t, func() bool { return isListening(suite.mqttPort) })
}

func (suite *MqttScriptingSuite) baseUrl() string {
	return fmt.Sprintf("http://127.0.0.1:%d", suite.httpPort)
}

func (suite *MqttScriptingSuite) request(method, path, body string) {
	try.Request(suite.T(), method, suite.baseUrl()+path,
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(body),
		try.HasStatusCode(http.StatusNoContent))
}

// connect returns an MQTT 5 client that is connected and closed when the test ends.
func (suite *MqttScriptingSuite) connect(clientId string) *mqtttest.Client {
	c := mqtttest.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.mqttPort))
	suite.T().Cleanup(c.Close)
	_, err := c.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{
			Protocol:     "MQTT",
			Version:      5,
			CleanSession: true,
			KeepAlive:    60,
			ClientId:     clientId,
		},
	})
	suite.Require().NoError(err)
	return c
}

// subscribe returns a connected client that is subscribed to topic.
func (suite *MqttScriptingSuite) subscribe(clientId, topic string) *mqtttest.Client {
	c := suite.connect(clientId)
	suite.nextMessageId++
	_, err := c.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.SUBSCRIBE},
		Payload: &mqtt.SubscribeRequest{
			MessageId: suite.nextMessageId,
			Topics:    []mqtt.SubscribeTopic{{Name: topic, QoS: 0}},
		},
	})
	suite.Require().NoError(err)
	return c
}

// publishQos1 writes one message like an MQTT client of the application under test.
func (suite *MqttScriptingSuite) publishQos1(c *mqtttest.Client, topic, payload string) *mqtt.PublishResponse {
	suite.nextMessageId++
	res, err := c.Send(&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.PUBLISH, QoS: 1},
		Payload: &mqtt.PublishRequest{Topic: topic, MessageId: suite.nextMessageId, Data: []byte(payload)},
	})
	suite.Require().NoError(err)
	suite.Require().Equal(mqtt.PUBACK, res.Header.Type)
	return res.Payload.(*mqtt.PublishResponse)
}

// receive returns the payload of the next message the subscriber gets within its timeout.
func (suite *MqttScriptingSuite) receive(c *mqtttest.Client) string {
	msg, err := c.Recv()
	suite.Require().NoError(err)
	return string(msg.Payload.(*mqtt.PublishRequest).Data)
}

// receivesNothing waits for the timeout of the subscriber and checks that no message arrives.
func (suite *MqttScriptingSuite) receivesNothing(c *mqtttest.Client) {
	_, err := c.Recv()
	suite.Require().Error(err)
}

// TestHttpRequestPublishesMessage verifies that POST /motion publishes the body to sensors/motion.
func (suite *MqttScriptingSuite) TestHttpRequestPublishesMessage() {
	subscriber := suite.subscribe("motion-subscriber", "sensors/motion")

	suite.request(http.MethodPost, "/motion", `{"sensorId": "m1", "detected": true}`)

	require.JSONEq(suite.T(), `{"sensorId": "m1", "detected": true}`, suite.receive(subscriber))
}

// TestPeriodicMessagesArrive verifies that every() publishes a generated reading repeatedly.
func (suite *MqttScriptingSuite) TestPeriodicMessagesArrive() {
	subscriber := suite.subscribe("humidity-subscriber", "sensors/humidity")
	subscriber.Timeout = 15 * time.Second

	for i := 0; i < 2; i++ {
		require.Contains(suite.T(), suite.receive(subscriber), `"sensorId"`)
	}
}

// TestHandlerChangesIncomingMessage verifies that subscribers get the value as the handler
// changed it, not as the client sent it.
func (suite *MqttScriptingSuite) TestHandlerChangesIncomingMessage() {
	subscriber := suite.subscribe("pressure-subscriber", "sensors/pressure")
	publisher := suite.connect("pressure-publisher")

	res := suite.publishQos1(publisher, "sensors/pressure", `{"sensorId":"p1","value":1013.2567}`)

	require.Equal(suite.T(), mqtt.PublishSuccess, res.ReasonCode)
	require.JSONEq(suite.T(), `{"sensorId":"p1","value":1013.3,"unit":"hPa"}`, suite.receive(subscriber))
}

// TestHandlerPublishesAlertOnOtherTopic verifies that only a reading above 30 leads to an alert,
// and to exactly one.
func (suite *MqttScriptingSuite) TestHandlerPublishesAlertOnOtherTopic() {
	subscriber := suite.subscribe("alert-subscriber", "sensors/alerts")
	publisher := suite.connect("temperature-publisher")

	suite.publishQos1(publisher, "sensors/temperature", `{"sensorId":"t1","value":20}`)
	suite.publishQos1(publisher, "sensors/temperature", `{"sensorId":"t1","value":35}`)

	require.Contains(suite.T(), suite.receive(subscriber), `"value":35`)
	subscriber.Timeout = time.Second
	suite.receivesNothing(subscriber)
}

// TestRetainedStatusForNewSubscribers verifies that the retained status reaches a new subscriber
// and that publishing an empty retained value removes it.
func (suite *MqttScriptingSuite) TestRetainedStatusForNewSubscribers() {
	first := suite.subscribe("status-subscriber-1", "devices/status")
	require.JSONEq(suite.T(), `{"state":"online"}`, suite.receive(first))

	suite.request(http.MethodDelete, "/devices/status", "")

	require.Empty(suite.T(), suite.receive(first), "connected subscribers still get the empty message")
	second := suite.subscribe("status-subscriber-2", "devices/status")
	second.Timeout = time.Second
	suite.receivesNothing(second)
}

// TestInvalidValueIsDeliveredUnvalidated verifies that a script can publish a message that
// violates the schema with value, while the same payload is rejected when a client sends it.
func (suite *MqttScriptingSuite) TestInvalidValueIsDeliveredUnvalidated() {
	invalid := `{"sensorId": "b1", "level": "low"}`
	subscriber := suite.subscribe("battery-subscriber", "sensors/battery")

	suite.request(http.MethodPost, "/sensors/battery/invalid", "")

	require.Equal(suite.T(), invalid, suite.receive(subscriber))

	publisher := suite.connect("battery-publisher")
	res := suite.publishQos1(publisher, "sensors/battery", invalid)
	require.Equal(suite.T(), mqtt.PayloadFormatInvalid, res.ReasonCode)
	require.Contains(suite.T(), res.Properties.ReasonString(), "expected integer but got string")
	subscriber.Timeout = time.Second
	suite.receivesNothing(subscriber)
}
