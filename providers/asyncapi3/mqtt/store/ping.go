package store

import (
	"mokapi/mqtt"
)

func (s *Store) ping(rw mqtt.MessageWriter, ping *mqtt.PingRequest, ctx *mqtt.ClientContext) {
	if s.clientOf(ctx) == nil {
		return
	}

	_ = rw.Write(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.PINGRESP,
		},
		Payload: &mqtt.PingResponse{},
	})
}
