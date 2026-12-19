package asyncapi3

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"mokapi/schema/json/schema"
)

// The typed fields of the MQTT bindings are read from configs, like the Kafka bindings.
// configs stays the source of everything Mokapi doesn't know (bindingVersion, unknown
// fields), so export and dashboard still show it. Optional values are nil when the
// specification doesn't set them, so a patch can tell "not mentioned" from false or 0.
// Where the AsyncAPI MQTT binding allows an integer or a schema (sessionExpiryInterval,
// maximumPacketSize, messageExpiryInterval), only the integer is typed; a schema is kept in configs.

const noMax = math.MaxInt

type MqttServerBindings struct {
	configs map[string]any

	ClientId              string
	CleanSession          *bool
	LastWill              *MqttLastWill
	KeepAlive             *int
	SessionExpiryInterval *int
	MaximumPacketSize     *int
}

type MqttLastWill struct {
	Topic   string
	Qos     *int
	Message string
	Retain  *bool
}

// MqttChannelBindings is not typed, the AsyncAPI MQTT channel binding has no fields.
type MqttChannelBindings struct {
	configs map[string]any
}

type MqttOperationBindings struct {
	configs map[string]any

	Qos                   *int
	Retain                *bool
	MessageExpiryInterval *int
}

type MqttMessageBindings struct {
	configs map[string]any

	ContentType            string
	PayloadFormatIndicator *int
	CorrelationData        *SchemaRef
	// ResponseTopic is a schema with a const when the specification uses a plain string.
	ResponseTopic *SchemaRef
}

// Configs returns the binding as it is written in the specification, nil if it isn't set.
func (b *MqttServerBindings) Configs() map[string]any {
	if !b.IsSet() {
		return nil
	}
	return b.marshal()
}

func (b *MqttServerBindings) IsSet() bool    { return b.configs != nil }
func (b *MqttChannelBindings) IsSet() bool   { return b.configs != nil }
func (b *MqttOperationBindings) IsSet() bool { return b.configs != nil }
func (b *MqttMessageBindings) IsSet() bool   { return b.configs != nil }

func (b MqttServerBindings) IsZero() bool    { return len(b.marshal()) == 0 }
func (b MqttChannelBindings) IsZero() bool   { return len(b.configs) == 0 }
func (b MqttOperationBindings) IsZero() bool { return len(b.marshal()) == 0 }
func (b MqttMessageBindings) IsZero() bool   { return len(b.marshal()) == 0 }

func (b *MqttServerBindings) unmarshal() error {
	var err error
	m := b.configs
	if b.ClientId, err = mqttString(m, "clientId"); err != nil {
		return err
	}
	if b.CleanSession, err = getBool(m, "cleanSession"); err != nil {
		return fmt.Errorf("invalid cleanSession: %w", err)
	}
	if b.LastWill, err = unmarshalLastWill(m); err != nil {
		return err
	}
	if b.KeepAlive, err = mqttInt(m, "keepAlive", 0, noMax); err != nil {
		return err
	}
	if b.SessionExpiryInterval, err = mqttInt(m, "sessionExpiryInterval", 0, noMax); err != nil {
		return err
	}
	b.MaximumPacketSize, err = mqttInt(m, "maximumPacketSize", 0, noMax)
	return err
}

func unmarshalLastWill(m map[string]any) (*MqttLastWill, error) {
	v, ok := m["lastWill"]
	if !ok || v == nil {
		return nil, nil
	}
	lw, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("invalid lastWill: cannot unmarshal %T to object: %v", v, v)
	}

	var err error
	w := &MqttLastWill{}
	if w.Topic, err = mqttString(lw, "topic"); err != nil {
		return nil, fmt.Errorf("invalid lastWill: %w", err)
	}
	if w.Qos, err = mqttInt(lw, "qos", 0, 2); err != nil {
		return nil, fmt.Errorf("invalid lastWill: %w", err)
	}
	if w.Message, err = mqttString(lw, "message"); err != nil {
		return nil, fmt.Errorf("invalid lastWill: %w", err)
	}
	if w.Retain, err = getBool(lw, "retain"); err != nil {
		return nil, fmt.Errorf("invalid lastWill.retain: %w", err)
	}
	return w, nil
}

// unmarshal has nothing to read, the channel binding has no fields.
func (b *MqttChannelBindings) unmarshal() error { return nil }

func (b *MqttOperationBindings) unmarshal() error {
	var err error
	if b.Qos, err = mqttInt(b.configs, "qos", 0, 2); err != nil {
		return err
	}
	if b.Retain, err = getBool(b.configs, "retain"); err != nil {
		return fmt.Errorf("invalid retain: %w", err)
	}
	b.MessageExpiryInterval, err = mqttInt(b.configs, "messageExpiryInterval", 0, noMax)
	return err
}

func (b *MqttMessageBindings) unmarshal() error {
	var err error
	m := b.configs
	if b.ContentType, err = mqttString(m, "contentType"); err != nil {
		return err
	}
	if b.PayloadFormatIndicator, err = mqttInt(m, "payloadFormatIndicator", 0, 1); err != nil {
		return err
	}
	if v, ok := m["correlationData"]; ok && v != nil {
		if b.CorrelationData, err = mqttSchema(v); err != nil {
			return fmt.Errorf("invalid correlationData: %w", err)
		}
	}
	if v, ok := m["responseTopic"]; ok && v != nil {
		if topic, isString := v.(string); isString {
			b.ResponseTopic = constSchema(topic)
		} else if b.ResponseTopic, err = mqttSchema(v); err != nil {
			return fmt.Errorf("invalid responseTopic: %w", err)
		}
	}
	return nil
}

func (b *MqttServerBindings) marshal() map[string]any {
	m := maps.Clone(b.configs)
	if m == nil {
		m = map[string]any{}
	}
	if b.ClientId != "" {
		m["clientId"] = b.ClientId
	}
	setIfNotNil(m, "cleanSession", b.CleanSession)
	if b.LastWill != nil {
		m["lastWill"] = b.LastWill.marshal()
	}
	setIfNotNil(m, "keepAlive", b.KeepAlive)
	setIfNotNil(m, "sessionExpiryInterval", b.SessionExpiryInterval)
	setIfNotNil(m, "maximumPacketSize", b.MaximumPacketSize)
	return m
}

func (w *MqttLastWill) marshal() map[string]any {
	m := map[string]any{}
	if w.Topic != "" {
		m["topic"] = w.Topic
	}
	setIfNotNil(m, "qos", w.Qos)
	if w.Message != "" {
		m["message"] = w.Message
	}
	setIfNotNil(m, "retain", w.Retain)
	return m
}

func (b *MqttOperationBindings) marshal() map[string]any {
	m := maps.Clone(b.configs)
	if m == nil {
		m = map[string]any{}
	}
	setIfNotNil(m, "qos", b.Qos)
	setIfNotNil(m, "retain", b.Retain)
	setIfNotNil(m, "messageExpiryInterval", b.MessageExpiryInterval)
	return m
}

func (b *MqttMessageBindings) marshal() map[string]any {
	m := maps.Clone(b.configs)
	if m == nil {
		m = map[string]any{}
	}
	if b.ContentType != "" {
		m["contentType"] = b.ContentType
	}
	setIfNotNil(m, "payloadFormatIndicator", b.PayloadFormatIndicator)
	if b.CorrelationData != nil {
		m["correlationData"] = b.CorrelationData
	}
	if b.ResponseTopic != nil {
		m["responseTopic"] = responseTopicValue(b.ResponseTopic)
	}
	return m
}

func (b *MqttChannelBindings) marshal() map[string]any {
	return b.configs
}

func (b *MqttServerBindings) patch(patch MqttServerBindings) {
	b.configs = patchConfigs(b.configs, patch.configs)
	if patch.ClientId != "" {
		b.ClientId = patch.ClientId
	}
	patchPointer(&b.CleanSession, patch.CleanSession)
	if patch.LastWill != nil {
		if b.LastWill == nil {
			b.LastWill = &MqttLastWill{}
		}
		b.LastWill.patch(*patch.LastWill)
	}
	patchPointer(&b.KeepAlive, patch.KeepAlive)
	patchPointer(&b.SessionExpiryInterval, patch.SessionExpiryInterval)
	patchPointer(&b.MaximumPacketSize, patch.MaximumPacketSize)
}

func (w *MqttLastWill) patch(patch MqttLastWill) {
	if patch.Topic != "" {
		w.Topic = patch.Topic
	}
	patchPointer(&w.Qos, patch.Qos)
	if patch.Message != "" {
		w.Message = patch.Message
	}
	patchPointer(&w.Retain, patch.Retain)
}

func (b *MqttChannelBindings) patch(patch MqttChannelBindings) {
	b.configs = patchConfigs(b.configs, patch.configs)
}

func (b *MqttOperationBindings) patch(patch MqttOperationBindings) {
	b.configs = patchConfigs(b.configs, patch.configs)
	patchPointer(&b.Qos, patch.Qos)
	patchPointer(&b.Retain, patch.Retain)
	patchPointer(&b.MessageExpiryInterval, patch.MessageExpiryInterval)
}

func (b *MqttMessageBindings) patch(patch MqttMessageBindings) {
	b.configs = patchConfigs(b.configs, patch.configs)
	if patch.ContentType != "" {
		b.ContentType = patch.ContentType
	}
	patchPointer(&b.PayloadFormatIndicator, patch.PayloadFormatIndicator)
	if patch.CorrelationData != nil {
		b.CorrelationData = patch.CorrelationData.clone(copies{})
	}
	if patch.ResponseTopic != nil {
		b.ResponseTopic = patch.ResponseTopic.clone(copies{})
	}
}

// applyTrait takes over the values the operation doesn't set itself.
func (b *MqttOperationBindings) applyTrait(trait MqttOperationBindings) {
	if b.Qos == nil {
		b.Qos = clonePointer(trait.Qos)
	}
	if b.Retain == nil {
		b.Retain = clonePointer(trait.Retain)
	}
	if b.MessageExpiryInterval == nil {
		b.MessageExpiryInterval = clonePointer(trait.MessageExpiryInterval)
	}
}

// applyTrait takes over the values the message doesn't set itself.
func (b *MqttMessageBindings) applyTrait(trait MqttMessageBindings) {
	if b.ContentType == "" {
		b.ContentType = trait.ContentType
	}
	if b.PayloadFormatIndicator == nil {
		b.PayloadFormatIndicator = clonePointer(trait.PayloadFormatIndicator)
	}
	if b.CorrelationData == nil {
		b.CorrelationData = trait.CorrelationData.clone(copies{})
	}
	if b.ResponseTopic == nil {
		b.ResponseTopic = trait.ResponseTopic.clone(copies{})
	}
}

func (b *MqttServerBindings) clone() MqttServerBindings {
	d := *b
	d.configs = maps.Clone(b.configs)
	if b.LastWill != nil {
		w := *b.LastWill
		w.Qos = clonePointer(b.LastWill.Qos)
		w.Retain = clonePointer(b.LastWill.Retain)
		d.LastWill = &w
	}
	d.CleanSession = clonePointer(b.CleanSession)
	d.KeepAlive = clonePointer(b.KeepAlive)
	d.SessionExpiryInterval = clonePointer(b.SessionExpiryInterval)
	d.MaximumPacketSize = clonePointer(b.MaximumPacketSize)
	return d
}

func (b *MqttChannelBindings) clone() MqttChannelBindings {
	return MqttChannelBindings{configs: maps.Clone(b.configs)}
}

func (b *MqttOperationBindings) clone() MqttOperationBindings {
	d := *b
	d.configs = maps.Clone(b.configs)
	d.Qos = clonePointer(b.Qos)
	d.Retain = clonePointer(b.Retain)
	d.MessageExpiryInterval = clonePointer(b.MessageExpiryInterval)
	return d
}

func (b *MqttMessageBindings) clone(c copies) MqttMessageBindings {
	d := *b
	d.configs = maps.Clone(b.configs)
	d.PayloadFormatIndicator = clonePointer(b.PayloadFormatIndicator)
	d.CorrelationData = b.CorrelationData.clone(c)
	d.ResponseTopic = b.ResponseTopic.clone(c)
	return d
}

func patchConfigs(configs, patch map[string]any) map[string]any {
	if configs == nil {
		return maps.Clone(patch)
	}
	maps.Copy(configs, patch)
	return configs
}

func patchPointer[T any](dst **T, patch *T) {
	if patch != nil {
		*dst = clonePointer(patch)
	}
}

func setIfNotNil[T any](m map[string]any, key string, v *T) {
	if v != nil {
		m[key] = *v
	}
}

func mqttString(m map[string]any, key string) (string, error) {
	v, ok := m[key]
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("invalid %s: cannot unmarshal %T to string: %v", key, v, v)
	}
	return s, nil
}

// mqttInt returns nil if the key is missing or a schema (see top of file).
func mqttInt(m map[string]any, key string, min, max int) (*int, error) {
	v, ok := m[key]
	if !ok || v == nil {
		return nil, nil
	}
	var i int
	switch n := v.(type) {
	case int:
		i = n
	case int64:
		i = int(n)
	case float64:
		if n != math.Trunc(n) {
			return nil, fmt.Errorf("invalid %s: cannot unmarshal float64 to int: %v", key, v)
		}
		i = int(n)
	case map[string]any:
		return nil, nil
	default:
		return nil, fmt.Errorf("invalid %s: cannot unmarshal %T to int: %v", key, v, v)
	}
	if i < min || i > max {
		if max == noMax {
			return nil, fmt.Errorf("invalid %s: expected at least %d, got %d", key, min, i)
		}
		return nil, fmt.Errorf("invalid %s: expected %d to %d, got %d", key, min, max, i)
	}
	return &i, nil
}

// mqttSchema converts a schema object read from configs. The JSON round trip lets
// SchemaRef decide between $ref, multi format and JSON schema, as for every other schema.
func mqttSchema(v any) (*SchemaRef, error) {
	if _, ok := v.(map[string]any); !ok {
		return nil, fmt.Errorf("cannot unmarshal %T to schema: %v", v, v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	r := &SchemaRef{}
	if err = json.Unmarshal(b, r); err != nil {
		return nil, err
	}
	return r, nil
}

func constSchema(s string) *SchemaRef {
	var c any = s
	return &SchemaRef{Value: &schema.Schema{Const: &c}}
}

// responseTopicValue writes a schema that only holds a const string back as the plain string.
func responseTopicValue(r *SchemaRef) any {
	if s, ok := r.Value.(*schema.Schema); ok && s.Const != nil {
		if topic, ok := (*s.Const).(string); ok {
			return topic
		}
	}
	return r
}
