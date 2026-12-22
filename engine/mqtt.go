package engine

import (
	"errors"
	"fmt"
	"mokapi/engine/common"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime"
	"time"

	log "github.com/sirupsen/logrus"
)

type MqttClient struct {
	app *runtime.App
}

func NewMqttClient(app *runtime.App) *MqttClient {
	return &MqttClient{
		app: app,
	}
}

func (c *MqttClient) Publish(args *common.MqttPublishArgs) (*common.MqttPublishResult, error) {
	m, api, t, err := c.tryGet(args.Cluster, args.Topic, args.Retry)
	if err != nil {
		return nil, err
	}

	ch := t.Config()
	msg, err := mqttMessage(t, args)
	if err != nil {
		return nil, err
	}

	payload, err := mqttPayload(ch, msg, args)
	if err != nil {
		return nil, err
	}

	settings, err := resolveMqttSettings(ch, msg, args)
	if err != nil {
		return nil, err
	}

	pa := store.PublishArgs{
		// value is raw and written as is (an empty value is the MQTT tombstone), data is validated
		SkipValidation: args.Value != nil,
		QoS:            settings.qos,
		Retain:         settings.retain,
		ClientId:       args.ClientId,
		ScriptFile:     args.ScriptFile,
		CausedBy:       args.CausedBy,
	}

	req := &mqtt.PublishRequest{
		Topic:      t.Name,
		Data:       payload,
		Properties: settings.properties,
	}

	_, err = m.Publish(req, pa)

	if err != nil {
		return nil, err
	}
	return &common.MqttPublishResult{
		Api:   api,
		Topic: t.Name,
		Value: string(payload),
	}, nil
}

// mqttMessage returns the message the publish is about, nil if there is none (a topic without
// channel, e.g. $SYS). A messageId selects that message, otherwise the message is chosen by the
// data or, for a generated payload, randomly. A raw value says nothing about its message, so
// it is only known if the channel has exactly one.
func mqttMessage(t *store.Topic, args *common.MqttPublishArgs) (*asyncapi3.Message, error) {
	ch := t.Config()
	if ch == nil {
		if args.MessageId != "" {
			return nil, fmt.Errorf("message '%v' not found in channel '%v'", args.MessageId, t.Name)
		}
		return nil, nil
	}

	return selectMessage(ch, args.MessageId, func() (*asyncapi3.Message, error) {
		switch {
		case args.Data.IsSet:
			return ch.GetMessageByPayload(args.Data.Value)
		case args.Value != nil:
			return onlyMessage(ch), nil
		}
		return anyMessage(ch), nil
	})
}

// mqttPayload returns the value as given, the encoded data, or a payload generated from the message.
func mqttPayload(ch *asyncapi3.Channel, msg *asyncapi3.Message, args *common.MqttPublishArgs) ([]byte, error) {
	if ch == nil {
		return args.Value, nil
	}

	switch {
	case args.Value != nil:
		return args.Value, nil
	case args.Data.IsSet:
		return encodePayload(msg, args.Data.Value)
	}

	if payloadSchema(msg) == nil {
		return nil, nil
	}
	value, err := generatePayload(msg)
	if err != nil {
		return nil, fmt.Errorf("unable to generate mqtt payload: %v", err)
	}
	return encodePayload(msg, value)
}

func (c *MqttClient) tryGet(cluster string, topic string, retry common.RetryArgs) (m *runtime.MqttInfo, api string, t *store.Topic, err error) {
	count := 0
	backoff := retry.InitialRetryTime
	for {
		m, api, t, err = c.get(cluster, topic)
		ambiguous := &ambiguousError{}
		if err == nil || errors.As(err, &ambiguous) {
			return
		}
		count++
		if count >= retry.Retries || backoff > retry.MaxRetryTime {
			return
		}
		log.Debugf("mqtt topic '%v' not found. Retry in %v", topic, backoff)
		time.Sleep(backoff)
		backoff *= time.Duration(retry.Factor)
	}
}

// get returns the cluster, its name and the topic. The name is taken from the same config
// snapshot that was used to find the topic, so a config removed in the meantime is "not found".
func (c *MqttClient) get(cluster string, topic string) (m *runtime.MqttInfo, api string, t *store.Topic, err error) {
	if len(cluster) == 0 {
		if len(topic) == 0 {
			clusters := c.app.Mqtt.List()
			if len(clusters) > 1 {
				err = newAmbiguousError("ambiguous cluster: specify the cluster")
				return
			}
			if len(clusters) == 1 {
				topics := clusters[0].Topics()
				if len(topics) > 1 {
					err = newAmbiguousError("ambiguous topic %v. Specify the cluster", topic)
					return
				}
				if snapshot := clusters[0].Config(); snapshot != nil && len(topics) == 1 {
					return clusters[0], snapshot.Info.Name, topics[0], nil
				}
			}
		} else {
			var topics []*store.Topic
			for _, v := range c.app.Mqtt.List() {
				snapshot := v.Config()
				if snapshot == nil {
					continue
				}
				if found, ok := v.Topic(topic); ok {
					m = v
					api = snapshot.Info.Name
					topics = append(topics, found)
				}
			}
			if len(topics) > 1 {
				err = newAmbiguousError("ambiguous topic %v. Specify the cluster", topic)
				return
			} else if len(topics) == 1 {
				t = topics[0]
			}
		}
	} else {
		m = c.app.Mqtt.Get(cluster)
		if m == nil {
			return nil, "", nil, fmt.Errorf("mqtt API '%v' not found", cluster)
		}
		snapshot := m.Config()
		if snapshot == nil {
			return nil, "", nil, fmt.Errorf("mqtt API '%v' not found", cluster)
		}
		api = snapshot.Info.Name
		t, _ = m.Topic(topic)
	}

	if t == nil {
		return nil, "", nil, fmt.Errorf("mqtt topic '%v' not found", topic)
	}

	return
}
