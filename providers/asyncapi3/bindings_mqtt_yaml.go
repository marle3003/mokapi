package asyncapi3

import "gopkg.in/yaml.v3"

// Value receivers: yaml.v3 does not call a pointer receiver on a field it can not address.
func (b MqttOperationBindings) MarshalYAML() (any, error) { return b.marshal(), nil }
func (b MqttMessageBindings) MarshalYAML() (any, error)   { return b.marshal(), nil }

func (b *MqttServerBindings) UnmarshalYAML(value *yaml.Node) error {
	return unmarshalMqttYAML(value, &b.configs, b.unmarshal)
}

func (b *MqttChannelBindings) UnmarshalYAML(value *yaml.Node) error {
	return unmarshalMqttYAML(value, &b.configs, b.unmarshal)
}

func (b *MqttOperationBindings) UnmarshalYAML(value *yaml.Node) error {
	return unmarshalMqttYAML(value, &b.configs, b.unmarshal)
}

func (b *MqttMessageBindings) UnmarshalYAML(value *yaml.Node) error {
	return unmarshalMqttYAML(value, &b.configs, b.unmarshal)
}

func unmarshalMqttYAML(value *yaml.Node, configs *map[string]any, unmarshal func() error) error {
	*configs = make(map[string]any)
	if err := value.Decode(*configs); err != nil {
		return err
	}
	return unmarshal()
}
