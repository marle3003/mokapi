package store

import (
	"math"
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

	first, ok := c.addInflight(&Message{}, 1, false)
	require.True(t, ok)
	second, ok := c.addInflight(&Message{}, 1, false)
	require.True(t, ok)

	require.Equal(t, uint16(math.MaxUint16), first)
	require.Equal(t, uint16(1), second)
}

func TestAddInflight_SkipsIdsInFlight(t *testing.T) {
	c := newInflightClient()
	c.messageId = math.MaxUint16
	c.inflight = []*InflightMessage{{MessageId: 1}, {MessageId: 2}}

	id, ok := c.addInflight(&Message{}, 1, false)

	require.True(t, ok)
	require.Equal(t, uint16(3), id)
}

func TestAddInflight_AllIdsInFlight(t *testing.T) {
	c := newInflightClient()
	for id := 1; id <= math.MaxUint16; id++ {
		c.inflight = append(c.inflight, &InflightMessage{MessageId: uint16(id)})
	}

	_, ok := c.addInflight(&Message{}, 1, false)

	require.False(t, ok)
}

func TestAddInflight_StoresPacketAsSent(t *testing.T) {
	c := newInflightClient()
	msg := &Message{Topic: "/foo/bar", QoS: 2}

	id, _ := c.addInflight(msg, 1, true)

	require.Len(t, c.inflight, 1)
	require.Equal(t, id, c.inflight[0].MessageId)
	require.Equal(t, byte(1), c.inflight[0].QoS)
	require.True(t, c.inflight[0].Retain)
	require.Same(t, msg, c.inflight[0].Message)
}
