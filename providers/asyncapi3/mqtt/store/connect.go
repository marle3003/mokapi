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
		}, ctx)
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
			SessionExpiryInterval: connect.Properties.SessionExpiryInterval(),
			state:                 ClientConnected,
			now:                   s.now,
		}
		c.attach(ctx, connect.KeepAlive)
		s.clients[clientId] = c
	}

	if connect.Topic != "" {
		if _, ok := s.topic(connect.Topic); ok {

			if connect.WillFlag {
				c.SetWill(&Message{
					Topic:  connect.Topic,
					Data:   connect.Message,
					QoS:    connect.WillQoS,
					Retain: connect.WillRetain,
				})
			}
		} else {
			log.Infof("mqtt broker: invalid topic %v", connect.Topic)
			err := rw.Write(&mqtt.Message{
				Header: &mqtt.Header{
					Type: mqtt.CONNACK,
				},
				Payload: &mqtt.ConnectResponse{
					SessionPresent: sessionPresent,
					ReasonCode:     mqtt.ErrTopicNameInvalid,
				},
			})
			if err != nil {
				log.Errorf("mqtt: failed to write connect response: %v", err)
			}
			s.logRequest(reqLog, ConnectResponse{
				ReasonCode: mqtt.ErrTopicNameInvalid,
			}, ctx)
			return
		}
	}

	props := mqtt.Properties{
		mqtt.SessionExpiryInterval: c.SessionExpiryInterval,
	}
	if assigned {
		props[mqtt.AssignedClientIdentifier] = clientId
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
