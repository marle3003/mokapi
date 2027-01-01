package store

import (
	"fmt"
	"mokapi/engine/common"
	"mokapi/kafka"
	"mokapi/runtime/events"
	"strconv"
	"strings"
)

// LogRecord stores the log of a record under the origin that was reserved before its handlers ran.
type LogRecord func(origin events.Origin, log *KafkaMessageLog, traits events.Traits)

type KafkaMessageLog struct {
	Topic          string               `json:"topic"`
	Offset         int64                `json:"offset"`
	Key            *LogValue            `json:"key"`
	Message        *LogValue            `json:"message"`
	SchemaId       int                  `json:"schemaId"`
	MessageId      string               `json:"messageId"`
	Partition      int                  `json:"partition"`
	Headers        map[string]*LogValue `json:"headers"`
	ProducerId     int64                `json:"producerId"`
	ProducerEpoch  int16                `json:"producerEpoch"`
	SequenceNumber int32                `json:"sequenceNumber"`
	Deleted        bool                 `json:"deleted"`
	Api            string               `json:"api"`
	ClientId       string               `json:"clientId"`
	ScriptFile     string               `json:"script"`
	Actions        []*common.Action     `json:"actions"`
	// Error is why the record was rejected. A rejected record is not stored and has no offset.
	Error string `json:"error,omitempty"`
	// Validation are the violations if the value, the key or a header was rejected
	events.Validation
}

type KafkaMessageInfo struct {
	Topic   string    `json:"topic"`
	Key     *LogValue `json:"key"`
	Message *LogValue `json:"message"`
	Deleted bool      `json:"deleted"`
}

type LogValue struct {
	Value  string `json:"value"`
	Binary []byte `json:"binary"`
}

func (l *KafkaMessageLog) Title() string {
	if l.Key == nil {
		return ""
	}
	if l.Key.Value != "" {
		return l.Key.Value
	}
	return string(l.Key.Binary)
}

// Size is the estimate of the bytes of the record. The log is complete when it is stored, only
// Deleted changes afterwards and it has no bytes.
func (l *KafkaMessageLog) Size() int {
	n := len(l.Topic) + len(l.MessageId) + len(l.Api) + len(l.ClientId) + len(l.ScriptFile) + len(l.Error)
	n += l.Key.Size() + l.Message.Size()
	for key, header := range l.Headers {
		n += len(key) + header.Size()
	}
	return n + common.ActionsSize(l.Actions) + l.ValidationSize()
}

// Size is the estimate of the bytes of a value, 0 for nil.
func (v *LogValue) Size() int {
	if v == nil {
		return 0
	}
	return len(v.Value) + len(v.Binary)
}

// Failure returns why the record was rejected or its handler failed, nil if neither.
func (l *KafkaMessageLog) Failure() *events.Failure {
	if l.Error != "" {
		return events.Rejected(l.Error)
	}
	return common.HandlerFailure(l.Actions)
}

type headerIndex struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func (l *KafkaMessageLog) IndexFields() map[string]any {
	m := map[string]any{
		"clientId":  l.ClientId,
		"offset":    l.Offset,
		"messageId": l.MessageId,
		"partition": l.Partition,
	}

	if l.Key != nil {
		if l.Key.Value != "" {
			m["key"] = l.Key.Value
		} else {
			m["key"] = string(l.Key.Binary)
		}
	}

	if l.Message != nil {
		if l.Message.Value != "" {
			m["message"] = l.Message.Value
		} else {
			m["message"] = string(l.Message.Binary)
		}
	}

	var headers []headerIndex
	for k, h := range l.Headers {
		val := ""
		if h != nil {
			val = h.Value
			if val == "" {
				val = string(h.Binary)
			}
		}
		headers = append(headers, headerIndex{
			Key:   k,
			Value: val,
		})
	}
	m["headers"] = headers

	return m
}

func newKafkaLog(record *kafka.Record) *KafkaMessageLog {
	return &KafkaMessageLog{
		Key:            &LogValue{Binary: kafka.Read(record.Key)},
		Message:        &LogValue{Binary: kafka.Read(record.Value)},
		Headers:        convertHeader(record.Headers),
		ProducerId:     record.ProducerId,
		ProducerEpoch:  record.ProducerEpoch,
		SequenceNumber: record.SequenceNumber,
	}
}

// logRejected logs a record that is not stored: its event has the reason, but no offset.
func logRejected(logger LogRecord, origin events.Origin, l *KafkaMessageLog, topic string, partition int, opts WriteOptions, reason string) {
	l.Topic = topic
	l.Partition = partition
	l.Offset = -1
	l.ClientId = opts.ClientId
	l.ScriptFile = opts.ScriptFile
	l.Error = reason
	logger(origin, l, events.NewTraits().With("partition", strconv.Itoa(partition)))
}

type KafkaRequestData interface {
	Title() string
}

func (s *Store) logRequest(h *kafka.Header, req KafkaRequest) func(res any) {
	name := s.cfg().Info.Name
	log := &KafkaRequestLogEvent{Api: name, Request: req}
	log.Header.set(h)
	return func(res any) {
		log.Response = res
		t := events.NewTraits().
			WithNamespace("kafka").
			WithName(name).
			With("type", "request").
			With("clientId", h.ClientId)
		_ = s.eh.Push(log, t)
	}
}

type KafkaRequestLogEvent struct {
	Api      string             `json:"api"`
	Header   KafkaRequestHeader `json:"header"`
	Request  KafkaRequest       `json:"request"`
	Response any                `json:"response"`
}

func (l *KafkaRequestLogEvent) Title() string {
	return l.Request.Title()
}

// Size counts the names of the event and the request. The response is left out, it is small
// compared to a record.
func (l *KafkaRequestLogEvent) Size() int {
	n := len(l.Api) + len(l.Header.RequestName)
	if l.Request == nil {
		return n
	}
	return n + l.Request.Size()
}

type KafkaRequest interface {
	Title() string
	// Size is the estimate of the bytes of the request data.
	Size() int
}

type KafkaRequestHeader struct {
	RequestKey  kafka.ApiKey `json:"requestKey"`
	RequestName string       `json:"requestName"`
	Version     int16        `json:"version"`
}

func (h *KafkaRequestHeader) set(header *kafka.Header) {
	h.RequestKey = header.ApiKey
	h.RequestName = strings.Split(header.ApiKey.String(), " ")[0]
	h.Version = header.ApiVersion
}

type KafkaResponseError struct {
	ErrorCode    string `json:"errorCode"`
	ErrorMessage string `json:"errorMessage"`
}

type KafkaJoinGroupRequest struct {
	GroupName    string   `json:"groupName"`
	MemberId     string   `json:"memberId"`
	ProtocolType string   `json:"protocolType"`
	Protocols    []string `json:"protocols"`
}

func (r *KafkaJoinGroupRequest) Title() string {
	return fmt.Sprintf("JoinGroup %s", r.GroupName)
}

func (r *KafkaJoinGroupRequest) Size() int {
	return len(r.GroupName) + len(r.MemberId) + len(r.ProtocolType) + events.SizeOf(r.Protocols)
}

type KafkaJoinGroupResponse struct {
	KafkaResponseError
	GenerationId int32    `json:"generationId"`
	ProtocolName string   `json:"protocolName"`
	MemberId     string   `json:"memberId"`
	LeaderId     string   `json:"leaderId"`
	Members      []string `json:"members,omitempty"`
}

type KafkaSyncGroupRequest struct {
	GroupName        string                              `json:"groupName"`
	GenerationId     int32                               `json:"generationId"`
	MemberId         string                              `json:"memberId"`
	ProtocolType     string                              `json:"protocolType"`
	ProtocolName     string                              `json:"protocolName"`
	GroupAssignments map[string]KafkaSyncGroupAssignment `json:"groupAssignments,omitempty"`
}

type KafkaSyncGroupAssignment struct {
	Version int16            `json:"version"`
	Topics  map[string][]int `json:"topics"`
}

func (r *KafkaSyncGroupRequest) Title() string {
	return fmt.Sprintf("SyncGroup %s", r.GroupName)
}

func (r *KafkaSyncGroupRequest) Size() int {
	n := len(r.GroupName) + len(r.MemberId) + len(r.ProtocolType) + len(r.ProtocolName)
	for member, assignment := range r.GroupAssignments {
		n += len(member)
		for topic := range assignment.Topics {
			n += len(topic)
		}
	}
	return n
}

type KafkaSyncGroupResponse struct {
	KafkaResponseError
	ProtocolType string                   `json:"protocolType"`
	ProtocolName string                   `json:"protocolName"`
	Assignment   KafkaSyncGroupAssignment `json:"assignment"`
}

type KafkaListOffsetsRequest struct {
	Topics map[string][]KafkaListOffsetsRequestPartition `json:"topics"`
}

func (r *KafkaListOffsetsRequest) Title() string {
	return "ListOffsets"
}

func (r *KafkaListOffsetsRequest) Size() int {
	n := 0
	for topic := range r.Topics {
		n += len(topic)
	}
	return n
}

type KafkaListOffsetsRequestPartition struct {
	Partition int   `json:"partition"`
	Timestamp int64 `json:"timestamp"`
}

type KafkaListOffsetsResponse struct {
	Topics map[string][]KafkaListOffsetsResponsePartition `json:"topics"`
}

type KafkaListOffsetsResponsePartition struct {
	Partition int                              `json:"partition"`
	Timestamp int64                            `json:"timestamp"`
	Offset    int64                            `json:"offset"`
	Snapshot  KafkaListOffsetsResponseSnapshot `json:"snapshot"`
}

type KafkaListOffsetsResponseSnapshot struct {
	StartOffset int64 `json:"startOffset"`
	EndOffset   int64 `json:"endOffset"`
}

type KafkaFindCoordinatorRequest struct {
	Key     string `json:"key"`
	KeyType int8   `json:"keyType"`
}

func (r *KafkaFindCoordinatorRequest) Title() string {
	return "FindCoordinator"
}

func (r *KafkaFindCoordinatorRequest) Size() int {
	return len(r.Key)
}

type KafkaFindCoordinatorResponse struct {
	KafkaResponseError
	Host string `json:"host"`
	Port int    `json:"port"`
}

type KafkaInitProducerIdRequest struct {
	TransactionalId      string `json:"transactionalId"`
	TransactionTimeoutMs int32  `json:"transactionTimeoutMs"`
	ProducerId           int64  `json:"producerId"`
	ProducerEpoch        int16  `json:"producerEpoch"`
	Enable2PC            bool   `json:"enable2PC"`
}

func (r *KafkaInitProducerIdRequest) Title() string {
	return "InitProducerId"
}

func (r *KafkaInitProducerIdRequest) Size() int {
	return len(r.TransactionalId)
}

type KafkaInitProducerIdResponse struct {
	KafkaResponseError
	ProducerId              int64 `json:"producerId"`
	ProducerEpoch           int16 `json:"producerEpoch"`
	OngoingTxnProducerId    int64 `json:"ongoingTxnProducerId"`
	OngoingTxnProducerEpoch int16 `json:"ongoingTxnProducerEpoch"`
}
