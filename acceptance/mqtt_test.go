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
