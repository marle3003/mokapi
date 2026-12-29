package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"time"

	log "github.com/sirupsen/logrus"
)

// takeOverWaitLimit is how long a CONNECT waits for the will of the first connection to reach the
// subscribers. A subscriber that doesn't read must not block the new client for longer.
const takeOverWaitLimit = 2 * time.Second

// connect holds s.m except while it closes the first connection of the client id and while it
// publishes the will of that connection, a handler may publish itself.
//
// A second CONNECT with the same client id ends the first connection, in the order of the
// specification (MQTT 3.1.4): the first connection is closed, then the new client gets its CONNACK,
// then the will of the first one is published and the queued messages are sent. A retained "online" of
// the new client is therefore not overwritten by the retained "offline" of the first one, and nothing
// reaches the client before its CONNACK (MQTT 3.1.4 [MQTT-3.2.0-1]). Every publish is delivered on a
// goroutine of its own, so the CONNECT also waits until the will is delivered (at most
// takeOverWaitLimit). Only then the next packet of the client is read, and a connected subscriber gets
// the will before the next message of the new client.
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

	clientId, server, ok := s.admit(rw, reqLog, connect, ctx)
	if !ok {
		return
	}

	// Another CONNECT with the same id can attach while s.m is released, then the first connection is
	// the one of that CONNECT.
	var wills []*Message
	var c *Client
	var pending []*InflightMessage
	for c == nil {
		if first, will := s.endFirstConnection(clientId, ctx); first != nil {
			wills = append(wills, will)
			first.Disconnect(mqtt.DisconnectSessionTakenOver)
			continue
		}
		c, pending = s.attachSession(rw, reqLog, connect, ctx, clientId, server)
	}

	var delivered []<-chan struct{}
	for _, will := range wills {
		delivered = append(delivered, s.publishWill(will, clientId))
	}
	waitDelivered(delivered, takeOverWaitLimit)
	c.resume(pending)
}

// admit assigns the client id and checks the CONNECT, a rejected one is answered and closed. The
// returned server is the one the client connected to, nil if there is none.
func (s *Store) admit(rw mqtt.MessageWriter, reqLog *ConnectRequest, connect *mqtt.ConnectRequest, ctx *mqtt.ClientContext) (clientId string, server *asyncapi3.Server, ok bool) {
	s.m.Lock()
	defer s.m.Unlock()

	clientId = connect.ClientId
	assigned := clientId == ""
	// MQTT 3.1.1 allows an empty client id only together with CleanSession=1 (spec 3.1.3.1).
	if assigned && (connect.Version == 5 || connect.CleanSession) {
		clientId = s.newClientId()
	}

	if ctx != nil {
		ctx.ClientId = clientId
	}

	if clientId == "" {
		s.rejectEmptyClientId(rw, reqLog, ctx)
		return "", nil, false
	}

	serverName, server := s.serverOf(ctx)
	if rej := s.checkConnect(connect, serverName, server); rej != nil {
		s.rejectConnect(rw, reqLog, connect, ctx, rej)
		return "", nil, false
	}
	return clientId, server, true
}

// endFirstConnection ends the association of the client id with a connection of another CONNECT and
// returns that connection and its will, nil if there is none. The caller closes the connection, after s.m
// is released. It is logged, a client that shares its id by mistake otherwise doesn't see why it is
// disconnected all the time.
func (s *Store) endFirstConnection(clientId string, ctx *mqtt.ClientContext) (first *mqtt.ClientContext, will *Message) {
	s.m.Lock()
	defer s.m.Unlock()

	c, ok := s.clients[clientId]
	if !ok {
		return nil, nil
	}
	first = c.connection()
	if first == nil || first == ctx {
		return nil, nil
	}
	log.Infof("mqtt broker: client '%s' connected again, its first connection is closed", first.ClientId)
	s.logRequest(&DisconnectRequest{
		Reason: mqtt.DisconnectSessionTakenOver,
		Error:  fmt.Sprintf("session of client '%s' taken over by a new connection", first.ClientId),
	}, nil, first)
	will, _ = s.release(first)
	return first, will
}

// attachSession writes the CONNACK and binds the session of the client id to the connection. It
// returns nil if another CONNECT attached in the meantime, the caller starts again with its connection.
// The returned deliveries are sent by resume, nothing may reach the client before its CONNACK
// (MQTT 3.1.4 [MQTT-3.2.0-1]), until then the session queues them.
func (s *Store) attachSession(rw mqtt.MessageWriter, reqLog *ConnectRequest, connect *mqtt.ConnectRequest, ctx *mqtt.ClientContext, clientId string, server *asyncapi3.Server) (*Client, []*InflightMessage) {
	s.m.Lock()
	defer s.m.Unlock()

	if existing, ok := s.clients[clientId]; ok {
		if first := existing.connection(); first != nil && first != ctx {
			return nil, nil
		}
	}

	sessionPresent := false
	if connect.CleanSession {
		delete(s.clients, clientId)
	}
	c, ok := s.clients[clientId]
	if ok {
		sessionPresent = true
	} else {
		if s.clients == nil {
			s.clients = map[string]*Client{}
		}
		c = &Client{
			Id:                    clientId,
			Clean:                 connect.CleanSession,
			SessionExpiryInterval: connect.Properties.SessionExpiryInterval(),
			now:                   s.now,
		}
		s.clients[clientId] = c
	}
	c.SetWill(willOf(connect))

	props := mqtt.Properties{
		mqtt.SessionExpiryInterval: c.SessionExpiryInterval,
	}
	if connect.ClientId == "" {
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
	pending := c.attach(ctx)

	s.logRequest(reqLog, ConnectResponse{
		SessionPresent: sessionPresent,
		ReasonCode:     mqtt.Success,
	}, ctx)

	s.startQoS()
	return c, pending
}

// waitDelivered waits until all channels are closed, at most for the limit in total. A nil channel
// has nothing to wait for.
func waitDelivered(delivered []<-chan struct{}, limit time.Duration) {
	timeout := time.NewTimer(limit)
	defer timeout.Stop()
	for _, d := range delivered {
		if d == nil {
			continue
		}
		select {
		case <-d:
		case <-timeout.C:
			return
		}
	}
}

// rejectEmptyClientId answers a CONNECT without client id that isn't allowed one. The caller holds s.m.
func (s *Store) rejectEmptyClientId(rw mqtt.MessageWriter, reqLog *ConnectRequest, ctx *mqtt.ClientContext) {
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
}

// willOf returns the will of the connection, nil if the CONNECT has none.
func willOf(connect *mqtt.ConnectRequest) *Message {
	if !connect.WillFlag {
		return nil
	}
	return &Message{
		Topic:      connect.Topic,
		Data:       connect.Message,
		QoS:        connect.WillQoS,
		Retain:     connect.WillRetain,
		Properties: connect.WillProperties,
	}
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
