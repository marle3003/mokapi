package engine_test

import (
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/smtp"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestEmit_HandlerGetsTheIdOfTheEvent verifies that every protocol hands the id of the event
// to its handlers, so that what a handler starts can point back to the event.
func TestEmit_HandlerGetsTheIdOfTheEvent(t *testing.T) {
	// run registers a handler, emits an event with the id and returns the id the handler got
	type emitter struct {
		name string
		run  func(eventId string) (handlerId string)
	}
	capture := func(called *string) common.EventHandlerFunc {
		return func(ctx *common.EventContext) (bool, error) {
			*called = ctx.EventId
			return true, nil
		}
	}
	emitters := []emitter{
		{"http", func(id string) string {
			var got string
			d := &engine.HttpEventDispatcher{}
			d.Register("s", &engine.HttpEventHandler{Execute: capture(&got)})
			d.EmitHttp(id, &common.HttpEventRequest{}, &common.HttpEventResponse{})
			return got
		}},
		{"kafka", func(id string) string {
			var got string
			d := &engine.KafkaEventDispatcher{}
			d.Register("s", &engine.KafkaEventHandler{Execute: capture(&got)})
			d.EmitKafka(id, &common.KafkaEventRecord{})
			return got
		}},
		{"mqtt", func(id string) string {
			var got string
			d := &engine.MqttEventDispatcher{}
			d.Register("s", &engine.MqttEventHandler{Execute: capture(&got)})
			d.EmitMqtt(id, &common.MqttMessageEvent{})
			return got
		}},
		{"websocket connect", func(id string) string {
			var got string
			d := &engine.WebsocketEventDispatcher{}
			d.Register("s", &engine.WebsocketEventHandler{Execute: capture(&got)})
			d.EmitWebsocketConnect(id, &common.WebsocketConnectEvent{})
			return got
		}},
		{"websocket message", func(id string) string {
			var got string
			d := &engine.WebsocketEventDispatcher{}
			d.Register("s", &engine.WebsocketEventHandler{Execute: capture(&got)})
			d.EmitWebsocketMessage(id, &common.WebsocketMessageEvent{})
			return got
		}},
		{"websocket close", func(id string) string {
			var got string
			d := &engine.WebsocketEventDispatcher{}
			d.Register("s", &engine.WebsocketEventHandler{Execute: capture(&got)})
			d.EmitWebsocketClose(id, &common.WebsocketCloseEvent{})
			return got
		}},
		{"smtp", func(id string) string {
			var got string
			d := &engine.MailEventDispatcher{}
			d.Register("s", &engine.MailEventHandler{Execute: capture(&got)})
			d.EmitSmtp(id, &common.MailEvent{Message: &smtp.Message{}})
			return got
		}},
		{"ldap", func(id string) string {
			var got string
			d := &engine.LdapEventDispatcher{}
			d.Register("s", &engine.LdapEventHandler{
				Filter:  common.LdapFilter{Operation: common.LdapSearch},
				Execute: capture(&got),
			})
			d.EmitLdap(id, &common.LdapEvent{Operation: common.LdapSearch})
			return got
		}},
	}

	for _, e := range emitters {
		t.Run(e.name, func(t *testing.T) {
			require.Equal(t, "event-1", e.run("event-1"))
		})
		t.Run(e.name+" without id", func(t *testing.T) {
			require.Equal(t, "", e.run(""))
		})
	}
}
