package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/try"
	"net/http"
	"net/url"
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
	dir := writeFixtures(t, "mqtt-scripting", ports)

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

// MqttBindingsScriptingSuite checks the mqtt bindings of an AsyncAPI document (smart home example
// of the bindings page, docs/mqtt/bindings.md) from the view of a mock developer: a script
// publishes with mqtt.publish() and MQTT clients see what the bindings and the script arguments
// make of the message. Every test uses its own topic, because all tests share one Mokapi.
type MqttBindingsScriptingSuite struct {
	BaseSuite
	httpPort, mqttPort int
}

const smartHome = "Smart Home"

func (suite *MqttBindingsScriptingSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.mqttPort = try.GetFreePort(), try.GetFreePort()
	dir := writeFixtures(t, filepath.Join("mqtt-scripting", "bindings"),
		map[string]int{"HTTP": suite.httpPort, "MQTT": suite.mqttPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	waitForScript(t, fmt.Sprintf("http://127.0.0.1:%d", suite.httpPort))
	try.WaitFor(t, func() bool { return isListening(suite.mqttPort) })
}

// publish calls mqtt.publish() of the fixture script with the given arguments (as JSON).
func (suite *MqttBindingsScriptingSuite) publish(args string, conditions ...try.ResponseCondition) {
	if len(conditions) == 0 {
		conditions = []try.ResponseCondition{try.HasStatusCode(http.StatusNoContent)}
	}
	try.Request(suite.T(), http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/sim/mqtt", suite.httpPort),
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(args), conditions...)
}

// subscribe returns a client of the given protocol version (4 is MQTT 3.1.1, 5 is MQTT 5) that is
// subscribed to the topic with QoS 1.
func (suite *MqttBindingsScriptingSuite) subscribe(version byte, clientId, topic string) *mqttWire {
	w := dialMqtt(suite.T(), suite.mqttPort, version, clientId, true)
	w.subscribe(topic, 1)
	return w
}

// TestPublishWithoutArgumentsUsesBindings verifies that mqtt.publish({ topic }) gets QoS, expiry,
// contentType, responseTopic and a generated correlationData from the bindings, and that an
// MQTT 3.1.1 subscriber gets the same message without properties.
func (suite *MqttBindingsScriptingSuite) TestPublishWithoutArgumentsUsesBindings() {
	topic := "home/kitchen/temperature"
	v5 := suite.subscribe(5, "bindings-default-v5", topic)
	v4 := suite.subscribe(4, "bindings-default-v4", topic)

	suite.publish(`{"topic":"` + topic + `"}`)

	msg := v5.mustReceive()
	require.Equal(suite.T(), byte(1), msg.QoS)
	require.Equal(suite.T(), "application/json", msg.Properties.ContentType)
	require.Equal(suite.T(), "home/temperature/ack", msg.Properties.ResponseTopic)
	require.Regexp(suite.T(), `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`, string(msg.Properties.CorrelationData))
	requireExpiryBetween(suite.T(), msg.Properties, 58, 60)

	legacy := v4.mustReceive()
	require.Equal(suite.T(), byte(1), legacy.QoS)
	require.Equal(suite.T(), msg.Payload, legacy.Payload)
	require.True(suite.T(), legacy.Properties.isEmpty())
}

// TestPublishWithoutArgumentsRetainsMessage verifies that retain of the operation binding makes
// the message retained, with its properties.
func (suite *MqttBindingsScriptingSuite) TestPublishWithoutArgumentsRetainsMessage() {
	topic := "home/hall/temperature"

	suite.publish(`{"topic":"` + topic + `"}`)

	late := suite.subscribe(5, "bindings-retained-v5", topic)
	msg := late.mustReceive()
	require.Equal(suite.T(), "application/json", msg.Properties.ContentType)
	requireExpiryBetween(suite.T(), msg.Properties, 58, 60)
}

// TestScriptArgumentsOverrideBindings verifies that qos, messageExpiryInterval, contentType,
// responseTopic and correlationData of the script win over the bindings.
func (suite *MqttBindingsScriptingSuite) TestScriptArgumentsOverrideBindings() {
	topic := "home/office/temperature"
	subscriber := suite.subscribe(5, "bindings-override-v5", topic)

	suite.publish(`{"topic":"` + topic + `","qos":0,"messageExpiryInterval":10,"contentType":"text/plain",` +
		`"responseTopic":"home/office/ack","correlationData":"req-1"}`)

	msg := subscriber.mustReceive()
	require.Equal(suite.T(), byte(0), msg.QoS, "subscribed with QoS 1, the message is sent with QoS 0")
	require.Equal(suite.T(), "text/plain", msg.Properties.ContentType)
	require.Equal(suite.T(), "home/office/ack", msg.Properties.ResponseTopic)
	require.Equal(suite.T(), "req-1", string(msg.Properties.CorrelationData))
	requireExpiryBetween(suite.T(), msg.Properties, 8, 10)
}

// TestRetainFalseOverridesBinding verifies that retain: false of the script wins over retain: true
// of the operation binding.
func (suite *MqttBindingsScriptingSuite) TestRetainFalseOverridesBinding() {
	topic := "home/bedroom/temperature"
	subscriber := suite.subscribe(5, "bindings-no-retain-v5", topic)

	suite.publish(`{"topic":"` + topic + `","retain":false}`)

	subscriber.mustReceive()
	late := suite.subscribe(5, "bindings-no-retain-late", topic)
	late.mustReceiveNothing()
}

// TestInvalidQosThrows verifies that a qos other than 0, 1 or 2 is an error of the script.
func (suite *MqttBindingsScriptingSuite) TestInvalidQosThrows() {
	suite.publish(`{"topic":"home/cellar/temperature","qos":3}`,
		try.HasStatusCode(http.StatusUnprocessableEntity),
		try.BodyContains("invalid qos: expected 0, 1 or 2"))
}

// TestSendOperationWinsOverReceiveOperation verifies that the send operation provides the defaults
// even if a receive operation of the channel comes first, and that a payload given as value gets the
// binding of the only message of the channel.
func (suite *MqttBindingsScriptingSuite) TestSendOperationWinsOverReceiveOperation() {
	subscriber := suite.subscribe(5, "bindings-lights", "home/lights")

	suite.publish(`{"topic":"home/lights","value":"on"}`)

	msg := subscriber.mustReceive()
	require.Equal(suite.T(), "on", msg.Payload)
	require.Equal(suite.T(), byte(1), msg.QoS, "qos of the send operation, not 0 of the receive operation")
	requireExpiryBetween(suite.T(), msg.Properties, 220, 222)
	require.Equal(suite.T(), "text/plain", msg.Properties.ContentType, "contentType of the message")
	require.Equal(suite.T(), "home/lights/ack", msg.Properties.ResponseTopic, "binding of the only message")
}

// TestFirstSendOperationInDocumentOrderWins verifies that of several send operations the first one
// of the document provides the defaults, not the first one in alphabetical order.
func (suite *MqttBindingsScriptingSuite) TestFirstSendOperationInDocumentOrderWins() {
	subscriber := suite.subscribe(5, "bindings-blinds", "home/blinds")

	suite.publish(`{"topic":"home/blinds","value":"half open"}`)

	msg := subscriber.mustReceive()
	require.Equal(suite.T(), byte(1), msg.QoS)
	requireExpiryBetween(suite.T(), msg.Properties, 29, 31)
}

// TestValueOnChannelWithSeveralMessagesUsesOperationBindingOnly verifies that a raw value doesn't
// say which message it is, so only the operation binding applies, and that messageId selects the
// message binding.
func (suite *MqttBindingsScriptingSuite) TestValueOnChannelWithSeveralMessagesUsesOperationBindingOnly() {
	subscriber := suite.subscribe(5, "bindings-scenes", "home/scenes")

	suite.publish(`{"topic":"home/scenes","value":"morning"}`)

	raw := subscriber.mustReceive()
	require.Equal(suite.T(), byte(1), raw.QoS)
	requireExpiryBetween(suite.T(), raw.Properties, 75, 77)
	require.Empty(suite.T(), raw.Properties.ResponseTopic)
	require.Empty(suite.T(), raw.Properties.ContentType)

	suite.publish(`{"topic":"home/scenes","messageId":"sunset","data":"evening"}`)

	selected := subscriber.mustReceive()
	require.Equal(suite.T(), "home/scenes/sunset/ack", selected.Properties.ResponseTopic)
	requireExpiryBetween(suite.T(), selected.Properties, 75, 77)
}

// TestHandlerReadsAndChangesProperties verifies the request/reply case: the on('mqtt') handler reads
// qos and the properties of a client request, and the subscriber gets the properties as the
// handler changed them.
func (suite *MqttBindingsScriptingSuite) TestHandlerReadsAndChangesProperties() {
	subscriber := suite.subscribe(5, "bindings-request-subscriber", "home/request")
	client := dialMqtt(suite.T(), suite.mqttPort, 5, "bindings-request-client", true)

	reason := client.publish("home/request", "status", wirePublishOptions{
		QoS: 1,
		Properties: mqttProperties{
			ResponseTopic:   "home/replies",
			CorrelationData: []byte("c-1"),
		},
	})

	require.Equal(suite.T(), byte(0), reason)
	msg := subscriber.mustReceive()
	require.Equal(suite.T(), "home/replies/handled", msg.Properties.ResponseTopic)
	require.Equal(suite.T(), "c-1|qos1", string(msg.Properties.CorrelationData))
}

// TestRetainedMessageOfScriptExpires verifies that a retained message gets the remaining interval on
// delivery and isn't delivered anymore once the interval has passed.
func (suite *MqttBindingsScriptingSuite) TestRetainedMessageOfScriptExpires() {
	topic := "home/garage/temperature"
	suite.publish(`{"topic":"` + topic + `","messageExpiryInterval":3}`)

	time.Sleep(1200 * time.Millisecond)
	first := suite.subscribe(5, "bindings-expiry-first", topic)
	requireExpiryBetween(suite.T(), first.mustReceive().Properties, 1, 2)

	time.Sleep(2500 * time.Millisecond)
	second := suite.subscribe(5, "bindings-expiry-second", topic)
	second.mustReceiveNothing()
	retained, ok := suite.cmd.App.Mqtt.Get(smartHome).Topic(topic)
	require.True(suite.T(), ok)
	require.Nil(suite.T(), retained.Retained, "an expired retained message is removed")
}

// TestLogMessageShowsQosAndProperties verifies that the dashboard REST API lists the qos and the
// properties of a published message, and the original expiry interval.
func (suite *MqttBindingsScriptingSuite) TestLogMessageShowsQosAndProperties() {
	topic := "home/study/temperature"
	suite.publish(`{"topic":"` + topic + `"}`)

	entry := logMessageOf(suite.T(), suite.cfg.Api.Port, smartHome, topic)

	require.Equal(suite.T(), float64(1), entry["qos"])
	props, ok := entry["properties"].(map[string]any)
	require.True(suite.T(), ok, "properties are missing: %v", entry)
	require.Equal(suite.T(), "application/json", props["contentType"])
	require.Equal(suite.T(), "home/temperature/ack", props["responseTopic"])
	require.NotEmpty(suite.T(), props["correlationData"])
	require.Equal(suite.T(), float64(60), props["messageExpiryInterval"])
}

// TestTopicListsOperationsAndMessageBindings verifies that the dashboard REST API lists the
// operations of a topic with their bindings, and the bindings of its messages.
func (suite *MqttBindingsScriptingSuite) TestTopicListsOperationsAndMessageBindings() {
	var topics []map[string]any
	suite.getJSON("/api/services/mqtt/"+url.PathEscape(smartHome)+"/topics", &topics)

	var topic map[string]any
	for _, t := range topics {
		if t["name"] == "home/{room}/temperature" {
			topic = t
		}
	}
	require.NotNil(suite.T(), topic, "topic home/{room}/temperature not found")

	operations, ok := topic["operations"].([]any)
	require.True(suite.T(), ok, "topic has no operations: %v", topic)
	require.Len(suite.T(), operations, 1)
	op := operations[0].(map[string]any)
	require.Equal(suite.T(), "publishReading", op["name"])
	require.Equal(suite.T(), "send", op["action"])
	bindings, err := json.Marshal(op["bindings"])
	require.NoError(suite.T(), err)
	require.Contains(suite.T(), string(bindings), `"qos":1`)
	require.Contains(suite.T(), string(bindings), `"retain":true`)
	require.Contains(suite.T(), string(bindings), `"messageExpiryInterval":60`)

	reading := topic["messages"].(map[string]any)["reading"].(map[string]any)
	require.Contains(suite.T(), reading, "bindings")
	messageBindings, err := json.Marshal(reading["bindings"])
	require.NoError(suite.T(), err)
	require.Contains(suite.T(), string(messageBindings), "home/temperature/ack")
}

// TestServerListsServerBinding verifies that the dashboard REST API lists the mqtt binding of the
// server.
func (suite *MqttBindingsScriptingSuite) TestServerListsServerBinding() {
	var info struct {
		Servers []struct {
			Name    string         `json:"name"`
			Configs map[string]any `json:"configs"`
		} `json:"servers"`
	}
	suite.getJSON("/api/services/mqtt/"+url.PathEscape(smartHome), &info)

	require.Len(suite.T(), info.Servers, 1)
	configs := info.Servers[0].Configs
	require.Equal(suite.T(), "dashboard", configs["clientId"])
	require.Equal(suite.T(), float64(60), configs["keepAlive"])
	require.Equal(suite.T(), float64(1200), configs["maximumPacketSize"])
}

func (suite *MqttBindingsScriptingSuite) getJSON(path string, v any) {
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", suite.cfg.Api.Port, path))
	require.NoError(suite.T(), err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(suite.T(), http.StatusOK, res.StatusCode)
	require.NoError(suite.T(), json.NewDecoder(res.Body).Decode(v))
}

// TestJobRunIsTheCauseOfItsMessages verifies that a message published by every() is caused by
// the run of the job, so the dashboard timeline shows it below the job.
func (suite *MqttScriptingSuite) TestJobRunIsTheCauseOfItsMessages() {
	t := suite.T()
	var message timelineEvent
	try.WaitFor(t, func() bool {
		for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "mqtt", "type": "message"}) {
			if e.Data["topic"] == "sensors/humidity" {
				message = e
				return true
			}
		}
		return false
	})

	require.NotEmpty(t, message.CausedBy)
	var run *timelineEvent
	for _, e := range fetchEvents(t, suite.cfg.Api.Port, map[string]string{"namespace": "job"}) {
		if e.Id == message.CausedBy {
			run = &e
		}
	}
	require.NotNil(t, run, "no job event with id %v", message.CausedBy)
	require.Empty(t, run.CausedBy)
	require.False(t, message.Time.Before(run.Time))
}
