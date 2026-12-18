package mqtt_test

import (
	"bytes"
	"mokapi/mqtt"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProperties_AssignedClientIdentifier(t *testing.T) {
	ctx := &mqtt.ClientContext{ProtocolVersion: 5}
	msg := &mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.CONNACK},
		Payload: &mqtt.ConnectResponse{
			ReasonCode: mqtt.Success,
			Properties: mqtt.Properties{mqtt.AssignedClientIdentifier: "mokapi-1234"},
		},
	}

	var b bytes.Buffer
	require.NoError(t, msg.Write(&b, ctx))
	require.Equal(t, []byte{
		0x20,       // Packet type
		0x11,       // length
		0x00,       // session present
		0x00,       // reason code
		0x0e,       // properties length
		0x12,       // Assigned Client Identifier
		0x00, 0x0b, // length
		'm', 'o', 'k', 'a', 'p', 'i', '-', '1', '2', '3', '4',
	}, b.Bytes())

	read := &mqtt.Message{}
	require.NoError(t, read.Read(&b, ctx))
	res := read.Payload.(*mqtt.ConnectResponse)
	require.Equal(t, "mokapi-1234", res.Properties[mqtt.AssignedClientIdentifier])
}

func TestPublishProperties_Write(t *testing.T) {
	format := byte(1)
	expiry := uint32(0x01020304)
	msg := &mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.PUBLISH},
		Payload: &mqtt.PublishRequest{
			Topic: "foo",
			Data:  []byte("bar"),
			Properties: mqtt.PublishProperties{
				ContentType:            "text/plain",
				PayloadFormatIndicator: &format,
				ResponseTopic:          "reply",
				CorrelationData:        []byte{0xCA, 0xFE},
				MessageExpiryInterval:  &expiry,
			},
		},
	}

	var b bytes.Buffer
	require.NoError(t, msg.Write(&b, &mqtt.ClientContext{ProtocolVersion: 5}))
	require.Equal(t, []byte{
		0x30,                      // Packet type
		0x2a,                      // length
		0x00, 0x03, 'f', 'o', 'o', // topic
		0x21,       // properties length
		0x01, 0x01, // Payload Format Indicator
		0x02, 0x01, 0x02, 0x03, 0x04, // Message Expiry Interval
		0x03, 0x00, 0x0a, 't', 'e', 'x', 't', '/', 'p', 'l', 'a', 'i', 'n', // Content Type
		0x08, 0x00, 0x05, 'r', 'e', 'p', 'l', 'y', // Response Topic
		0x09, 0x00, 0x02, 0xCA, 0xFE, // Correlation Data
		'b', 'a', 'r',
	}, b.Bytes())
}

func TestPublishProperties_RoundTrip(t *testing.T) {
	format := byte(1)
	expiry := uint32(4000000000)
	in := mqtt.PublishProperties{
		ContentType:            "application/json",
		PayloadFormatIndicator: &format,
		ResponseTopic:          "reply",
		CorrelationData:        []byte{0, 1, 2},
		MessageExpiryInterval:  &expiry,
	}
	ctx := &mqtt.ClientContext{ProtocolVersion: 5}

	var b bytes.Buffer
	require.NoError(t, (&mqtt.Message{
		Header:  &mqtt.Header{Type: mqtt.PUBLISH},
		Payload: &mqtt.PublishRequest{Topic: "foo", Data: []byte("bar"), Properties: in},
	}).Write(&b, ctx))

	read := &mqtt.Message{}
	require.NoError(t, read.Read(&b, ctx))
	req := read.Payload.(*mqtt.PublishRequest)
	require.Equal(t, in, req.Properties)
	require.Equal(t, "foo", req.Topic)
	require.Equal(t, "bar", string(req.Data))
}

func TestPublishProperties_NotWrittenForV3(t *testing.T) {
	var b bytes.Buffer
	require.NoError(t, (&mqtt.Message{
		Header: &mqtt.Header{Type: mqtt.PUBLISH},
		Payload: &mqtt.PublishRequest{
			Topic: "foo", Data: []byte("bar"),
			Properties: mqtt.PublishProperties{ResponseTopic: "reply"},
		},
	}).Write(&b, &mqtt.ClientContext{ProtocolVersion: 4}))
	require.Equal(t, []byte{0x30, 0x08, 0x00, 0x03, 'f', 'o', 'o', 'b', 'a', 'r'}, b.Bytes())
}

func TestPublishProperties_SkipsOtherProperties(t *testing.T) {
	in := []byte{
		0x30, // Packet type
		0x3a, // length
		0x00, 0x03, 'f', 'o', 'o',
		0x32,                                   // properties length
		0x26, 0x00, 0x01, 'k', 0x00, 0x01, 'v', // User Property
		0x08, 0x00, 0x05, 'r', 'e', 'p', 'l', 'y', // Response Topic
		0x23, 0x00, 0x07, // Topic Alias
		0x0B, 0x80, 0x01, // Subscription Identifier (variable int)
		0x09, 0x00, 0x02, 0xCA, 0xFE, // Correlation Data
		0x01, 0x00, // Payload Format Indicator
		0x02, 0x00, 0x00, 0x00, 0x0a, // Message Expiry Interval
		0x03, 0x00, 0x01, 'x', // Content Type
		'b', 'a', 'r',
	}
	in[1] = byte(len(in) - 2)
	in[7] = byte(len(in) - 8 - 3)

	read := &mqtt.Message{}
	require.NoError(t, read.Read(bytes.NewReader(in), &mqtt.ClientContext{ProtocolVersion: 5}))
	req := read.Payload.(*mqtt.PublishRequest)
	require.Equal(t, "foo", req.Topic)
	require.Equal(t, "bar", string(req.Data))
	require.Equal(t, "reply", req.Properties.ResponseTopic)
	require.Equal(t, []byte{0xCA, 0xFE}, req.Properties.CorrelationData)
	require.Equal(t, "x", req.Properties.ContentType)
	require.Equal(t, uint32(10), *req.Properties.MessageExpiryInterval)
	require.Equal(t, byte(0), *req.Properties.PayloadFormatIndicator)
}

func TestPublishProperties_UnknownPropertyFails(t *testing.T) {
	in := []byte{0x30, 0x09, 0x00, 0x03, 'f', 'o', 'o', 0x02, 0x7f, 0x01, 'x'}
	read := &mqtt.Message{}
	require.Error(t, read.Read(bytes.NewReader(in), &mqtt.ClientContext{ProtocolVersion: 5}))
}

// A property Mokapi does not use must be consumed completely, otherwise the
// next property is read from the wrong position.
func TestPublishProperties_SkipsPropertiesByType(t *testing.T) {
	testcases := []struct {
		name  string
		bytes []byte
	}{
		{"byte (Request Problem Information)", []byte{0x17, 0x01}},
		{"two byte integer (Topic Alias)", []byte{0x23, 0x00, 0x07}},
		{"four byte integer (Will Delay Interval)", []byte{0x18, 0x00, 0x00, 0x01, 0x00}},
		{"variable byte integer (Subscription Identifier)", []byte{0x0B, 0x80, 0x01}},
		{"string (Response Information)", []byte{0x1A, 0x00, 0x02, 'a', 'b'}},
		{"binary (Authentication Data)", []byte{0x16, 0x00, 0x03, 1, 2, 3}},
		{"string pair (User Property)", []byte{0x26, 0x00, 0x01, 'k', 0x00, 0x01, 'v'}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			props := append(append([]byte{}, tc.bytes...), 0x08, 0x00, 0x01, 'r')
			body := append([]byte{0x00, 0x03, 'f', 'o', 'o', byte(len(props))}, props...)
			body = append(body, 'x')
			in := append([]byte{0x30, byte(len(body))}, body...)

			read := &mqtt.Message{}
			require.NoError(t, read.Read(bytes.NewReader(in), &mqtt.ClientContext{ProtocolVersion: 5}))
			req := read.Payload.(*mqtt.PublishRequest)
			require.Equal(t, "r", req.Properties.ResponseTopic)
			require.Equal(t, "x", string(req.Data))
		})
	}
}

func TestProperties_ReadConnect(t *testing.T) {
	in := []byte{
		0x10, 0x23,
		0x00, 0x04, 'M', 'Q', 'T', 'T', 0x05, // protocol name and version
		0x02,       // connect flags: clean start
		0x00, 0x3c, // keep alive
		0x0f,                         // properties length
		0x11, 0x00, 0x00, 0x00, 0x1e, // Session Expiry Interval
		0x26, 0x00, 0x01, 'k', 0x00, 0x01, 'v', // User Property
		0x21, 0x00, 0x0a, // Receive Maximum is skipped
		0x00, 0x02, 'c', '1', // client id
	}
	in[1] = byte(len(in) - 2)

	read := &mqtt.Message{}
	require.NoError(t, read.Read(bytes.NewReader(in), &mqtt.ClientContext{}))
	req := read.Payload.(*mqtt.ConnectRequest)

	require.Equal(t, "c1", req.ClientId)
	require.Equal(t, int32(30), req.Properties.SessionExpiryInterval())
	require.Equal(t, map[string]string{"k": "v"}, req.Properties[mqtt.UserProperty])
	require.Len(t, req.Properties, 2, "skipped properties are not kept")
}

func TestProperties_ReadConnectWithoutProperties(t *testing.T) {
	in := []byte{
		0x10, 0x0f,
		0x00, 0x04, 'M', 'Q', 'T', 'T', 0x05,
		0x02, 0x00, 0x3c,
		0x00,                 // no properties
		0x00, 0x02, 'c', '1', // client id
	}

	read := &mqtt.Message{}
	require.NoError(t, read.Read(bytes.NewReader(in), &mqtt.ClientContext{}))
	req := read.Payload.(*mqtt.ConnectRequest)

	require.Equal(t, "c1", req.ClientId)
	require.Empty(t, req.Properties)
}
