package store_test

import (
	"fmt"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/mqtt/mqtttest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"mokapi/schema/json/schema/schematest"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

func newQosStore(t *testing.T, retry time.Duration) *store.Store {
	return newQosStoreWith(t, retry, enginetest.NewEngine(), &eventstest.Handler{})
}

func newQosStoreWith(t *testing.T, retry time.Duration, emitter common.EventEmitter, eh events.Handler) *store.Store {
	s := store.New(
		asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("test-server", "", ""),
			asyncapi3test.WithChannel("/foo/bar")),
		emitter, eh, monitor.NewMqtt())
	// the retry ticker starts with the first CONNECT
	s.RetryInterval = retry
	t.Cleanup(s.Close)
	return s
}

func (c *client) subscribe(topic string, qos byte) {
	c.send(&mqtt.Message{
		Payload: &mqtt.SubscribeRequest{
			MessageId: 1,
			Topics:    []mqtt.SubscribeTopic{{Name: topic, QoS: qos}},
		},
		Context: c.ctx,
	})
}

func (c *client) publishQoS(qos byte, id uint16, dup bool) *mqtttest.MessageRecorder {
	return c.publishAt("/foo/bar", qos, id, dup)
}

// A subscriber that acknowledges a QoS 1 message with PUBACK must not get the message again.
func TestInflight_Qos1IsClearedByPuback(t *testing.T) {
	s := newQosStore(t, 200*time.Millisecond)
	publisher := newClient("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 1)

	publisher.publishQoS(1, 11, false)
	pub := consumer.receive(t)

	consumer.acknowledge(mqtt.PUBACK, pub.MessageId)

	// the retry interval is 200ms, so the message would be sent again within this second
	consumer.requireNothingReceivedFor(t, time.Second)
}

// MQTT 3.1.1 4.3.3: the receiver of a QoS 2 PUBLISH answers PUBREC, not PUBACK.
func TestPublish_Qos2IsAnsweredWithPubrec(t *testing.T) {
	for _, version := range []byte{4, 5} {
		t.Run(map[byte]string{4: "MQTT 3.1.1", 5: "MQTT 5"}[version], func(t *testing.T) {
			s := newQosStore(t, time.Hour)
			publisher := newClient("publisher", s)
			defer publisher.close()
			publisher.clientCtx.ProtocolVersion = version
			publisher.connect()

			rr := publisher.publishQoS(2, 7, false)

			require.NotNil(t, rr.Message)
			require.Equal(t, mqtt.PUBREC, rr.Message.Header.Type)
			require.Equal(t, uint16(7), rr.Message.Payload.(*mqtt.PublishResponse).MessageId)
		})
	}
}

// MQTT 3.1.1 4.3.3 (Method B): a PUBLISH that is sent again with DUP before the PUBREL is
// acknowledged but not delivered a second time (exactly once).
func TestPublish_Qos2DuplicateIsDeliveredOnce(t *testing.T) {
	s := newQosStore(t, time.Hour)
	publisher := newClient("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 0)

	publisher.publishQoS(2, 7, false)
	publisher.publishQoS(2, 7, true)

	consumer.receive(t)
	consumer.requireNothingReceivedFor(t, 300*time.Millisecond)
}

func (c *client) receiveMessage(t *testing.T) *mqtt.Message {
	_ = c.conn.SetReadDeadline(time.Now().Add(time.Second))
	res := &mqtt.Message{}
	require.NoError(t, res.Read(c.conn, c.clientCtx))
	return res
}

func (c *client) acknowledge(typ mqtt.Type, id uint16) *mqtttest.MessageRecorder {
	return c.send(&mqtt.Message{
		Header:  &mqtt.Header{Type: typ},
		Payload: &mqtt.PublishResponse{MessageId: id},
		Context: c.ctx,
	})
}

func (c *client) requireNothingReceivedFor(t *testing.T, d time.Duration) {
	_ = c.conn.SetReadDeadline(time.Now().Add(d))
	res := &mqtt.Message{}
	err := res.Read(c.conn, c.clientCtx)
	require.Error(t, err, "unexpected packet %v", res.Payload)
}

// The in-flight entry keeps the packet as it was sent: a QoS 2 message for a QoS 1 subscriber is
// sent with QoS 1 and so it is resent.
func TestInflight_ResendUsesEffectiveQos(t *testing.T) {
	s := newQosStore(t, 200*time.Millisecond)
	publisher := newClient("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 1)

	publisher.publishQoS(2, 11, false)

	first := consumer.receiveMessage(t)
	resent := consumer.receiveMessage(t)
	require.Equal(t, byte(1), first.Header.QoS)
	require.Equal(t, byte(1), resent.Header.QoS)
	require.Equal(t, first.Payload.(*mqtt.PublishRequest).MessageId, resent.Payload.(*mqtt.PublishRequest).MessageId)
}

// A retained message that is published to existing subscribers is sent without the retain flag,
// and it is resent the same way.
func TestInflight_ResendKeepsRetainFlagAsSent(t *testing.T) {
	s := newQosStore(t, 200*time.Millisecond)
	publisher := newClient("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 1)

	publisher.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: 1, Retain: true},
		Payload: &mqtt.PublishRequest{MessageId: 3, Topic: "/foo/bar", Data: []byte("hello")},
		Context: publisher.ctx,
	})

	first := consumer.receiveMessage(t)
	resent := consumer.receiveMessage(t)
	require.False(t, first.Header.Retain)
	require.Equal(t, first.Header.Retain, resent.Header.Retain)
}

func TestInflight_UnknownPubackIsIgnored(t *testing.T) {
	s := newQosStore(t, 200*time.Millisecond)
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.connect()

	rr := consumer.acknowledge(mqtt.PUBACK, 99)

	require.Nil(t, rr.Message)
}

func (c *client) connectWith(clean bool) {
	c.send(&mqtt.Message{
		Payload: &mqtt.ConnectRequest{ClientId: c.clientCtx.ClientId, CleanSession: clean},
		Context: c.ctx,
	})
}

func (c *client) publishAt(topic string, qos byte, id uint16, dup bool) *mqtttest.MessageRecorder {
	return c.send(&mqtt.Message{
		Header:  &mqtt.Header{QoS: qos, Dup: dup},
		Payload: &mqtt.PublishRequest{MessageId: id, Topic: topic, Data: []byte("hello")},
		Context: c.ctx,
	})
}

func requireAcknowledgement(t *testing.T, rr *mqtttest.MessageRecorder, typ mqtt.Type, id uint16) *mqtt.PublishResponse {
	require.NotNil(t, rr.Message, "no acknowledgement")
	require.Equal(t, typ, rr.Message.Header.Type)
	res := rr.Message.Payload.(*mqtt.PublishResponse)
	require.Equal(t, id, res.MessageId)
	return res
}

func TestPublish_Qos1IsStillAnsweredWithPuback(t *testing.T) {
	s := newQosStore(t, time.Hour)
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.connect()

	rr := publisher.publishQoS(1, 5, false)

	requireAcknowledgement(t, rr, mqtt.PUBACK, 5)
}

func TestPublish_PubrelIsAnsweredWithPubcompAndFreesTheId(t *testing.T) {
	s := newQosStore(t, time.Hour)
	publisher := newClient("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 0)

	publisher.publishQoS(2, 7, false)
	rr := publisher.acknowledge(mqtt.PUBREL, 7)
	requireAcknowledgement(t, rr, mqtt.PUBCOMP, 7)
	publisher.publishQoS(2, 7, false)

	consumer.receive(t)
	consumer.receive(t)
}

func TestPublish_Qos2DuplicateWritesNoSecondLogEntryAndRunsNoHandler(t *testing.T) {
	eh := &eventstest.Handler{}
	emitter := &countingEmitter{}
	s := newQosStoreWith(t, time.Hour, emitter, eh)
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.connect()

	publisher.publishQoS(2, 7, false)
	rr := publisher.publishQoS(2, 7, true)

	requireAcknowledgement(t, rr, mqtt.PUBREC, 7)
	require.Equal(t, int32(1), emitter.calls.Load())
	require.Len(t, eh.GetEvents(events.NewTraits().WithNamespace("mqtt").With("type", "message")), 1)
}

// The packet identifier is known by the id alone, a sender that lost the PUBREC may leave the DUP flag out.
func TestPublish_Qos2DuplicateIsRecognizedWithoutDupFlag(t *testing.T) {
	s := newQosStore(t, time.Hour)
	publisher := newClient("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 0)

	publisher.publishQoS(2, 7, false)
	rr := publisher.publishQoS(2, 7, false)

	requireAcknowledgement(t, rr, mqtt.PUBREC, 7)
	consumer.receive(t)
	consumer.requireNothingReceivedFor(t, 200*time.Millisecond)
}

func TestPublish_UnknownPubrelIsAnsweredWithPubcomp(t *testing.T) {
	// MQTT 3.1.1 has no reason code, the codec leaves it out
	for _, version := range []byte{4, 5} {
		t.Run(map[byte]string{4: "MQTT 3.1.1", 5: "MQTT 5"}[version], func(t *testing.T) {
			s := newQosStore(t, time.Hour)
			publisher := newClient("publisher", s)
			defer publisher.close()
			publisher.clientCtx.ProtocolVersion = version
			publisher.connect()

			rr := publisher.acknowledge(mqtt.PUBREL, 99)

			res := requireAcknowledgement(t, rr, mqtt.PUBCOMP, 99)
			require.Equal(t, mqtt.PacketIdentifierNotFound, res.ReasonCode)
		})
	}
}

func TestPublish_Qos2RejectedByBindingMqtt5GetsPubrecWithReason(t *testing.T) {
	emitter := &countingEmitter{}
	s := newBoundStore(emitter, &eventstest.Handler{})
	defer s.Close()
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.clientCtx.ProtocolVersion = 5
	publisher.connect()

	rr := publisher.publishAt("foo", 2, 7, false)

	res := requireAcknowledgement(t, rr, mqtt.PUBREC, 7)
	require.Equal(t, mqtt.ImplementationSpecificError, res.ReasonCode)
	require.Equal(t, "qos 2 exceeds binding qos 1 of operation publishFoo", res.Properties.ReasonString())

	// the id is not kept: the retry is checked again and the PUBREL finds nothing
	rr = publisher.publishAt("foo", 2, 7, true)
	require.Equal(t, mqtt.ImplementationSpecificError, requireAcknowledgement(t, rr, mqtt.PUBREC, 7).ReasonCode)
	rr = publisher.acknowledge(mqtt.PUBREL, 7)
	require.Equal(t, mqtt.PacketIdentifierNotFound, requireAcknowledgement(t, rr, mqtt.PUBCOMP, 7).ReasonCode)
}

func TestPublish_Qos2RejectedBySchemaMqtt5GetsPubrecWithReason(t *testing.T) {
	s := store.New(
		asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("test-server", "", ""),
			asyncapi3test.WithChannel("/num", asyncapi3test.WithMessage("msg", asyncapi3test.WithPayload(schematest.New("integer"))))),
		enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewMqtt())
	defer s.Close()
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.clientCtx.ProtocolVersion = 5
	publisher.connect()

	rr := publisher.publishAt("/num", 2, 7, false)

	res := requireAcknowledgement(t, rr, mqtt.PUBREC, 7)
	require.Equal(t, mqtt.PayloadFormatInvalid, res.ReasonCode)
	require.NotEmpty(t, res.Properties.ReasonString())
}

func TestPublish_Qos2RejectedByBindingMqtt311GetsNoPubrec(t *testing.T) {
	s := newBoundStore(&countingEmitter{}, &eventstest.Handler{})
	defer s.Close()
	publisher := newClient("publisher", s)
	defer publisher.close()
	publisher.clientCtx.ProtocolVersion = 4
	publisher.connect()

	rr := publisher.publishAt("foo", 2, 7, false)

	require.Nil(t, rr.Message)
}

func TestPublish_Qos2IdIsKeptWithSessionAndDroppedWithCleanSession(t *testing.T) {
	for _, tc := range []struct {
		name      string
		clean     bool
		delivered int
	}{
		{name: "CleanSession=0 keeps the id", clean: false, delivered: 1},
		{name: "CleanSession=1 drops the id", clean: true, delivered: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newQosStore(t, time.Hour)
			consumer := newClient("consumer", s)
			defer consumer.close()
			consumer.connect()
			consumer.subscribe("/foo/bar", 0)
			publisher := newClient("publisher", s)
			publisher.connectWith(tc.clean)
			publisher.publishQoS(2, 7, false)
			publisher.close()

			again := newClient("publisher", s)
			defer again.close()
			again.connectWith(tc.clean)
			rr := again.publishQoS(2, 7, true)

			requireAcknowledgement(t, rr, mqtt.PUBREC, 7)
			for i := 0; i < tc.delivered; i++ {
				consumer.receive(t)
			}
			consumer.requireNothingReceivedFor(t, 200*time.Millisecond)
		})
	}
}

func (c *client) acknowledgeWith(typ mqtt.Type, id uint16, reason mqtt.PublishReason) *mqtttest.MessageRecorder {
	return c.send(&mqtt.Message{
		Header:  &mqtt.Header{Type: typ},
		Payload: &mqtt.PublishResponse{MessageId: id, ReasonCode: reason},
		Context: c.ctx,
	})
}

// qos2Delivery connects a subscriber and delivers one QoS 2 message to it. A short retry interval
// shows a resend quickly, but only MQTT 3.1.1 clients get one.
func qos2Delivery(t *testing.T, version byte, retry time.Duration) (*store.Store, *client, uint16) {
	s := newQosStore(t, retry)
	publisher := newClient("publisher", s)
	t.Cleanup(publisher.close)
	consumer := newClient("consumer", s)
	t.Cleanup(consumer.close)
	consumer.clientCtx.ProtocolVersion = version
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 2)

	publisher.publishQoS(2, 11, false)
	pub := consumer.receiveMessage(t)
	require.Equal(t, byte(2), pub.Header.QoS)
	return s, consumer, pub.Payload.(*mqtt.PublishRequest).MessageId
}

// MQTT 3.1.1 4.3.3: the PUBREC of the receiver is answered with a PUBREL, the PUBCOMP completes
// the delivery.
func TestInflight_PubrecIsAnsweredWithPubrel(t *testing.T) {
	_, consumer, id := qos2Delivery(t, 5, time.Hour)

	rr := consumer.acknowledge(mqtt.PUBREC, id)

	requireAcknowledgement(t, rr, mqtt.PUBREL, id)
	require.Equal(t, byte(1), rr.Message.Header.QoS, "the fixed header of a PUBREL is 0x62")
}

func TestInflight_RepeatedPubrecIsAnsweredWithPubrelAgain(t *testing.T) {
	_, consumer, id := qos2Delivery(t, 5, time.Hour)

	consumer.acknowledge(mqtt.PUBREC, id)
	rr := consumer.acknowledge(mqtt.PUBREC, id)

	requireAcknowledgement(t, rr, mqtt.PUBREL, id)
}

func TestInflight_PubcompCompletesTheDelivery(t *testing.T) {
	_, consumer, id := qos2Delivery(t, 4, 200*time.Millisecond)

	consumer.acknowledge(mqtt.PUBREC, id)
	_ = consumer.receiveMessage(t) // the resend of the PUBREL is not part of this test
	consumer.acknowledge(mqtt.PUBCOMP, id)

	consumer.requireNothingReceivedFor(t, time.Second)
}

// MQTT 5 4.3.3: a PUBREC with a reason code of 0x80 or more ends the delivery, there is no PUBREL.
func TestInflight_PubrecWithErrorEndsTheDelivery(t *testing.T) {
	s, consumer, id := qos2Delivery(t, 5, time.Hour)

	rr := consumer.acknowledgeWith(mqtt.PUBREC, id, mqtt.ImplementationSpecificError)

	require.Nil(t, rr.Message)
	// MQTT 5 has no timer resend, the session resume shows whether the entry is gone
	go resendInflight(s, "consumer", 0)
	consumer.requireNothingReceivedFor(t, 300*time.Millisecond)
}

func TestInflight_PubackWithErrorEndsTheDelivery(t *testing.T) {
	s, consumer, first := consumerWithDelivery(t, 5, time.Hour)

	consumer.acknowledgeWith(mqtt.PUBACK, first.Payload.(*mqtt.PublishRequest).MessageId, mqtt.ImplementationSpecificError)

	// MQTT 5 has no timer resend, the session resume shows whether the entry is gone
	go resendInflight(s, "consumer", 0)
	consumer.requireNothingReceivedFor(t, 300*time.Millisecond)
}

func TestInflight_UnknownPubrecIsAnsweredWithPubrel(t *testing.T) {
	s := newQosStore(t, time.Hour)
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.clientCtx.ProtocolVersion = 5
	consumer.connect()

	rr := consumer.acknowledge(mqtt.PUBREC, 99)

	res := requireAcknowledgement(t, rr, mqtt.PUBREL, 99)
	require.Equal(t, mqtt.PacketIdentifierNotFound, res.ReasonCode)
}

func TestInflight_UnknownPubcompIsIgnored(t *testing.T) {
	s := newQosStore(t, time.Hour)
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.connect()

	rr := consumer.acknowledge(mqtt.PUBCOMP, 99)

	require.Nil(t, rr.Message)
}

// A PUBACK does not complete a QoS 2 delivery.
func TestInflight_PubackForQos2DeliveryIsIgnored(t *testing.T) {
	s, consumer, id := qos2Delivery(t, 5, time.Hour)

	rr := consumer.acknowledge(mqtt.PUBACK, id)
	require.Nil(t, rr.Message)

	go resendInflight(s, "consumer", 0)
	again := consumer.receiveMessage(t)
	require.Equal(t, mqtt.PUBLISH, again.Header.Type, "the PUBLISH is resent")
	require.Equal(t, byte(2), again.Header.QoS)
}

// A PUBREC is not valid for a QoS 1 delivery: no PUBREL, the delivery stays in flight.
func TestInflight_PubrecForQos1DeliveryIsIgnored(t *testing.T) {
	s, consumer, first := consumerWithDelivery(t, 5, time.Hour)
	id := first.Payload.(*mqtt.PublishRequest).MessageId

	rr := consumer.acknowledge(mqtt.PUBREC, id)
	require.Nil(t, rr.Message)

	go resendInflight(s, "consumer", 0)
	again := consumer.receiveMessage(t)
	require.Equal(t, mqtt.PUBLISH, again.Header.Type, "the PUBLISH is resent")
	require.Equal(t, byte(1), again.Header.QoS)
	require.Equal(t, id, again.Payload.(*mqtt.PublishRequest).MessageId)
}

func TestInflight_RetainedQos2MessageIsDeliveredWithHandshake(t *testing.T) {
	s := newQosStore(t, time.Hour)
	_, err := s.Publish(&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello")}, store.PublishArgs{QoS: 2, Retain: true})
	require.NoError(t, err)
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.connect()

	consumer.subscribe("/foo/bar", 2)
	pub := consumer.receiveMessage(t)
	require.Equal(t, byte(2), pub.Header.QoS)
	id := pub.Payload.(*mqtt.PublishRequest).MessageId

	requireAcknowledgement(t, consumer.acknowledge(mqtt.PUBREC, id), mqtt.PUBREL, id)
	require.Nil(t, consumer.acknowledge(mqtt.PUBCOMP, id).Message)
}

func resendInflight(s *store.Store, clientId string, d time.Duration) {
	for _, c := range s.Clients() {
		if c.Id == clientId {
			c.ResendInflight(d)
		}
	}
}

// consumerWithDelivery subscribes with QoS 1 and receives the first delivery.
func consumerWithDelivery(t *testing.T, version byte, retry time.Duration) (*store.Store, *client, *mqtt.Message) {
	s := newQosStore(t, retry)
	publisher := newClient("publisher", s)
	t.Cleanup(publisher.close)
	consumer := newClient("consumer", s)
	t.Cleanup(consumer.close)
	consumer.clientCtx.ProtocolVersion = version
	publisher.connect()
	consumer.connectKeepingSession()
	consumer.subscribe("/foo/bar", 1)
	publisher.publishQoS(1, 11, false)
	return s, consumer, consumer.receiveMessage(t)
}

// MQTT 3.1.1 4.4: the PUBLISH is sent again with the DUP flag.
func TestResend_Mqtt311ResendsWithDupFlagOnTimer(t *testing.T) {
	_, consumer, first := consumerWithDelivery(t, 4, 200*time.Millisecond)

	resent := consumer.receiveMessage(t)

	require.False(t, first.Header.Dup)
	require.True(t, resent.Header.Dup)
	require.Equal(t, first.Payload.(*mqtt.PublishRequest).MessageId, resent.Payload.(*mqtt.PublishRequest).MessageId)
}

// MQTT 5 4.4: the server resends only when the session is resumed.
func TestResend_Mqtt5ResendsOnlyOnSessionResume(t *testing.T) {
	s, consumer, first := consumerWithDelivery(t, 5, 200*time.Millisecond)

	consumer.requireNothingReceivedFor(t, time.Second)

	go resendInflight(s, "consumer", 0)
	resent := consumer.receiveMessage(t)
	require.True(t, resent.Header.Dup)
	require.Equal(t, first.Payload.(*mqtt.PublishRequest).MessageId, resent.Payload.(*mqtt.PublishRequest).MessageId)
}

func TestResend_Mqtt5ResendsOnReconnectWithKeptSession(t *testing.T) {
	s, consumer, first := consumerWithDelivery(t, 5, time.Hour)
	consumer.close()

	again := newClient("consumer", s)
	defer again.close()
	again.clientCtx.ProtocolVersion = 5
	connected := again.connectAsync()

	resent := again.receiveMessage(t)
	<-connected
	require.Equal(t, mqtt.PUBLISH, resent.Header.Type)
	require.True(t, resent.Header.Dup)
	require.Equal(t, first.Payload.(*mqtt.PublishRequest).MessageId, resent.Payload.(*mqtt.PublishRequest).MessageId)
}

// After the PUBREC only the PUBREL is sent again, never the PUBLISH (MQTT 3.1.1 4.4).
func TestResend_AfterPubrecOnlyPubrelIsResent(t *testing.T) {
	for _, version := range []byte{4, 5} {
		t.Run(map[byte]string{4: "MQTT 3.1.1", 5: "MQTT 5"}[version], func(t *testing.T) {
			s := newQosStore(t, time.Hour)
			publisher := newClient("publisher", s)
			defer publisher.close()
			consumer := newClient("consumer", s)
			defer consumer.close()
			consumer.clientCtx.ProtocolVersion = version
			publisher.connect()
			consumer.connect()
			consumer.subscribe("/foo/bar", 2)
			publisher.publishQoS(2, 11, false)
			id := consumer.receiveMessage(t).Payload.(*mqtt.PublishRequest).MessageId
			consumer.acknowledge(mqtt.PUBREC, id)

			go resendInflight(s, "consumer", 0)

			resent := consumer.receiveMessage(t)
			require.Equal(t, mqtt.PUBREL, resent.Header.Type)
			require.Equal(t, byte(1), resent.Header.QoS)
			require.Equal(t, id, resent.Payload.(*mqtt.PublishResponse).MessageId)
			consumer.requireNothingReceivedFor(t, 200*time.Millisecond)
		})
	}
}

func TestResend_Mqtt311ResendsPubrelOnTimer(t *testing.T) {
	s := newQosStore(t, 200*time.Millisecond)
	publisher := newClient("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.clientCtx.ProtocolVersion = 4
	publisher.connect()
	consumer.connect()
	consumer.subscribe("/foo/bar", 2)
	publisher.publishQoS(2, 11, false)
	id := consumer.receiveMessage(t).Payload.(*mqtt.PublishRequest).MessageId
	consumer.acknowledge(mqtt.PUBREC, id)

	resent := consumer.receiveMessage(t)

	require.Equal(t, mqtt.PUBREL, resent.Header.Type)
}

// Resending at the session resume and on the timer at the same time is harmless: the client
// answers a duplicate with the same acknowledgement.
func TestResend_ResumeTwiceSendsTheMessageTwice(t *testing.T) {
	s, consumer, _ := consumerWithDelivery(t, 5, time.Hour)

	go func() {
		resendInflight(s, "consumer", 0)
		resendInflight(s, "consumer", 0)
	}()

	require.True(t, consumer.receiveMessage(t).Header.Dup)
	require.True(t, consumer.receiveMessage(t).Header.Dup)
}

func TestResend_ExpiredMessageIsDroppedForBothVersions(t *testing.T) {
	for _, version := range []byte{4, 5} {
		t.Run(map[byte]string{4: "MQTT 3.1.1", 5: "MQTT 5"}[version], func(t *testing.T) {
			s := newQosStore(t, time.Hour)
			clock := &fakeClock{now: time.Now()}
			s.SetClock(clock.Now)
			consumer := newClient("consumer", s)
			defer consumer.close()
			consumer.clientCtx.ProtocolVersion = version
			consumer.connect()
			consumer.subscribe("/foo/bar", 1)
			_, err := s.Publish(&mqtt.PublishRequest{
				Topic: "/foo/bar", Data: []byte("hello"),
				Properties: mqtt.PublishProperties{MessageExpiryInterval: u32(5)},
			}, store.PublishArgs{QoS: 1})
			require.NoError(t, err)
			consumer.receiveMessage(t)
			clock.Advance(6 * time.Second)

			go resendInflight(s, "consumer", 0)

			consumer.requireNothingReceivedFor(t, 300*time.Millisecond)
		})
	}
}

// The subscriber has the message once it sent the PUBREC, so its expiry does not end the delivery:
// the PUBREL is still sent.
func TestResend_PubrelIsResentAfterTheMessageExpired(t *testing.T) {
	s := newQosStore(t, time.Hour)
	clock := &fakeClock{now: time.Now()}
	s.SetClock(clock.Now)
	consumer := newClient("consumer", s)
	defer consumer.close()
	consumer.clientCtx.ProtocolVersion = 5
	consumer.connect()
	consumer.subscribe("/foo/bar", 2)
	_, err := s.Publish(&mqtt.PublishRequest{
		Topic: "/foo/bar", Data: []byte("hello"),
		Properties: mqtt.PublishProperties{MessageExpiryInterval: u32(5)},
	}, store.PublishArgs{QoS: 2})
	require.NoError(t, err)
	id := consumer.receiveMessage(t).Payload.(*mqtt.PublishRequest).MessageId
	requireAcknowledgement(t, consumer.acknowledge(mqtt.PUBREC, id), mqtt.PUBREL, id)
	clock.Advance(6 * time.Second)

	go resendInflight(s, "consumer", 0)

	resent := consumer.receiveMessage(t)
	require.Equal(t, mqtt.PUBREL, resent.Header.Type)
	require.Equal(t, id, resent.Payload.(*mqtt.PublishResponse).MessageId)
}

// loseConnection ends the connection of a client without a DISCONNECT, as the server does when the
// network is gone. The test side of the pipe is closed after the store learned about it, so a send
// attempt of the store would fail.
func loseConnection(s *store.Store, c *client) {
	s.ConnectionClosed(c.clientCtx, nil)
	c.close()
}

// loggedErrors returns the errors Mokapi logs while the test runs.
func loggedErrors(t *testing.T) func() []string {
	hook := logtest.NewGlobal()
	t.Cleanup(func() { log.StandardLogger().ReplaceHooks(make(log.LevelHooks)) })
	return func() []string {
		var errs []string
		for _, e := range hook.AllEntries() {
			if e.Level <= log.ErrorLevel {
				errs = append(errs, e.Message)
			}
		}
		return errs
	}
}

// A session without a connection keeps QoS 1 and 2 messages for its next connection, they have never been sent
// (MQTT 3.1.1 3.1.2.4, 4.3.2 [MQTT-4.3.2-2], 4.3.3 [MQTT-4.3.3-2]).
func TestOfflineSession_QueuedMessages(t *testing.T) {
	for _, qos := range []byte{1, 2} {
		t.Run(fmt.Sprintf("QoS %d is sent after the reconnect without DUP", qos), func(t *testing.T) {
			s := newQosStore(t, 50*time.Millisecond)
			errs := loggedErrors(t)
			publisher := newClient("publisher", s)
			defer publisher.close()
			publisher.connect()
			consumer := newClient("consumer", s)
			consumer.connect()
			consumer.subscribe("/foo/bar", qos)
			loseConnection(s, consumer)

			publisher.publishAt("/foo/bar", qos, 11, false)
			// the retry timer runs meanwhile, it must not touch a session without a connection
			time.Sleep(300 * time.Millisecond)

			again := newClient("consumer", s)
			defer again.close()
			connected := again.connectAsync()
			msg := again.receiveMessage(t)
			<-connected
			require.Equal(t, mqtt.PUBLISH, msg.Header.Type)
			require.Equal(t, qos, msg.Header.QoS)
			require.False(t, msg.Header.Dup, "the message was never sent")
			require.Empty(t, errs())
		})

		t.Run(fmt.Sprintf("QoS %d a second resend has DUP", qos), func(t *testing.T) {
			s := newQosStore(t, time.Hour)
			publisher := newClient("publisher", s)
			defer publisher.close()
			publisher.connect()
			consumer := newClient("consumer", s)
			consumer.connect()
			consumer.subscribe("/foo/bar", qos)
			loseConnection(s, consumer)
			publisher.publishAt("/foo/bar", qos, 11, false)
			time.Sleep(100 * time.Millisecond)
			again := newClient("consumer", s)
			defer again.close()
			connected := again.connectAsync()
			require.False(t, again.receiveMessage(t).Header.Dup)
			<-connected

			go resendInflight(s, "consumer", 0)

			require.True(t, again.receiveMessage(t).Header.Dup)
		})

		t.Run(fmt.Sprintf("QoS %d sent before the connection loss comes with DUP", qos), func(t *testing.T) {
			s := newQosStore(t, time.Hour)
			publisher := newClient("publisher", s)
			defer publisher.close()
			publisher.connect()
			consumer := newClient("consumer", s)
			consumer.connect()
			consumer.subscribe("/foo/bar", qos)
			publisher.publishAt("/foo/bar", qos, 11, false)
			require.False(t, consumer.receiveMessage(t).Header.Dup)
			loseConnection(s, consumer)

			again := newClient("consumer", s)
			defer again.close()
			connected := again.connectAsync()
			resent := again.receiveMessage(t)
			<-connected

			require.True(t, resent.Header.Dup)
		})
	}

	t.Run("QoS 0 is dropped", func(t *testing.T) {
		s := newQosStore(t, time.Hour)
		errs := loggedErrors(t)
		publisher := newClient("publisher", s)
		defer publisher.close()
		publisher.connect()
		consumer := newClient("consumer", s)
		consumer.connect()
		consumer.subscribe("/foo/bar", 0)
		loseConnection(s, consumer)

		publisher.publishAt("/foo/bar", 0, 0, false)
		time.Sleep(100 * time.Millisecond)

		again := newClient("consumer", s)
		defer again.close()
		again.connect()
		again.requireNothingReceived(t)
		require.Empty(t, errs())
	})
}
