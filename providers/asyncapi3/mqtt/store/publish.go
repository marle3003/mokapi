package store

import (
	"fmt"
	engine "mokapi/engine/common"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime/events"
	"strings"
	"time"
	"unicode"

	log "github.com/sirupsen/logrus"
)

type PublishArgs struct {
	QoS            byte
	Retain         bool
	ClientId       string
	ScriptFile     string
	SkipValidation bool
}

// Publish validates and emits the message to the JavaScript handlers before it
// is retained and delivered. A handler may publish again (mqtt.publish), so
// s.m is never held while the emitter runs.
func (s *Store) Publish(publish *mqtt.PublishRequest, args PublishArgs) (mqtt.PublishReason, error) {
	msg := &Message{
		Topic:  publish.Topic,
		Data:   publish.Data,
		QoS:    args.QoS,
		Retain: args.Retain,

		Properties: publish.Properties,
	}

	s.m.Lock()
	msg.ReceivedAt = s.now()
	topic, ok := s.topic(msg.Topic)
	apiName := s.cfg.Info.Name
	s.m.Unlock()
	if !ok {
		return mqtt.TopicNameInvalid, fmt.Errorf("topic %s not found", msg.Topic)
	}

	var messageId string
	var err error
	if !args.SkipValidation {
		messageId, err = topic.validate(msg.Data)
		if err != nil {
			return mqtt.PayloadFormatInvalid, fmt.Errorf("mqtt: topic validation error '%s': %s", msg.Topic, err)
		}
	}

	evt := &engine.MqttMessageEvent{
		Api:    apiName,
		Topic:  topic.Name,
		Value:  string(msg.Data),
		QoS:    args.QoS,
		Retain: args.Retain,

		ContentType:           msg.Properties.ContentType,
		ResponseTopic:         msg.Properties.ResponseTopic,
		CorrelationData:       string(msg.Properties.CorrelationData),
		MessageExpiryInterval: copyUint32(msg.Properties.MessageExpiryInterval),
	}
	actions := s.eventEmitter.EmitMqtt(evt)
	if actions != nil {
		// compare as string to keep the original bytes if the handler left the value untouched
		if evt.Value != string(msg.Data) {
			msg.Data = []byte(evt.Value)
		}
		if !args.SkipValidation {
			messageId, err = topic.validate(msg.Data)
			if err != nil {
				return mqtt.PayloadFormatInvalid, fmt.Errorf("mqtt: topic validation error '%s': %s", msg.Topic, err)
			}
		}
		args.Retain = evt.Retain
		msg.Properties = changedProperties(msg.Properties, evt)
	}

	s.m.Lock()
	if args.Retain {
		// Update may have replaced the topic while the emitter ran
		if current, ok := s.topic(msg.Topic); ok {
			current.Retained = retainedMessage(msg)
		}
	}
	clients := s.clientList()
	s.m.Unlock()

	go func() {
		for _, client := range clients {
			client.publish(msg)
		}
	}()

	s.logMessage(apiName, messageId, topic, msg, actions, args)
	return mqtt.PublishSuccess, nil
}

// changedProperties applies the handler's changes. The properties of the
// request are not modified, they may still be referenced by the caller.
func changedProperties(p mqtt.PublishProperties, evt *engine.MqttMessageEvent) mqtt.PublishProperties {
	p.ContentType = evt.ContentType
	p.ResponseTopic = evt.ResponseTopic
	// compare as string to keep the original bytes if the handler left the value untouched
	if evt.CorrelationData != string(p.CorrelationData) {
		p.CorrelationData = []byte(evt.CorrelationData)
	}
	p.MessageExpiryInterval = copyUint32(evt.MessageExpiryInterval)
	return p
}

func copyUint32(v *uint32) *uint32 {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}

// retainedMessage returns the message to keep for its topic. A retained message
// with an empty payload removes the retained message (MQTT 3.3.1.3), so nil.
func retainedMessage(msg *Message) *Message {
	if len(msg.Data) == 0 {
		return nil
	}
	return msg
}

func (s *Store) publish(rw mqtt.MessageWriter, publish *mqtt.PublishRequest, qos byte, retain bool, ctx *mqtt.ClientContext) {
	s.m.RLock()
	client, ok := s.clients[ctx.ClientId]
	s.m.RUnlock()
	if !ok {
		panic("unknown client")
	}
	client.Alive()

	args := PublishArgs{
		QoS:      qos,
		Retain:   retain,
		ClientId: ctx.ClientId,
	}

	reason, err := s.Publish(publish, args)

	if qos != 0 {
		res := &mqtt.PublishResponse{
			MessageId:  publish.MessageId,
			ReasonCode: reason,
		}
		if err != nil {
			res.Properties = map[byte]any{
				mqtt.ReasonString: singleLine(err),
			}
		}

		_ = puback(rw, res)
	}
}

func puback(rw mqtt.MessageWriter, payload *mqtt.PublishResponse) error {
	return rw.Write(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.PUBACK,
		},
		Payload: payload,
	})
}

func (s *Store) Topic(name string) (*Topic, bool) {
	s.m.Lock()
	defer s.m.Unlock()

	return s.topic(name)
}

// topic creates topics lazily, the caller must hold s.m for writing.
func (s *Store) topic(name string) (*Topic, bool) {
	if t, ok := s.topics[name]; ok {
		return t, ok
	}

	ch := parameterizedChannel(s.cfg, name)
	if ch == nil {
		return nil, false
	}

	if s.topics == nil {
		s.topics = make(map[string]*Topic)
	}

	t := &Topic{Name: name, cfg: ch}
	s.topics[name] = t
	return t, true
}

// parameterizedChannel returns the available MQTT channel with parameters
// whose address matches the topic name.
func parameterizedChannel(cfg *asyncapi3.Config, name string) *asyncapi3.Channel {
	for _, ch := range cfg.Channels {
		if ch == nil || ch.Value == nil {
			continue
		}
		if !ch.Value.IsChannelAvailable("mqtt") {
			continue
		}
		if len(ch.Value.Parameters) == 0 {
			continue
		}
		if err := ch.Value.IsNameValid(name); err != nil {
			continue
		}
		return ch.Value
	}
	return nil
}

func (s *Store) logMessage(apiName string, messageId string, topic *Topic, msg *Message, actions []*engine.Action, args PublishArgs) {
	topicName := topic.cfg.ResolveAddress()
	labels := []string{apiName, topicName}
	if topic.Name != topicName {
		labels = append(labels, topic.Name)
	}

	s.monitor.Messages.WithLabel(labels...).Add(1)
	s.monitor.LastMessage.WithLabel(labels...).Set(float64(time.Now().Unix()))

	traits := events.
		NewTraits().
		WithNamespace("mqtt").
		WithName(apiName).
		With("topic", topicName).
		With("type", "message").
		With("clientId", args.ClientId)
	if topic.Name != topicName {
		traits.With("instance", topic.Name)
	}

	err := s.eh.Push(&LogMessage{
		Topic:     topic.Name,
		MessageId: messageId,
		Message: &LogValue{
			Value:  string(msg.Data),
			Binary: msg.Data,
		},
		QoS:        args.QoS,
		Properties: newLogProperties(msg.Properties),
		Retain:     args.Retain,
		Api:        apiName,
		ClientId:   args.ClientId,
		ScriptFile: args.ScriptFile,
		Actions:    actions,
	}, traits)
	if err != nil {
		log.Errorf("mqtt: failed to log message: %s", err)
	}
}

// singleLine flattens a (multi-line) validation error for the MQTT 5 Reason String.
// The specification (1.5.4) says UTF-8 strings should not contain control
// characters and clients such as mosquitto reject the whole packet otherwise.
// "header:\n\t- first\n\t- second" becomes "header: first; second".
func singleLine(err error) string {
	var sb strings.Builder
	for i, line := range strings.Split(err.Error(), "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "- ")
		switch i {
		case 0:
			sb.WriteString(line)
		case 1:
			sb.WriteString(" " + line)
		default:
			sb.WriteString("; " + line)
		}
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, sb.String())
}
