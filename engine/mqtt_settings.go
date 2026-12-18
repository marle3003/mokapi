package engine

import (
	"fmt"
	"mokapi/engine/common"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
)

// mqttSettings are the QoS, the retain flag and the MQTT 5 properties of a script publish.
type mqttSettings struct {
	qos        byte
	retain     bool
	properties mqtt.PublishProperties
}

// resolveMqttSettings applies the precedence script argument > binding > built-in default.
// The operation binding is taken from the operation of the message (any operation of the
// channel if the message is unknown, then only the operation binding applies).
func resolveMqttSettings(ch *asyncapi3.Channel, msg *asyncapi3.Message, args *common.MqttPublishArgs) (mqttSettings, error) {
	var op asyncapi3.MqttOperationBindings
	if ch != nil {
		if o := ch.OperationFor(msg); o != nil && o.Bindings != nil {
			op = o.Bindings.Mqtt
		}
	}
	var mb asyncapi3.MqttMessageBindings
	if msg != nil && msg.Bindings != nil {
		mb = msg.Bindings.Mqtt
	}

	s := mqttSettings{}
	switch {
	case args.QoS.IsSet:
		s.qos = args.QoS.Value
	case op.Qos != nil:
		s.qos = byte(*op.Qos)
	}
	switch {
	case args.Retain.IsSet:
		s.retain = args.Retain.Value
	case op.Retain != nil:
		s.retain = *op.Retain
	}

	p := &s.properties
	switch {
	case args.MessageExpiryInterval.IsSet:
		p.MessageExpiryInterval = &args.MessageExpiryInterval.Value
	case op.MessageExpiryInterval != nil:
		interval := uint32(*op.MessageExpiryInterval)
		p.MessageExpiryInterval = &interval
	}

	if mb.PayloadFormatIndicator != nil {
		indicator := byte(*mb.PayloadFormatIndicator)
		p.PayloadFormatIndicator = &indicator
	}

	p.ContentType = firstNotEmpty(args.ContentType, mb.ContentType, contentTypeOf(msg))

	var err error
	if p.ResponseTopic, err = stringOrGenerated(args.ResponseTopic, mb.ResponseTopic); err != nil {
		return s, fmt.Errorf("unable to generate mqtt responseTopic: %v", err)
	}
	correlationData, err := stringOrGenerated(args.CorrelationData, mb.CorrelationData)
	if err != nil {
		return s, fmt.Errorf("unable to generate mqtt correlationData: %v", err)
	}
	if correlationData != "" {
		p.CorrelationData = []byte(correlationData)
	}
	return s, nil
}

func contentTypeOf(msg *asyncapi3.Message) string {
	if msg == nil {
		return ""
	}
	return msg.ContentType
}

func firstNotEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// stringOrGenerated returns the script argument if given, otherwise a value generated from the
// schema of the binding (empty if the binding has none).
func stringOrGenerated(arg string, schema *asyncapi3.SchemaRef) (string, error) {
	if arg != "" || schema == nil {
		return arg, nil
	}
	v, err := createValue(schema)
	if err != nil {
		return "", err
	}
	switch s := v.(type) {
	case nil:
		return "", nil
	case string:
		return s, nil
	default:
		return fmt.Sprint(s), nil
	}
}
