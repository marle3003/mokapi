package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/try"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/stretchr/testify/require"
)

const firstByteDISCONNECT = 0xE0

// disconnect ends the session the way an MQTT client does it: with a DISCONNECT packet, followed by
// the close of the connection.
func (w *mqttWire) disconnect() {
	w.t.Helper()
	body := []byte{}
	if w.version == 5 {
		body = []byte{0x00} // normal disconnection
	}
	w.send(firstByteDISCONNECT, body)
	w.close()
}

// dashboardClients returns the ids of the clients that the dashboard REST API lists for the MQTT API.
func (suite *MqttBindingsSuite) dashboardClients() []string {
	t := suite.T()
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/services/mqtt/%s",
		suite.cfg.Api.Port, url.PathEscape("Sensor Bindings")))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)

	var info struct {
		Clients []struct {
			ClientId string `json:"clientId"`
		} `json:"clients"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&info))
	var ids []string
	for _, c := range info.Clients {
		ids = append(ids, c.ClientId)
	}
	return ids
}

// waitForClientListed polls the dashboard: the broker handles the DISCONNECT asynchronously.
func (suite *MqttBindingsSuite) waitForClientListed(clientId string, listed bool) {
	try.WaitFor(suite.T(), func() bool {
		return slices.Contains(suite.dashboardClients(), clientId) == listed
	})
}

// TestCleanSessionClientIsGoneAfterDisconnect verifies that a client with CleanSession=1 is no
// longer listed in the dashboard after its DISCONNECT. MQTT 3.1.1, 3.1.2.4: the session lasts as
// long as the connection.
func (suite *MqttBindingsSuite) TestCleanSessionClientIsGoneAfterDisconnect() {
	topic := "sensors/clean-session-gone"
	subscriber := suite.dial(4, "clean-session-gone", true)
	subscriber.subscribe(topic, 1)
	suite.waitForClientListed("clean-session-gone", true)

	subscriber.disconnect()

	suite.waitForClientListed("clean-session-gone", false)
}

// TestPersistentSessionClientIsKeptAfterDisconnect verifies that a client with CleanSession=0 stays
// listed after its DISCONNECT, because the broker keeps its session for the next connect.
func (suite *MqttBindingsSuite) TestPersistentSessionClientIsKeptAfterDisconnect() {
	subscriber := suite.dial(4, "persistent-session-kept", false)
	subscriber.subscribe("sensors/persistent-session-kept", 1)

	subscriber.disconnect()

	// nothing changes that could be awaited, so give the broker time to handle the DISCONNECT
	time.Sleep(500 * time.Millisecond)
	require.Contains(suite.T(), suite.dashboardClients(), "persistent-session-kept")
}

// eachVersion runs the test for MQTT 3.1.1 and MQTT 5, id makes topics and client ids unique.
func (suite *MqttBindingsSuite) eachVersion(test func(version byte, id string)) {
	for _, version := range []byte{4, 5} {
		suite.Run(fmt.Sprintf("version %d", version), func() { test(version, fmt.Sprintf("v%d", version)) })
	}
}

func (suite *MqttBindingsSuite) dialWithWill(version byte, clientId, topic string) *mqttWire {
	return dialMqttWithWill(suite.T(), suite.mqttPort, version, clientId, true, &wireWill{Topic: topic, Payload: "offline", QoS: 1})
}

// TestWillIsPublishedOnConnectionLoss verifies the main purpose of a will (MQTT 3.1.1, 3.1.2.5): the
// broker publishes it when the connection ends without a DISCONNECT.
func (suite *MqttBindingsSuite) TestWillIsPublishedOnConnectionLoss() {
	suite.eachVersion(func(version byte, id string) {
		topic := "sensors/will-lost-" + id
		subscriber := suite.subscribe(version, "will-lost-subscriber-"+id, topic)
		device := suite.dialWithWill(version, "will-lost-device-"+id, topic)

		device.close()

		require.Equal(suite.T(), "offline", subscriber.mustReceive().Payload)
		subscriber.mustReceiveNothing()
	})
}

// TestWillIsNotPublishedAfterDisconnect verifies that a DISCONNECT discards the will.
func (suite *MqttBindingsSuite) TestWillIsNotPublishedAfterDisconnect() {
	suite.eachVersion(func(version byte, id string) {
		topic := "sensors/will-disconnect-" + id
		subscriber := suite.subscribe(version, "will-disconnect-subscriber-"+id, topic)
		device := suite.dialWithWill(version, "will-disconnect-device-"+id, topic)

		device.disconnect()

		subscriber.mustReceiveNothing()
	})
}

// TestKeepAliveTimeoutEndsConnectionAndPublishesWill verifies that the broker closes the connection of
// a client that sends nothing within one and a half times the keep alive (MQTT 3.1.1, 3.1.2.10).
func (suite *MqttBindingsSuite) TestKeepAliveTimeoutEndsConnectionAndPublishesWill() {
	suite.eachVersion(func(version byte, id string) {
		topic := "sensors/keep-alive-" + id
		subscriber := suite.subscribe(version, "keep-alive-subscriber-"+id, topic)
		device, _ := connectMqttWith(suite.T(), suite.mqttPort, version, "keep-alive-device-"+id, true,
			&wireWill{Topic: topic, Payload: "offline", QoS: 1}, wireConnectOptions{KeepAlive: 1})

		require.Equal(suite.T(), "offline", subscriber.mustReceive().Payload)
		device.requireClosed()
	})
}

// TestSecondConnectWithSameClientIdEndsFirstConnection verifies that the broker closes the existing
// connection of a client id and publishes its will (MQTT 3.1.1, 3.1.4), as after a network change.
func (suite *MqttBindingsSuite) TestSecondConnectWithSameClientIdEndsFirstConnection() {
	suite.eachVersion(func(version byte, id string) {
		topic := "sensors/take-over-" + id
		subscriber := suite.subscribe(version, "take-over-subscriber-"+id, topic)
		first := suite.dialWithWill(version, "take-over-device-"+id, topic)

		suite.dial(version, "take-over-device-"+id, true)

		require.Equal(suite.T(), "offline", subscriber.mustReceive().Payload)
		first.requireClosed()
	})
}

// TestCleanSessionClientIsGoneAfterConnectionLoss verifies that the session of a client with
// CleanSession=1 ends with the connection, also without a DISCONNECT (MQTT 3.1.1, 3.1.2.4).
func (suite *MqttBindingsSuite) TestCleanSessionClientIsGoneAfterConnectionLoss() {
	device := suite.dial(4, "clean-session-lost", true)
	suite.waitForClientListed("clean-session-lost", true)

	device.close()

	suite.waitForClientListed("clean-session-lost", false)
}
