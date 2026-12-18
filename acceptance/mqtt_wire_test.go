package acceptance

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
	Properties mqttProperties
}

const (
	packetCONNACK = 2
	packetPUBLISH = 3
	packetPUBACK  = 4
	packetSUBACK  = 9
)

// dialMqtt connects with the given protocol version (4 is MQTT 3.1.1, 5 is MQTT 5). The
// connection is closed when the test ends.
func dialMqtt(t *testing.T, port int, version byte, clientId string, cleanSession bool) *mqttWire {
	t.Helper()
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 5*time.Second)
	require.NoError(t, err)
	w := &mqttWire{t: t, conn: conn, reader: bufio.NewReader(conn), version: version}
	t.Cleanup(w.close)

	var body bytes.Buffer
	writeWireString(&body, "MQTT")
	body.WriteByte(version)
	if cleanSession {
		body.WriteByte(0x02)
	} else {
		body.WriteByte(0x00)
	}
	_ = binary.Write(&body, binary.BigEndian, uint16(60))
	if version == 5 {
		body.WriteByte(0) // no properties
	}
	writeWireString(&body, clientId)
	w.send(0x10, body.Bytes())

	typ, _, ack := w.readPacket(5 * time.Second)
	require.Equal(t, byte(packetCONNACK), typ)
	require.Equal(t, byte(0), ack[1], "connection refused")
	return w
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

// publish returns the reason code of the PUBACK, 0 for QoS 0 and for MQTT 3.1.1.
func (w *mqttWire) publish(topic, payload string, opts wirePublishOptions) byte {
	w.t.Helper()
	first := byte(0x30) | opts.QoS<<1
	if opts.Retain {
		first |= 0x01
	}

	var body bytes.Buffer
	writeWireString(&body, topic)
	if opts.QoS > 0 {
		_ = binary.Write(&body, binary.BigEndian, w.nextPacketId())
	}
	if w.version == 5 {
		props := encodeWireProperties(opts.Properties)
		writeWireVariableInt(&body, len(props))
		body.Write(props)
	}
	body.WriteString(payload)
	w.send(first, body.Bytes())

	if opts.QoS == 0 {
		return 0
	}
	ack := w.readUntil(packetPUBACK)
	if w.version == 5 && len(ack) > 2 {
		return ack[2]
	}
	return 0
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
	propPayloadFormatIndicator = 0x01
	propMessageExpiryInterval  = 0x02
	propContentType            = 0x03
	propResponseTopic          = 0x08
	propCorrelationData        = 0x09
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

// writeFixtures copies the fixture files into a new directory for Mokapi and replaces the
// placeholders (__HTTP__, __MQTT__) with the ports of the test, which are only known at runtime.
func writeFixtures(t *testing.T, srcDir string, files []string, ports map[string]int) string {
	t.Helper()
	dir := t.TempDir()
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(srcDir, file))
		require.NoError(t, err)
		for name, port := range ports {
			content = bytes.ReplaceAll(content, []byte("__"+name+"__"), []byte(fmt.Sprint(port)))
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}
	return dir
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
