package store

import (
	"math"
	"mokapi/mqtt"
	"slices"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

type ClientState uint8

const (
	ClientConnected ClientState = iota
	ClientDisconnected
)

type Client struct {
	Id                    string
	Clean                 bool
	SessionExpiryInterval int32
	KeepAlive             int16

	// m guards everything below, publish requests reach a client from many connections
	m            sync.Mutex
	subscription map[string]Subscription
	willMessage  *Message
	lastSeen     time.Time
	state        ClientState
	ctx          *mqtt.ClientContext
	messageId    uint16
	inflight     []*InflightMessage
	// receivedQoS2 holds the packet identifiers of QoS 2 messages the client sent that are
	// handled and wait for the PUBREL. Part of the session, separate from the identifiers of
	// the deliveries to the client.
	receivedQoS2 map[uint16]struct{}
	now          func() time.Time
}

type Subscription struct {
	// may contain special topic wildcard characters
	Name string
	QoS  byte
}

// inflightState tells which acknowledgement a delivery waits for (MQTT 3.1.1 4.3).
type inflightState uint8

const (
	// awaitingAck: the PUBLISH is sent, PUBACK (QoS 1) or PUBREC (QoS 2) is missing
	awaitingAck inflightState = iota
	// awaitingComplete: the PUBREL is sent, PUBCOMP is missing
	awaitingComplete
)

// InflightMessage is a delivery that the subscriber has not acknowledged completely. QoS and Retain
// are those of the PUBLISH as it was sent: QoS is the lower one of message and subscription, Retain is
// only set for a retained message that was sent because of a new subscription.
type InflightMessage struct {
	MessageId uint16
	Message   *Message
	QoS       byte
	Retain    bool
	State     inflightState
	Retries   int
	SendAt    time.Time
}

// publish delivers a new message to all matching subscriptions right away. Expiry does not
// apply: the message has not been held, so the original interval is sent (MQTT 5, 3.3.2.3.3).
// The retain flag is not set, also if the message was published with it (3.3.1.3).
func (c *Client) publish(msg *Message) {
	for _, sub := range c.subscriptions() {
		if topicMatches(sub.Name, msg.Topic) {
			c.deliver(msg, sub, false, msg.Properties)
		}
	}
}

// publishRetained delivers a retained message for a new subscription, with the retain flag
// (3.3.1.3). It is not delivered if it has expired or the client has unsubscribed in the meantime.
func (c *Client) publishRetained(msg *Message, sub Subscription) {
	props, ok := msg.propertiesAt(c.now())
	if !ok || !c.isSubscribed(sub.Name) {
		return
	}
	c.deliver(msg, sub, true, props)
}

func (c *Client) deliver(msg *Message, sub Subscription, retain bool, props mqtt.PublishProperties) {
	effectiveQoS := min(msg.QoS, sub.QoS)

	id := uint16(0)
	if effectiveQoS > 0 {
		var ok bool
		id, ok = c.addInflight(msg, effectiveQoS, retain)
		if !ok {
			log.Errorf("mqtt: all packet identifiers of client '%s' are in use, message for topic %s dropped", c.Id, msg.Topic)
			return
		}
	}

	err := c.context().Send(newPublishPacket(msg, id, effectiveQoS, false, retain, props))
	if err != nil {
		log.Errorf("mqtt: failed to publish msg %d: %v", id, err)
	}
}

// newPublishPacket builds the PUBLISH sent to a subscriber. props are the properties
// to deliver, see Message.propertiesAt.
func newPublishPacket(msg *Message, id uint16, qos byte, dup, retain bool, props mqtt.PublishProperties) *mqtt.Message {
	return &mqtt.Message{
		Header: &mqtt.Header{
			Type:   mqtt.PUBLISH,
			QoS:    qos,
			Dup:    dup,
			Retain: retain,
		},
		Payload: &mqtt.PublishRequest{
			MessageId:  id,
			Topic:      msg.Topic,
			Data:       msg.Data,
			Properties: props,
		},
	}
}

func (c *Client) Subscribe(topic string, qos byte) Subscription {
	c.m.Lock()
	defer c.m.Unlock()

	if c.subscription == nil {
		c.subscription = map[string]Subscription{}
	}

	sub := Subscription{Name: topic, QoS: qos}
	c.subscription[topic] = sub
	return sub
}

// Unsubscribe reports whether the client was subscribed to topic.
func (c *Client) Unsubscribe(topic string) bool {
	c.m.Lock()
	defer c.m.Unlock()

	_, ok := c.subscription[topic]
	delete(c.subscription, topic)
	return ok
}

func (c *Client) isSubscribed(topic string) bool {
	c.m.Lock()
	defer c.m.Unlock()

	_, ok := c.subscription[topic]
	return ok
}

func (c *Client) subscriptions() []Subscription {
	c.m.Lock()
	defer c.m.Unlock()

	subs := make([]Subscription, 0, len(c.subscription))
	for _, sub := range c.subscription {
		subs = append(subs, sub)
	}
	return subs
}

// Will returns the will message set on connect.
func (c *Client) Will() *Message {
	c.m.Lock()
	defer c.m.Unlock()

	return c.willMessage
}

func (c *Client) SetWill(msg *Message) {
	c.m.Lock()
	defer c.m.Unlock()

	c.willMessage = msg
}

// attach binds the client to the connection it (re)connected with.
func (c *Client) attach(ctx *mqtt.ClientContext, keepAlive int16) {
	c.m.Lock()
	defer c.m.Unlock()

	c.ctx = ctx
	c.KeepAlive = keepAlive
	c.lastSeen = time.Now()
}

// endsWithConnection reports whether the session ends with the network connection: with
// CleanSession=1 for MQTT 3.1.1 (3.1.2.4), with a Session Expiry Interval of 0 for MQTT 5
// (3.1.2.11.2). Clean Start of MQTT 5 only discards an old session at CONNECT.
func (c *Client) endsWithConnection() bool {
	if c.ProtocolVersion() >= 5 {
		return c.SessionExpiryInterval == 0
	}
	return c.Clean
}

func (c *Client) checkSession(now time.Time) {
	c.m.Lock()
	defer c.m.Unlock()

	if now.After(c.lastSeen.Add(time.Duration(c.KeepAlive) * time.Second)) {
		c.state = ClientConnected
	}
}

func (c *Client) context() *mqtt.ClientContext {
	c.m.Lock()
	defer c.m.Unlock()

	return c.ctx
}

// ResendInflight sends the deliveries again that are not acknowledged: the PUBLISH with the DUP
// flag, or the PUBREL if the subscriber answered with PUBREC (MQTT 3.1.1 4.4). With a duration it
// is the retry timer, which only MQTT 3.1.1 clients get: an MQTT 5 client gets a resend only when it
// resumes its session, duration 0 (MQTT 5 4.4). Messages that expired are dropped for both.
func (c *Client) ResendInflight(duration time.Duration) {
	c.m.Lock()
	ctx := c.ctx
	now := c.now()
	retryTimer := duration > 0
	skipResend := retryTimer && ctx.ProtocolVersion >= 5
	pending := c.inflight[:0]
	var packets []*mqtt.Message
	for _, inflight := range c.inflight {
		props, ok := inflight.Message.propertiesAt(now)
		// the PUBREL is sent whatever happens to the message, the subscriber has it
		if !ok && inflight.State == awaitingAck {
			continue
		}
		pending = append(pending, inflight)

		if skipResend || (retryTimer && inflight.SendAt.Add(duration).After(now)) {
			continue
		}

		if inflight.State == awaitingComplete {
			packets = append(packets, acknowledgement(mqtt.PUBREL, inflight.MessageId, mqtt.PublishSuccess, nil))
		} else {
			packets = append(packets, newPublishPacket(inflight.Message, inflight.MessageId, inflight.QoS, true, inflight.Retain, props))
		}
	}
	c.inflight = pending
	c.m.Unlock()

	// a blocked connection must not block the next acknowledgement of the client
	for _, p := range packets {
		_ = ctx.Send(p)
	}
}

// addInflight registers a delivery with a packet identifier that no delivery of the client uses
// (MQTT 3.1.1 2.3.1), 0 is not valid. It reports false if all identifiers are in use.
func (c *Client) addInflight(msg *Message, qos byte, retain bool) (uint16, bool) {
	c.m.Lock()
	defer c.m.Unlock()

	// every in-flight delivery has its own identifier, so there is none left
	if len(c.inflight) == math.MaxUint16 {
		return 0, false
	}
	for {
		c.messageId++
		if c.messageId == 0 || c.inflightEntry(c.messageId) != nil {
			continue
		}
		c.inflight = append(c.inflight, &InflightMessage{
			MessageId: c.messageId,
			Message:   msg,
			QoS:       qos,
			Retain:    retain,
			SendAt:    c.now(),
		})
		return c.messageId, true
	}
}

// inflightEntry returns the delivery with the packet identifier. The caller must hold c.m.
func (c *Client) inflightEntry(id uint16) *InflightMessage {
	for _, m := range c.inflight {
		if m.MessageId == id {
			return m
		}
	}
	return nil
}

// removeInflight drops the delivery with the packet identifier. The caller must hold c.m.
func (c *Client) removeInflight(id uint16) {
	c.inflight = slices.DeleteFunc(c.inflight, func(m *InflightMessage) bool { return m.MessageId == id })
}

func (c *Client) Addr() string {
	return c.context().Addr
}

func (c *Client) ServerAddress() string {
	return c.context().ServerAddress
}

func (c *Client) ProtocolVersion() byte {
	return c.context().ProtocolVersion
}

func (c *Client) Alive() {
	c.m.Lock()
	defer c.m.Unlock()

	c.lastSeen = time.Now()
}
