package store

import (
	"mokapi/mqtt"
	"strings"
)

// retainedDelivery is a retained message and the new subscription it is sent for.
type retainedDelivery struct {
	msg *Message
	sub Subscription
}

func (s *Store) subscribe(rw mqtt.MessageWriter, subscribe *mqtt.SubscribeRequest, ctx *mqtt.ClientContext) {
	client, ok := s.clients[ctx.ClientId]
	if !ok {
		panic("client not found")
	}

	res := &mqtt.SubscribeResponse{
		MessageId: subscribe.MessageId,
	}

	var deliveries []retainedDelivery
	for _, topic := range subscribe.Topics {
		sub := client.Subscribe(topic.Name, topic.QoS)
		res.ReasonCodes = append(res.ReasonCodes, mqtt.SubscriptionReason(topic.QoS))

		for _, msg := range s.getRetainedMessages(topic.Name) {
			deliveries = append(deliveries, retainedDelivery{msg: msg, sub: sub})
		}
	}

	rw.Write(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.SUBACK,
		},
		Payload: res,
	})

	// The SUBACK has to reach the client first: clients expect it as the answer to their
	// SUBSCRIBE. The goroutine keeps deliver away from s.m, which the caller holds.
	go func() {
		for _, d := range deliveries {
			client.publishRetained(d.msg, d.sub)
		}
	}()

	reqLog := &SubscribeRequest{
		MessageId: subscribe.MessageId,
	}
	for _, topic := range subscribe.Topics {
		reqLog.Topics = append(reqLog.Topics, SubscribeTopic{
			Name: topic.Name,
			QoS:  topic.QoS,
		})
	}
	resLog := &SubscribeResponse{ReasonCodes: res.ReasonCodes}

	s.logRequest(reqLog, resLog, ctx)
}

func (s *Store) unsubscribe(rw mqtt.MessageWriter, req *mqtt.UnsubscribeRequest, ctx *mqtt.ClientContext) {
	client, ok := s.clients[ctx.ClientId]
	if !ok {
		panic("client not found")
	}

	res := &mqtt.UnsubscribeResponse{
		MessageId: req.MessageId,
	}

	for _, topic := range req.Topics {
		if client.Unsubscribe(topic) {
			res.ReasonCodes = append(res.ReasonCodes, mqtt.UnsubscribeSuccess)
		} else {
			res.ReasonCodes = append(res.ReasonCodes, mqtt.NoSubscriptionExisted)
		}
	}

	rw.Write(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.UNSUBACK,
		},
		Payload: res,
	})
}

// getRetainedMessages returns the retained messages for the filter and removes
// the expired ones from their topic. The caller must hold s.m for writing.
func (s *Store) getRetainedMessages(name string) []*Message {
	var retained []*Message
	now := s.now()
	for _, topic := range s.topics {
		if topic.Retained == nil || !topicMatches(name, topic.Name) {
			continue
		}
		if _, ok := topic.Retained.propertiesAt(now); !ok {
			topic.Retained = nil
			continue
		}

		retained = append(retained, topic.Retained)
	}
	return retained
}

func topicMatches(filter string, topic string) bool {
	// special case for system topics
	if len(topic) > 0 && topic[0] == '$' {
		if len(filter) > 0 && filter[0] != '$' {
			return false
		}
	}

	fLevels := strings.Split(filter, "/")
	tLevels := strings.Split(topic, "/")

	for i := 0; i < len(fLevels); i++ {
		f := fLevels[i]

		// multi level matches all
		if f == "#" {
			return true
		}

		if i >= len(tLevels) {
			return false
		}

		// single level wildcard or exact match
		if f == "+" || f == tLevels[i] {
			continue
		}

		return false
	}

	return len(fLevels) == len(tLevels)
}
