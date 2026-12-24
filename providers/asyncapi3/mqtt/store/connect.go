package store

import (
	"crypto/rand"
	"encoding/hex"
	"mokapi/mqtt"

	log "github.com/sirupsen/logrus"
)

func (s *Store) connect(rw mqtt.MessageWriter, connect *mqtt.ConnectRequest, ctx *mqtt.ClientContext) {

	reqLog := &ConnectRequest{
		Version:      connect.Version,
		CleanSession: connect.CleanSession,
		KeepAlive:    connect.KeepAlive,
		Message:      nil,
		Username:     connect.Username,
		Password:     connect.Password,
	}
	if connect.Topic != "" {
		reqLog.Message = &PublishMessage{
			QoS:     connect.WillQoS,
			Retain:  connect.WillRetain,
			Topic:   connect.Topic,
			Message: string(connect.Message),
		}
	}

	clientId := connect.ClientId
	assigned := clientId == ""
	// MQTT 3.1.1 allows an empty client id only together with CleanSession=1 (spec 3.1.3.1).
	if assigned && (connect.Version == 5 || connect.CleanSession) {
		clientId = s.newClientId()
	}

	if ctx != nil {
		ctx.ClientId = clientId
	}

	if clientId == "" {
		err := rw.Write(&mqtt.Message{
			Header: &mqtt.Header{
				Type: mqtt.CONNACK,
			},
			Payload: &mqtt.ConnectResponse{
				ReasonCode: mqtt.ErrIdentifierRejected,
			},
		})
		if err != nil {
			log.Errorf("mqtt: failed to write connect response: %v", err)
		}
		s.logRequest(reqLog, ConnectResponse{
			ReasonCode: mqtt.ErrIdentifierRejected,
			Error:      "empty client identifier requires CleanSession=1",
		}, ctx)
		// the server must close the connection after a CONNACK with a non-zero return code
		// (MQTT 3.1.1 [MQTT-3.2.2-5]). ctx.ClientId is already empty, so no session is affected.
		if ctx != nil {
			ctx.Close()
		}
		return
	}

	serverName, server := s.serverOf(ctx)
	if rej := s.checkConnect(connect, serverName, server); rej != nil {
		s.rejectConnect(rw, reqLog, connect, ctx, rej)
		return
	}

	sessionPresent := false
	if connect.CleanSession {
		delete(s.clients, clientId)
	}
	c, ok := s.clients[clientId]
	if ok {
		sessionPresent = true
		c.attach(ctx, connect.KeepAlive)
		go c.ResendInflight(0)
	} else {
		if s.clients == nil {
			s.clients = map[string]*Client{}
		}
		c = &Client{
			Id:                    clientId,
			Clean:                 connect.CleanSession,
			SessionExpiryInterval: connect.Properties.SessionExpiryInterval(),
			state:                 ClientConnected,
			now:                   s.now,
		}
		c.attach(ctx, connect.KeepAlive)
		s.clients[clientId] = c
	}

	if connect.WillFlag {
		c.SetWill(&Message{
			Topic:  connect.Topic,
			Data:   connect.Message,
			QoS:    connect.WillQoS,
			Retain: connect.WillRetain,
		})
	}

	props := mqtt.Properties{
		mqtt.SessionExpiryInterval: c.SessionExpiryInterval,
	}
	if assigned {
		props[mqtt.AssignedClientIdentifier] = clientId
	}
	if server != nil && server.Bindings != nil {
		if size := server.Bindings.Mqtt.MaximumPacketSize; size != nil {
			props[mqtt.MaximumPacketSize] = int32(*size)
		}
	}
	err := rw.Write(&mqtt.Message{
		Header: &mqtt.Header{
			Type: mqtt.CONNACK,
		},
		Payload: &mqtt.ConnectResponse{
			SessionPresent: sessionPresent,
			ReasonCode:     mqtt.Success,
			Properties:     props,
		},
	})
	if err != nil {
		log.Errorf("mqtt: failed to write connect response: %v", err)
	}

	s.logRequest(reqLog, ConnectResponse{
		SessionPresent: sessionPresent,
		ReasonCode:     mqtt.Success,
	}, ctx)

	s.startQoS()
}

// newClientId returns a random client id that no known client uses.
func (s *Store) newClientId() string {
	for {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id := "mokapi-" + hex.EncodeToString(b)
		if _, exists := s.clients[id]; !exists {
			return id
		}
	}
}

// rejectConnect logs the rejection and tells the client. An MQTT 5 client gets the CONNACK
// with the reason and the text. MQTT 3.1.1 has no code for these reasons (a CONNACK with
// such a code is invalid), so it gets none. Both connections are closed: the server must close
// the connection after a CONNACK with a code of 0x80 or more (MQTT 5, 3.2.2.2). The write of the
// CONNACK is synchronous, so it reaches the client before the connection is closed.
// The caller holds s.m, Close doesn't wait.
func (s *Store) rejectConnect(rw mqtt.MessageWriter, reqLog *ConnectRequest, connect *mqtt.ConnectRequest, ctx *mqtt.ClientContext, rej *rejection[mqtt.Code]) {
	log.Infof("mqtt broker: connect of client '%s' rejected: %v", connect.ClientId, rej.Err)

	if connect.Version == 5 {
		err := rw.Write(&mqtt.Message{
			Header: &mqtt.Header{Type: mqtt.CONNACK},
			Payload: &mqtt.ConnectResponse{
				ReasonCode: rej.Reason,
				Properties: mqtt.Properties{mqtt.ReasonString: singleLine(rej.Err)},
			},
		})
		if err != nil {
			log.Errorf("mqtt: failed to write connect response: %v", err)
		}
	}

	// the request log carries the client id, so it is written before the id is dropped
	s.logRequest(reqLog, ConnectResponse{ReasonCode: rej.Reason, Error: singleLine(rej.Err)}, ctx)

	if ctx != nil {
		// the connection never became the client: nothing may act on the session of that id
		ctx.ClientId = ""
		ctx.Close()
	}
}
