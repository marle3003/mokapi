package common

type MqttFilter struct {
	Api   string
	Topic string
}

// MqttMessageEvent is the message passed to on('mqtt') handlers. Unset
// properties are an empty string, MessageExpiryInterval is nil if not set.
// QoS is read-only, a handler cannot change how the message was sent.
type MqttMessageEvent struct {
	Api    string
	Topic  string
	QoS    byte `json:"qos"`
	Retain bool
	Value  string

	ContentType     string
	ResponseTopic   string
	CorrelationData string
	// MessageExpiryInterval is the original value in seconds, not the remaining time.
	MessageExpiryInterval *uint32
}
