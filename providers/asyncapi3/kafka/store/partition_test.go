package store

import (
	"mokapi/engine/common"
	"mokapi/kafka"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime/events"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema/schematest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newTopicWithConfig(c *asyncapi3.Channel) *Topic {
	t := &Topic{}
	t.config.Store(c)
	return t
}

func TestPartition(t *testing.T) {
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)

	require.Equal(t, 0, p.Index)
	require.Equal(t, int64(0), p.StartOffset())
	require.Equal(t, int64(0), p.Offset())
}

func TestPartition_Write(t *testing.T) {
	var logs []int64
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {
			logs = append(logs, log.Offset)
		},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)

	wr, err := p.Write(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:    time.Now(),
				Key:     kafka.NewBytes([]byte(`"foo-1"`)),
				Value:   kafka.NewBytes([]byte(`"bar-1"`)),
				Headers: nil,
			},
			{
				Offset:  0,
				Key:     kafka.NewBytes([]byte(`"foo-2"`)),
				Value:   kafka.NewBytes([]byte(`"bar-2"`)),
				Headers: nil,
			},
		},
	})

	require.NoError(t, err)
	require.Len(t, wr.Records, 0)
	require.Equal(t, int64(0), wr.BaseOffset)
	require.Equal(t, int64(2), p.Offset())
	require.Equal(t, int64(0), p.StartOffset())

	b, errCode := p.Read(0, 4)
	require.Equal(t, kafka.None, errCode)
	require.Equal(t, 1, len(b.Records))

	b, errCode = p.Read(0, 100)
	require.Equal(t, kafka.None, errCode)
	require.Equal(t, 2, len(b.Records))

	require.False(t, b.Records[0].Time.IsZero(), "time is set")

	require.Len(t, logs, 2)
}

func TestPartition_Read_Empty(t *testing.T) {
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)
	b, errCode := p.Read(0, 1)
	require.Equal(t, kafka.None, errCode)
	require.Equal(t, 0, len(b.Records))
}

func TestPartition_Read(t *testing.T) {
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)
	wr, err := p.Write(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:    time.Now(),
				Key:     kafka.NewBytes([]byte(`"foo-1"`)),
				Value:   kafka.NewBytes([]byte(`12`)),
				Headers: nil,
			},
		},
	})
	require.NoError(t, err)
	require.Len(t, wr.Records, 0)
	require.Equal(t, int64(0), wr.BaseOffset)

	b, errCode := p.Read(1, 1)
	require.Equal(t, kafka.None, errCode)
	require.Equal(t, 0, len(b.Records))
}

func TestPartition_Read_OutOfOffset_Empty(t *testing.T) {
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)
	b, errCode := p.Read(10, 1)
	require.Equal(t, kafka.None, errCode)
	require.Equal(t, 0, len(b.Records))
}

func TestPartition_Read_OutOfOffset(t *testing.T) {
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)
	_, _ = p.Write(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:    time.Now(),
				Key:     kafka.NewBytes([]byte(`"foo-1"`)),
				Value:   kafka.NewBytes([]byte(`12`)),
				Headers: nil,
			},
		},
	})

	b, errCode := p.Read(-10, 1)
	require.Equal(t, kafka.OffsetOutOfRange, errCode)
	require.Equal(t, 0, len(b.Records))
}

func TestPartition_Write_Value_Validator(t *testing.T) {
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, _ events.Traits) {
		}, func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		newTopicWithConfig(&asyncapi3.Channel{Bindings: &asyncapi3.ChannelBindings{
			Kafka: asyncapi3.TopicBindings{ValueSchemaValidation: new(true)},
		}}),
	)
	p.validator.Store(&validator{
		validators: []recordValidator{
			&messageValidator{
				messageId: "message-foo-id",
				payload: &schemaValidator{
					parser:      &parser.Parser{Schema: schematest.New("string")},
					contentType: "application/json",
				},
			},
		}})

	wr, err := p.Write(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:    time.Now(),
				Key:     kafka.NewBytes([]byte(`"foo-1"`)),
				Value:   kafka.NewBytes([]byte(`12`)),
				Headers: nil,
			},
		},
	})

	require.NoError(t, err)
	require.Len(t, wr.Records, 1)
	require.Equal(t, int32(0), wr.Records[0].BatchIndex)
	require.Equal(t, "1 validation error:\n\t- /: invalid type, expected string but got number (type)", wr.Records[0].BatchIndexErrorMessage)
	require.Equal(t, int64(0), wr.BaseOffset)
	require.Equal(t, int64(0), p.Offset())
	require.Equal(t, int64(0), p.StartOffset())

	wr, err = p.Write(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:  time.Now(),
				Key:   kafka.NewBytes([]byte(`"foo-1"`)),
				Value: kafka.NewBytes([]byte(`"12"`)),
				Headers: []kafka.RecordHeader{{
					Key:   "bar-1",
					Value: []byte("foobar"),
				}},
			},
		},
	})

	require.NoError(t, err)
	require.Len(t, wr.Records, 0)
	require.Equal(t, int64(0), wr.BaseOffset)
	require.Equal(t, int64(1), p.Offset())
	require.Equal(t, int64(0), p.StartOffset())
	r := p.Segments[p.ActiveSegment].Record(0)
	require.NotNil(t, r)
	require.Len(t, r.Headers, 1)
	require.Equal(t, "bar-1", r.Headers[0].Key)
	require.Equal(t, []byte("foobar"), r.Headers[0].Value)
}

func TestPatition_Retention(t *testing.T) {
	p := newPartition(0, []*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)
	require.Equal(t, int64(0), p.Head)
	_, _ = p.Write(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:    time.Now(),
				Key:     kafka.NewBytes([]byte(`"foo-1"`)),
				Value:   kafka.NewBytes([]byte(`12`)),
				Headers: nil,
			},
		},
	})
	wr, err := p.Write(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:    time.Now(),
				Key:     kafka.NewBytes([]byte(`"foo-1"`)),
				Value:   kafka.NewBytes([]byte(`12`)),
				Headers: nil,
			},
		},
	})
	require.NoError(t, err)
	require.Len(t, wr.Records, 0)
	require.Equal(t, int64(1), wr.BaseOffset)
	require.Equal(t, int64(0), p.Head)
	require.Equal(t, int64(2), p.Tail)

	// rolling
	p.addSegmentLocked()
	require.Len(t, p.Segments, 2)
	require.False(t, p.Segments[0].Closed.IsZero())

	// retention
	p.removeClosedSegments()
	require.Len(t, p.Segments, 1)
	require.Equal(t, int64(2), p.Head)
}

func TestPartition_Write_Producer_ClientId(t *testing.T) {
	var logs []*KafkaMessageLog
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {
			logs = append(logs, log)
		},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{},
	)

	wr, err := p.WriteWithOptions(kafka.RecordBatch{
		Records: []*kafka.Record{
			{
				Time:    time.Now(),
				Key:     kafka.NewBytes([]byte(`"foo-1"`)),
				Value:   kafka.NewBytes([]byte(`"bar-1"`)),
				Headers: nil,
			},
		},
	}, WriteOptions{ClientId: "foo"})
	require.NoError(t, err)
	require.Len(t, wr.Records, 0)

	require.Equal(t, "foo", logs[0].ClientId)
}

func TestPartition_Write_ActiveSegmentWasRemoved(t *testing.T) {
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			return nil
		},
		&Topic{Name: "foo"},
	)
	// the cleaner removed the active segment while an older one is still there
	p.Segments[0] = newSegment(0)
	p.ActiveSegment = 5

	done := make(chan error, 1)
	go func() {
		_, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{{Key: kafka.NewBytes([]byte("foo"))}}})
		done <- err
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("write is blocked")
	}
	require.Equal(t, int64(1), p.Offset())
	require.Contains(t, p.Segments, int64(0))
	require.Contains(t, p.Segments, p.ActiveSegment)
}

func TestPartition_Record(t *testing.T) {
	newBatch := func() kafka.RecordBatch {
		return kafka.RecordBatch{Records: []*kafka.Record{
			{Time: time.Now(), Key: kafka.NewBytes([]byte("k0")), Value: kafka.NewBytes([]byte("v0"))},
			{Time: time.Now(), Key: kafka.NewBytes([]byte("k1")), Value: kafka.NewBytes([]byte("v1"))},
		}}
	}
	newPartitionWithRecords := func() *Partition {
		p := newPartition(0, []*Broker{{Id: 1}},
			func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
			func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
				return nil
			},
			&Topic{},
		)
		_, err := p.Write(newBatch())
		require.NoError(t, err)
		return p
	}

	t.Run("record at offset", func(t *testing.T) {
		p := newPartitionWithRecords()
		r := p.Record(1)
		require.NotNil(t, r)
		require.Equal(t, "k1", kafka.BytesToString(r.Key))
	})

	t.Run("offset after tail", func(t *testing.T) {
		p := newPartitionWithRecords()
		require.Nil(t, p.Record(2))
	})

	t.Run("offset before head", func(t *testing.T) {
		p := newPartitionWithRecords()
		p.addSegmentLocked()
		p.removeClosedSegments()
		require.Equal(t, int64(2), p.StartOffset())
		require.Nil(t, p.Record(0))
		require.Nil(t, p.Record(-1))
	})
}

// newIdempotentPartition returns a partition of a store with one registered producer. The
// returned counter holds how often the handlers ran.
func newIdempotentPartition(t *testing.T) (p *Partition, producer ProducerState, handlerRuns *int) {
	s := NewEmpty(nil, nil, nil)
	producer = s.registerProducer()
	handlerRuns = new(int)
	p = newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(_ events.Origin, log *KafkaMessageLog, traits events.Traits) {},
		func(_ string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			*handlerRuns++
			return nil
		},
		&Topic{Name: "foo", s: s},
	)
	return
}

func producerRecord(producer ProducerState, sequence int32) *kafka.Record {
	return &kafka.Record{
		Time:           time.Now(),
		Key:            kafka.NewBytes([]byte("key")),
		Value:          kafka.NewBytes([]byte("value")),
		ProducerId:     producer.ProducerId,
		ProducerEpoch:  producer.ProducerEpoch,
		SequenceNumber: sequence,
	}
}

func TestPartition_Write_DuplicateBatch(t *testing.T) {
	p, producer, handlerRuns := newIdempotentPartition(t)
	batch := kafka.RecordBatch{Records: []*kafka.Record{producerRecord(producer, 0)}}
	_, err := p.Write(batch)
	require.NoError(t, err)

	wr, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{producerRecord(producer, 0)}})

	require.NoError(t, err)
	require.Equal(t, kafka.DuplicateSequenceNumber, wr.ErrorCode)
	require.Equal(t, int64(1), p.Offset())
	require.Equal(t, 1, *handlerRuns, "retry must not run the handlers again")
}

func TestPartition_Write_SecondBatchWithMultipleRecords(t *testing.T) {
	p, producer, _ := newIdempotentPartition(t)
	_, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{producerRecord(producer, 0), producerRecord(producer, 1)}})
	require.NoError(t, err)

	wr, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{producerRecord(producer, 2), producerRecord(producer, 3)}})

	require.NoError(t, err)
	require.Equal(t, kafka.None, wr.ErrorCode)
	require.Equal(t, int64(4), p.Offset())
	require.Equal(t, int32(3), p.producers[producer.ProducerId].LastSequence)
}

func TestPartition_Write_OutOfOrderSequence(t *testing.T) {
	p, producer, _ := newIdempotentPartition(t)

	wr, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{producerRecord(producer, 1)}})

	require.NoError(t, err)
	require.Equal(t, kafka.OutOfOrderSequenceNumber, wr.ErrorCode)
	require.Equal(t, "expected sequence number 0 but got 1", wr.ErrorMessage)
	require.Equal(t, int64(0), p.Offset())
}

func TestPartition_Write_UnknownProducerId(t *testing.T) {
	p, producer, handlerRuns := newIdempotentPartition(t)
	producer.ProducerId = 42

	wr, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{producerRecord(producer, 0)}})

	require.NoError(t, err)
	require.Equal(t, kafka.InvalidProducerIdMapping, wr.ErrorCode)
	require.Equal(t, int64(0), p.Offset())
	require.Equal(t, 0, *handlerRuns)
}

func TestPartition_Write_InvalidProducerEpoch(t *testing.T) {
	p, producer, handlerRuns := newIdempotentPartition(t)
	producer.ProducerEpoch = 5

	wr, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{producerRecord(producer, 0)}})

	require.NoError(t, err)
	require.Equal(t, kafka.InvalidProducerEpoch, wr.ErrorCode)
	require.Equal(t, int64(0), p.Offset())
	require.Equal(t, 0, *handlerRuns)
}

// A batch is committed as a whole: handlers of earlier records have run, but nothing is stored
// and the producer state does not advance, so the client can retry the batch.
func TestPartition_Write_RejectedLastRecord(t *testing.T) {
	p, producer, handlerRuns := newIdempotentPartition(t)
	p.Topic.config.Store(&asyncapi3.Channel{Bindings: &asyncapi3.ChannelBindings{
		Kafka: asyncapi3.TopicBindings{ValueSchemaValidation: new(true)},
	}})
	p.validator.Store(&validator{
		validators: []recordValidator{
			&messageValidator{
				messageId: "message-foo-id",
				payload: &schemaValidator{
					parser:      &parser.Parser{Schema: schematest.New("string")},
					contentType: "application/json",
				},
			},
		}})
	valid := producerRecord(producer, 0)
	valid.Value = kafka.NewBytes([]byte(`"ok"`))
	invalid := producerRecord(producer, 1)
	invalid.Value = kafka.NewBytes([]byte(`12`))

	wr, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{valid, invalid}})

	require.NoError(t, err)
	require.Equal(t, kafka.InvalidRecord, wr.ErrorCode)
	require.Len(t, wr.Records, 1)
	require.Equal(t, int32(1), wr.Records[0].BatchIndex)
	require.Equal(t, int64(0), p.Offset())
	require.NotContains(t, p.producers, producer.ProducerId)
	require.Equal(t, 1, *handlerRuns)
}

func TestPartition_Write_OriginOfTheRecord(t *testing.T) {
	var triggered []string
	var origins []events.Origin
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(origin events.Origin, log *KafkaMessageLog, traits events.Traits) {
			origins = append(origins, origin)
		},
		func(eventId string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
			triggered = append(triggered, eventId)
			return nil
		},
		&Topic{},
	)
	record := func(key string) *kafka.Record {
		return &kafka.Record{Key: kafka.NewBytes([]byte(`"` + key + `"`)), Value: kafka.NewBytes([]byte(`"bar"`))}
	}

	before := time.Now()
	_, err := p.WriteWithOptions(kafka.RecordBatch{Records: []*kafka.Record{record("a"), record("b")}},
		WriteOptions{CausedBy: "request-1"})

	require.NoError(t, err)
	require.Len(t, origins, 2)
	require.Equal(t, triggered, []string{origins[0].Id, origins[1].Id}, "handlers get the id the log is stored with")
	require.NotEqual(t, origins[0].Id, origins[1].Id)
	for _, o := range origins {
		require.Equal(t, "request-1", o.CausedBy)
		require.False(t, o.Time.Before(before))
	}
}

func TestPartition_Write_WithoutCauseIsRoot(t *testing.T) {
	var origin events.Origin
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(o events.Origin, log *KafkaMessageLog, traits events.Traits) { origin = o },
		func(string, string, int, *kafka.Record, int) []*common.Action { return nil },
		&Topic{},
	)

	_, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{
		{Key: kafka.NewBytes([]byte(`"a"`)), Value: kafka.NewBytes([]byte(`"bar"`))},
	}})

	require.NoError(t, err)
	require.NotEmpty(t, origin.Id)
	require.Empty(t, origin.CausedBy)
}

type loggedRecord struct {
	origin events.Origin
	log    *KafkaMessageLog
	traits events.Traits
}

// newLoggingPartition returns partition 0 of topic "foo" that takes string values and collects
// what it logs. handle runs as the event handler of a record.
func newLoggingPartition(handle func(eventId string, record *kafka.Record) []*common.Action) (*Partition, *[]loggedRecord, ProducerState) {
	s := NewEmpty(nil, nil, nil)
	topic := newTopicWithConfig(&asyncapi3.Channel{Bindings: &asyncapi3.ChannelBindings{
		Kafka: asyncapi3.TopicBindings{ValueSchemaValidation: new(true)},
	}})
	topic.Name, topic.s = "foo", s
	logs := &[]loggedRecord{}
	p := newPartition(
		0,
		[]*Broker{{Id: 1}},
		func(origin events.Origin, log *KafkaMessageLog, traits events.Traits) {
			*logs = append(*logs, loggedRecord{origin: origin, log: log, traits: traits})
		},
		func(eventId string, _ string, _ int, record *kafka.Record, _ int) []*common.Action {
			if handle == nil {
				return nil
			}
			return handle(eventId, record)
		},
		topic,
	)
	p.validator.Store(&validator{validators: []recordValidator{&messageValidator{
		messageId: "message-foo-id",
		payload: &schemaValidator{
			parser:      &parser.Parser{Schema: schematest.New("string")},
			contentType: "application/json",
		},
	}}})
	return p, logs, s.registerProducer()
}

func valueRecord(value string) *kafka.Record {
	return &kafka.Record{Key: kafka.NewBytes([]byte("key")), Value: kafka.NewBytes([]byte(value))}
}

const notAString = "1 validation error:\n\t- /: invalid type, expected string but got number (type)"

func notAStringViolations() events.Validation {
	return events.Validation{ValidationErrors: []events.ValidationError{{
		Path: new(""), Keyword: "type", Message: "invalid type, expected string but got number",
	}}}
}

func TestPartition_Write_LogsRejectedRecord(t *testing.T) {
	p, logs, _ := newLoggingPartition(nil)

	_, err := p.WriteWithOptions(kafka.RecordBatch{Records: []*kafka.Record{valueRecord("12")}},
		WriteOptions{ClientId: "client", ScriptFile: "script.js", CausedBy: "request-1"})

	require.NoError(t, err)
	require.Len(t, *logs, 1)
	got := (*logs)[0]
	require.Equal(t, &KafkaMessageLog{
		Topic:      "foo",
		Offset:     -1,
		Key:        &LogValue{Binary: []byte("key")},
		Message:    &LogValue{Binary: []byte("12")},
		Headers:    map[string]*LogValue{},
		Error:      notAString,
		Validation: notAStringViolations(),
		ClientId:   "client",
		ScriptFile: "script.js",
	}, got.log)
	require.Equal(t, "request-1", got.origin.CausedBy)
	require.NotEmpty(t, got.origin.Id)
	require.Equal(t, "0", got.traits.Get("partition"))
}

func TestPartition_Write_RejectedAfterHandlersKeepsIdAndActions(t *testing.T) {
	var eventId string
	actions := []*common.Action{{Duration: 1}}
	p, logs, _ := newLoggingPartition(func(id string, record *kafka.Record) []*common.Action {
		eventId = id
		record.Value = kafka.NewBytes([]byte("12"))
		return actions
	})

	_, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{valueRecord(`"ok"`)}})

	require.NoError(t, err)
	require.Len(t, *logs, 1)
	got := (*logs)[0]
	require.Equal(t, eventId, got.origin.Id)
	require.Equal(t, actions, got.log.Actions)
	require.Equal(t, notAString, got.log.Error)
	require.Equal(t, notAStringViolations(), got.log.Validation)
	require.Equal(t, []byte("12"), got.log.Message.Binary, "the value that was refused")
}

func TestPartition_Write_LogsOnlyTheRecordAtFault(t *testing.T) {
	p, logs, _ := newLoggingPartition(nil)
	batch := kafka.RecordBatch{Records: []*kafka.Record{valueRecord(`"ok"`), valueRecord("12"), valueRecord("13")}}

	_, err := p.Write(batch)

	require.NoError(t, err)
	require.Len(t, *logs, 1)
	require.Equal(t, []byte("12"), (*logs)[0].log.Message.Binary)
}

func TestPartition_Write_LogsRejectedProducerState(t *testing.T) {
	testcases := []struct {
		name     string
		producer func(p ProducerState) ProducerState
		sequence int32
		reason   string
		handled  bool
	}{
		{
			name:     "unknown producer id",
			producer: func(p ProducerState) ProducerState { p.ProducerId = 42; return p },
			reason:   "unknown producer id",
		},
		{
			name:     "invalid epoch",
			producer: func(p ProducerState) ProducerState { p.ProducerEpoch = 5; return p },
			reason:   "producer epoch does not match",
		},
		{
			// the gap is only refused at the commit, so the handlers have run
			name:     "sequence gap",
			producer: func(p ProducerState) ProducerState { return p },
			sequence: 3,
			reason:   "expected sequence number 0 but got 3",
			handled:  true,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			var eventId string
			p, logs, producer := newLoggingPartition(func(id string, _ *kafka.Record) []*common.Action {
				eventId = id
				return []*common.Action{{}}
			})
			record := producerRecord(tc.producer(producer), tc.sequence)
			record.Value = kafka.NewBytes([]byte(`"ok"`))

			_, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{record}})

			require.NoError(t, err)
			require.Len(t, *logs, 1)
			got := (*logs)[0]
			require.Equal(t, tc.reason, got.log.Error)
			require.Equal(t, int64(-1), got.log.Offset)
			require.Equal(t, tc.handled, len(got.log.Actions) == 1)
			if tc.handled {
				require.Equal(t, eventId, got.origin.Id)
			}
		})
	}
}

func TestPartition_Write_DuplicateIsNotLoggedAgain(t *testing.T) {
	testcases := []struct {
		name string
		// retry writes the committed record a second time
		retry func(t *testing.T, p *Partition, producer ProducerState)
	}{
		{
			name: "found before the handlers run",
			retry: func(t *testing.T, p *Partition, producer ProducerState) {
				record := producerRecord(producer, 0)
				record.Value = kafka.NewBytes([]byte(`"ok"`))
				wr, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{record}})
				require.NoError(t, err)
				require.Equal(t, kafka.DuplicateSequenceNumber, wr.ErrorCode)
			},
		},
		{
			name: "found at the commit",
			retry: func(t *testing.T, p *Partition, producer ProducerState) {
				record := producerRecord(producer, 0)
				result := p.commit([]*kafka.Record{record}, nil, time.Now())
				require.Equal(t, kafka.DuplicateSequenceNumber, result.ErrorCode)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			p, logs, producer := newLoggingPartition(nil)
			record := producerRecord(producer, 0)
			record.Value = kafka.NewBytes([]byte(`"ok"`))
			_, err := p.Write(kafka.RecordBatch{Records: []*kafka.Record{record}})
			require.NoError(t, err)

			tc.retry(t, p, producer)

			require.Len(t, *logs, 1)
		})
	}
}
