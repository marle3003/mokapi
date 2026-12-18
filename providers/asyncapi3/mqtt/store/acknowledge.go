package store

import (
	"mokapi/mqtt"

	log "github.com/sirupsen/logrus"
)

// acknowledge handles PUBACK, PUBREC, PUBREL and PUBCOMP of a client. Like a publish it
// holds s.m only to resolve the client, see ServeMessage.
func (s *Store) acknowledge(rw mqtt.MessageWriter, typ mqtt.Type, res *mqtt.PublishResponse, ctx *mqtt.ClientContext) {
	s.m.RLock()
	client, ok := s.clients[ctx.ClientId]
	s.m.RUnlock()
	if !ok {
		panic("unknown client")
	}
	client.Alive()

	switch typ {
	case mqtt.PUBACK:
		client.acknowledgeDelivery(res.MessageId)
	case mqtt.PUBREC:
		reason, ok := client.receiveDelivery(res)
		if ok {
			_ = rw.Write(acknowledgement(mqtt.PUBREL, res.MessageId, reason, nil))
		}
	case mqtt.PUBREL:
		reason := mqtt.PublishSuccess
		if !client.releaseReceived(res.MessageId) {
			reason = mqtt.PacketIdentifierNotFound
		}
		_ = rw.Write(acknowledgement(mqtt.PUBCOMP, res.MessageId, reason, nil))
	case mqtt.PUBCOMP:
		client.completeDelivery(res.MessageId)
	}
}

// acknowledgeDelivery handles the PUBACK of a QoS 1 delivery. An unknown packet identifier is
// ignored, the delivery is already acknowledged (MQTT 3.1.1 4.3.2). The reason code does not
// matter, an error ends the delivery too.
func (c *Client) acknowledgeDelivery(id uint16) {
	c.m.Lock()
	defer c.m.Unlock()

	entry := c.inflightEntry(id)
	if entry == nil || entry.QoS != 1 {
		log.Debugf("mqtt: client '%s' acknowledged unknown QoS 1 delivery %d", c.Id, id)
		return
	}
	c.removeInflight(id)
}

// receiveDelivery handles the PUBREC of a QoS 2 delivery. It returns the reason code of the
// PUBREL the client gets as answer, or false if there is none: an error reason code ends the
// delivery (MQTT 5 4.3.3). A PUBREC for an unknown delivery is answered too, the PUBREL
// tells the client that its PUBCOMP was lost or the delivery is gone (MQTT 3.1.1 [MQTT-4.3.3-2]).
func (c *Client) receiveDelivery(res *mqtt.PublishResponse) (mqtt.PublishReason, bool) {
	c.m.Lock()
	defer c.m.Unlock()

	entry := c.inflightEntry(res.MessageId)
	switch {
	case entry == nil:
		return mqtt.PacketIdentifierNotFound, true
	case entry.QoS != 2:
		log.Debugf("mqtt: client '%s' sent PUBREC for QoS 1 delivery %d", c.Id, res.MessageId)
		return 0, false
	case res.ReasonCode >= 0x80:
		c.removeInflight(res.MessageId)
		return 0, false
	}
	entry.State = awaitingComplete
	return mqtt.PublishSuccess, true
}

// completeDelivery handles the PUBCOMP that ends a QoS 2 delivery. An unknown packet identifier is
// ignored.
func (c *Client) completeDelivery(id uint16) {
	c.m.Lock()
	defer c.m.Unlock()

	entry := c.inflightEntry(id)
	if entry == nil || entry.State != awaitingComplete {
		log.Debugf("mqtt: client '%s' completed unknown QoS 2 delivery %d", c.Id, id)
		return
	}
	c.removeInflight(id)
}

// acknowledgement builds PUBACK, PUBREC, PUBREL or PUBCOMP. The reason string explains a
// rejection (MQTT 5 only, MQTT 3.1.1 has no room for it).
func acknowledgement(typ mqtt.Type, id uint16, reason mqtt.PublishReason, err error) *mqtt.Message {
	header := &mqtt.Header{Type: typ}
	if typ == mqtt.PUBREL {
		header.QoS = 1 // the fixed header flags of a PUBREL are 0010 (MQTT 3.1.1 3.6.1)
	}
	res := &mqtt.PublishResponse{MessageId: id, ReasonCode: reason}
	if err != nil {
		res.Properties = mqtt.Properties{mqtt.ReasonString: singleLine(err)}
	}
	return &mqtt.Message{Header: header, Payload: res}
}

// hasReceived reports whether a QoS 2 PUBLISH with the packet identifier was handled and its PUBREL
// is missing.
func (c *Client) hasReceived(id uint16) bool {
	c.m.Lock()
	defer c.m.Unlock()

	_, ok := c.receivedQoS2[id]
	return ok
}

func (c *Client) markReceived(id uint16) {
	c.m.Lock()
	defer c.m.Unlock()

	if c.receivedQoS2 == nil {
		c.receivedQoS2 = map[uint16]struct{}{}
	}
	c.receivedQoS2[id] = struct{}{}
}

// releaseReceived forgets the packet identifier and reports whether it was known.
func (c *Client) releaseReceived(id uint16) bool {
	c.m.Lock()
	defer c.m.Unlock()

	_, ok := c.receivedQoS2[id]
	delete(c.receivedQoS2, id)
	return ok
}
