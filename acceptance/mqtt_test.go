package acceptance

import (
	"encoding/json"
	"fmt"
	"io"
	"mokapi/config/static"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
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

type MqttSuite struct{ BaseSuite }

func (suite *MqttSuite) SetupSuite() {
	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	wd, err := os.Getwd()
	require.NoError(suite.T(), err)
	cfg.ConfigFile = path.Join(wd, "mokapi.yaml")
	cfg.Providers.File.Directories = []static.FileConfig{{Path: "./mqtt"}}
	cfg.Api.Search.Enabled = true
	suite.initCmd(cfg)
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
	time.Sleep(2 * time.Second)
	t := suite.T()

	m := suite.cmd.App.Mqtt.Get("Sensor Service")
	topic, _ := m.Topic("sensors/temperature")
	require.NotNil(t, topic.Retained)
	require.Equal(t, `{"sensorId":"s123","value":12.3}`, string(topic.Retained.Data))
}

func (suite *MqttSuite) TestPublish() {
	time.Sleep(2 * time.Second)
	t := suite.T()

	c := mqtttest.NewClient("localhost:8883")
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
	time.Sleep(2 * time.Second)
	t := suite.T()

	c := mqtttest.NewClient("localhost:8883")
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
	time.Sleep(2 * time.Second)
	t := suite.T()

	subscriber := mqtttest.NewClient("localhost:8883")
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

	publisher := mqtttest.NewClient("localhost:8883")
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
	waitForScript(suite.T(), "http://localhost:18095")

	body := `{"topic":"` + topic + `","message":` + message + `}`
	try.Request(suite.T(), http.MethodPost, "http://localhost:18095/sim/mqtt",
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

	c := mqtttest.NewClient("localhost:8883")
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

// TestConnectV5WithEmptyClientIdReturnsAssignedClientIdentifier verifies that an MQTT 5 client
// with a zero-length client id learns the id chosen by the broker from the CONNACK (3.2.2.3.7).
func (suite *MqttSuite) TestConnectV5WithEmptyClientIdReturnsAssignedClientIdentifier() {
	time.Sleep(2 * time.Second)
	t := suite.T()

	c := mqtttest.NewClient("localhost:8883")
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
	_, err = subscriber.Send(&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.SUBSCRIBE},
		Payload: &mqtt.SubscribeRequest{
			MessageId: 2,
			Topics:    []mqtt.SubscribeTopic{{Name: "devices/status", QoS: 0}},
		},
	})
	require.NoError(t, err)

	msg, err := subscriber.Recv()
	require.NoError(t, err, "retained message must be delivered to the new subscriber after reload")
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
	dir := writeFixtures(suite.T(), "mqtt-bindings", []string{"asyncapi.yml", "invalid.yml"},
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
	subscriber := suite.dial(5, "redelivery-subscriber", false)
	subscriber.subscribe(topic, 1)
	subscriber.close()

	publisher := suite.dial(5, "redelivery-publisher", true)
	publisher.publish(topic, "request", wirePublishOptions{QoS: 1, Properties: requestProperties()})

	reconnected := suite.dial(5, "redelivery-subscriber", false)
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
	subscriber := suite.dial(5, "offline-subscriber", false)
	subscriber.subscribe(topic, 1)
	subscriber.close()

	publisher := suite.dial(5, "offline-publisher", true)
	publisher.publish(topic, "short-lived", wirePublishOptions{QoS: 1,
		Properties: mqttProperties{MessageExpiryInterval: uint32Ptr(1)}})
	publisher.publish(topic, "long-lived", wirePublishOptions{QoS: 1,
		Properties: mqttProperties{MessageExpiryInterval: uint32Ptr(60)}})
	time.Sleep(1500 * time.Millisecond)

	reconnected := suite.dial(5, "offline-subscriber", false)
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
