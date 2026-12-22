package websocket

import (
	engine "mokapi/engine/common"
)

func newEventChannel(ch *Channel, eventId string) *engine.WebsocketEventChannel {
	ec := &engine.WebsocketEventChannel{
		Key:    ch.Config().ResolveAddress(),
		Name:   ch.Name,
		Params: ch.params(),
		Conn:   answerChannel{ch: ch, eventId: eventId},
	}
	for _, c := range ch.connectedClients() {
		ec.Clients = append(ec.Clients, newEventClient(c, eventId))
	}
	return ec
}

func newEventClient(client *Client, eventId string) *engine.WebsocketEventClient {
	c := &engine.WebsocketEventClient{
		RemoteAddress: client.RemoteAddr,
		Headers:       map[string]any{},
		Query:         map[string]any{},
		Conn:          answerClient{client: client, eventId: eventId},
	}
	for k, v := range client.Query {
		c.Query[k] = v
	}
	for k, v := range client.Headers {
		c.Headers[k] = v
	}
	return c
}

// answerClient is the connection a handler gets for the event with the id. What the handler
// sends is logged as caused by that event.
type answerClient struct {
	client  *Client
	eventId string
}

func (a answerClient) Send(message any) error {
	return a.client.sendMessage(message, "", a.eventId)
}

// answerChannel is the channel a handler gets for the event with the id, see answerClient.
type answerChannel struct {
	ch      *Channel
	eventId string
}

func (a answerChannel) Broadcast(message any) error {
	return a.ch.BroadcastFromScript(message, "", a.eventId)
}
