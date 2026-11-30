package store_test

import (
	"fmt"
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/kafka"
	"mokapi/kafka/kafkatest"
	"mokapi/kafka/metaData"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/asyncapi3/kafka/store"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func brokerConfig(brokerName string) *asyncapi3.Config {
	return asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("test", "", ""),
		asyncapi3test.WithServer(brokerName, "kafka", "127.0.0.1:9092"),
	)
}

func newStoreWithBroker(brokerName string) *store.Store {
	return store.New(brokerConfig(brokerName), enginetest.NewEngine(), &eventstest.Handler{}, monitor.NewKafka())
}

// Clients connect through ServeMessage while the dashboard lists them. Run with -race.
func TestStore_ClientsAreReadWhileClientsConnect(t *testing.T) {
	s := newStoreWithBroker("a")
	defer s.Close()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			s.ServeMessage(kafkatest.NewRecorder(), kafkatest.NewRequest(fmt.Sprintf("client-%d", i), 4, &metaData.Request{}))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_ = s.Clients()
			_, _ = s.Client(fmt.Sprintf("client-%d", i))
		}
	}()
	wg.Wait()
}

// Request handlers look up their broker while Update replaces the brokers. Run with -race.
func TestStore_BrokerIsLookedUpWhileBrokersChange(t *testing.T) {
	s := newStoreWithBroker("a")
	defer s.Close()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			// a new name removes the old broker and adds a new one
			s.Update(brokerConfig(fmt.Sprintf("broker-%d", i)))
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_ = s.BrokerByPort("127.0.0.1:9092")
		}
	}()
	wg.Wait()
}

// A script handler runs while the partition is locked and may look up topics through the store
// (mokapi/kafka produce). Update must therefore never wait for a partition lock while it holds
// the store lock, otherwise handler and Update block each other.
func TestStore_UpdateDoesNotWaitForPartitionWriteInHandler(t *testing.T) {
	config := func() *asyncapi3.Config {
		return asyncapi3test.NewConfig(
			asyncapi3test.WithInfo("test", "", ""),
			asyncapi3test.WithServer("foo", "kafka", "127.0.0.1:9092"),
			asyncapi3test.WithChannel("foo"))
	}

	handlerEntered := make(chan struct{})
	releaseHandler := make(chan struct{})
	var s *store.Store
	emitter := enginetest.KafkaEventHandlerFunc(func(record *common.KafkaEventRecord) []*common.Action {
		close(handlerEntered)
		<-releaseHandler
		_ = s.Topic("foo")
		return nil
	})
	s = store.New(config(), emitter, &eventstest.Handler{}, monitor.NewKafka())

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		_, _ = s.Topic("foo").Partition(0).Write(kafka.RecordBatch{Records: []*kafka.Record{
			{Key: kafka.NewBytes([]byte("k")), Value: kafka.NewBytes([]byte("v"))},
		}})
	}()
	<-handlerEntered

	updateDone := make(chan struct{})
	go func() {
		defer close(updateDone)
		s.Update(config())
	}()

	select {
	case <-updateDone:
	case <-time.After(5 * time.Second):
		// the handler's store lookup would now wait behind Update as well: a real deadlock,
		// so the goroutines are left behind
		t.Fatal("Update is blocked by a partition write that is waiting in a handler")
	}

	close(releaseHandler)
	select {
	case <-writeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("partition write did not finish")
	}
	s.Close()
}

func newStoreWithHandler(t *testing.T, handler enginetest.KafkaEventHandlerFunc) *store.Store {
	s := store.New(brokerConfig("foo"), handler, &eventstest.Handler{}, monitor.NewKafka())
	s.Update(asyncapi3test.NewConfig(
		asyncapi3test.WithInfo("test", "", ""),
		asyncapi3test.WithServer("foo", "kafka", "127.0.0.1:9092"),
		asyncapi3test.WithChannel("foo")))
	t.Cleanup(s.Close)
	return s
}

func singleRecordBatch(key string) kafka.RecordBatch {
	return kafka.RecordBatch{Records: []*kafka.Record{
		{Time: time.Now(), Key: kafka.NewBytes([]byte(key)), Value: kafka.NewBytes([]byte("v"))},
	}}
}

// A handler that is still running must not hold the partition: offsets and reads stay available.
func TestPartition_HandlerDoesNotBlockReads(t *testing.T) {
	handlerEntered := make(chan struct{})
	releaseHandler := make(chan struct{})
	s := newStoreWithHandler(t, func(record *common.KafkaEventRecord) []*common.Action {
		close(handlerEntered)
		<-releaseHandler
		return nil
	})
	p := s.Topic("foo").Partition(0)

	writeDone := make(chan struct{})
	go func() {
		defer close(writeDone)
		_, _ = p.Write(singleRecordBatch("k"))
	}()
	<-handlerEntered

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		_ = p.Offset()
		_, _ = p.Read(0, 1000)
	}()
	select {
	case <-readDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Offset and Read are blocked by a partition write that is waiting in a handler")
	}

	close(releaseHandler)
	<-writeDone
	if p.Offset() != 1 {
		t.Fatalf("expected offset 1, got %d", p.Offset())
	}
}

// Concurrent producers get unique, contiguous offsets while a reader polls. Run with -race.
func TestPartition_ConcurrentWritesGetContiguousOffsets(t *testing.T) {
	const writers, perWriter = 8, 25
	s := newStoreWithHandler(t, func(record *common.KafkaEventRecord) []*common.Action { return nil })
	p := s.Topic("foo").Partition(0)

	stopReader := make(chan struct{})
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		for {
			select {
			case <-stopReader:
				return
			default:
				_ = p.Offset()
				_, _ = p.Read(0, 1000)
			}
		}
	}()

	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				_, _ = p.Write(singleRecordBatch("k"))
			}
		}()
	}
	wg.Wait()
	close(stopReader)
	<-readerDone

	total := int64(writers * perWriter)
	if p.Offset() != total {
		t.Fatalf("expected offset %d, got %d", total, p.Offset())
	}
	for offset := int64(0); offset < total; offset++ {
		r := p.Record(offset)
		if r == nil || r.Offset != offset {
			t.Fatalf("record at offset %d is missing or has a wrong offset: %+v", offset, r)
		}
	}
}

// A retry that arrives while the original is still in its handler is not yet known as a
// duplicate: both run the handlers, but only one is committed (at-least-once, like Kafka).
func TestPartition_ConcurrentIdenticalRetryIsCommittedOnce(t *testing.T) {
	var handlerRuns atomic.Int32
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	s := newStoreWithHandler(t, func(record *common.KafkaEventRecord) []*common.Action {
		if handlerRuns.Add(1) == 1 {
			close(firstEntered)
			<-releaseFirst
		}
		return nil
	})
	p := s.Topic("foo").Partition(0)
	producer := s.RegisterProducer()
	batch := func() kafka.RecordBatch {
		b := singleRecordBatch("k")
		b.Records[0].ProducerId = producer.ProducerId
		b.Records[0].ProducerEpoch = producer.ProducerEpoch
		return b
	}

	firstResult := make(chan store.WriteResult, 1)
	go func() {
		wr, _ := p.Write(batch())
		firstResult <- wr
	}()
	<-firstEntered

	retryResult := make(chan store.WriteResult, 1)
	go func() {
		wr, _ := p.Write(batch())
		retryResult <- wr
	}()
	var retry store.WriteResult
	select {
	case retry = <-retryResult:
	case <-time.After(5 * time.Second):
		t.Fatal("retry is blocked by the original write that is waiting in a handler")
	}
	close(releaseFirst)
	first := <-firstResult

	codes := []kafka.ErrorCode{first.ErrorCode, retry.ErrorCode}
	if !slices.Contains(codes, kafka.None) || !slices.Contains(codes, kafka.DuplicateSequenceNumber) {
		t.Fatalf("expected one commit and one DuplicateSequenceNumber, got first %v, retry %v", first.ErrorCode, retry.ErrorCode)
	}
	if p.Offset() != 1 {
		t.Fatalf("expected the batch to be committed once, got offset %d", p.Offset())
	}
	if handlerRuns.Load() != 2 {
		t.Fatalf("expected the handler to run twice, got %d", handlerRuns.Load())
	}
}
