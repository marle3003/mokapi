package store

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mokapi/kafka"
	"mokapi/media"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime/events"
	avro "mokapi/schema/avro/schema"
	"mokapi/schema/encoding"
	"mokapi/schema/json/parser"
	"mokapi/schema/json/schema"
	"slices"
	"strconv"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
)

type validator struct {
	validators []recordValidator
}

type recordValidator interface {
	Validate(record *kafka.Record) (*KafkaMessageLog, error)
}

func newValidator(c *asyncapi3.Channel) *validator {
	v := &validator{}

	// sorted, the error of a record that matches no message is the one of the last validator
	for _, id := range slices.Sorted(maps.Keys(c.Messages)) {
		msg := c.Messages[id]
		if msg.Value == nil {
			continue
		}
		v.validators = append(v.validators, newMessageValidator(id, msg.Value, c))
	}

	return v
}

func (v *validator) Validate(record *kafka.Record) (l *KafkaMessageLog, err error) {
	if v == nil {
		return newKafkaLog(record), nil
	}

	for _, val := range v.validators {
		// a failed validator has read key and value
		rewind(record.Key)
		rewind(record.Value)
		l, err = val.Validate(record)
		if err == nil {
			return
		}
	}
	return newKafkaLog(record), err
}

func rewind(b kafka.Bytes) {
	if b != nil {
		_, _ = b.Seek(0, io.SeekStart)
	}
}

// checkError says which part of a record a check failed for, the text stays the one of err.
type checkError struct {
	// location is empty for the value
	location string
	err      error
}

func (e *checkError) Error() string {
	return e.err.Error()
}

func invalidHeader(name string, err error) error {
	return &checkError{location: "message.header." + name, err: err}
}

// violationsOf returns the violations for the event of a rejected record, none if err isn't from
// the check of the value, the key or a header.
func violationsOf(err error) events.Validation {
	var check *checkError
	if !errors.As(err, &check) {
		return events.Validation{}
	}
	return events.NewValidation(events.LocatedError{Location: check.location, Err: check.err})
}

type messageValidator struct {
	messageId string
	msg       *asyncapi3.Message
	key       *schemaValidator
	payload   *schemaValidator
	header    *headerValidator
}

func newMessageValidator(messageId string, msg *asyncapi3.Message, channel *asyncapi3.Channel) *messageValidator {
	v := &messageValidator{messageId: messageId, msg: msg}

	var msgParser encoding.Parser
	if msg.Payload != nil && isValueSchemaValidationEnabled(channel) {
		var err error
		msgParser, err = msg.Payload.GetParser(msg.ContentType)
		if err != nil {
			log.Errorf("unsupported payload type: %T", msg.Payload.Value)
		}
		if msgParser != nil {
			v.payload = &schemaValidator{
				parser:      msgParser,
				contentType: msg.ContentType,
			}
		}
	}

	if msg.Bindings != nil && msg.Bindings.Kafka.Key != nil && isKeySchemaValidationEnabled(channel) {
		p, err := msg.Bindings.Kafka.Key.GetParser("", asyncapi3.WithStringConversion())
		if err != nil {
			log.Errorf("kafka key of message '%s': %v", msg.Name, err)
		} else {
			v.key = &schemaValidator{parser: p}
		}
	}

	if msg.Headers != nil {
		var headerParser encoding.Parser
		switch s := msg.Headers.Value.(type) {
		case *schema.Schema:
			headerParser = &parser.Parser{Schema: s}
		case *asyncapi3.AvroRef:
			headerParser = &avro.Parser{Schema: s.Schema}
		default:
			log.Errorf("unsupported header type: %T", msg.Headers.Value)
		}

		if headerParser != nil {
			v.header = &headerValidator{
				schema: msg.Headers,
			}
		}
	} else {
		v.header = &headerValidator{}
	}

	return v
}

func (mv *messageValidator) Validate(record *kafka.Record) (*KafkaMessageLog, error) {
	r := &KafkaMessageLog{
		Key:            &LogValue{},
		Message:        &LogValue{},
		Headers:        make(map[string]*LogValue),
		MessageId:      mv.messageId,
		ProducerId:     record.ProducerId,
		ProducerEpoch:  record.ProducerEpoch,
		SequenceNumber: record.SequenceNumber,
	}

	if record.Value != nil && mv.msg != nil && mv.msg.Bindings != nil && mv.msg.Bindings.Kafka.SchemaIdLocation == "payload" {
		var err error
		r.SchemaId, err = readSchemaId(record.Value, mv.msg.Bindings.Kafka.SchemaIdPayloadEncoding)
		if err != nil {
			return nil, err
		}
	}

	if mv.payload != nil {
		if _, err := mv.payload.Validate(record.Value); err != nil {
			return r, &checkError{err: err}
		}
		b := kafka.Read(record.Value)
		r.Message.Value = string(b)
		r.Message.Binary = b
	} else {
		r.Message.Binary = kafka.Read(record.Value)
	}

	if mv.key != nil {
		if k, err := mv.key.Validate(record.Key); err != nil {
			err = fmt.Errorf("invalid key: %w", &checkError{location: "message.key", err: err})
			return r, err
		} else {
			b, _ := json.Marshal(k)
			r.Key.Value = string(b)
		}
	} else {
		r.Key.Binary = kafka.Read(record.Key)
	}

	if mv.header != nil {
		if h, err := mv.header.Validate(record.Headers); err != nil {
			err = fmt.Errorf("invalid header: %w", err)
			return r, err
		} else {
			r.Headers = h
		}
	} else {
		r.Key.Binary = kafka.Read(record.Key)
	}

	return r, nil
}

type schemaValidator struct {
	parser      encoding.Parser
	contentType string
}

func (v *schemaValidator) Validate(data io.Reader) (any, error) {
	return encoding.DecodeFrom(data, encoding.WithContentType(media.ParseContentType(v.contentType)), encoding.WithParser(v.parser))
}

type headerValidator struct {
	schema *asyncapi3.SchemaRef
}

func (v *headerValidator) Validate(headers []kafka.RecordHeader) (map[string]*LogValue, error) {
	return parseHeader(headers, v.schema)
}

func readSchemaId(payload kafka.Bytes, encoding string) (int, error) {
	var schemaIdLen int
	var err error
	switch encoding {
	case "confluent":
		schemaIdLen = 4
	case "":
		schemaIdLen = 4
	default:
		schemaIdLen, err = strconv.Atoi(encoding)
		if err != nil {
			return -1, fmt.Errorf("unsupported schemaIdPayloadEncoding '%v'", encoding)
		}
	}

	// read magic byte
	_, err = payload.Read(make([]byte, 1))
	if err != nil {
		return -1, err
	}

	b := make([]byte, schemaIdLen)
	n, err := payload.Read(b)
	if err != nil {
		return -1, fmt.Errorf("read schemaId failed: %w", err)
	} else if n != schemaIdLen {
		return -1, fmt.Errorf("read schemaId failed; expected %v bytes but read %v bytes", schemaIdLen, n)
	}

	var version int32
	_, err = binary.Decode(b, binary.BigEndian, &version)

	return int(version), err
}

func convertHeader(headers []kafka.RecordHeader) map[string]*LogValue {
	result := map[string]*LogValue{}
	for _, header := range headers {
		result[header.Key] = &LogValue{Binary: header.Value}
	}
	return result
}

func parseHeader(headers []kafka.RecordHeader, sr *asyncapi3.SchemaRef) (map[string]*LogValue, error) {
	if sr == nil || sr.Value == nil {
		return convertHeader(headers), nil
	}
	m := map[string][]byte{}
	for _, header := range headers {
		m[header.Key] = header.Value
	}

	result := map[string]*LogValue{}
	switch s := sr.Value.(type) {
	case *schema.Schema:
		if s.Properties == nil {
			return result, fmt.Errorf("invalid header definition: expected object with properties")
		}
		done := map[string]bool{}
		p := parser.Parser{}
		for it := s.Properties.Iter(); it.Next(); {
			if b, ok := m[it.Key()]; ok {
				t := it.Value().Type
				var v any
				var err error
				switch {
				case t.IsString():
					v = string(b)
				case t.IsInteger():
					switch len(b) {
					case 1:
						var i int8
						_, err = binary.Decode(b, binary.LittleEndian, &i)
						v = int(i)
					case 2:
						var i int16
						_, err = binary.Decode(b, binary.LittleEndian, &i)
						v = int(i)
					case 4:
						var i int32
						_, err = binary.Decode(b, binary.LittleEndian, &i)
						v = int(i)
					case 8:
						var i int64
						_, err = binary.Decode(b, binary.LittleEndian, &i)
						v = int(i)
					default:
						return nil, invalidHeader(it.Key(), fmt.Errorf("invalid header %v: expected integer got: %v", it.Key(), b))
					}
				case t.IsNumber():
					var f float32
					_, err = binary.Decode(b, binary.LittleEndian, &f)
					v = float64(f)
				}
				if err != nil {
					return nil, invalidHeader(it.Key(), err)
				}
				v, err = p.ParseWith(v, it.Value())
				if err != nil {
					return nil, invalidHeader(it.Key(), err)
				}
				result[it.Key()] = &LogValue{Value: fmt.Sprintf("%v", v)}
				done[it.Key()] = true
			} else if slices.Contains(s.Required, it.Key()) {
				return nil, invalidHeader(it.Key(), fmt.Errorf("required property '%s' is missing in header", it.Key()))
			}
		}
		if len(done) != len(headers) && !s.IsFreeForm() {
			var additional []string
			for _, h := range headers {
				if _, ok := done[h.Key]; !ok {
					additional = append(additional, h.Key)
				}
			}
			err := fmt.Errorf("additional headers not allowed: %v", additional)
			if len(additional) == 0 {
				// a header was sent twice, there is no other name to point to
				return nil, &checkError{location: "message.header", err: err}
			}
			// the text names all of them, the violation is placed at the first one
			return nil, invalidHeader(additional[0], err)
		}
		for _, h := range headers {
			if _, ok := done[h.Key]; !ok {
				if utf8.Valid(h.Value) {
					result[h.Key] = &LogValue{Value: string(h.Value), Binary: h.Value}
				} else {
					result[h.Key] = &LogValue{Binary: h.Value}
				}
			}
		}
	case *asyncapi3.AvroRef:
		for _, f := range s.Fields {
			if v, ok := m[f.Name]; ok {
				val, err := encoding.Decode(v, encoding.WithParser(&avro.Parser{Schema: s.Schema}))
				if err != nil {
					return nil, invalidHeader(f.Name, err)
				}
				b, _ := json.Marshal(val)
				result[f.Name] = &LogValue{Value: string(b)}
			}
		}
	}
	return result, nil
}

func isValueSchemaValidationEnabled(ch *asyncapi3.Channel) bool {
	if ch.Bindings == nil {
		return true
	}
	return ch.Bindings.Kafka.IsValueSchemaValidation()
}

func isKeySchemaValidationEnabled(ch *asyncapi3.Channel) bool {
	if ch.Bindings == nil {
		return true
	}
	return ch.Bindings.Kafka.IsKeySchemaValidation()
}
