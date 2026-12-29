package store_test

import (
	"encoding/json"
	"mokapi/engine/enginetest"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fakeClock lets tests move time forward instead of waiting for a message to expire.
type fakeClock struct {
	m   sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.m.Lock()
	defer c.m.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.m.Lock()
	defer c.m.Unlock()
	c.now = c.now.Add(d)
}

func newPropertiesStore(t *testing.T) (*store.Store, *fakeClock, *eventstest.Handler) {
	clock := &fakeClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	eh := &eventstest.Handler{}
	s := store.New(
		asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("test-server", "", ""),
			asyncapi3test.WithChannel("/foo/bar")),
		enginetest.NewEngine(), eh, monitor.NewMqtt())
	s.SetClock(clock.Now)
	t.Cleanup(s.Close)
	return s, clock, eh
}

func newV5Client(id string, s *store.Store) *client {
	c := newClient(id, s)
	c.clientCtx.ProtocolVersion = 5
	return c
}

func (c *client) subscribeQoS1(topic string) {
	c.send(&mqtt.Message{
		Payload: &mqtt.SubscribeRequest{
			MessageId: 1,
			Topics:    []mqtt.SubscribeTopic{{Name: topic, QoS: 1}},
		},
		Context: c.ctx,
	})
}

// publishQoS1 returns after the broker finished delivering to the current subscribers: Publish
// delivers in a goroutine, which could otherwise run after a following subscribe.
func (c *client) publishQoS1(topic string, props mqtt.PublishProperties, retain bool) {
	defer time.Sleep(100 * time.Millisecond)
	c.send(&mqtt.Message{
		Header: &mqtt.Header{QoS: 1, Retain: retain},
		Payload: &mqtt.PublishRequest{
			MessageId: 11, Topic: topic, Data: []byte("hello"), Properties: props,
		},
		Context: c.ctx,
	})
}

func (c *client) receive(t *testing.T) *mqtt.PublishRequest {
	_ = c.conn.SetReadDeadline(time.Now().Add(time.Second))
	res := &mqtt.Message{}
	require.NoError(t, res.Read(c.conn, c.clientCtx))
	return res.Payload.(*mqtt.PublishRequest)
}

func (c *client) requireNothingReceived(t *testing.T) {
	_ = c.conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
	res := &mqtt.Message{}
	require.Error(t, res.Read(c.conn, c.clientCtx))
}

func u32(v uint32) *uint32 { return &v }
func u8(v byte) *byte      { return &v }

func requestProperties(expiry *uint32) mqtt.PublishProperties {
	return mqtt.PublishProperties{
		ContentType:            "text/plain",
		PayloadFormatIndicator: u8(1),
		ResponseTopic:          "/foo/reply",
		CorrelationData:        []byte{0xff, 0x00, 0x01},
		MessageExpiryInterval:  expiry,
	}
}

func TestPublish_PropertiesAreForwarded(t *testing.T) {
	s, _, _ := newPropertiesStore(t)
	publisher := newV5Client("publisher", s)
	defer publisher.close()
	consumer := newV5Client("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribeQoS1("/foo/bar")

	publisher.publishQoS1("/foo/bar", requestProperties(u32(60)), false)

	pub := consumer.receive(t)
	require.Equal(t, requestProperties(u32(60)), pub.Properties)
}

func TestPublish_RetainedMessageKeepsPropertiesAndReceivedAt(t *testing.T) {
	s, clock, _ := newPropertiesStore(t)

	_, err := s.Publish(
		&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello"), Properties: requestProperties(u32(60))},
		store.PublishArgs{Retain: true},
	)
	require.NoError(t, err)

	topic, _ := s.Topic("/foo/bar")
	require.Equal(t, requestProperties(u32(60)), topic.Retained.Properties)
	require.Equal(t, clock.Now(), topic.Retained.ReceivedAt)
}

func TestSubscribe_RetainedMessageIsDeliveredWithRemainingInterval(t *testing.T) {
	s, clock, _ := newPropertiesStore(t)
	publisher := newV5Client("publisher", s)
	defer publisher.close()
	consumer := newV5Client("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()

	publisher.publishQoS1("/foo/bar", requestProperties(u32(10)), true)
	clock.Advance(3500 * time.Millisecond)
	consumer.subscribeQoS1("/foo/bar")

	pub := consumer.receive(t)
	require.Equal(t, uint32(7), *pub.Properties.MessageExpiryInterval)
	require.Equal(t, "/foo/reply", pub.Properties.ResponseTopic)

	topic, _ := s.Topic("/foo/bar")
	require.Equal(t, uint32(10), *topic.Retained.Properties.MessageExpiryInterval, "stored message stays unchanged")
}

func TestSubscribe_ExpiredRetainedMessageIsRemoved(t *testing.T) {
	s, clock, _ := newPropertiesStore(t)
	publisher := newV5Client("publisher", s)
	defer publisher.close()
	consumer := newV5Client("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()

	publisher.publishQoS1("/foo/bar", requestProperties(u32(2)), true)
	clock.Advance(2 * time.Second)
	consumer.subscribeQoS1("/foo/bar")

	consumer.requireNothingReceived(t)
	topic, _ := s.Topic("/foo/bar")
	require.Nil(t, topic.Retained)
}

func TestSubscribe_RetainedMessageWithoutIntervalNeverExpires(t *testing.T) {
	s, clock, _ := newPropertiesStore(t)
	publisher := newV5Client("publisher", s)
	defer publisher.close()
	consumer := newV5Client("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()

	publisher.publishQoS1("/foo/bar", requestProperties(nil), true)
	clock.Advance(24 * time.Hour)
	consumer.subscribeQoS1("/foo/bar")

	pub := consumer.receive(t)
	require.Nil(t, pub.Properties.MessageExpiryInterval)
}

func TestSubscribe_RetainedMessageToMqtt3SubscriberHasNoProperties(t *testing.T) {
	s, _, _ := newPropertiesStore(t)
	publisher := newV5Client("publisher", s)
	defer publisher.close()
	consumer := newClient("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()

	publisher.publishQoS1("/foo/bar", requestProperties(u32(10)), true)
	consumer.subscribeQoS1("/foo/bar")

	pub := consumer.receive(t)
	require.Equal(t, mqtt.PublishProperties{}, pub.Properties)
	require.Equal(t, "hello", string(pub.Data))
}

// publishWhileConsumerIsOffline subscribes with QoS 1, goes away and reconnects. The channel is closed
// when the store has handled the CONNECT and sent the queued messages, see connectAsync.
func publishWhileConsumerIsOffline(t *testing.T, s *store.Store, clock *fakeClock, expiry uint32, offline time.Duration) (*client, <-chan struct{}) {
	publisher := newV5Client("publisher", s)
	t.Cleanup(publisher.close)
	consumer := newV5Client("consumer", s)
	publisher.connect()
	consumer.connectKeepingSession()
	consumer.subscribeQoS1("/foo/bar")
	consumer.close()

	publisher.publishQoS1("/foo/bar", requestProperties(u32(expiry)), false)
	clock.Advance(offline)

	consumer = newV5Client("consumer", s)
	t.Cleanup(consumer.close)
	return consumer, consumer.connectAsync()
}

func TestResendInflight_SendsRemainingInterval(t *testing.T) {
	s, clock, _ := newPropertiesStore(t)

	consumer, connected := publishWhileConsumerIsOffline(t, s, clock, 10, 4*time.Second)

	pub := consumer.receive(t)
	<-connected
	require.Equal(t, uint32(6), *pub.Properties.MessageExpiryInterval)
	require.Equal(t, []byte{0xff, 0x00, 0x01}, pub.Properties.CorrelationData)
}

func TestResendInflight_SkipsExpiredMessage(t *testing.T) {
	s, clock, _ := newPropertiesStore(t)

	consumer, connected := publishWhileConsumerIsOffline(t, s, clock, 10, 10*time.Second)

	<-connected
	consumer.requireNothingReceived(t)
}

func TestLogMessage_QoSAndProperties(t *testing.T) {
	s, _, eh := newPropertiesStore(t)

	_, err := s.Publish(
		&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello"), Properties: requestProperties(u32(60))},
		store.PublishArgs{QoS: 1},
	)
	require.NoError(t, err)

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	require.Len(t, evts, 1)
	b, err := json.Marshal(evts[0].Data)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(b, &got))
	require.Equal(t, float64(1), got["qos"])
	require.Equal(t, map[string]any{
		"contentType":            "text/plain",
		"payloadFormatIndicator": float64(1),
		"responseTopic":          "/foo/reply",
		"correlationDataBase64":  "/wAB",
		"messageExpiryInterval":  float64(60),
	}, got["properties"])
}

func TestLogMessage_CorrelationDataAsText(t *testing.T) {
	s, _, eh := newPropertiesStore(t)

	_, err := s.Publish(
		&mqtt.PublishRequest{Topic: "/foo/bar", Properties: mqtt.PublishProperties{CorrelationData: []byte("req-7")}},
		store.PublishArgs{},
	)
	require.NoError(t, err)

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	b, _ := json.Marshal(evts[0].Data)
	var got map[string]any
	require.NoError(t, json.Unmarshal(b, &got))
	require.Equal(t, map[string]any{"correlationData": "req-7"}, got["properties"])
}

func TestLogMessage_WithoutPropertiesOmitsThem(t *testing.T) {
	s, _, eh := newPropertiesStore(t)

	_, err := s.Publish(&mqtt.PublishRequest{Topic: "/foo/bar", Data: []byte("hello")}, store.PublishArgs{})
	require.NoError(t, err)

	evts := eh.GetEvents(events.NewTraits().WithNamespace("mqtt"))
	b, _ := json.Marshal(evts[0].Data)
	require.NotContains(t, string(b), "properties")
}

func TestPublish_IntervalZeroIsDeliveredToConnectedSubscriber(t *testing.T) {
	s, _, _ := newPropertiesStore(t)
	publisher := newV5Client("publisher", s)
	defer publisher.close()
	consumer := newV5Client("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()
	consumer.subscribeQoS1("/foo/bar")

	publisher.publishQoS1("/foo/bar", requestProperties(u32(0)), true)

	pub := consumer.receive(t)
	require.Equal(t, uint32(0), *pub.Properties.MessageExpiryInterval)
}

func TestSubscribe_RetainedMessageWithIntervalZeroIsNotDelivered(t *testing.T) {
	s, _, _ := newPropertiesStore(t)
	publisher := newV5Client("publisher", s)
	defer publisher.close()
	consumer := newV5Client("consumer", s)
	defer consumer.close()
	publisher.connect()
	consumer.connect()

	publisher.publishQoS1("/foo/bar", requestProperties(u32(0)), true)
	consumer.subscribeQoS1("/foo/bar")

	consumer.requireNothingReceived(t)
}
