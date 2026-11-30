package store_test

import (
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/kafka"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A message handler that produces to the partition it is running for must not block the write.
// The handler runs on its own goroutine, as the script event loop does, so a deadlock fails the
// test with a message instead of hanging the test binary.
func TestPartition_HandlerWritesToOwnPartition(t *testing.T) {
	var s *store.Store
	handlerDone := make(chan error, 1)
	f := enginetest.KafkaEventHandlerFunc(func(record *common.KafkaEventRecord) []*common.Action {
		if record.Key != "trigger" {
			return nil
		}
		_, err := s.Topic("foo").Partition(0).Write(newRecordBatch("reply"))
		handlerDone <- err
		return nil
	})
	s = store.New(asyncapi3test.NewConfig(), f, &events.StoreManager{}, monitor.NewKafka())
	defer s.Close()
	s.Update(asyncapi3test.NewConfig(
		asyncapi3test.WithServer("foo", "kafka", "127.0.0.1"),
		asyncapi3test.WithChannel("foo")))

	written := make(chan error, 1)
	go func() {
		_, err := s.Topic("foo").Partition(0).Write(newRecordBatch("trigger"))
		written <- err
	}()

	select {
	case err := <-written:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("write did not return within 2s: handler writing to its own partition deadlocks on Partition.m")
	}
	require.NoError(t, <-handlerDone)
	partition := s.Topic("foo").Partition(0)
	require.Equal(t, int64(2), partition.Offset())
	// the reply is committed while the original record is still in its handler
	require.Equal(t, "reply", kafka.BytesToString(partition.Record(0).Key))
	require.Equal(t, "trigger", kafka.BytesToString(partition.Record(1).Key))
}

func TestPartition_Write_HandlerWritesToOtherPartition(t *testing.T) {
	var s *store.Store
	f := enginetest.KafkaEventHandlerFunc(func(record *common.KafkaEventRecord) []*common.Action {
		if record.Key == "trigger" {
			_, _ = s.Topic("foo").Partition(1).Write(newRecordBatch("reply"))
		}
		return nil
	})
	s = store.New(asyncapi3test.NewConfig(), f, &events.StoreManager{}, monitor.NewKafka())
	defer s.Close()
	s.Update(asyncapi3test.NewConfig(
		asyncapi3test.WithServer("foo", "kafka", "127.0.0.1"),
		asyncapi3test.WithChannel("foo", asyncapi3test.WithKafkaChannelBinding(asyncapi3.TopicBindings{Partitions: 2}))))

	_, err := s.Topic("foo").Partition(0).Write(newRecordBatch("trigger"))

	require.NoError(t, err)
	require.Equal(t, int64(1), s.Topic("foo").Partition(0).Offset())
	require.Equal(t, int64(1), s.Topic("foo").Partition(1).Offset())
	require.Equal(t, "reply", kafka.BytesToString(s.Topic("foo").Partition(1).Record(0).Key))
}

func newRecordBatch(key string) kafka.RecordBatch {
	return kafka.RecordBatch{Records: []*kafka.Record{{
		Time:  time.Now(),
		Key:   kafka.NewBytes([]byte(key)),
		Value: kafka.NewBytes([]byte("bar")),
	}}}
}
