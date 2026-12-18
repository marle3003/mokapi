package store

import (
	"fmt"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"time"
)

// Message is immutable once it is published: retained and in-flight messages
// are shared between goroutines.
type Message struct {
	Topic  string
	Data   []byte
	QoS    byte
	Retain bool
	// Properties are the MQTT 5 properties as published, MessageExpiryInterval
	// is the original value. Use propertiesAt to get the ones to deliver.
	Properties mqtt.PublishProperties
	ReceivedAt time.Time
}

// propertiesAt returns the properties to deliver at the given time. The
// message expiry interval is reduced by the time the message has been held
// (MQTT 5, 3.3.2.3.3). ok is false if the message has expired. It applies to
// retained delivery and resend, not to the live delivery of a new message.
func (m *Message) propertiesAt(now time.Time) (props mqtt.PublishProperties, ok bool) {
	props = m.Properties
	if props.MessageExpiryInterval == nil {
		return props, true
	}

	held := uint32(max(now.Sub(m.ReceivedAt), 0) / time.Second)
	if held >= *props.MessageExpiryInterval {
		return props, false
	}
	remaining := *props.MessageExpiryInterval - held
	props.MessageExpiryInterval = &remaining
	return props, true
}

type Topic struct {
	Name     string
	Retained *Message

	cfg *asyncapi3.Channel
}

func (t *Topic) Config() *asyncapi3.Channel {
	return t.cfg
}

// matchMessage returns the id of the message the value is valid for, empty if the topic
// has no message or no message matches.
func (t *Topic) matchMessage(value []byte) (messageId string, err error) {
	if t.cfg == nil {
		return "", nil
	}
	msg, err := t.cfg.GetMessageByPayload(value)
	if err != nil {
		return "", err
	}
	return t.cfg.MessageId(msg), nil
}

func (s *Store) addSysTopic(name string, val string) {
	s.m.Lock()
	defer s.m.Unlock()

	t := &Topic{
		Name: name,
		Retained: &Message{
			Topic:  name,
			Data:   []byte(val),
			Retain: true,
		},
	}
	if s.topics == nil {
		s.topics = map[string]*Topic{}
	}
	s.topics[name] = t
}

func (s *Store) updateSysTopic(name string, val string) {
	s.m.Lock()
	defer s.m.Unlock()

	t, ok := s.topics[name]
	if !ok {
		panic(fmt.Sprintf("mqtt: sys topic '%s' not found", name))
	}
	// readers may still hold the previous message
	t.Retained = &Message{Topic: name, Data: []byte(val), Retain: true}
}
