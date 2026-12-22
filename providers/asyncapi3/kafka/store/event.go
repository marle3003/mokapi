package store

import (
	"mokapi/engine/common"
	"mokapi/kafka"
)

// Trigger runs the handlers for a record. eventId is the id its log is stored with.
type Trigger func(eventId string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action
