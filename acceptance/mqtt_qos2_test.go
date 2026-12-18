package acceptance

import (
	"encoding/binary"
	"time"

	"github.com/stretchr/testify/require"
)

// The packet types and fixed headers of the QoS 2 handshake (MQTT 3.1.1 and 5, 3.5 to 3.7).
const (
	packetPUBREC   = 5
	packetPUBREL   = 6
	packetPUBCOMP  = 7
	packetPINGRESP = 13

	firstBytePUBREC  = 0x50
	firstBytePUBREL  = 0x62 // the flags 0x02 are fixed
	firstBytePUBCOMP = 0x70
	firstBytePINGREQ = 0xc0
)

// expectPacket returns the flags and body of the next packet that is not a PUBLISH and fails the
// test if it is not of the given type or the broker closes the connection.
func (w *mqttWire) expectPacket(expected byte) (flags byte, body []byte) {
	w.t.Helper()
	for {
		typ, flags, body, err := w.tryReadPacket(5 * time.Second)
		require.NoError(w.t, err, "expected packet type %d but the connection is closed or silent", expected)
		if typ == packetPUBLISH {
			w.pending = append(w.pending, w.parsePublish(flags, body))
			continue
		}
		require.Equal(w.t, expected, typ, "expected packet type %d, got %d", expected, typ)
		return flags, body
	}
}

// requireConnectionOpen sends a PINGREQ: a broker that ended the connection does not answer it.
func (w *mqttWire) requireConnectionOpen() {
	w.t.Helper()
	w.send(firstBytePINGREQ, nil)
	w.expectPacket(packetPINGRESP)
}

// writeHandshakePacket sends a PUBREC, PUBREL or PUBCOMP with the shortest valid body: the packet
// identifier (for MQTT 5 the reason code 0x00 and the properties can be left out).
func (w *mqttWire) writeHandshakePacket(first byte, id uint16) {
	w.t.Helper()
	body := make([]byte, 2)
	binary.BigEndian.PutUint16(body, id)
	w.send(first, body)
}

// requireHandshakePacket checks a PUBREC, PUBREL or PUBCOMP for the packet identifier.
func (w *mqttWire) requireHandshakePacket(typ, expectedFlags byte, id uint16) {
	w.t.Helper()
	flags, body := w.expectPacket(typ)
	require.Equal(w.t, expectedFlags, flags)
	require.GreaterOrEqual(w.t, len(body), 2)
	require.Equal(w.t, id, binary.BigEndian.Uint16(body))
}

// nextPublishWithId returns the packet identifier of the next QoS > 0 PUBLISH the broker sends.
func (w *mqttWire) nextPublishWithId() (id uint16, qos byte) {
	w.t.Helper()
	typ, flags, body, err := w.tryReadPacket(5 * time.Second)
	require.NoError(w.t, err, "no PUBLISH within 5s")
	require.Equal(w.t, byte(packetPUBLISH), typ)
	topicLen := int(binary.BigEndian.Uint16(body))
	return binary.BigEndian.Uint16(body[2+topicLen:]), (flags >> 1) & 0x03
}

func (suite *MqttBindingsSuite) eachProtocolVersion(test func(version byte, id string)) {
	suite.Run("MQTT 5", func() { test(5, "v5") })
	suite.Run("MQTT 3.1.1", func() { test(4, "v4") })
}

// TestQos2PublishIsAnsweredWithPubrecAndPubcomp verifies the handshake of a publisher: PUBLISH is
// answered with PUBREC, PUBREL with PUBCOMP, and the connection stays open (MQTT 3.1.1 4.3.3).
func (suite *MqttBindingsSuite) TestQos2PublishIsAnsweredWithPubrecAndPubcomp() {
	suite.eachProtocolVersion(func(version byte, id string) {
		publisher := suite.dial(version, "qos2-publisher-"+id, true)

		packetId := publisher.writePublish("sensors/qos2-"+id, "21", wirePublishOptions{QoS: 2})
		publisher.requireHandshakePacket(packetPUBREC, 0x00, packetId)

		publisher.writeHandshakePacket(firstBytePUBREL, packetId)
		publisher.requireHandshakePacket(packetPUBCOMP, 0x00, packetId)

		publisher.requireConnectionOpen()
	})
}

// TestQos2PublishIsDeliveredOnce verifies exactly-once delivery: a PUBLISH that the publisher sends
// again with DUP before it sent the PUBREL (it did not get the PUBREC) is answered but not
// delivered a second time.
func (suite *MqttBindingsSuite) TestQos2PublishIsDeliveredOnce() {
	suite.eachProtocolVersion(func(version byte, id string) {
		topic := "sensors/qos2-once-" + id
		subscriber := suite.dial(version, "qos2-once-subscriber-"+id, true)
		subscriber.subscribe(topic, 0)
		publisher := suite.dial(version, "qos2-once-publisher-"+id, true)

		packetId := publisher.writePublish(topic, "21", wirePublishOptions{QoS: 2})
		publisher.requireHandshakePacket(packetPUBREC, 0x00, packetId)
		publisher.packetId-- // the same packet identifier again, with the DUP flag
		publisher.writePublish(topic, "21", wirePublishOptions{QoS: 2, Dup: true})
		publisher.requireHandshakePacket(packetPUBREC, 0x00, packetId)
		publisher.writeHandshakePacket(firstBytePUBREL, packetId)
		publisher.requireHandshakePacket(packetPUBCOMP, 0x00, packetId)

		require.Equal(suite.T(), "21", subscriber.mustReceive().Payload)
		subscriber.mustReceiveNothing()
	})
}

// TestQos2MessageIsDeliveredWithHandshake verifies the handshake of a subscriber: it answers the
// PUBLISH with PUBREC, the broker sends PUBREL, the subscriber answers PUBCOMP. The connection stays
// open and the message is not sent again.
func (suite *MqttBindingsSuite) TestQos2MessageIsDeliveredWithHandshake() {
	suite.eachProtocolVersion(func(version byte, id string) {
		topic := "sensors/qos2-subscriber-" + id
		subscriber := suite.dial(version, "qos2-subscriber-"+id, true)
		subscriber.subscribe(topic, 2)
		publisher := suite.dial(version, "qos2-subscriber-publisher-"+id, true)
		// the answer of the publisher is not part of this test
		publisher.writePublish(topic, "21", wirePublishOptions{QoS: 2})

		packetId, qos := subscriber.nextPublishWithId()
		require.Equal(suite.T(), byte(2), qos)

		subscriber.writeHandshakePacket(firstBytePUBREC, packetId)
		subscriber.requireHandshakePacket(packetPUBREL, 0x02, packetId)
		subscriber.writeHandshakePacket(firstBytePUBCOMP, packetId)

		subscriber.requireConnectionOpen()
		subscriber.mustReceiveNothing()
	})
}

// TestRejectedQos2PublishIsAnsweredPerProtocolVersion verifies that a QoS 2 PUBLISH above the
// binding QoS is not delivered. An MQTT 5 client gets the reason in the PUBREC and a retry with the
// same packet identifier is checked again, it is not taken for a duplicate. A PUBREL for it gets a
// PUBCOMP with "packet identifier not found". An MQTT 3.1.1 client gets no PUBREC at all.
func (suite *MqttEnforcementSuite) TestRejectedQos2PublishIsAnsweredPerProtocolVersion() {
	text := "qos 2 exceeds binding qos 1 of operation publishReading"

	suite.Run("MQTT 5", func() {
		t := suite.T()
		topic := "home/qos2-rejected-v5/temperature"
		subscriber := suite.subscribe(5, "qos2-rejected-subscriber-v5", topic)
		publisher := suite.dial(5, "qos2-rejected-publisher-v5")

		packetId := publisher.writePublish(topic, `{"celsius":20}`, wirePublishOptions{QoS: 2})
		_, body := publisher.expectPacket(packetPUBREC)
		ack := publisher.parseAck(body)
		require.Equal(t, packetId, ack.PacketId)
		require.Equal(t, byte(reasonImplementationError), ack.ReasonCode)
		require.Equal(t, text, ack.ReasonString)

		publisher.packetId--
		publisher.writePublish(topic, `{"celsius":20}`, wirePublishOptions{QoS: 2, Dup: true})
		_, body = publisher.expectPacket(packetPUBREC)
		require.Equal(t, byte(reasonImplementationError), publisher.parseAck(body).ReasonCode, "the retry is checked again")

		publisher.writeHandshakePacket(firstBytePUBREL, packetId)
		_, body = publisher.expectPacket(packetPUBCOMP)
		ack = publisher.parseAck(body)
		require.Equal(t, packetId, ack.PacketId)
		require.Equal(t, byte(0x92), ack.ReasonCode)

		subscriber.mustReceiveNothing()
	})

	suite.Run("MQTT 3.1.1", func() {
		topic := "home/qos2-rejected-v4/temperature"
		subscriber := suite.subscribe(4, "qos2-rejected-subscriber-v4", topic)
		publisher := suite.dial(4, "qos2-rejected-publisher-v4")

		publisher.publishWithoutAck(topic, `{"celsius":20}`, wirePublishOptions{QoS: 2})

		publisher.requireConnectionOpen()
		subscriber.mustReceiveNothing()
	})
}
