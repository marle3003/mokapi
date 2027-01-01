package store

import (
	"fmt"
	"mokapi/kafka"
	"mokapi/kafka/produce"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime/events"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	log "github.com/sirupsen/logrus"
)

type Partition struct {
	Index         int
	Segments      map[int64]*Segment
	ActiveSegment int64
	Head          int64
	Tail          int64
	Topic         *Topic

	// only for log cleaner
	leader *Broker

	// atomic: write validates without the partition lock (the handlers may write to this
	// partition), and Update replaces it without that lock.
	validator atomic.Pointer[validator]
	logger    LogRecord
	trigger   Trigger

	producers map[int64]*PartitionProducerState

	// guards the fields above; lock order: Store.m, Topic.m, Partition.m.
	// Methods ending in Locked expect the caller to hold it.
	m sync.RWMutex
}

type Segment struct {
	Head        int64
	Tail        int64
	Log         []*record
	Size        int
	Opened      time.Time
	Closed      time.Time
	LastWritten time.Time
}

type record struct {
	Data *kafka.Record
	Log  *KafkaMessageLog
}

type WriteOptions struct {
	SkipValidation bool
	ClientId       string
	ScriptFile     string
	// CausedBy is the id of the event whose script wrote the records
	CausedBy string
}

type WriteResult struct {
	BaseOffset   int64
	Records      []produce.RecordError
	ErrorCode    kafka.ErrorCode
	ErrorMessage string
}

type PartitionProducerState struct {
	ProducerId   int64
	Epoch        int16
	LastSequence int32
}

func newPartition(index int, brokers Brokers, logger LogRecord, trigger Trigger, topic *Topic) *Partition {
	brokerList := make([]*Broker, 0, len(brokers))
	ch := topic.Config()
	for _, b := range brokers {
		if ch != nil && len(ch.Servers) > 0 {
			if slices.ContainsFunc(ch.Servers, func(s *asyncapi3.ServerRef) bool {
				return s.Value == b.config
			}) {
				brokerList = append(brokerList, b)
			}
		} else {
			brokerList = append(brokerList, b)
		}
	}
	p := &Partition{
		Index:     index,
		Head:      0,
		Tail:      0,
		Segments:  make(map[int64]*Segment),
		logger:    logger,
		trigger:   trigger,
		Topic:     topic,
		producers: make(map[int64]*PartitionProducerState),
	}
	if len(brokerList) > 0 {
		p.leader = brokerList[0]
	}
	return p
}

func (p *Partition) Read(offset int64, maxBytes int) (kafka.RecordBatch, kafka.ErrorCode) {
	if p == nil {
		return kafka.RecordBatch{}, kafka.UnknownTopicOrPartition
	}
	p.m.RLock()
	defer p.m.RUnlock()

	batch := kafka.NewRecordBatch()
	if offset < p.Head {
		return batch, kafka.OffsetOutOfRange
	}

	size := 0
	var baseOffset int64
	var baseTime time.Time
	for {
		if offset >= p.Tail || size > maxBytes {
			return batch, kafka.None
		}
		seg := p.getSegmentLocked(offset)
		if seg == nil {
			return batch, kafka.None
		}

		for seg.Contains(offset) {
			r := seg.Record(offset)

			if baseOffset == 0 {
				baseOffset = r.Offset
				baseTime = r.Time
			}

			size += r.Size(baseOffset, baseTime)
			batch.Records = append(batch.Records, r)
			offset++

			if size > maxBytes {
				return batch, kafka.None
			}
		}
	}
}

func (p *Partition) WriteSkipValidation(batch kafka.RecordBatch) (WriteResult, error) {
	return p.write(batch, WriteOptions{SkipValidation: true})
}

func (p *Partition) Write(batch kafka.RecordBatch) (WriteResult, error) {
	return p.write(batch, WriteOptions{SkipValidation: false})
}

func (p *Partition) WriteWithOptions(batch kafka.RecordBatch, opts WriteOptions) (WriteResult, error) {
	return p.write(batch, opts)
}

// preparedRecord is a record that passed validation and the handlers and waits for its offset.
type preparedRecord struct {
	data   *kafka.Record
	log    *KafkaMessageLog
	origin events.Origin
}

// write validates the records and runs the handlers without the partition lock, so a handler
// can write to this partition itself. Only the commit takes the lock.
func (p *Partition) write(batch kafka.RecordBatch, opts WriteOptions) (WriteResult, error) {
	if p == nil {
		return WriteResult{}, fmt.Errorf("partition is nil")
	}

	// Reject what is already known to be wrong before any handler runs: a retry of a committed
	// batch, an unknown producer, a wrong epoch. A gap (OutOfOrderSequenceNumber) is left to the
	// commit, because the batches before it may be committed by then. A retry that arrives while
	// the original is still in its handlers is not known as a duplicate yet: the handlers run
	// twice and the commit rejects one of them (at-least-once, like Kafka).
	p.m.RLock()
	result, _, _ := p.checkIdempotenceLocked(batch.Records)
	p.m.RUnlock()
	if result.ErrorCode != kafka.None && result.ErrorCode != kafka.OutOfOrderSequenceNumber {
		r := batch.Records[result.rejectedIndex()]
		p.logRejection(result, events.Begin(opts.CausedBy), newKafkaLog(r), opts)
		return result, nil
	}

	now := time.Now()
	prepared, result := p.prepare(batch.Records, opts, now)
	if result.ErrorCode != kafka.None {
		return result, nil
	}

	result = p.commit(batch.Records, prepared, now)
	if result.ErrorCode != kafka.None {
		// logged after the commit released the partition lock
		r := prepared[result.rejectedIndex()]
		p.logRejection(result, r.origin, r.log, opts)
	}
	return result, nil
}

// logRejection logs the record a batch was refused for, one event for the whole batch. A
// duplicate is no rejection: the client retries a batch that is already stored.
func (p *Partition) logRejection(result WriteResult, origin events.Origin, l *KafkaMessageLog, opts WriteOptions) {
	if result.ErrorCode == kafka.DuplicateSequenceNumber {
		return
	}
	logRejected(p.logger, origin, l, p.Topic.Name, p.Index, opts, result.ErrorMessage)
}

// prepare validates the records and runs the handlers. It reads no field that the partition
// lock guards, because the handlers may write to this partition.
func (p *Partition) prepare(records []*kafka.Record, opts WriteOptions, now time.Time) ([]preparedRecord, WriteResult) {
	result := WriteResult{}
	prepared := make([]preparedRecord, 0, len(records))
	for i, r := range records {
		// the id is reserved before the handlers run, so what they start points to this record
		origin := events.Begin(opts.CausedBy)
		kLog, err := p.validator.Load().Validate(r)
		if err != nil && !opts.SkipValidation {
			result.fail(i, kafka.InvalidRecord, err.Error())
			rejected := newKafkaLog(r)
			rejected.Validation = violationsOf(err)
			p.logRejection(result, origin, rejected, opts)
			return nil, result
		}
		actions := p.trigger(origin.Id, p.Topic.Name, p.Index, r, kLog.SchemaId)
		if len(actions) > 0 && !opts.SkipValidation {
			// validate again
			kLog, err = p.validator.Load().Validate(r)
			if err != nil {
				result.fail(i, kafka.InvalidRecord, err.Error())
				rejected := newKafkaLog(r)
				rejected.Actions = actions
				rejected.Validation = violationsOf(err)
				p.logRejection(result, origin, rejected, opts)
				return nil, result
			}
		}
		kLog.Actions = actions

		if r.Time.IsZero() {
			r.Time = now
		}

		kLog.Topic = p.Topic.Name
		kLog.ClientId = opts.ClientId
		kLog.ScriptFile = opts.ScriptFile

		prepared = append(prepared, preparedRecord{data: r, log: kLog, origin: origin})
	}
	return prepared, result
}

// commit assigns the offsets and stores the prepared records. The idempotence check is repeated
// under the lock, because other writers may have committed since the pre-check.
func (p *Partition) commit(records []*kafka.Record, prepared []preparedRecord, now time.Time) WriteResult {
	p.m.Lock()
	defer p.m.Unlock()

	result, producerId, lastSequence := p.checkIdempotenceLocked(records)
	if result.ErrorCode != kafka.None {
		return result
	}

	result.BaseOffset = p.Tail
	for _, r := range prepared {
		p.appendLocked(r, result.BaseOffset, prepared[0].data.Time, now)
	}

	if producerId > 0 {
		if state, ok := p.producers[producerId]; ok {
			state.LastSequence = lastSequence
		} else {
			p.producers[producerId] = &PartitionProducerState{LastSequence: lastSequence}
		}
	}
	return result
}

func (p *Partition) appendLocked(r preparedRecord, baseOffset int64, baseTime time.Time, now time.Time) {
	r.data.Offset = p.Tail

	if len(p.Segments) == 0 {
		p.Segments[p.ActiveSegment] = newSegment(p.Tail)
	}

	segment, ok := p.Segments[p.ActiveSegment]
	if !ok {
		segment = p.addSegmentLocked()
	}

	segment.Log = append(segment.Log, &record{Data: r.data, Log: r.log})
	segment.Tail++
	segment.LastWritten = now
	segment.Size += r.data.Size(baseOffset, baseTime)
	p.Tail++

	r.log.Partition = p.Index
	r.log.Offset = r.data.Offset
	p.logger(r.origin, r.log, events.NewTraits().With("partition", strconv.Itoa(p.Index)))
}

// checkIdempotenceLocked checks the sequence numbers of the records against the last sequence
// stored for their producer. A batch has one producer, the first idempotent record names it.
// It returns the failure, if any, and the producer id and last sequence number the batch
// leaves behind (producerId 0 for a batch without producer).
func (p *Partition) checkIdempotenceLocked(records []*kafka.Record) (result WriteResult, producerId int64, lastSequence int32) {
	var producer ProducerState
	var next int32
	for i, r := range records {
		if r.ProducerId <= 0 {
			continue
		}
		if producerId == 0 {
			ps, ok := p.Topic.s.producer(r.ProducerId)
			if !ok {
				result.fail(i, kafka.InvalidProducerIdMapping, "unknown producer id")
				return result, 0, 0
			}
			producer, producerId = ps, ps.ProducerId
			if state, ok := p.producers[producerId]; ok {
				next = state.LastSequence + 1
			}
		}

		if producer.ProducerEpoch != r.ProducerEpoch {
			// this is without transactional produce not possible
			// due to producer will always get a new producer id
			// should return PRODUCER_FENCED when record epoch is lower as current known
			// this should be adjusted when transactional is implemented
			result.fail(i, kafka.InvalidProducerEpoch, "producer epoch does not match")
			return result, 0, 0
		}
		if r.SequenceNumber < next {
			result.fail(i, kafka.DuplicateSequenceNumber, fmt.Sprintf("message sequence number already received: %d", r.SequenceNumber))
			return result, 0, 0
		}
		if r.SequenceNumber > next {
			result.fail(i, kafka.OutOfOrderSequenceNumber, fmt.Sprintf("expected sequence number %d but got %d", next, r.SequenceNumber))
			return result, 0, 0
		}
		next++
	}
	return result, producerId, next - 1
}

func (p *Partition) Offset() int64 {
	p.m.RLock()
	defer p.m.RUnlock()
	return p.Tail
}

func (p *Partition) StartOffset() int64 {
	p.m.RLock()
	defer p.m.RUnlock()
	return p.Head
}

func (p *Partition) OffsetTimestamp(offset int64) int64 {
	p.m.RLock()
	defer p.m.RUnlock()

	s := p.getSegmentLocked(offset)
	if s == nil {
		return -1
	}
	r := s.Record(offset)
	if r == nil {
		return -1
	}
	return r.Time.Unix()
}

// Record returns the record at the given offset or nil if no segment holds it.
func (p *Partition) Record(offset int64) *kafka.Record {
	p.m.RLock()
	defer p.m.RUnlock()

	s := p.getSegmentLocked(offset)
	if s == nil {
		return nil
	}
	return s.Record(offset)
}

func (p *Partition) getSegmentLocked(offset int64) *Segment {
	for _, v := range p.Segments {
		if v.Head <= offset && offset <= v.Tail {
			return v
		}
	}

	return nil
}

func (p *Partition) delete() {
	p.m.Lock()
	defer p.m.Unlock()

	for _, s := range p.Segments {
		p.removeSegmentLocked(s)
	}
}

func (p *Partition) removeClosedSegments() {
	p.m.Lock()
	defer p.m.Unlock()

	for _, s := range p.Segments {
		if !s.Closed.IsZero() {
			p.removeSegmentLocked(s)
		}
	}
}

func (p *Partition) removeSegmentLocked(s *Segment) {
	if p.Head < s.Tail {
		p.Head = s.Tail
	}

	s.delete()
	delete(p.Segments, s.Head)
}

func (p *Partition) addSegmentLocked() *Segment {
	now := time.Now()

	if active, ok := p.Segments[p.ActiveSegment]; ok && active.Closed.IsZero() {
		active.Closed = now
	}
	p.ActiveSegment = p.Tail
	s := newSegment(p.Tail)
	p.Segments[p.ActiveSegment] = s
	log.Infof("kafka: added new segment to partition %v, topic %v", p.Index, p.Topic.Name)

	return s
}

func newSegment(offset int64) *Segment {
	return &Segment{
		Head:   offset,
		Tail:   offset,
		Log:    make([]*record, 0),
		Opened: time.Now(),
	}
}

func (s *Segment) Contains(offset int64) bool {
	return offset >= s.Head && offset < s.Tail
}

func (s *Segment) Record(offset int64) *kafka.Record {
	index := int(offset - s.Head)
	if index < 0 || index >= len(s.Log) {
		return nil
	}
	return s.Log[index].Data
}

func (s *Segment) delete() {
	for _, r := range s.Log {
		log.Debugf("delete record: %v", r.Data.Offset)
		if r.Data.Key != nil {
			_ = r.Data.Key.Close()
		}
		if r.Data.Value != nil {
			_ = r.Data.Value.Close()
		}
		r.Log.Deleted = true
	}
}

// rejectedIndex is the position in the batch of the record that fail named.
func (r *WriteResult) rejectedIndex() int {
	return int(r.Records[0].BatchIndex)
}

func (r *WriteResult) fail(index int, code kafka.ErrorCode, msg string) {
	r.ErrorCode = code
	r.ErrorMessage = msg
	r.Records = append(r.Records, produce.RecordError{
		BatchIndex:             int32(index),
		BatchIndexErrorMessage: msg,
	})
}
