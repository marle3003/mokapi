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
	// CausedBy is the id of the event whose script publishes the message
	CausedBy string
}

// Publish emits the message to the JavaScript handlers before it is retained and
// delivered. Unless args.SkipValidation is set, the value is checked against the
// message schemas of the channel after the handlers ran, they may have changed it. The
// bindings are checked by the caller (see checkPublish). A handler may publish again
// (mqtt.publish), so s.m is never held while the emitter runs.
func (s *Store) Publish(publish *mqtt.PublishRequest, args PublishArgs) (mqtt.PublishReason, error) {
	reason, _, err := s.publishWithDelivery(publish, args)
	return reason, err
}

// publishWithDelivery is Publish, it also returns a channel that is closed when the message is
// delivered to all clients. It is nil if the message is not delivered.
func (s *Store) publishWithDelivery(publish *mqtt.PublishRequest, args PublishArgs) (mqtt.PublishReason, <-chan struct{}, error) {
	// the id is reserved before the handlers run, so what they start points to this message
	origin := events.Begin(args.CausedBy)
	msg := newMessage(publish, args)

	s.m.Lock()
	msg.ReceivedAt = s.now()
	topic, ok := s.topic(msg.Topic)
	apiName := s.cfg.Info.Name
	s.m.Unlock()
	if !ok {
		err := fmt.Errorf("topic %s not found", msg.Topic)
		s.logUnknownTopic(origin, apiName, msg, args, err)
		return mqtt.TopicNameInvalid, nil, err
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
	actions := s.eventEmitter.EmitMqtt(origin.Id, evt)
	if actions != nil {
		// compare as string to keep the original bytes if the handler left the value untouched
		if evt.Value != string(msg.Data) {
			msg.Data = []byte(evt.Value)
		}
		args.Retain = evt.Retain
		msg.Properties = changedProperties(msg.Properties, evt)
	}

	messageId, err := topic.matchMessage(msg.Data)
	if err != nil && !args.SkipValidation {
		err = &payloadError{schemaError(err)}
		s.logRejectedMessage(origin, apiName, "", topic, msg, actions, args, err)
		return mqtt.PayloadFormatInvalid, nil, err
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

	delivered := make(chan struct{})
	go func() {
		defer close(delivered)
		for _, client := range clients {
			client.publish(msg)
		}
	}()

	s.logMessage(origin, apiName, messageId, topic, msg, actions, args)
	return mqtt.PublishSuccess, delivered, nil
}

func newMessage(publish *mqtt.PublishRequest, args PublishArgs) *Message {
	return &Message{
		Topic:  publish.Topic,
		Data:   publish.Data,
		QoS:    args.QoS,
		Retain: args.Retain,

		Properties: publish.Properties,
	}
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
	client := s.clientOf(ctx)
	s.m.RUnlock()
	if client == nil {
		return
	}

	args := PublishArgs{
		QoS:      qos,
		Retain:   retain,
		ClientId: ctx.ClientId,
	}

	// MQTT 3.1.1 4.3.3: a QoS 2 PUBLISH that is repeated before the PUBREL is acknowledged, but
	// not handled again. The first one was handled right away, see receivedQoS2.
	if qos == 2 && client.hasReceived(publish.MessageId) {
		_ = rw.Write(acknowledgement(mqtt.PUBREC, publish.MessageId, mqtt.PublishSuccess, nil))
		return
	}

	reason, err := s.publishChecked(publish, args)
	// MQTT 3.1.1 has no way to tell the client that a message is rejected, it gets no acknowledgement
	accepted := reason == mqtt.PublishSuccess
	if qos == 2 && accepted {
		client.markReceived(publish.MessageId)
	}
	if qos != 0 && (accepted || ctx.ProtocolVersion >= 5) {
		typ := mqtt.PUBACK
		if qos == 2 {
			typ = mqtt.PUBREC
		}
		_ = rw.Write(acknowledgement(typ, publish.MessageId, reason, err))
	}
}

// publishChecked rejects a message that violates the schema or the bindings before it
// reaches the handlers, the rejection is logged but not retained or delivered.
func (s *Store) publishChecked(publish *mqtt.PublishRequest, args PublishArgs) (mqtt.PublishReason, error) {
	s.m.Lock()
	topic, ok := s.topic(publish.Topic)
	apiName := s.cfg.Info.Name
	s.m.Unlock()
	if ok {
		if rej := checkPublish(topic.cfg, publish.Data, args.QoS, args.Retain, publish.Properties); rej != nil {
			s.logRejectedMessage(events.Begin(args.CausedBy), apiName, rej.MessageId, topic, newMessage(publish, args), nil, args, rej.Err)
			return rej.Reason, rej.Err
		}
	}
	return s.Publish(publish, args)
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

func (s *Store) logMessage(origin events.Origin, apiName string, messageId string, topic *Topic, msg *Message, actions []*engine.Action, args PublishArgs) {
	entry := newLogMessage(apiName, messageId, msg, args)
	entry.Actions = actions
	s.countAndPushMessageLog(origin, apiName, topic, entry, args)
}

// logRejectedMessage logs a message that was not accepted. It has no actions if the handlers did
// not see it.
func (s *Store) logRejectedMessage(origin events.Origin, apiName string, messageId string, topic *Topic, msg *Message, actions []*engine.Action, args PublishArgs, reason error) {
	entry := newLogMessage(apiName, messageId, msg, args)
	entry.Actions = actions
	entry.Error = singleLine(reason)
	entry.Validation = violationsOf(reason)
	s.countAndPushMessageLog(origin, apiName, topic, entry, args)
}

// logUnknownTopic logs a message to a topic that the spec does not define. It is not counted in
// the metrics: its topic comes from the client and would create any number of labels.
func (s *Store) logUnknownTopic(origin events.Origin, apiName string, msg *Message, args PublishArgs, reason error) {
	entry := newLogMessage(apiName, "", msg, args)
	entry.Error = singleLine(reason)
	s.pushMessageLog(origin, entry, messageTraits(apiName, msg.Topic, args.ClientId))
}

func newLogMessage(apiName string, messageId string, msg *Message, args PublishArgs) *LogMessage {
	return &LogMessage{
		Topic:     msg.Topic,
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
	}
}

func (s *Store) countAndPushMessageLog(origin events.Origin, apiName string, topic *Topic, entry *LogMessage, args PublishArgs) {
	topicName := topic.Name
	if topic.cfg != nil {
		topicName = topic.cfg.ResolveAddress()
	}
	labels := []string{apiName, topicName}
	traits := messageTraits(apiName, topicName, args.ClientId)
	if topic.Name != topicName {
		labels = append(labels, topic.Name)
		traits.With("instance", topic.Name)
	}

	s.monitor.Messages.WithLabel(labels...).Add(1)
	s.monitor.LastMessage.WithLabel(labels...).Set(float64(time.Now().Unix()))

	s.pushMessageLog(origin, entry, traits)
}

func messageTraits(apiName, topicName, clientId string) events.Traits {
	return events.
		NewTraits().
		WithNamespace("mqtt").
		WithName(apiName).
		With("topic", topicName).
		With("type", "message").
		With("clientId", clientId)
}

func (s *Store) pushMessageLog(origin events.Origin, entry *LogMessage, traits events.Traits) {
	if _, err := s.eh.PushFrom(origin, entry, traits); err != nil {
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
