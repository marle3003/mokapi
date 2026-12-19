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
