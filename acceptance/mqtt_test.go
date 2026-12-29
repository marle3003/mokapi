package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/try"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/stretchr/testify/require"
)

type MqttSuite struct {
	BaseSuite
	httpPort, mqttPort int
}

func (suite *MqttSuite) SetupSuite() {
	suite.httpPort, suite.mqttPort = try.GetFreePort(), try.GetFreePort()
	dir := writeFixtures(suite.T(), "mqtt",
		map[string]int{"HTTP": suite.httpPort, "MQTT": suite.mqttPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	wd, err := os.Getwd()
	require.NoError(suite.T(), err)
	cfg.ConfigFile = path.Join(wd, "mokapi.yaml")
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	cfg.Api.Search.Enabled = true
	suite.initCmd(cfg)

	for _, ready := range []string{"/sim/ready", "/sim/ready-forward", "/sim/ready-rewrite"} {
		waitForReadyRoute(suite.T(), suite.simUrl(), ready)
	}
	waitForPort(suite.T(), suite.brokerAddr())
}

func (suite *MqttSuite) brokerAddr() string {
	return fmt.Sprintf("localhost:%d", suite.mqttPort)
}

func (suite *MqttSuite) simUrl() string {
	return fmt.Sprintf("http://localhost:%d", suite.httpPort)
}

// TestExportAsyncApi verifies that the dashboard exports the AsyncAPI specification of a mqtt
// service as YAML and JSON.
func (suite *MqttSuite) TestExportAsyncApi() {
	time.Sleep(2 * time.Second)
	t := suite.T()

	for _, ext := range []string{"yaml", "json"} {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/services/mqtt/%s/asyncapi.%s",
			suite.cfg.Api.Port, url.PathEscape("Sensor Service"), ext))
		require.NoError(t, err)
		body, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		require.NoError(t, err)

		require.Equal(t, http.StatusOK, res.StatusCode, ext)
		require.Contains(t, string(body), "Sensor Service", ext)
		require.Contains(t, string(body), "mqtt", ext)
	}
}

func (suite *MqttSuite) TestScriptPublish() {
	t := suite.T()

	m := suite.cmd.App.Mqtt.Get("Sensor Service")
	var topic *store.Topic
	try.WaitFor(t, func() bool {
		topic, _ = m.Topic("sensors/temperature")
		return topic != nil && topic.Retained != nil
	})
	require.Equal(t, `{"sensorId":"s123","value":12.3}`, string(topic.Retained.Data))
}

func (suite *MqttSuite) TestPublish() {
	time.Sleep(2 * time.Second)
	t := suite.T()

	c := mqtttest.NewClient(suite.brokerAddr())
	defer c.Close()

	_, err := c.Send(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.CONNECT,
		},
		Payload: &mqtt.ConnectRequest{
			Protocol:     "MQTT",
			Version:      5,
			CleanSession: true,
			KeepAlive:    60,
			ClientId:     "client-foo",
		},
	})
	require.NoError(suite.T(), err)

	p := &mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.PUBLISH,
			QoS:  1,
		},
		Payload: &mqtt.PublishRequest{
			Topic:     "sensors/temperature",
			MessageId: 10,
			Data:      []byte(`{ "sensorId":"s123", "value":10 }`),
		},
	}
	res, err := c.Send(p)

	require.NoError(t, err)
	require.Equal(t, mqtt.PUBACK, res.Header.Type)
	msg := res.Payload.(*mqtt.PublishResponse)
	require.Equal(t, uint16(10), msg.MessageId)
	require.Equal(t, mqtt.PublishSuccess, msg.ReasonCode)
}

func (suite *MqttSuite) TestHandlerCanPublishToAnotherTopic() {
	t := suite.T()

	c := mqtttest.NewClient(suite.brokerAddr())
	defer c.Close()

	_, err := c.Send(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.CONNECT,
		},
		Payload: &mqtt.ConnectRequest{
			Protocol:     "MQTT",
			Version:      5,
			CleanSession: true,
			KeepAlive:    60,
			ClientId:     "client-forward",
		},
	})
	require.NoError(t, err)

	reading := `{"sensorId":"s-forward","value":42}`
	res, err := c.Send(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.PUBLISH,
			QoS:  1,
		},
		Payload: &mqtt.PublishRequest{
			Topic:     "sensors/temperature",
			MessageId: 11,
			Data:      []byte(reading),
		},
	})

	require.NoError(t, err)
	require.Equal(t, mqtt.PUBACK, res.Header.Type)
	msg := res.Payload.(*mqtt.PublishResponse)
	require.Equal(t, uint16(11), msg.MessageId)
	require.Equal(t, mqtt.PublishSuccess, msg.ReasonCode)

	m := suite.cmd.App.Mqtt.Get("Sensor Service")
	topic, ok := m.Topic("sensors/alerts")
	require.True(t, ok)
	require.NotNil(t, topic.Retained)
	require.Equal(t, reading, string(topic.Retained.Data))
}

// TestHandlerCanChangeMessageValue verifies that a value changed by a message handler is what
// subscribers and the retained message get.
func (suite *MqttSuite) TestHandlerCanChangeMessageValue() {
	t := suite.T()

	subscriber := mqtttest.NewClient(suite.brokerAddr())
	defer subscriber.Close()
	_, err := subscriber.Send(&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{Protocol: "MQTT", Version: 5, CleanSession: true, KeepAlive: 60, ClientId: "client-rewrite-sub"},
	})
	require.NoError(t, err)
	_, err = subscriber.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.SUBSCRIBE},
		Payload: &mqtt.SubscribeRequest{
			MessageId: 1,
			Topics:    []mqtt.SubscribeTopic{{Name: "sensors/normalized", QoS: 0}},
		},
	})
	require.NoError(t, err)

	publisher := mqtttest.NewClient(suite.brokerAddr())
	defer publisher.Close()
	_, err = publisher.Send(&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{Protocol: "MQTT", Version: 5, CleanSession: true, KeepAlive: 60, ClientId: "client-rewrite-pub"},
	})
	require.NoError(t, err)
	res, err := publisher.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.PUBLISH, QoS: 1, Retain: true},
		Payload: &mqtt.PublishRequest{
			Topic:     "sensors/normalized",
			MessageId: 12,
			Data:      []byte(`{"sensorId":"s1","value":21}`),
		},
	})
	require.NoError(t, err)
	require.Equal(t, mqtt.PublishSuccess, res.Payload.(*mqtt.PublishResponse).ReasonCode)

	expected := `{"sensorId":"s1","unit":"celsius","value":21}`
	msg, err := subscriber.Recv()
	require.NoError(t, err)
	require.JSONEq(t, expected, string(msg.Payload.(*mqtt.PublishRequest).Data), "subscriber must get the value changed by the handler")

	topic, ok := suite.cmd.App.Mqtt.Get("Sensor Service").Topic("sensors/normalized")
	require.True(t, ok)
	require.NotNil(t, topic.Retained)
	require.JSONEq(t, expected, string(topic.Retained.Data), "retained message must be the value changed by the handler")
}

// simulatePublish asks the fixture script to publish a message to the topic and returns the
// retained payload of that topic.
func (suite *MqttSuite) simulatePublish(topic, message string, conditions ...try.ResponseCondition) []byte {
	waitForScript(suite.T(), suite.simUrl())

	body := `{"topic":"` + topic + `","message":` + message + `}`
	try.Request(suite.T(), http.MethodPost, suite.simUrl()+"/sim/mqtt",
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(body), conditions...)

	m := suite.cmd.App.Mqtt.Get("Sensor Service")
	t, ok := m.Topic(topic)
	require.True(suite.T(), ok)
	if t.Retained == nil {
		return nil
	}
	return t.Retained.Data
}

// TestPublishGeneratesPayloadOfSelectedMessage verifies that messageId alone publishes a payload
// generated from the selected message of the topic.
func (suite *MqttSuite) TestPublishGeneratesPayloadOfSelectedMessage() {
	data := suite.simulatePublish("sensors/events", `{"messageId":"alarm"}`, try.HasStatusCode(http.StatusNoContent))

	var payload map[string]any
	require.NoError(suite.T(), json.Unmarshal(data, &payload), string(data))
	require.Contains(suite.T(), []any{"warning", "critical"}, payload["level"])
	require.NotEmpty(suite.T(), payload["sensorId"])
}

// TestPublishDataIsEncodedWithSelectedMessage verifies that data valid for the selected message
// is published as its encoded payload.
func (suite *MqttSuite) TestPublishDataIsEncodedWithSelectedMessage() {
	data := suite.simulatePublish("sensors/events",
		`{"messageId":"reading","data":{"sensorId":"s1","value":21.5}}`, try.HasStatusCode(http.StatusNoContent))

	require.JSONEq(suite.T(), `{"sensorId":"s1","value":21.5}`, string(data))
}

// TestPublishInvalidDataForSelectedMessageFails verifies that data is validated against the
// selected message, even if another message of the topic would accept it.
func (suite *MqttSuite) TestPublishInvalidDataForSelectedMessageFails() {
	suite.simulatePublish("sensors/events",
		`{"messageId":"alarm","data":{"sensorId":"s1","value":21.5}}`,
		try.HasStatusCode(http.StatusUnprocessableEntity),
		try.BodyContains("required properties are missing: level"))
}

// TestPublishGeneratesPayloadWithoutMessageId verifies that a message without messageId, data and
// value gets a generated payload of one of the topic's messages.
func (suite *MqttSuite) TestPublishGeneratesPayloadWithoutMessageId() {
	data := suite.simulatePublish("sensors/events", `{}`, try.HasStatusCode(http.StatusNoContent))

	var payload map[string]any
	require.NoError(suite.T(), json.Unmarshal(data, &payload), string(data))
	require.NotEmpty(suite.T(), payload["sensorId"])
}

// TestPublishUnknownMessageIdFails verifies that a typo in messageId is reported to the script.
func (suite *MqttSuite) TestPublishUnknownMessageIdFails() {
	suite.simulatePublish("sensors/events", `{"messageId":"alrm"}`,
		try.HasStatusCode(http.StatusUnprocessableEntity),
		try.BodyContains("message 'alrm' not found in channel 'sensors/events'"))
}

// TestPublishDataNullIsValidatedAgainstSelectedMessage verifies that data null is data like any
// other: it is validated against the selected message instead of generating a payload.
func (suite *MqttSuite) TestPublishDataNullIsValidatedAgainstSelectedMessage() {
	suite.simulatePublish("sensors/events", `{"messageId":"alarm","data":null}`,
		try.HasStatusCode(http.StatusUnprocessableEntity))
}

// TestPublishValueIsWrittenWithoutValidation verifies that value is raw: a payload that does not
// match the schema of the topic is published as written, unlike data.
func (suite *MqttSuite) TestPublishValueIsWrittenWithoutValidation() {
	data := suite.simulatePublish("sensors/events", `{"value":"not a sensor event"}`,
		try.HasStatusCode(http.StatusNoContent))

	require.Equal(suite.T(), "not a sensor event", string(data))
}

// TestPublishEmptyRetainedValueRemovesRetainedMessage verifies the MQTT rule that a retained
// publish with an empty payload deletes the retained message of the topic instead of storing the
// empty payload.
func (suite *MqttSuite) TestPublishEmptyRetainedValueRemovesRetainedMessage() {
	reading := `"{\"sensorId\":\"s1\",\"value\":21.5}"`
	data := suite.simulatePublish("sensors/events", `{"value":`+reading+`}`, try.HasStatusCode(http.StatusNoContent))
	require.NotEmpty(suite.T(), data)

	data = suite.simulatePublish("sensors/events", `{"value":null}`, try.HasStatusCode(http.StatusNoContent))

	require.Nil(suite.T(), data, "retained message must be removed, not replaced by an empty payload")
}

// TestConnectWithEmptyClientIdAndCleanSession verifies that a client which sends a zero-length client
// id (e.g. mosquitto_sub without -i) is accepted and can use the connection (MQTT 3.1.1 3.1.3.1).
func (suite *MqttSuite) TestConnectWithEmptyClientIdAndCleanSession() {
	time.Sleep(2 * time.Second)
	t := suite.T()

	c := mqtttest.NewClient(suite.brokerAddr())
	defer c.Close()

	res, err := c.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{
			Protocol:     "MQTT",
			Version:      4,
			CleanSession: true,
			KeepAlive:    60,
		},
	})
	require.NoError(t, err)
	require.Equal(t, mqtt.CONNACK, res.Header.Type)
	require.Equal(t, mqtt.Success.Code, res.Payload.(*mqtt.ConnectResponse).ReasonCode.Code)

	res, err = c.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.SUBSCRIBE},
		Payload: &mqtt.SubscribeRequest{
			MessageId: 1,
			Topics:    []mqtt.SubscribeTopic{{Name: "sensors/temperature"}},
		},
	})
	require.NoError(t, err)
	require.Equal(t, mqtt.SUBACK, res.Header.Type)
}

// TestConnectWithEmptyClientIdWithoutCleanSessionIsRejected verifies that an MQTT 3.1.1 client with a
// zero-length client id and CleanSession=0 gets CONNACK 0x02 (identifier rejected) and that the
// server closes the connection afterwards (MQTT 3.1.1 [MQTT-3.2.2-5]).
func (suite *MqttSuite) TestConnectWithEmptyClientIdWithoutCleanSessionIsRejected() {
	time.Sleep(2 * time.Second)

	wire, ack := connectMqtt(suite.T(), suite.mqttPort, 4, "", false, nil)

	require.False(suite.T(), ack.Closed, "expected a CONNACK")
	require.Equal(suite.T(), byte(0x02), ack.ReasonCode)
	wire.requireClosed()
}

// TestConnectV5WithEmptyClientIdReturnsAssignedClientIdentifier verifies that an MQTT 5 client
// with a zero-length client id learns the id chosen by the broker from the CONNACK (3.2.2.3.7).
func (suite *MqttSuite) TestConnectV5WithEmptyClientIdReturnsAssignedClientIdentifier() {
	time.Sleep(2 * time.Second)
	t := suite.T()

	c := mqtttest.NewClient(suite.brokerAddr())
	defer c.Close()

	res, err := c.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.CONNECT},
		Payload: &mqtt.ConnectRequest{
			Protocol:     "MQTT",
			Version:      5,
			CleanSession: true,
			KeepAlive:    60,
		},
	})
	require.NoError(t, err)
	connack := res.Payload.(*mqtt.ConnectResponse)
	require.Equal(t, mqtt.Success.Code, connack.ReasonCode.Code)
	require.NotEmpty(t, connack.Properties[mqtt.AssignedClientIdentifier])
}

// MqttReloadSuite checks what happens to the broker state when the AsyncAPI file is reloaded.
type MqttReloadSuite struct {
	BaseSuite
	dir  string
	port int
}

func (suite *MqttReloadSuite) SetupSuite() {
	suite.port = try.GetFreePort()
	suite.dir = suite.T().TempDir()
	suite.writeSpec("")

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: suite.dir}}
	suite.initCmd(cfg)
}

func (suite *MqttReloadSuite) writeSpec(description string) {
	spec := fmt.Sprintf(`asyncapi: 3.0.0
info:
  title: Reload Service
  version: 1.0.0
  description: %q
servers:
  mokapi:
    host: 'localhost:%d'
    protocol: mqtt
channels:
  status:
    address: 'devices/status'
    messages:
      StatusEvent:
        contentType: text/plain
        payload:
          type: string
`, description, suite.port)
	suite.Require().NoError(os.WriteFile(filepath.Join(suite.dir, "reload.yml"), []byte(spec), 0o600))
}

func (suite *MqttReloadSuite) connect(clientId string) *mqtttest.Client {
	c := mqtttest.NewClient(fmt.Sprintf("localhost:%d", suite.port))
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

// TestRetainedMessageSurvivesFileReload verifies that the retained message of a topic is still
// delivered to a new subscriber after the AsyncAPI file was reloaded.
func (suite *MqttReloadSuite) TestRetainedMessageSurvivesFileReload() {
	t := suite.T()
	try.WaitFor(t, func() bool { return suite.cmd.App.Mqtt.Get("Reload Service") != nil })

	publisher := suite.connect("reload-publisher")
	res, err := publisher.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.PUBLISH, QoS: 1, Retain: true},
		Payload: &mqtt.PublishRequest{
			Topic:     "devices/status",
			MessageId: 1,
			Data:      []byte("online"),
		},
	})
	require.NoError(t, err)
	require.Equal(t, mqtt.PublishSuccess, res.Payload.(*mqtt.PublishResponse).ReasonCode)

	suite.writeSpec("changed")
	try.WaitFor(t, func() bool {
		cfg := suite.cmd.App.Mqtt.Get("Reload Service").Config()
		return cfg != nil && cfg.Info.Description == "changed"
	})

	subscriber := suite.connect("reload-subscriber")
	res, err = subscriber.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.SUBSCRIBE},
		Payload: &mqtt.SubscribeRequest{
			MessageId: 2,
			Topics:    []mqtt.SubscribeTopic{{Name: "devices/status", QoS: 0}},
		},
	})
	require.NoError(t, err)
	require.IsType(t, &mqtt.SubscribeResponse{}, res.Payload, "SUBACK must come before the retained message")

	msg, err := subscriber.Recv()
	require.NoError(t, err, "retained message must be delivered to the new subscriber after reload")
	require.IsType(t, &mqtt.PublishRequest{}, msg.Payload)
	require.Equal(t, "online", string(msg.Payload.(*mqtt.PublishRequest).Data))
}

// MqttBindingsSuite checks what the broker does with the MQTT 5 properties of messages that
// clients publish, with an AsyncAPI document that has no scripts: it forwards them to MQTT 5
// subscribers, keeps them for retained and queued messages, honors the message expiry interval, and
// refuses a document with an invalid mqtt binding.
type MqttBindingsSuite struct {
	BaseSuite
	mqttPort int
}

const sensorBindings = "Sensor Bindings"

func (suite *MqttBindingsSuite) SetupSuite() {
	suite.mqttPort = try.GetFreePort()
	dir := writeFixtures(suite.T(), "mqtt-bindings",
		map[string]int{"MQTT": suite.mqttPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	try.WaitFor(suite.T(), func() bool { return isListening(suite.mqttPort) })
}

// requestProperties are the properties of a client that sends a request and expects the answer on
// another topic. The correlation data is not valid UTF-8 on purpose, the broker must not change it.
func requestProperties() mqttProperties {
	return mqttProperties{
		PayloadFormatIndicator: bytePtr(1),
		MessageExpiryInterval:  uint32Ptr(60),
		ContentType:            "text/plain",
		ResponseTopic:          "sensors/replies",
		CorrelationData:        []byte{0xff, 0x00, 0x01},
	}
}

func (suite *MqttBindingsSuite) requireRequestProperties(p mqttProperties) {
	t := suite.T()
	require.NotNil(t, p.PayloadFormatIndicator)
	require.Equal(t, byte(1), *p.PayloadFormatIndicator)
	require.Equal(t, "text/plain", p.ContentType)
	require.Equal(t, "sensors/replies", p.ResponseTopic)
	require.Equal(t, []byte{0xff, 0x00, 0x01}, p.CorrelationData)
	requireExpiryBetween(t, p, 58, 60)
}

func (suite *MqttBindingsSuite) dial(version byte, clientId string, cleanSession bool) *mqttWire {
	return dialMqtt(suite.T(), suite.mqttPort, version, clientId, cleanSession)
}

func (suite *MqttBindingsSuite) subscribe(version byte, clientId, topic string) *mqttWire {
	w := suite.dial(version, clientId, true)
	w.subscribe(topic, 1)
	return w
}

// TestClientPropertiesAreForwarded verifies that an MQTT 5 subscriber gets the properties a client
// published, and an MQTT 3.1.1 subscriber the same message without properties.
func (suite *MqttBindingsSuite) TestClientPropertiesAreForwarded() {
	topic := "sensors/forward"
	v5 := suite.subscribe(5, "forward-v5", topic)
	v4 := suite.subscribe(4, "forward-v4", topic)
	publisher := suite.dial(5, "forward-publisher", true)

	reason := publisher.publish(topic, "request", wirePublishOptions{QoS: 1, Properties: requestProperties()})

	require.Equal(suite.T(), byte(0), reason)
	msg := v5.mustReceive()
	require.Equal(suite.T(), "request", msg.Payload)
	suite.requireRequestProperties(msg.Properties)

	legacy := v4.mustReceive()
	require.Equal(suite.T(), "request", legacy.Payload)
	require.True(suite.T(), legacy.Properties.isEmpty())
}

// TestClientPropertiesAreForwardedForRetainedMessage verifies that a subscriber that comes later
// gets the retained message with the properties of the publisher.
func (suite *MqttBindingsSuite) TestClientPropertiesAreForwardedForRetainedMessage() {
	topic := "sensors/retained"
	publisher := suite.dial(5, "retained-publisher", true)
	publisher.publish(topic, "request", wirePublishOptions{QoS: 1, Retain: true, Properties: requestProperties()})

	late := suite.subscribe(5, "retained-subscriber", topic)

	msg := late.mustReceive()
	require.Equal(suite.T(), "request", msg.Payload)
	suite.requireRequestProperties(msg.Properties)
}

// TestClientPropertiesAreForwardedOnRedelivery verifies that a QoS 1 message that a client with a
// persistent session missed is delivered with its properties after the client reconnects.
func (suite *MqttBindingsSuite) TestClientPropertiesAreForwardedOnRedelivery() {
	topic := "sensors/redelivery"
	subscriber := dialMqttKeepingSession(suite.T(), suite.mqttPort, "redelivery-subscriber")
	subscriber.subscribe(topic, 1)
	subscriber.close()

	publisher := suite.dial(5, "redelivery-publisher", true)
	publisher.publish(topic, "request", wirePublishOptions{QoS: 1, Properties: requestProperties()})

	reconnected := dialMqttKeepingSession(suite.T(), suite.mqttPort, "redelivery-subscriber")
	msg := reconnected.mustReceive()
	require.Equal(suite.T(), "request", msg.Payload)
	suite.requireRequestProperties(msg.Properties)
}

// TestRetainedMessageOfClientExpires verifies that a retained message gets the remaining interval on
// delivery and isn't delivered anymore after the interval has passed.
func (suite *MqttBindingsSuite) TestRetainedMessageOfClientExpires() {
	topic := "sensors/expiring"
	publisher := suite.dial(5, "expiring-publisher", true)
	publisher.publish(topic, "reading", wirePublishOptions{QoS: 1, Retain: true,
		Properties: mqttProperties{MessageExpiryInterval: uint32Ptr(2)}})

	first := suite.subscribe(5, "expiring-first", topic)
	requireExpiryBetween(suite.T(), first.mustReceive().Properties, 1, 2)

	time.Sleep(2500 * time.Millisecond)
	second := suite.subscribe(5, "expiring-second", topic)
	second.mustReceiveNothing()
}

// TestMessageWithIntervalZeroIsOnlyDeliveredToConnectedSubscribers verifies that a message with a
// message expiry interval of 0 reaches the subscribers that are connected when it is published, but
// not a subscriber that comes later, because the retained message has expired already.
func (suite *MqttBindingsSuite) TestMessageWithIntervalZeroIsOnlyDeliveredToConnectedSubscribers() {
	topic := "sensors/interval-zero"
	connected := suite.subscribe(5, "zero-connected", topic)
	publisher := suite.dial(5, "zero-publisher", true)

	publisher.publish(topic, "now or never", wirePublishOptions{QoS: 1, Retain: true,
		Properties: mqttProperties{MessageExpiryInterval: uint32Ptr(0)}})

	msg := connected.mustReceive()
	require.Equal(suite.T(), "now or never", msg.Payload)
	requireExpiryBetween(suite.T(), msg.Properties, 0, 0)

	late := suite.subscribe(5, "zero-late", topic)
	late.mustReceiveNothing()
}

// TestQueuedMessageExpiresForOfflineSession verifies that a message for a client that is offline
// is dropped when its interval has passed before the client reconnects.
func (suite *MqttBindingsSuite) TestQueuedMessageExpiresForOfflineSession() {
	topic := "sensors/offline"
	subscriber := dialMqttKeepingSession(suite.T(), suite.mqttPort, "offline-subscriber")
	subscriber.subscribe(topic, 1)
	subscriber.close()

	publisher := suite.dial(5, "offline-publisher", true)
	publisher.publish(topic, "short-lived", wirePublishOptions{QoS: 1,
		Properties: mqttProperties{MessageExpiryInterval: uint32Ptr(1)}})
	publisher.publish(topic, "long-lived", wirePublishOptions{QoS: 1,
		Properties: mqttProperties{MessageExpiryInterval: uint32Ptr(60)}})
	time.Sleep(1500 * time.Millisecond)

	reconnected := dialMqttKeepingSession(suite.T(), suite.mqttPort, "offline-subscriber")
	msg := reconnected.mustReceive()
	require.Equal(suite.T(), "long-lived", msg.Payload, "the expired message is dropped")
	reconnected.mustReceiveNothing()
}

// TestLogMessageShowsClientProperties verifies that the dashboard REST API lists the qos and the
// properties of a message a client published. The correlation data is shown as text if it is valid
// UTF-8, otherwise as Base64.
func (suite *MqttBindingsSuite) TestLogMessageShowsClientProperties() {
	publisher := suite.dial(5, "log-publisher", true)
	publisher.publish("sensors/log-binary", "request", wirePublishOptions{QoS: 1, Properties: requestProperties()})
	publisher.publish("sensors/log-text", "request", wirePublishOptions{QoS: 1,
		Properties: mqttProperties{ResponseTopic: "sensors/replies", CorrelationData: []byte("req-7")}})
	api := suite.cfg.Api.Port

	binary := logMessageOf(suite.T(), api, sensorBindings, "sensors/log-binary")
	require.Equal(suite.T(), float64(1), binary["qos"])
	props, ok := binary["properties"].(map[string]any)
	require.True(suite.T(), ok, "properties are missing: %v", binary)
	require.Equal(suite.T(), "text/plain", props["contentType"])
	require.Equal(suite.T(), "sensors/replies", props["responseTopic"])
	require.Equal(suite.T(), float64(1), props["payloadFormatIndicator"])
	require.Equal(suite.T(), float64(60), props["messageExpiryInterval"])
	require.Equal(suite.T(), "/wAB", props["correlationDataBase64"], "not valid UTF-8")

	text, ok := logMessageOf(suite.T(), api, sensorBindings, "sensors/log-text")["properties"].(map[string]any)
	require.True(suite.T(), ok, "properties are missing")
	require.Equal(suite.T(), "req-7", text["correlationData"])
	require.NotContains(suite.T(), text, "correlationDataBase64")
}

// TestOperationWithInvalidQosFailsToLoad verifies that a document with qos 3 in a mqtt binding is not
// loaded, while the valid document of the same directory is.
func (suite *MqttBindingsSuite) TestOperationWithInvalidQosFailsToLoad() {
	try.WaitFor(suite.T(), func() bool { return suite.cmd.App.Mqtt.Get(sensorBindings) != nil })
	time.Sleep(time.Second)

	require.Nil(suite.T(), suite.cmd.App.Mqtt.Get("Invalid Bindings"))
}

// MqttEnforcementSuite checks what a mock developer sees when their MQTT client breaks the
// bindings of the AsyncAPI document (smart home example of docs/mqtt/bindings.md): the broker
// rejects the packet like a strict broker would, with the reason code and text an MQTT 5 client can
// read, silently for MQTT 3.1.1, and shows the rejection in the message and request log.
//
// The server "broker" of asyncapi.yml has bindings and requires a last will. Only the tests about
// the server binding connect to it. All other clients use the server "open" of the same document, so
// they don't need a will. no-bindings.yml is a document without any binding for the tests about
// fields that are not set. Every test uses its own topics and client ids, because all tests share
// one Mokapi.
type MqttEnforcementSuite struct {
	BaseSuite
	httpPort, brokerPort, openPort, plainPort int
}

const (
	smartHomeEnforcement = "Smart Home Enforcement"
	plainHome            = "Plain Home"

	// the reason codes of MQTT 5, 0x83 is "implementation specific error"
	reasonImplementationError  = 0x83
	reasonTopicNameInvalid     = 0x90
	reasonPayloadFormatInvalid = 0x99
	reasonPacketTooLarge       = 0x95

	// the types of the request log
	requestTypeConnect    = 1
	requestTypeDisconnect = 14

	maximumPacketSize = 1200

	// not valid UTF-8: the Latin-1 byte of "é"
	invalidUtf8 = "caf\xe9"
)

func (suite *MqttEnforcementSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.brokerPort, suite.openPort, suite.plainPort =
		try.GetFreePort(), try.GetFreePort(), try.GetFreePort(), try.GetFreePort()
	dir := writeFixtures(t, "mqtt-enforcement",
		map[string]int{"HTTP": suite.httpPort, "MQTT": suite.brokerPort, "MQTT_OPEN": suite.openPort, "MQTT_PLAIN": suite.plainPort})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	waitForScript(t, suite.baseUrl())
	try.WaitFor(t, func() bool {
		return isListening(suite.brokerPort) && isListening(suite.openPort) && isListening(suite.plainPort)
	})
}

// eachVersion runs the test for an MQTT 5 and an MQTT 3.1.1 client. The id is part of the topics
// and client ids of the test, so the two runs don't see each other's messages.
func (suite *MqttEnforcementSuite) eachVersion(test func(version byte, id string)) {
	suite.Run("MQTT 5", func() { test(5, "v5") })
	suite.Run("MQTT 3.1.1", func() { test(4, "v4") })
}

// validWill is a last will that the server binding accepts.
func validWill() *wireWill {
	return &wireWill{Topic: "home/status", Payload: "offline", QoS: 1}
}

// dial connects to the server without bindings.
func (suite *MqttEnforcementSuite) dial(version byte, clientId string) *mqttWire {
	return dialMqtt(suite.T(), suite.openPort, version, clientId, true)
}

// dialBroker connects to the server with bindings, with a will that its lastWill accepts.
func (suite *MqttEnforcementSuite) dialBroker(version byte, clientId string) *mqttWire {
	return dialMqttWithWill(suite.T(), suite.brokerPort, version, clientId, true, validWill())
}

// subscribe returns a client that is subscribed to the topic with QoS 1.
func (suite *MqttEnforcementSuite) subscribe(version byte, clientId, topic string) *mqttWire {
	w := suite.dial(version, clientId)
	w.subscribe(topic, 1)
	return w
}

func (suite *MqttEnforcementSuite) baseUrl() string {
	return fmt.Sprintf("http://127.0.0.1:%d", suite.httpPort)
}

// simPublish calls app.mqtt().publish() of the fixture script with the topic and options (as JSON).
func (suite *MqttEnforcementSuite) simPublish(args string) {
	try.Request(suite.T(), http.MethodPost, suite.baseUrl()+"/sim/mqtt",
		map[string]string{"Content-Type": "application/json"}, strings.NewReader(args),
		try.HasStatusCode(http.StatusNoContent))
}

// handlerRanFor returns true if the on('mqtt') handler of the fixture script ran for the topic.
func (suite *MqttEnforcementSuite) handlerRanFor(topic string) bool {
	t := suite.T()
	res, err := http.Get(suite.baseUrl() + "/sim/handled?topic=" + url.QueryEscape(topic))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode, string(body))
	return string(body) == "true"
}

// eventually polls the condition for a short time, for log entries that are written after the
// client got its answer.
func (suite *MqttEnforcementSuite) eventually(condition func() bool) {
	deadline := time.Now().Add(3 * time.Second)
	for !condition() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
}

// rejectedMessage returns the one message log entry of the topic that is marked with an error.
func (suite *MqttEnforcementSuite) rejectedMessage(topic string) map[string]any {
	t := suite.T()
	var rejected []map[string]any
	suite.eventually(func() bool {
		rejected = nil
		for _, m := range logMessagesOf(t, suite.cfg.Api.Port, smartHomeEnforcement, topic) {
			if m["error"] != nil && m["error"] != "" {
				rejected = append(rejected, m)
			}
		}
		return len(rejected) > 0
	})
	require.Len(t, rejected, 1, "rejected message of %s is not in the message log", topic)
	return rejected[0]
}

// requireNoRejectedMessage checks that the topic has log entries and none is marked with an error.
func (suite *MqttEnforcementSuite) requireNoRejectedMessage(api, topic string) {
	t := suite.T()
	entries := logMessagesOf(t, suite.cfg.Api.Port, api, topic)
	require.NotEmpty(t, entries, "no log entry for %s", topic)
	for _, m := range entries {
		require.Empty(t, m["error"], "message of %s is marked as rejected", topic)
	}
}

// requestLogEntry returns the entry of the given type (CONNECT, DISCONNECT) of the client's
// request log.
func (suite *MqttEnforcementSuite) requestLogEntry(clientId string, requestType float64) map[string]any {
	t := suite.T()
	var entry map[string]any
	suite.eventually(func() bool {
		entry = nil
		for _, e := range mqttRequestLog(t, suite.cfg.Api.Port, smartHomeEnforcement, clientId) {
			if e["type"] == requestType {
				entry = e
				return true
			}
		}
		return false
	})
	require.NotNil(t, entry, "no request log entry of type %v for client %s", requestType, clientId)
	return entry
}

// requireRejection publishes a message that the broker has to reject. An MQTT 5 client gets a PUBACK
// with the reason code and text, an MQTT 3.1.1 client no answer at all.
func (suite *MqttEnforcementSuite) requireRejection(w *mqttWire, topic, payload string, opts wirePublishOptions, code byte, text string) {
	if w.version != 5 {
		w.publishWithoutAck(topic, payload, opts)
		return
	}
	ack := w.publishForAck(topic, payload, opts)
	require.Equal(suite.T(), code, ack.ReasonCode)
	require.Equal(suite.T(), text, ack.ReasonString)
}

// TestPublishAboveBindingQosIsRejected verifies that a PUBLISH with a QoS above the qos of the
// operation binding is not delivered and answered with PUBACK 0x83 and the reason (MQTT 5, nothing
// for MQTT 3.1.1), and that the message log shows it with the error. QoS 1 and 0 are accepted.
func (suite *MqttEnforcementSuite) TestPublishAboveBindingQosIsRejected() {
	suite.eachVersion(func(version byte, id string) {
		t := suite.T()
		topic := "home/qos-" + id + "/temperature"
		subscriber := suite.subscribe(version, "qos-subscriber-"+id, topic)
		publisher := suite.dial(version, "qos-publisher-"+id)
		text := "qos 2 exceeds binding qos 1 of operation publishReading"

		suite.requireRejection(publisher, topic, `{"celsius":20}`, wirePublishOptions{QoS: 2}, reasonImplementationError, text)
		require.Equal(t, byte(0), publisher.publish(topic, `{"celsius":21}`, wirePublishOptions{QoS: 1}))
		require.Equal(t, byte(0), publisher.publish(topic, `{"celsius":22}`, wirePublishOptions{QoS: 0}))

		require.Equal(t, []string{`{"celsius":21}`, `{"celsius":22}`}, subscriber.mustReceivePayloads(2))
		subscriber.mustReceiveNothing()
		entry := suite.rejectedMessage(topic)
		require.Equal(t, text, entry["error"])
		require.Equal(t, "reading", entry["messageId"])
		require.Equal(t, float64(2), entry["qos"])
	})
}

// TestPublishWithRetainIsRejected verifies that the retain flag is rejected where the operation
// binding says retain: false, and that nothing is delivered or retained.
func (suite *MqttEnforcementSuite) TestPublishWithRetainIsRejected() {
	suite.eachVersion(func(version byte, id string) {
		t := suite.T()
		topic := "home/retain-" + id + "/temperature"
		subscriber := suite.subscribe(version, "retain-subscriber-"+id, topic)
		publisher := suite.dial(version, "retain-publisher-"+id)
		text := "retain is not allowed by binding of operation publishReading"

		suite.requireRejection(publisher, topic, `{"celsius":20}`, wirePublishOptions{QoS: 1, Retain: true}, reasonImplementationError, text)
		require.Equal(t, byte(0), publisher.publish(topic, `{"celsius":21}`, wirePublishOptions{QoS: 1}))

		require.Equal(t, []string{`{"celsius":21}`}, subscriber.mustReceivePayloads(1))
		subscriber.mustReceiveNothing()
		suite.subscribe(version, "retain-late-"+id, topic).mustReceiveNothing()
		require.Equal(t, text, suite.rejectedMessage(topic)["error"])
	})
}

// TestRetainTrueAllowsFlagAndNoFlag verifies that retain: true accepts a PUBLISH with the retain
// flag and one without, and that only the first one is retained.
func (suite *MqttEnforcementSuite) TestRetainTrueAllowsFlagAndNoFlag() {
	suite.eachVersion(func(version byte, id string) {
		t := suite.T()
		topic := "home/retain-true-" + id + "/lights"
		subscriber := suite.subscribe(version, "lights-subscriber-"+id, topic)
		publisher := suite.dial(version, "lights-publisher-"+id)

		require.Equal(t, byte(0), publisher.publish(topic, "on", wirePublishOptions{QoS: 1, Retain: true}))
		require.Equal(t, byte(0), publisher.publish(topic, "dimmed", wirePublishOptions{QoS: 1}))

		require.Equal(t, []string{"dimmed", "on"}, subscriber.mustReceivePayloads(2))
		late := suite.subscribe(version, "lights-late-"+id, topic)
		require.Equal(t, "on", late.mustReceive().Payload)
		late.mustReceiveNothing()
	})
}

// TestInvalidUtf8IsRejected verifies that a payload that is not valid UTF-8 is rejected with 0x99
// if the message binding says payloadFormatIndicator: 1, or if the client sends that property.
func (suite *MqttEnforcementSuite) TestInvalidUtf8IsRejected() {
	suite.Run("message binding", func() {
		suite.eachVersion(func(version byte, id string) {
			t := suite.T()
			topic := "home/utf8-" + id + "/notes"
			subscriber := suite.subscribe(version, "utf8-subscriber-"+id, topic)
			publisher := suite.dial(version, "utf8-publisher-"+id)
			text := "payload is not valid UTF-8 (payloadFormatIndicator 1 of message note)"

			suite.requireRejection(publisher, topic, invalidUtf8, wirePublishOptions{QoS: 1}, reasonPayloadFormatInvalid, text)
			require.Equal(t, byte(0), publisher.publish(topic, "café", wirePublishOptions{QoS: 1}))

			require.Equal(t, "café", subscriber.mustReceive().Payload)
			subscriber.mustReceiveNothing()
			entry := suite.rejectedMessage(topic)
			require.Equal(t, text, entry["error"])
			require.Equal(t, "note", entry["messageId"])
		})
	})

	suite.Run("client property", func() {
		t := suite.T()
		topic := "home/utf8-property/events"
		subscriber := suite.subscribe(5, "utf8-property-subscriber", topic)
		publisher := suite.dial(5, "utf8-property-publisher")
		text := "payload is not valid UTF-8 (payloadFormatIndicator 1 of publish)"

		suite.requireRejection(publisher, topic, invalidUtf8,
			wirePublishOptions{QoS: 1, Properties: mqttProperties{PayloadFormatIndicator: bytePtr(1)}}, reasonPayloadFormatInvalid, text)
		// the message has no binding, so the same bytes are fine without the property
		require.Equal(t, byte(0), publisher.publish(topic, invalidUtf8, wirePublishOptions{QoS: 1}))

		require.Equal(t, invalidUtf8, subscriber.mustReceive().Payload, "only the message without the property is delivered")
		subscriber.mustReceiveNothing()
		require.Equal(t, text, suite.rejectedMessage(topic)["error"])
	})
}

// TestRejectedPublishGetsNoAckForMqtt311AndQos0 verifies that no PUBACK is sent to an MQTT 3.1.1
// client and for QoS 0, for a binding violation and for a payload that doesn't match the schema.
// The PUBACK of the next message has no reason code for MQTT 3.1.1 (it used to have one for schema
// errors, which corrupted the stream). An MQTT 5 client with QoS 1 gets the schema error.
func (suite *MqttEnforcementSuite) TestRejectedPublishGetsNoAckForMqtt311AndQos0() {
	suite.Run("MQTT 3.1.1", func() {
		t := suite.T()
		topic := "home/no-ack-v4/temperature"
		publisher := suite.dial(4, "no-ack-publisher-v4")

		publisher.publishWithoutAck(topic, `{"celsius":20}`, wirePublishOptions{QoS: 2})
		publisher.publishWithoutAck(topic, `{"celsius":"hot"}`, wirePublishOptions{QoS: 1})

		ack := publisher.publishForAck(topic, `{"celsius":21}`, wirePublishOptions{QoS: 1})
		require.Equal(t, byte(0), ack.ReasonCode)
	})

	suite.Run("MQTT 5 QoS 0", func() {
		t := suite.T()
		topic := "home/no-ack-v5/temperature"
		publisher := suite.dial(5, "no-ack-publisher-v5")

		publisher.publishWithoutAck(topic, `{"celsius":20}`, wirePublishOptions{QoS: 0, Retain: true})
		publisher.publishWithoutAck(topic, `{"celsius":"hot"}`, wirePublishOptions{QoS: 0})

		ack := publisher.publishForAck(topic, `{"celsius":21}`, wirePublishOptions{QoS: 1})
		require.Equal(t, byte(0), ack.ReasonCode)
	})

	suite.Run("MQTT 5 schema error", func() {
		t := suite.T()
		topic := "home/no-ack-schema/temperature"
		publisher := suite.dial(5, "no-ack-publisher-schema")

		ack := publisher.publishForAck(topic, `{"celsius":"hot"}`, wirePublishOptions{QoS: 1})

		require.Equal(t, byte(reasonPayloadFormatInvalid), ack.ReasonCode)
		require.NotEmpty(t, ack.ReasonString)
		require.NotEmpty(t, suite.rejectedMessage(topic)["error"])
	})
}

// TestRejectedPublishRunsNoHandlerAndIsNotRetained verifies that a rejected message doesn't run the
// on('mqtt') handlers and isn't retained, while an accepted message does run them.
func (suite *MqttEnforcementSuite) TestRejectedPublishRunsNoHandlerAndIsNotRetained() {
	suite.eachVersion(func(version byte, id string) {
		t := suite.T()
		rejected := "home/no-handler-" + id + "/temperature"
		accepted := "home/handler-control-" + id + "/temperature"
		publisher := suite.dial(version, "no-handler-publisher-"+id)

		suite.requireRejection(publisher, rejected, `{"celsius":20}`, wirePublishOptions{QoS: 1, Retain: true},
			reasonImplementationError, "retain is not allowed by binding of operation publishReading")
		require.Equal(t, byte(0), publisher.publish(accepted, `{"celsius":21}`, wirePublishOptions{QoS: 1}))

		require.True(t, suite.handlerRanFor(accepted), "the handler runs for an accepted message")
		require.False(t, suite.handlerRanFor(rejected), "the handler must not run for a rejected message")
		suite.subscribe(version, "no-handler-late-"+id, rejected).mustReceiveNothing()
	})
}

// TestConnectWithoutRequiredWillIsRejected verifies that a client without a will can't connect to a
// server whose binding has a lastWill: CONNACK 0x83 with the reason for MQTT 5, a closed connection
// for MQTT 3.1.1, and the error in the request log.
func (suite *MqttEnforcementSuite) TestConnectWithoutRequiredWillIsRejected() {
	suite.eachVersion(func(version byte, id string) {
		clientId := "no-will-" + id

		wire, ack := connectMqtt(suite.T(), suite.brokerPort, version, clientId, true, nil)

		suite.requireConnectRejected(version, clientId, wire, ack, reasonImplementationError,
			"last will is required by binding of server broker")
	})
}

// requireConnectRejected checks the answer to a rejected CONNECT and its request log entry. The
// request log shows the reason code the client would have got also for MQTT 3.1.1. A text that ends
// with "..." is checked by its beginning, the rest is the error of the schema.
func (suite *MqttEnforcementSuite) requireConnectRejected(version byte, clientId string, wire *mqttWire, ack wireConnack, code byte, text string) {
	t := suite.T()
	requireText := func(actual any) {
		if prefix, ok := strings.CutSuffix(text, "..."); ok {
			require.Greater(t, len(fmt.Sprint(actual)), len(prefix))
			require.True(t, strings.HasPrefix(fmt.Sprint(actual), prefix), actual)
		} else {
			require.Equal(t, text, actual)
		}
	}

	if version == 5 {
		require.Equal(t, code, ack.ReasonCode)
		requireText(ack.ReasonString)
		wire.requireClosed() // the server closes the connection after a CONNACK with an error code
	} else {
		require.True(t, ack.Closed, "an MQTT 3.1.1 client is disconnected without CONNACK")
	}

	response, ok := suite.requestLogEntry(clientId, requestTypeConnect)["response"].(map[string]any)
	require.True(t, ok, "the request log has no response")
	reasonCode, ok := response["reasonCode"].(map[string]any)
	require.True(t, ok, "the response has no reason code")
	require.Equal(t, float64(code), reasonCode["code"])
	requireText(response["error"])
}

// TestConnectWithWrongWillIsRejected verifies the checks of the will against the lastWill binding.
func (suite *MqttEnforcementSuite) TestConnectWithWrongWillIsRejected() {
	tests := []struct {
		name string
		will wireWill
		code byte
		text string
	}{
		{
			name: "topic",
			will: wireWill{Topic: "home/other", Payload: "offline", QoS: 1},
			code: reasonTopicNameInvalid,
			text: "will topic 'home/other' does not match lastWill topic 'home/status' of server broker",
		},
		{
			name: "qos",
			will: wireWill{Topic: "home/status", Payload: "offline", QoS: 2},
			code: reasonImplementationError,
			text: "will qos 2 exceeds lastWill qos 1 of server broker",
		},
		{
			name: "retain",
			will: wireWill{Topic: "home/status", Payload: "offline", QoS: 1, Retain: true},
			code: reasonImplementationError,
			text: "will retain is not allowed by lastWill of server broker",
		},
		{
			name: "payload",
			will: wireWill{Topic: "home/status", Payload: "broken", QoS: 1},
			code: reasonPayloadFormatInvalid,
			text: "will payload: ...",
		},
	}
	for _, tt := range tests {
		suite.Run(tt.name, func() {
			suite.eachVersion(func(version byte, id string) {
				clientId := "wrong-will-" + tt.name + "-" + id
				will := tt.will

				wire, ack := connectMqtt(suite.T(), suite.brokerPort, version, clientId, true, &will)

				suite.requireConnectRejected(version, clientId, wire, ack, tt.code, tt.text)
			})
		})
	}
}

// TestConnackAnnouncesMaximumPacketSize verifies that an MQTT 5 client sees the maximumPacketSize
// of the server binding in the CONNACK, and doesn't if the binding doesn't set it.
func (suite *MqttEnforcementSuite) TestConnackAnnouncesMaximumPacketSize() {
	t := suite.T()

	_, ack := connectMqtt(t, suite.brokerPort, 5, "connack-limit", true, validWill())
	require.Equal(t, byte(0), ack.ReasonCode)
	require.NotNil(t, ack.MaximumPacketSize)
	require.Equal(t, uint32(maximumPacketSize), *ack.MaximumPacketSize)

	_, ack = connectMqtt(t, suite.plainPort, 5, "connack-no-limit", true, nil)
	require.Equal(t, byte(0), ack.ReasonCode)
	require.Nil(t, ack.MaximumPacketSize)
}

// payloadForPacketSize returns a payload that makes a QoS 0 PUBLISH to the topic exactly size
// bytes long (fixed header, 2 bytes remaining length, topic, MQTT 5 property length, payload).
func payloadForPacketSize(version byte, topic string, size int) string {
	overhead := 1 + 2 + 2 + len(topic)
	if version == 5 {
		overhead++
	}
	return strings.Repeat("a", size-overhead)
}

// TestTooLargePacketEndsConnection verifies that a packet above maximumPacketSize ends the
// connection (DISCONNECT 0x95 for MQTT 5, a close for MQTT 3.1.1), that it isn't delivered, that a
// packet of exactly the limit is accepted, and that the request log shows the event.
func (suite *MqttEnforcementSuite) TestTooLargePacketEndsConnection() {
	suite.eachVersion(func(version byte, id string) {
		t := suite.T()
		topic := "home/large-" + id + "/events"
		subscriber := suite.subscribe(version, "large-subscriber-"+id, topic)
		clientId := "large-publisher-" + id
		publisher := suite.dialBroker(version, clientId)

		atLimit := payloadForPacketSize(version, topic, maximumPacketSize)
		publisher.publish(topic, atLimit, wirePublishOptions{QoS: 0})
		require.Equal(t, atLimit, subscriber.mustReceive().Payload)

		publisher.publish(topic, payloadForPacketSize(version, topic, 2048), wirePublishOptions{QoS: 0})

		if version == 5 {
			require.Equal(t, byte(reasonPacketTooLarge), publisher.readDisconnect())
		}
		publisher.requireClosed()
		subscriber.mustReceiveNothing()
		request, ok := suite.requestLogEntry(clientId, requestTypeDisconnect)["request"].(map[string]any)
		require.True(t, ok, "the request log has no request")
		require.Equal(t, float64(reasonPacketTooLarge), request["reason"])
		require.Equal(t, "packet size 2048 exceeds maximumPacketSize 1200 of server broker", request["error"])
	})
}

// TestUnsetBindingFieldsAreNotChecked verifies that fields that a binding doesn't set are not
// checked: QoS 2, retain, bytes that are not UTF-8 and a large packet, with a channel that has no
// binding and on a server without bindings (no will required).
func (suite *MqttEnforcementSuite) TestUnsetBindingFieldsAreNotChecked() {
	suite.Run("operation without binding", func() {
		suite.eachVersion(func(version byte, id string) {
			t := suite.T()
			topic := "home/unset-" + id + "/events"
			publisher := suite.dial(version, "unset-publisher-"+id)

			require.Equal(t, byte(0), publisher.publish(topic, invalidUtf8, wirePublishOptions{QoS: 2, Retain: true}))

			suite.requireNoRejectedMessage(smartHomeEnforcement, topic)
		})
	})

	suite.Run("server without binding", func() {
		suite.eachVersion(func(version byte, id string) {
			t := suite.T()
			topic := "home/unset-server-" + id + "/events"
			subscriber := dialMqtt(t, suite.plainPort, version, "unset-server-subscriber-"+id, true)
			subscriber.subscribe(topic, 1)
			publisher := dialMqtt(t, suite.plainPort, version, "unset-server-publisher-"+id, true)
			large := payloadForPacketSize(version, topic, 5000)

			require.Equal(t, byte(0), publisher.publish(topic, large, wirePublishOptions{QoS: 0}))
			require.Equal(t, byte(0), publisher.publish(topic, invalidUtf8, wirePublishOptions{QoS: 2, Retain: true}))

			require.ElementsMatch(t, []string{large, invalidUtf8}, subscriber.mustReceivePayloads(2))
			suite.requireNoRejectedMessage(plainHome, topic)
		})
	})
}

// TestScriptPublishIsNotChecked verifies that app.mqtt().publish() of a script can use QoS and retain
// that the operation binding doesn't allow for clients: script arguments win.
func (suite *MqttEnforcementSuite) TestScriptPublishIsNotChecked() {
	t := suite.T()
	topic := "home/script/temperature"
	subscriber := suite.subscribe(5, "script-subscriber", topic)

	suite.simPublish(`{"topic":"` + topic + `","data":{"celsius":21.5},"qos":2,"retain":true}`)

	require.JSONEq(t, `{"celsius":21.5}`, subscriber.mustReceive().Payload)
	late := suite.subscribe(5, "script-late", topic)
	require.JSONEq(t, `{"celsius":21.5}`, late.mustReceive().Payload, "the message is retained")
	suite.requireNoRejectedMessage(smartHomeEnforcement, topic)
}

// TestHandlerChangeIsNotCheckedAgainstBindings verifies that a handler can set the retain flag
// where the operation binding says retain: false, the message is retained as the handler wants.
func (suite *MqttEnforcementSuite) TestHandlerChangeIsNotCheckedAgainstBindings() {
	suite.eachVersion(func(version byte, id string) {
		t := suite.T()
		topic := "home/handler-" + id + "/temperature"
		publisher := suite.dial(version, "handler-publisher-"+id)

		require.Equal(t, byte(0), publisher.publish(topic, `{"celsius":21}`, wirePublishOptions{QoS: 1}))

		late := suite.subscribe(version, "handler-late-"+id, topic)
		require.JSONEq(t, `{"celsius":21}`, late.mustReceive().Payload, "the handler set retain")
		suite.requireNoRejectedMessage(smartHomeEnforcement, topic)
	})
}

// TestScriptPublishWithDataSelectsSameMessageEveryRun verifies that app.mqtt().publish() with data picks
// the same message of a channel with two matching messages in every run: the first one of the
// document, not a random one.
func (suite *MqttEnforcementSuite) TestScriptPublishWithDataSelectsSameMessageEveryRun() {
	t := suite.T()
	topic := "home/scenes"
	runs := 25

	for i := 0; i < runs; i++ {
		suite.simPublish(`{"topic":"` + topic + `","data":"evening"}`)
	}

	entries := logMessagesOf(t, suite.cfg.Api.Port, smartHomeEnforcement, topic)
	require.Len(t, entries, runs)
	for _, entry := range entries {
		require.Equal(t, "sunrise", entry["messageId"])
	}
}
