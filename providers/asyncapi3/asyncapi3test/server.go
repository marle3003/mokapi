package asyncapi3test

import "mokapi/providers/asyncapi3"

type ServerOptions func(s *asyncapi3.Server)

func WithServerDescription(description string) ServerOptions {
	return func(s *asyncapi3.Server) {
		s.Description = description
	}
}

func WithServerTags(tags ...asyncapi3.Tag) ServerOptions {
	return func(s *asyncapi3.Server) {
		for _, tag := range tags {
			s.Tags = append(s.Tags, &asyncapi3.TagRef{Value: &tag})
		}
	}
}

func WithKafkaServerBinding(k asyncapi3.BrokerBindings) ServerOptions {
	return func(s *asyncapi3.Server) {
		if s.Bindings == nil {
			s.Bindings = &asyncapi3.ServerBindings{}
		}
		s.Bindings.Kafka = k
	}
}

func WithMqttServerBinding(b asyncapi3.MqttServerBindings) ServerOptions {
	return func(s *asyncapi3.Server) {
		if s.Bindings == nil {
			s.Bindings = &asyncapi3.ServerBindings{}
		}
		s.Bindings.Mqtt = b
	}
}
