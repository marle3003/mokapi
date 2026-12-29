package store

import (
	"context"
	"math"
	"mokapi/mqtt"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newInflightClient() *Client {
	return &Client{now: time.Now}
}

func TestAddInflight_SkipsZeroWhenIdWraps(t *testing.T) {
	c := newInflightClient()
	c.messageId = math.MaxUint16 - 1

	first, _, ok := c.addInflight(&Message{}, 1, false)
	require.True(t, ok)
	second, _, ok := c.addInflight(&Message{}, 1, false)
	require.True(t, ok)

	require.Equal(t, uint16(math.MaxUint16), first)
	require.Equal(t, uint16(1), second)
}

func TestAddInflight_SkipsIdsInFlight(t *testing.T) {
	c := newInflightClient()
	c.messageId = math.MaxUint16
	c.inflight = []*InflightMessage{{MessageId: 1}, {MessageId: 2}}

	id, _, ok := c.addInflight(&Message{}, 1, false)

	require.True(t, ok)
	require.Equal(t, uint16(3), id)
}

func TestAddInflight_AllIdsInFlight(t *testing.T) {
	c := newInflightClient()
	for id := 1; id <= math.MaxUint16; id++ {
		c.inflight = append(c.inflight, &InflightMessage{MessageId: uint16(id)})
	}

	_, _, ok := c.addInflight(&Message{}, 1, false)

	require.False(t, ok)
}

func TestAddInflight_StoresPacketAsSent(t *testing.T) {
	c := newInflightClient()
	msg := &Message{Topic: "/foo/bar", QoS: 2}

	id, _, _ := c.addInflight(msg, 1, true)

	require.Len(t, c.inflight, 1)
	require.Equal(t, id, c.inflight[0].MessageId)
	require.Equal(t, byte(1), c.inflight[0].QoS)
	require.True(t, c.inflight[0].Retain)
	require.Same(t, msg, c.inflight[0].Message)
}

func TestAddInflight_ConnectedDeliveryIsSentOnTheConnection(t *testing.T) {
	c := newInflightClient()
	ctx := &mqtt.ClientContext{}
	c.attach(ctx)

	_, got, _ := c.addInflight(&Message{}, 1, false)

	require.Same(t, ctx, got)
	require.True(t, c.inflight[0].Sent)
}

func TestAddInflight_QueuedDeliveryIsNotSent(t *testing.T) {
	c := newInflightClient()

	_, ctx, _ := c.addInflight(&Message{}, 1, false)

	require.Nil(t, ctx)
	require.False(t, c.inflight[0].Sent)
}

// discardConn is the connection of a client that reads everything.
type discardConn struct{ net.Conn }

func (discardConn) Write(b []byte) (int, error) { return len(b), nil }
func (discardConn) RemoteAddr() net.Addr        { return &net.TCPAddr{} }
func (discardConn) LocalAddr() net.Addr         { return &net.TCPAddr{} }

// A message that is delivered while the client attaches its connection is either sent by the delivery
// or part of what attach returns for the resume. Otherwise an MQTT 5 client doesn't get it before its
// next reconnect.
func TestDeliver_WhileTheConnectionIsAttachedIsNeverLost(t *testing.T) {
	sub := Subscription{Name: "foo", QoS: 1}
	msg := &Message{Topic: "foo", QoS: 1}

	for round := 0; round < 300; round++ {
		c := newInflightClient()
		ctx := mqtt.ClientFromContext(mqtt.NewClientContext(context.Background(), discardConn{}))
		started := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			close(started)
			for i := 0; i < 20; i++ {
				c.deliver(msg, sub, false, mqtt.PublishProperties{})
			}
		}()

		<-started
		pending := c.attach(ctx)
		<-done
		c.resume(pending)

		for _, m := range c.inflight {
			require.True(t, m.Sent, "round %d: message %d is queued but nobody sends it", round, m.MessageId)
		}
	}
}

// countingConn counts the writes, one per packet.
type countingConn struct {
	discardConn
	writes int
}

func (c *countingConn) Write(b []byte) (int, error) {
	c.writes++
	return len(b), nil
}

// The retry timer may fire between attach and resume: the queued message is sent once, not twice.
func TestResume_RetryTimerBetweenAttachAndResumeSendsOnce(t *testing.T) {
	c := newInflightClient()
	c.addInflight(&Message{Topic: "foo", QoS: 1}, 1, false)
	conn := &countingConn{}
	ctx := mqtt.ClientFromContext(mqtt.NewClientContext(context.Background(), conn))
	ctx.ProtocolVersion = 4
	now := time.Now().Add(time.Hour)
	c.now = func() time.Time { return now }

	pending := c.attach(ctx)
	c.ResendInflight(time.Second)
	c.resume(pending)

	require.Equal(t, 1, conn.writes)

	// the timer works again once the session has resumed
	now = now.Add(time.Hour)
	c.ResendInflight(time.Second)
	require.Equal(t, 2, conn.writes)
}
