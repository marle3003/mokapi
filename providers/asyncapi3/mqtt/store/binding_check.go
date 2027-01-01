package store

import (
	"errors"
	"fmt"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime/events"
	"unicode/utf8"
)

// rejection is why a client packet is not accepted: the reason code for the
// client (a PUBACK or CONNACK code) and the text for its Reason String and the log.
// MessageId is empty if no message of the channel matched, and for a CONNECT.
type rejection[Code any] struct {
	Reason    Code
	Err       error
	MessageId string
}

func reject[Code any](reason Code, messageId string, format string, args ...any) *rejection[Code] {
	return &rejection[Code]{Reason: reason, Err: fmt.Errorf(format, args...), MessageId: messageId}
}

// checkPublish checks a PUBLISH of a client against the schema of the channel and the
// bindings of the selected message and operation. Fields that aren't set aren't checked.
// A topic without a channel ($SYS) is not checked.
func checkPublish(ch *asyncapi3.Channel, payload []byte, qos byte, retain bool, props mqtt.PublishProperties) *rejection[mqtt.PublishReason] {
	if ch == nil {
		return nil
	}

	msg, err := ch.GetMessageByPayload(payload)
	if err != nil {
		return &rejection[mqtt.PublishReason]{Reason: mqtt.PayloadFormatInvalid, Err: &payloadError{schemaError(err)}}
	}
	messageId := ch.MessageId(msg)
	rejectMessage := func(reason mqtt.PublishReason, format string, args ...any) *rejection[mqtt.PublishReason] {
		return reject(reason, messageId, format, args...)
	}

	if op := ch.OperationFor(msg); op != nil {
		name := operationName(ch, op)
		if b := op.Bindings; b != nil {
			if q := b.Mqtt.Qos; q != nil && int(qos) > *q {
				return rejectMessage(mqtt.ImplementationSpecificError, "qos %d exceeds binding qos %d of operation %s", qos, *q, name)
			}
			if r := b.Mqtt.Retain; r != nil && !*r && retain {
				return rejectMessage(mqtt.ImplementationSpecificError, "retain is not allowed by binding of operation %s", name)
			}
		}
	}

	if !utf8.Valid(payload) {
		if msg != nil && msg.Bindings != nil && isOne(msg.Bindings.Mqtt.PayloadFormatIndicator) {
			return rejectMessage(mqtt.PayloadFormatInvalid, "payload is not valid UTF-8 (payloadFormatIndicator 1 of message %s)", messageId)
		}
		if props.PayloadFormatIndicator != nil && *props.PayloadFormatIndicator == 1 {
			return rejectMessage(mqtt.PayloadFormatInvalid, "payload is not valid UTF-8 (payloadFormatIndicator 1 of publish)")
		}
	}
	return nil
}

func isOne(v *int) bool {
	return v != nil && *v == 1
}

// schemaError returns the validation error without the "message validation failed"
// wrapper of GetMessageByPayload, it is the text the client and the log show.
func schemaError(err error) error {
	if inner := errors.Unwrap(err); inner != nil {
		return inner
	}
	return err
}

// payloadError is why the payload matches no message of the channel. Unlike a violated binding
// it has violations for the event.
type payloadError struct {
	error
}

// violationsOf returns the violations for the event of a rejected message, none if err isn't
// from the check of the payload.
func violationsOf(err error) events.Validation {
	var invalid *payloadError
	if !errors.As(err, &invalid) {
		return events.Validation{}
	}
	return events.NewValidation(events.LocatedError{Err: invalid.error})
}

// operationName returns the key of the operation in the document, or the channel name
// if the operation has no key.
func operationName(ch *asyncapi3.Channel, op *asyncapi3.Operation) string {
	if ch.Config != nil {
		for name, ref := range ch.Config.Operations {
			if ref != nil && ref.Value == op {
				return name
			}
		}
	}
	if ch.Name != "" {
		return ch.Name
	}
	return "unnamed"
}

// checkConnect checks the CONNECT against the lastWill of the server binding and the schema of
// the will topic. Fields that aren't set aren't checked, without a server binding nothing is
// checked except that the will topic exists. The caller must hold s.m.
func (s *Store) checkConnect(connect *mqtt.ConnectRequest, serverName string, server *asyncapi3.Server) *rejection[mqtt.Code] {
	var lastWill *asyncapi3.MqttLastWill
	if server != nil && server.Bindings != nil {
		lastWill = server.Bindings.Mqtt.LastWill
	}
	rejectConnect := func(code mqtt.Code, format string, args ...any) *rejection[mqtt.Code] {
		return reject(code, "", format, args...)
	}

	if !connect.WillFlag {
		if lastWill != nil {
			return rejectConnect(mqtt.ErrImplementationSpecific, "last will is required by binding of server %s", serverName)
		}
		return nil
	}

	if lastWill != nil && lastWill.Topic != "" && lastWill.Topic != connect.Topic {
		return rejectConnect(mqtt.ErrTopicNameInvalid, "will topic '%s' does not match lastWill topic '%s' of server %s",
			connect.Topic, lastWill.Topic, serverName)
	}
	topic, ok := s.topic(connect.Topic)
	if !ok {
		return rejectConnect(mqtt.ErrTopicNameInvalid, "will topic '%s' not found", connect.Topic)
	}
	if lastWill == nil {
		return nil
	}
	if lastWill.Qos != nil && int(connect.WillQoS) > *lastWill.Qos {
		return rejectConnect(mqtt.ErrImplementationSpecific, "will qos %d exceeds lastWill qos %d of server %s",
			connect.WillQoS, *lastWill.Qos, serverName)
	}
	if lastWill.Retain != nil && !*lastWill.Retain && connect.WillRetain {
		return rejectConnect(mqtt.ErrImplementationSpecific, "will retain is not allowed by lastWill of server %s", serverName)
	}
	if topic.cfg != nil {
		if _, err := topic.cfg.GetMessageByPayload(connect.Message); err != nil {
			return rejectConnect(mqtt.ErrPayloadFormatInvalid, "will payload: %v", schemaError(err))
		}
	}
	return nil
}
