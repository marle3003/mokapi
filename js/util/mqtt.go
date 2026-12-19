package util

import (
	"fmt"
	"math"
	"mokapi/engine/common"

	"github.com/dop251/goja"
)

// SetMqttPublishOption maps the publish option name that mqtt.publish and app.mqtt share: QoS,
// message expiry interval and the MQTT 5 properties. Other names are ignored. An option that is
// undefined or null is not set, so the binding of the specification applies.
func SetMqttPublishOption(args *common.MqttPublishArgs, name string, v goja.Value) error {
	if goja.IsUndefined(v) || goja.IsNull(v) {
		return nil
	}

	switch name {
	case "qos":
		n, ok := integerOption(v)
		if !ok || n < 0 || n > 2 {
			return fmt.Errorf("invalid qos: expected 0, 1 or 2")
		}
		args.QoS = common.Optional[byte]{Value: byte(n), IsSet: true}
	case "messageExpiryInterval":
		n, ok := integerOption(v)
		if !ok || n < 0 || n > math.MaxUint32 {
			return fmt.Errorf("invalid messageExpiryInterval: expected an integer of seconds from 0 to %d", uint32(math.MaxUint32))
		}
		args.MessageExpiryInterval = common.Optional[uint32]{Value: uint32(n), IsSet: true}
	case "contentType":
		args.ContentType = v.String()
	case "responseTopic":
		args.ResponseTopic = v.String()
	case "correlationData":
		args.CorrelationData = v.String()
	}
	return nil
}

func integerOption(v goja.Value) (int64, bool) {
	switch n := v.Export().(type) {
	case int64:
		return n, true
	case float64:
		return int64(n), n == math.Trunc(n) && !math.IsInf(n, 0)
	}
	return 0, false
}
