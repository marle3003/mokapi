package store_test

import (
	"mokapi/engine/common"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/runtime/events"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestKafkaMessageLog_Size(t *testing.T) {
	t.Run("key, value, headers and handler logs", func(t *testing.T) {
		l := &store.KafkaMessageLog{
			Topic:      "orders",                                                                                                // 6
			Key:        &store.LogValue{Value: "k1", Binary: []byte("k1")},                                                      // 4
			Message:    &store.LogValue{Value: "hello", Binary: []byte("hello")},                                                // 10
			MessageId:  "m-1",                                                                                                   // 3
			Headers:    map[string]*store.LogValue{"trace": {Binary: []byte("abc")}, "nil": nil},                                // 5+3+3
			Api:        "Shop",                                                                                                  // 4
			ClientId:   "client",                                                                                                // 6
			Actions:    []*common.Action{{Error: &common.Error{Message: "boom"}}},                                               // 4
			Error:      "rejected",                                                                                              // 8
			Validation: events.Validation{ValidationErrors: []events.ValidationError{{Location: "message.key", Message: "no"}}}, // 11+2
		}
		require.Equal(t, 6+4+10+3+11+4+6+4+8+13, l.Size())
	})

	t.Run("record without key, value and headers", func(t *testing.T) {
		require.Equal(t, len("orders"), (&store.KafkaMessageLog{Topic: "orders"}).Size())
	})
}

func TestKafkaRequestLogEvent_Size(t *testing.T) {
	header := store.KafkaRequestHeader{RequestName: "JoinGroup"} // 9

	testcases := []struct {
		name    string
		request store.KafkaRequest
		size    int
	}{
		{
			name:    "join group",
			request: &store.KafkaJoinGroupRequest{GroupName: "g1", MemberId: "m1", ProtocolType: "consumer", Protocols: []string{"range", "roundrobin"}},
			size:    2 + 2 + 8 + 5 + 10,
		},
		{
			name: "sync group with assignments",
			request: &store.KafkaSyncGroupRequest{
				GroupName: "g1", MemberId: "m1", ProtocolType: "consumer", ProtocolName: "range",
				GroupAssignments: map[string]store.KafkaSyncGroupAssignment{"member-1": {Topics: map[string][]int{"orders": {0, 1}}}},
			},
			size: 2 + 2 + 8 + 5 + len("member-1") + len("orders"),
		},
		{
			name:    "list offsets",
			request: &store.KafkaListOffsetsRequest{Topics: map[string][]store.KafkaListOffsetsRequestPartition{"orders": {{Partition: 0}}}},
			size:    6,
		},
		{
			name:    "find coordinator",
			request: &store.KafkaFindCoordinatorRequest{Key: "g1"},
			size:    2,
		},
		{
			name:    "init producer id",
			request: &store.KafkaInitProducerIdRequest{TransactionalId: "tx-1"},
			size:    4,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			l := &store.KafkaRequestLogEvent{Api: "Shop", Header: header, Request: tc.request}
			require.Equal(t, 4+9+tc.size, l.Size())
		})
	}

	t.Run("without request", func(t *testing.T) {
		require.Equal(t, 4+9, (&store.KafkaRequestLogEvent{Api: "Shop", Header: header}).Size())
	})
}
