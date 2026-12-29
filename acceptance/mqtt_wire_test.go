package acceptance

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// mqttWire is an MQTT client that writes and reads the packets byte by byte. The acceptance
// tests of the MQTT bindings use it to see exactly what a client of the application under test
// sends and gets on the wire, including the MQTT 5 properties of a PUBLISH, independent of the
// codec of Mokapi.
type mqttWire struct {
	t        *testing.T
	conn     net.Conn
	reader   *bufio.Reader
	version  byte
	packetId uint16
	// publishes that arrived while the client waited for the answer to a request
	pending []*wirePublish
}

// mqttProperties are the MQTT 5 properties of a PUBLISH that the bindings are about.
type mqttProperties struct {
	PayloadFormatIndicator *byte
	MessageExpiryInterval  *uint32
	ContentType            string
	ResponseTopic          string
	CorrelationData        []byte
}

type wirePublish struct {
	Topic      string
	QoS        byte
	Retain     bool
	Payload    string
	Properties mqttProperties
}

type wirePublishOptions struct {
	QoS        byte
	Retain     bool
	Dup        bool
	Properties mqttProperties
}

// wireWill is the last will of a CONNECT.
type wireWill struct {
	Topic   string
	Payload string
	QoS     byte
	Retain  bool
}

// wireConnack is what the broker answers to a CONNECT. Closed is true if it closed the connection
// without a CONNACK, which is how an MQTT 3.1.1 client learns that its CONNECT was rejected.
type wireConnack struct {
	Closed            bool
	ReasonCode        byte
	ReasonString      string
	MaximumPacketSize *uint32
}

// wireAck is a PUBACK. ReasonCode is 0 and ReasonString empty for MQTT 3.1.1.
type wireAck struct {
	PacketId     uint16
	ReasonCode   byte
	ReasonString string
}

const (
	packetCONNACK    = 2
	packetPUBLISH    = 3
	packetPUBACK     = 4
	packetSUBACK     = 9
	packetDISCONNECT = 14
)

// dialMqtt connects with the given protocol version (4 is MQTT 3.1.1, 5 is MQTT 5) and fails the
// test if the broker refuses the connection. The connection is closed when the test ends.
func dialMqtt(t *testing.T, port int, version byte, clientId string, cleanSession bool) *mqttWire {
	t.Helper()
	return dialMqttWithWill(t, port, version, clientId, cleanSession, nil)
}

// dialMqttWithWill is dialMqtt for a client that sends a last will.
func dialMqttWithWill(t *testing.T, port int, version byte, clientId string, cleanSession bool, will *wireWill) *mqttWire {
	t.Helper()
	w, ack := connectMqtt(t, port, version, clientId, cleanSession, will)
	requireAccepted(t, ack)
	return w
}

func requireAccepted(t *testing.T, ack wireConnack) {
	t.Helper()
	require.False(t, ack.Closed, "connection closed without CONNACK")
	require.Equal(t, byte(0), ack.ReasonCode, "connection refused: %s", ack.ReasonString)
}

// connectMqtt sends a CONNECT and returns the answer of the broker, whatever it is.
func connectMqtt(t *testing.T, port int, version byte, clientId string, cleanSession bool, will *wireWill) (*mqttWire, wireConnack) {
	t.Helper()
	return connectMqttWith(t, port, version, clientId, cleanSession, will, wireConnectOptions{KeepAlive: 60})
}

// wireConnectOptions are the settings of a CONNECT that most tests leave alone.
type wireConnectOptions struct {
	// KeepAlive in seconds. The client never sends a PINGREQ by itself.
	KeepAlive uint16
	// SessionExpiryInterval in seconds, sent to an MQTT 5 broker only if it isn't 0. Without it the
	// session ends with the connection.
	SessionExpiryInterval uint32
}

// dialMqttKeepingSession connects an MQTT 5 client with a persistent session that outlives its
// connection, so the broker queues what is published while the client is offline.
func dialMqttKeepingSession(t *testing.T, port int, clientId string) *mqttWire {
	t.Helper()
	w, ack := connectMqttWith(t, port, 5, clientId, false, nil, wireConnectOptions{KeepAlive: 60, SessionExpiryInterval: 300})
	requireAccepted(t, ack)
	return w
}

// connectMqttWith sends a CONNECT with the options and returns the answer of the broker, whatever it is.
func connectMqttWith(t *testing.T, port int, version byte, clientId string, cleanSession bool, will *wireWill, opts wireConnectOptions) (*mqttWire, wireConnack) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 5*time.Second)
	require.NoError(t, err)
	w := &mqttWire{t: t, conn: conn, reader: bufio.NewReader(conn), version: version}
	t.Cleanup(w.close)

	var flags byte
	if cleanSession {
		flags |= 0x02
	}
	if will != nil {
		flags |= 0x04 | will.QoS<<3
		if will.Retain {
			flags |= 0x20
		}
	}

	var body bytes.Buffer
	writeWireString(&body, "MQTT")
	body.WriteByte(version)
	body.WriteByte(flags)
	_ = binary.Write(&body, binary.BigEndian, opts.KeepAlive)
	if version == 5 {
		if opts.SessionExpiryInterval == 0 {
			body.WriteByte(0) // no properties
		} else {
			body.WriteByte(5)
			body.WriteByte(propSessionExpiryInterval)
			_ = binary.Write(&body, binary.BigEndian, opts.SessionExpiryInterval)
		}
	}
	writeWireString(&body, clientId)
	if will != nil {
		if version == 5 {
			body.WriteByte(0) // no will properties
		}
		writeWireString(&body, will.Topic)
		writeWireString(&body, will.Payload)
	}
	w.send(0x10, body.Bytes())

	typ, _, ack, err := w.tryReadPacket(5 * time.Second)
	if err != nil {
		require.False(t, isTimeout(err), "neither CONNACK nor closed connection")
		return w, wireConnack{Closed: true}
	}
	require.Equal(t, byte(packetCONNACK), typ)
	return w, w.parseConnack(ack)
}

func (w *mqttWire) parseConnack(body []byte) wireConnack {
	w.t.Helper()
	c := wireConnack{ReasonCode: body[1]}
	if w.version != 5 {
		return c
	}
	b := body[2:]
	r := bytes.NewReader(b)
	size, err := readWireVariableInt(r)
	require.NoError(w.t, err)
	b = b[len(b)-r.Len():][:size]
	for len(b) > 0 {
		id := b[0]
		b = b[1:]
		switch id {
		case propSessionExpiryInterval:
			b = b[4:]
		case propAssignedClientIdentifier:
			n := int(binary.BigEndian.Uint16(b))
			b = b[2+n:]
		case propReasonString:
			n := int(binary.BigEndian.Uint16(b))
			c.ReasonString = string(b[2 : 2+n])
			b = b[2+n:]
		case propMaximumPacketSize:
			v := binary.BigEndian.Uint32(b)
			c.MaximumPacketSize = &v
			b = b[4:]
		default:
			w.t.Fatalf("unexpected property 0x%02x in CONNACK", id)
		}
	}
	return c
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

// close ends the connection without a DISCONNECT packet, as a client does that loses its network.
func (w *mqttWire) close() {
	if w.conn != nil {
		_ = w.conn.Close()
		w.conn = nil
	}
}

func (w *mqttWire) subscribe(topic string, qos byte) {
	w.t.Helper()
	var body bytes.Buffer
	_ = binary.Write(&body, binary.BigEndian, w.nextPacketId())
	if w.version == 5 {
		body.WriteByte(0) // no properties
	}
	writeWireString(&body, topic)
	body.WriteByte(qos)
	w.send(0x82, body.Bytes())
	w.readUntil(packetSUBACK)
}

// publish returns the reason code of the PUBACK (PUBREC for QoS 2), 0 for QoS 0 and for MQTT 3.1.1.
// A QoS 2 message that is accepted is completed: the PUBREL is sent and the PUBCOMP read.
func (w *mqttWire) publish(topic, payload string, opts wirePublishOptions) byte {
	w.t.Helper()
	if opts.QoS == 0 {
		w.writePublish(topic, payload, opts)
		return 0
	}
	ack := w.publishForAck(topic, payload, opts)
	if opts.QoS == 2 && ack.ReasonCode < 0x80 {
		w.writeHandshakePacket(firstBytePUBREL, ack.PacketId)
		w.requireHandshakePacket(packetPUBCOMP, 0x00, ack.PacketId)
	}
	return ack.ReasonCode
}

// publishForAck publishes with QoS 1 or 2 and returns the PUBACK (PUBREC for QoS 2) of the broker
// with its reason code and reason string. It fails the test if the acknowledgement is not for this
// packet. A QoS 2 handshake is not completed.
func (w *mqttWire) publishForAck(topic, payload string, opts wirePublishOptions) wireAck {
	w.t.Helper()
	require.NotZero(w.t, opts.QoS, "QoS 0 has no acknowledgement")
	id := w.writePublish(topic, payload, opts)
	typ := byte(packetPUBACK)
	if opts.QoS == 2 {
		typ = packetPUBREC
	}
	ack := w.parseAck(w.readUntil(typ))
	require.Equal(w.t, id, ack.PacketId)
	return ack
}

// publishWithoutAck publishes and fails the test if a PUBACK or PUBREC arrives within a short time. The
// connection must still be open afterwards, so a test publishes a message that is accepted next.
func (w *mqttWire) publishWithoutAck(topic, payload string, opts wirePublishOptions) {
	w.t.Helper()
	w.writePublish(topic, payload, opts)
	for {
		typ, flags, body, err := w.tryReadPacket(500 * time.Millisecond)
		if err != nil {
			require.True(w.t, isTimeout(err), "connection lost: %v", err)
			return
		}
		require.NotContains(w.t, []byte{packetPUBACK, packetPUBREC}, typ, "unexpected acknowledgement %v", body)
		if typ == packetPUBLISH {
			w.pending = append(w.pending, w.parsePublish(flags, body))
		}
	}
}

// writePublish sends a PUBLISH and returns its packet identifier, 0 for QoS 0.
func (w *mqttWire) writePublish(topic, payload string, opts wirePublishOptions) uint16 {
	w.t.Helper()
	first := byte(0x30) | opts.QoS<<1
	if opts.Retain {
		first |= 0x01
	}
	if opts.Dup {
		first |= 0x08
	}

	var id uint16
	var body bytes.Buffer
	writeWireString(&body, topic)
	if opts.QoS > 0 {
		id = w.nextPacketId()
		_ = binary.Write(&body, binary.BigEndian, id)
	}
	if w.version == 5 {
		props := encodeWireProperties(opts.Properties)
		writeWireVariableInt(&body, len(props))
		body.Write(props)
	}
	body.WriteString(payload)
	w.send(first, body.Bytes())
	return id
}

func (w *mqttWire) parseAck(body []byte) wireAck {
	w.t.Helper()
	ack := wireAck{PacketId: binary.BigEndian.Uint16(body)}
	if w.version != 5 {
		require.Len(w.t, body, 2, "a PUBACK of MQTT 3.1.1 has no reason code")
		return ack
	}
	if len(body) < 3 {
		return ack
	}
	ack.ReasonCode = body[2]
	if len(body) < 4 {
		return ack
	}
	r := bytes.NewReader(body[3:])
	size, err := readWireVariableInt(r)
	require.NoError(w.t, err)
	props := body[len(body)-r.Len():][:size]
	for len(props) > 0 {
		id := props[0]
		if id != propReasonString {
			w.t.Fatalf("unexpected property 0x%02x in PUBACK", id)
		}
		n := int(binary.BigEndian.Uint16(props[1:]))
		ack.ReasonString = string(props[3 : 3+n])
		props = props[3+n:]
	}
	return ack
}

// readDisconnect returns the reason code of the DISCONNECT the broker sends before it ends the
// connection (MQTT 5 only).
func (w *mqttWire) readDisconnect() byte {
	w.t.Helper()
	body := w.readUntil(packetDISCONNECT)
	if len(body) == 0 {
		return 0
	}
	return body[0]
}

// requireClosed fails the test if the broker does not close the connection. Packets that arrive
// before are skipped.
func (w *mqttWire) requireClosed() {
	w.t.Helper()
	for {
		_, _, _, err := w.tryReadPacket(5 * time.Second)
		if err == nil {
			continue
		}
		require.False(w.t, isTimeout(err), "connection is still open")
		return
	}
}

// next returns the next PUBLISH the broker sends, or an error if none arrives within timeout.
func (w *mqttWire) next(timeout time.Duration) (*wirePublish, error) {
	if len(w.pending) > 0 {
		p := w.pending[0]
		w.pending = w.pending[1:]
		return p, nil
	}
	deadline := time.Now().Add(timeout)
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, fmt.Errorf("no PUBLISH within %v", timeout)
		}
		typ, flags, body, err := w.tryReadPacket(remaining)
		if err != nil {
			return nil, err
		}
		if typ == packetPUBLISH {
			return w.parsePublish(flags, body), nil
		}
	}
}

// mustReceive fails the test if no PUBLISH arrives.
func (w *mqttWire) mustReceive() *wirePublish {
	w.t.Helper()
	p, err := w.next(5 * time.Second)
	require.NoError(w.t, err)
	return p
}

// mustReceivePayloads returns the payloads of the next n messages in alphabetical order, because
// the broker delivers the messages of different PUBLISH packets in no fixed order.
func (w *mqttWire) mustReceivePayloads(n int) []string {
	w.t.Helper()
	var payloads []string
	for i := 0; i < n; i++ {
		payloads = append(payloads, w.mustReceive().Payload)
	}
	sort.Strings(payloads)
	return payloads
}

// mustReceiveNothing waits and fails the test if a PUBLISH arrives.
func (w *mqttWire) mustReceiveNothing() {
	w.t.Helper()
	p, err := w.next(time.Second)
	require.Error(w.t, err, "unexpected message: %+v", p)
}

func (w *mqttWire) nextPacketId() uint16 {
	w.packetId++
	return w.packetId
}

func (w *mqttWire) send(first byte, body []byte) {
	w.t.Helper()
	var packet bytes.Buffer
	packet.WriteByte(first)
	writeWireVariableInt(&packet, len(body))
	packet.Write(body)
	_, err := w.conn.Write(packet.Bytes())
	require.NoError(w.t, err)
}

// readUntil returns the body of the next packet of the given type and keeps the PUBLISH
// packets that arrive before it.
func (w *mqttWire) readUntil(expected byte) []byte {
	w.t.Helper()
	for {
		typ, flags, body := w.readPacket(5 * time.Second)
		switch typ {
		case expected:
			return body
		case packetPUBLISH:
			w.pending = append(w.pending, w.parsePublish(flags, body))
		}
	}
}

func (w *mqttWire) readPacket(timeout time.Duration) (typ, flags byte, body []byte) {
	w.t.Helper()
	typ, flags, body, err := w.tryReadPacket(timeout)
	require.NoError(w.t, err)
	return
}

func (w *mqttWire) tryReadPacket(timeout time.Duration) (typ, flags byte, body []byte, err error) {
	_ = w.conn.SetReadDeadline(time.Now().Add(timeout))
	first, err := w.reader.ReadByte()
	if err != nil {
		return 0, 0, nil, err
	}
	size, err := readWireVariableInt(w.reader)
	if err != nil {
		return 0, 0, nil, err
	}
	body = make([]byte, size)
	if _, err = io.ReadFull(w.reader, body); err != nil {
		return 0, 0, nil, err
	}
	return first >> 4, first & 0x0f, body, nil
}

func (w *mqttWire) parsePublish(flags byte, body []byte) *wirePublish {
	w.t.Helper()
	p := &wirePublish{QoS: (flags >> 1) & 0x03, Retain: flags&0x01 == 1}

	topicLen := int(binary.BigEndian.Uint16(body))
	p.Topic = string(body[2 : 2+topicLen])
	rest := body[2+topicLen:]
	if p.QoS > 0 {
		rest = rest[2:] // packet identifier
	}
	if w.version == 5 {
		propLen, n := binary.Uvarint(rest)
		require.Greater(w.t, n, 0, "invalid property length")
		rest = rest[n:]
		p.Properties = decodeWireProperties(w.t, rest[:propLen])
		rest = rest[propLen:]
	}
	p.Payload = string(rest)
	return p
}

// MQTT 5 property identifiers (3.3.2.3)
const (
	propPayloadFormatIndicator   = 0x01
	propMessageExpiryInterval    = 0x02
	propContentType              = 0x03
	propResponseTopic            = 0x08
	propCorrelationData          = 0x09
	propSessionExpiryInterval    = 0x11
	propAssignedClientIdentifier = 0x12
	propReasonString             = 0x1f
	propMaximumPacketSize        = 0x27
)

func encodeWireProperties(p mqttProperties) []byte {
	var b bytes.Buffer
	if p.PayloadFormatIndicator != nil {
		b.WriteByte(propPayloadFormatIndicator)
		b.WriteByte(*p.PayloadFormatIndicator)
	}
	if p.MessageExpiryInterval != nil {
		b.WriteByte(propMessageExpiryInterval)
		_ = binary.Write(&b, binary.BigEndian, *p.MessageExpiryInterval)
	}
	if p.ContentType != "" {
		b.WriteByte(propContentType)
		writeWireString(&b, p.ContentType)
	}
	if p.ResponseTopic != "" {
		b.WriteByte(propResponseTopic)
		writeWireString(&b, p.ResponseTopic)
	}
	if p.CorrelationData != nil {
		b.WriteByte(propCorrelationData)
		_ = binary.Write(&b, binary.BigEndian, uint16(len(p.CorrelationData)))
		b.Write(p.CorrelationData)
	}
	return b.Bytes()
}

func decodeWireProperties(t *testing.T, b []byte) mqttProperties {
	t.Helper()
	var p mqttProperties
	readString := func() string {
		n := int(binary.BigEndian.Uint16(b))
		s := string(b[2 : 2+n])
		b = b[2+n:]
		return s
	}
	for len(b) > 0 {
		id := b[0]
		b = b[1:]
		switch id {
		case propPayloadFormatIndicator:
			v := b[0]
			p.PayloadFormatIndicator = &v
			b = b[1:]
		case propMessageExpiryInterval:
			v := binary.BigEndian.Uint32(b)
			p.MessageExpiryInterval = &v
			b = b[4:]
		case propContentType:
			p.ContentType = readString()
		case propResponseTopic:
			p.ResponseTopic = readString()
		case propCorrelationData:
			p.CorrelationData = []byte(readString())
		default:
			t.Fatalf("unexpected property 0x%02x in PUBLISH", id)
		}
	}
	return p
}

func (p mqttProperties) isEmpty() bool {
	return p.PayloadFormatIndicator == nil && p.MessageExpiryInterval == nil &&
		p.ContentType == "" && p.ResponseTopic == "" && len(p.CorrelationData) == 0
}

// requireExpiryBetween checks the remaining message expiry interval of a delivered message. The
// broker sends what is left of the interval, so the exact value depends on the time it took.
func requireExpiryBetween(t *testing.T, p mqttProperties, min, max uint32) {
	t.Helper()
	require.NotNil(t, p.MessageExpiryInterval, "message expiry interval is missing")
	require.GreaterOrEqual(t, *p.MessageExpiryInterval, min)
	require.LessOrEqual(t, *p.MessageExpiryInterval, max)
}

func uint32Ptr(v uint32) *uint32 { return &v }

func bytePtr(v byte) *byte { return &v }

func writeWireString(b *bytes.Buffer, s string) {
	_ = binary.Write(b, binary.BigEndian, uint16(len(s)))
	b.WriteString(s)
}

func writeWireVariableInt(b *bytes.Buffer, v int) {
	for {
		digit := byte(v % 128)
		v /= 128
		if v > 0 {
			digit |= 0x80
		}
		b.WriteByte(digit)
		if v == 0 {
			return
		}
	}
}

func readWireVariableInt(r io.ByteReader) (int, error) {
	value, multiplier := 0, 1
	for {
		digit, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		value += int(digit&0x7f) * multiplier
		if digit&0x80 == 0 {
			return value, nil
		}
		multiplier *= 128
	}
}

// mqttLogMessages returns the data of the message log entries of an MQTT API, as the dashboard
// REST API delivers them.
func mqttLogMessages(t *testing.T, apiPort int, api string) []map[string]any {
	t.Helper()
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/events?traits[namespace]=mqtt&traits[name]=%s&traits[type]=message&size=1000",
		apiPort, url.QueryEscape(api)))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)

	var page struct {
		Items []struct {
			Data map[string]any `json:"data"`
		} `json:"items"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&page))

	var data []map[string]any
	for _, e := range page.Items {
		data = append(data, e.Data)
	}
	return data
}

// logMessageOf returns the message log entry for the topic.
func logMessageOf(t *testing.T, apiPort int, api, topic string) map[string]any {
	t.Helper()
	for _, m := range mqttLogMessages(t, apiPort, api) {
		if m["topic"] == topic {
			return m
		}
	}
	t.Fatalf("no log entry for topic %q of %q", topic, api)
	return nil
}

// logMessagesOf returns the message log entries of the topic.
func logMessagesOf(t *testing.T, apiPort int, api, topic string) []map[string]any {
	t.Helper()
	var entries []map[string]any
	for _, m := range mqttLogMessages(t, apiPort, api) {
		if m["topic"] == topic {
			entries = append(entries, m)
		}
	}
	return entries
}

// mqttRequestLog returns the data of the request log entries (CONNECT, SUBSCRIBE, DISCONNECT) of a
// client of an MQTT API, as the dashboard REST API delivers them.
func mqttRequestLog(t *testing.T, apiPort int, api, clientId string) []map[string]any {
	t.Helper()
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/events?traits[namespace]=mqtt&traits[name]=%s&traits[type]=request&traits[clientId]=%s&size=1000",
		apiPort, url.QueryEscape(api), url.QueryEscape(clientId)))
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode)

	var page struct {
		Items []struct {
			Data map[string]any `json:"data"`
		} `json:"items"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&page))

	var data []map[string]any
	for _, e := range page.Items {
		data = append(data, e.Data)
	}
	return data
}
