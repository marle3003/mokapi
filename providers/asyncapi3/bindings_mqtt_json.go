package asyncapi3

import "encoding/json"

func (b MqttServerBindings) MarshalJSON() ([]byte, error)    { return json.Marshal(b.marshal()) }
func (b MqttChannelBindings) MarshalJSON() ([]byte, error)   { return json.Marshal(b.marshal()) }
func (b MqttOperationBindings) MarshalJSON() ([]byte, error) { return json.Marshal(b.marshal()) }
func (b MqttMessageBindings) MarshalJSON() ([]byte, error)   { return json.Marshal(b.marshal()) }

func (b *MqttServerBindings) UnmarshalJSON(data []byte) error {
	return unmarshalMqttJSON(data, &b.configs, b.unmarshal)
}

func (b *MqttChannelBindings) UnmarshalJSON(data []byte) error {
	return unmarshalMqttJSON(data, &b.configs, b.unmarshal)
}

func (b *MqttOperationBindings) UnmarshalJSON(data []byte) error {
	return unmarshalMqttJSON(data, &b.configs, b.unmarshal)
}

func (b *MqttMessageBindings) UnmarshalJSON(data []byte) error {
	return unmarshalMqttJSON(data, &b.configs, b.unmarshal)
}

func unmarshalMqttJSON(data []byte, configs *map[string]any, unmarshal func() error) error {
	if err := json.Unmarshal(data, configs); err != nil {
		return err
	}
	return unmarshal()
}
