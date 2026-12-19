package js_test

import (
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/jstest"
	"testing"

	r "github.com/stretchr/testify/require"
)

func TestScript_Mqtt_Publish(t *testing.T) {
	host := &enginetest.Host{
		MqttClientTest: &enginetest.MqttClient{
			PublishFunc: func(args *common.MqttPublishArgs) (*common.MqttPublishResult, error) {
				return &common.MqttPublishResult{Api: "Broker", Topic: "Topic", Value: "foo"}, nil
			},
		},
	}

	s, err := jstest.New(jstest.WithSource(
		`import { publish } from 'mokapi/mqtt'
			 export default function() {
			 	const res = publish()
			 	return { api: res.api, topic: res.topic, value: res.value, cluster: res.cluster }
			 }`),
		js.WithHost(host))
	r.NoError(t, err)
	v, err := s.RunDefault()
	r.NoError(t, err)
	r.Equal(t, map[string]any{
		"api":     "Broker",
		"topic":   "Topic",
		"value":   "foo",
		"cluster": nil,
	}, v.Export())
}

func TestScript_Mqtt_Publish_Options(t *testing.T) {
	var published *common.MqttPublishArgs
	host := &enginetest.Host{
		MqttClientTest: &enginetest.MqttClient{
			PublishFunc: func(args *common.MqttPublishArgs) (*common.MqttPublishResult, error) {
				published = args
				return &common.MqttPublishResult{}, nil
			},
		},
	}

	run := func(t *testing.T, options string) error {
		published = nil
		s, err := jstest.New(jstest.WithSource(
			`import { publish } from 'mokapi/mqtt'
			 export default function() { publish(`+options+`) }`),
			js.WithHost(host))
		r.NoError(t, err)
		_, err = s.RunDefault()
		return err
	}

	t.Run("options are passed to the client", func(t *testing.T) {
		r.NoError(t, run(t, `{ qos: 1, retain: false, messageExpiryInterval: 10, contentType: 'text/plain', responseTopic: 'r', correlationData: 'c' }`))
		r.Equal(t, common.Optional[byte]{IsSet: true, Value: 1}, published.QoS)
		r.Equal(t, common.Optional[bool]{IsSet: true, Value: false}, published.Retain)
		r.Equal(t, common.Optional[uint32]{IsSet: true, Value: 10}, published.MessageExpiryInterval)
		r.Equal(t, "text/plain", published.ContentType)
		r.Equal(t, "r", published.ResponseTopic)
		r.Equal(t, "c", published.CorrelationData)
	})

	t.Run("invalid qos throws a JavaScript error", func(t *testing.T) {
		err := run(t, `{ qos: 3 }`)
		r.ErrorContains(t, err, "invalid qos: expected 0, 1 or 2")
		r.Nil(t, published)
	})
}
