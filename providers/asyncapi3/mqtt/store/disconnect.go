package store

import (
	"mokapi/mqtt"
)

// disconnect holds s.m only to end the association with the connection and to log the request. The
// will is published afterwards without the lock, see ServeMessage. Only a DISCONNECT with the reason
// 0x00 discards it (MQTT 5 3.1.2.5), the one of MQTT 3.1.1 has no reason and reads as 0x00.
func (s *Store) disconnect(disconnect *mqtt.DisconnectRequest, ctx *mqtt.ClientContext) {
	s.m.Lock()
	will, ok := s.release(ctx)
	if ok {
		s.logRequest(&DisconnectRequest{Reason: disconnect.Reason}, nil, ctx)
	}
	s.m.Unlock()

	if disconnect.Reason != mqtt.DisconnectNormal {
		s.publishWill(will, ctx.ClientId)
	}
}
