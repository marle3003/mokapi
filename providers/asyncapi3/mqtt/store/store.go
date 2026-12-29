package store

import (
	"errors"
	"fmt"
	"maps"
	engine "mokapi/engine/common"
	"mokapi/mqtt"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"mokapi/version"
	"net"
	"slices"
	"sync"
	"time"

	log "github.com/sirupsen/logrus"
)

type Store struct {
	RetryInterval time.Duration

	clients      map[string]*Client
	topics       map[string]*Topic
	startedQoS   bool
	m            sync.RWMutex
	close        chan bool
	eh           events.Handler
	cfg          *asyncapi3.Config
	monitor      *monitor.Mqtt
	eventEmitter engine.EventEmitter
	now          func() time.Time
}

func New(cfg *asyncapi3.Config, emitter engine.EventEmitter, eh events.Handler, m *monitor.Mqtt) *Store {
	s := &Store{
		RetryInterval: 10 * time.Second,
		topics:        make(map[string]*Topic),
		close:         make(chan bool, 1),
		cfg:           cfg,
		eh:            eh,
		monitor:       m,
		eventEmitter:  emitter,
		now:           time.Now,
	}

	s.Update(cfg)

	s.addSysTopic("$SYS/broker/version", "Mokapi "+version.BuildVersion)
	s.addSysTopic("$SYS/broker/uptime", time.Now().Format(time.RFC3339))

	return s
}

// Topics returns a snapshot of the topics, including the $SYS topics.
func (s *Store) Topics() []*Topic {
	s.m.RLock()
	defer s.m.RUnlock()
	return slices.Collect(maps.Values(s.topics))
}

// Update makes the topics follow the new config and keeps their retained
// messages. Topics are replaced, never changed, because Topic.cfg is read
// without holding s.m.
func (s *Store) Update(cfg *asyncapi3.Config) {
	s.m.Lock()
	defer s.m.Unlock()

	s.cfg = cfg

	topics := make(map[string]*Topic)
	for name, old := range s.topics {
		if old.cfg == nil {
			topics[name] = old
		}
	}

	for address, ch := range cfg.Channels {
		if ch == nil || ch.Value == nil {
			continue
		}
		if !ch.Value.IsChannelAvailable("mqtt") {
			continue
		}
		if len(ch.Value.Parameters) > 0 {
			continue
		}

		if ch.Value.Address != "" {
			address = ch.Value.Address
		}

		topics[address] = s.reconfiguredTopic(address, ch.Value)
	}

	for name, old := range s.topics {
		if _, ok := topics[name]; ok || old.cfg == nil {
			continue
		}
		if ch := parameterizedChannel(cfg, name); ch != nil {
			topics[name] = s.reconfiguredTopic(name, ch)
		}
	}

	s.topics = topics
}

// reconfiguredTopic returns a new topic for the channel that takes over the
// retained message of the current topic with that name. The caller must hold s.m.
func (s *Store) reconfiguredTopic(name string, ch *asyncapi3.Channel) *Topic {
	t := &Topic{Name: name, cfg: ch}
	if old, ok := s.topics[name]; ok {
		t.Retained = old.Retained
	}
	return t
}

func (s *Store) ServeMessage(rw mqtt.MessageWriter, req *mqtt.Message) {
	ctx := mqtt.ClientFromContext(req.Context)

	// A publish runs JavaScript handlers, which may publish themselves
	// (mqtt.publish) and so re-enter the store. It must not hold s.m.
	// The same applies to a disconnect, which publishes the client's will, and to a connect, which
	// closes the first connection of its client id and publishes its will.
	switch msg := req.Payload.(type) {
	case *mqtt.ConnectRequest:
		s.connect(rw, msg, ctx)
		return
	case *mqtt.PublishRequest:
		s.publish(rw, msg, req.Header.QoS, req.Header.Retain, ctx)
		return
	case *mqtt.DisconnectRequest:
		s.disconnect(msg, ctx)
		return
	case *mqtt.PublishResponse:
		s.acknowledge(rw, req.Header.Type, msg, ctx)
		return
	}

	s.m.Lock()
	defer s.m.Unlock()

	switch msg := req.Payload.(type) {
	case *mqtt.SubscribeRequest:
		s.subscribe(rw, msg, ctx)
	case *mqtt.UnsubscribeRequest:
		s.unsubscribe(rw, msg, ctx)
	case *mqtt.PingRequest:
		s.ping(rw, msg, ctx)
	}
}

// MaxPacketSize implements mqtt.PacketSizeLimiter: it is the maximumPacketSize of the server
// binding the client connected to, 0 means unlimited. It runs before every read of a connection.
func (s *Store) MaxPacketSize(ctx *mqtt.ClientContext) int {
	s.m.RLock()
	defer s.m.RUnlock()

	if _, server := s.serverOf(ctx); server != nil && server.Bindings != nil {
		if size := server.Bindings.Mqtt.MaximumPacketSize; size != nil {
			return *size
		}
	}
	return 0
}

// PacketTooLarge implements mqtt.PacketSizeLimiter: the server ends the connection, the request
// log shows why.
func (s *Store) PacketTooLarge(ctx *mqtt.ClientContext, size, limit int) {
	s.m.RLock()
	name, _ := s.serverOf(ctx)
	s.m.RUnlock()

	err := fmt.Errorf("packet size %d exceeds maximumPacketSize %d of server %s", size, limit, name)
	s.logRequest(&DisconnectRequest{Reason: mqtt.DisconnectPacketTooLarge, Error: err.Error()}, nil, ctx)
}

// ConnectionClosed implements mqtt.ConnectionObserver: the connection of a client has ended, whatever
// the cause. The will is published unless the client said goodbye before or Mokapi stops, a session
// that ends with its connection is deleted. The server calls it for every connection, also for one
// that never connected.
func (s *Store) ConnectionClosed(ctx *mqtt.ClientContext, reason error) {
	if ctx.ClientId == "" {
		return
	}

	s.m.Lock()
	will, ok := s.release(ctx)
	if ok && errors.Is(reason, mqtt.ErrKeepAliveTimeout) {
		s.logRequest(&DisconnectRequest{Reason: mqtt.DisconnectKeepAliveTimeout, Error: reason.Error()}, nil, ctx)
	}
	s.m.Unlock()

	// the clients of the other servers stay connected, but not if Mokapi stops
	if !errors.Is(reason, mqtt.ErrServerClosed) {
		s.publishWill(will, ctx.ClientId)
	}
}

// clientOf returns the client that the connection belongs to. It is nil, and the connection is closed,
// if there is none: the connection never connected, or it was taken over or its session ended in the
// meantime. A late packet of such a connection must not touch the session of the new one. The caller
// must hold s.m.
func (s *Store) clientOf(ctx *mqtt.ClientContext) *Client {
	client, ok := s.clients[ctx.ClientId]
	if !ok || client.connection() != ctx {
		log.Debugf("mqtt: closing connection %s, it is not (anymore) the connection of a client", ctx.Addr)
		ctx.Close()
		return nil
	}
	return client
}

// release ends the association of the client with the connection and returns its will, nil if
// there is none. A session that ends with its connection is deleted. It does nothing if the
// client isn't connected through ctx (anymore), so a DISCONNECT and the end of the connection
// can both call it. The caller must hold s.m.
func (s *Store) release(ctx *mqtt.ClientContext) (will *Message, ok bool) {
	client, found := s.clients[ctx.ClientId]
	if !found {
		return nil, false
	}
	// the version of the connection decides how the session ends, read before the client forgets it
	endsWithConnection := client.endsWithConnection()
	will, ok = client.release(ctx)
	if !ok {
		return nil, false
	}
	if endsWithConnection {
		delete(s.clients, ctx.ClientId)
	}
	return will, true
}

// publishWill publishes the will like a regular message, so it is validated, handled by scripts, logged
// and retained only if requested. The client is already gone, so a failure can only be logged. The caller
// must not hold s.m, a handler may publish itself. The returned channel is closed when the will is
// delivered to all clients, it is nil if there is nothing to wait for.
func (s *Store) publishWill(will *Message, clientId string) <-chan struct{} {
	if will == nil {
		return nil
	}
	_, delivered, err := s.publishWithDelivery(
		&mqtt.PublishRequest{Topic: will.Topic, Data: will.Data, Properties: will.Properties},
		PublishArgs{QoS: will.QoS, Retain: will.Retain, ClientId: clientId},
	)
	if err != nil {
		log.Errorf("mqtt: failed to publish will message of client '%s': %s", clientId, err)
	}
	return delivered
}

// serverOf returns the MQTT server (name and definition) the client connected to, or nil if
// there is no way to tell. The server is found by the port the client connected to. A container
// port mapping changes that port, so with exactly one MQTT server this one applies. The caller
// must hold s.m.
func (s *Store) serverOf(ctx *mqtt.ClientContext) (string, *asyncapi3.Server) {
	if s.cfg == nil || s.cfg.Servers == nil {
		return "", nil
	}

	var port string
	if ctx != nil {
		_, port, _ = net.SplitHostPort(ctx.ServerAddress)
	}
	var onlyName string
	var only *asyncapi3.Server
	count := 0
	for it := s.cfg.Servers.Iter(); it.Next(); {
		server := it.Value()
		if server == nil || server.Value == nil || server.Value.Protocol != "mqtt" {
			continue
		}
		if serverPort(server.Value.Host) == port {
			return it.Key(), server.Value
		}
		onlyName, only = it.Key(), server.Value
		count++
	}
	if count == 1 {
		return onlyName, only
	}
	return "", nil
}

// serverPort returns the port of a server host, 1883 if it has none.
func serverPort(host string) string {
	if _, port, err := net.SplitHostPort(host); err == nil {
		return port
	}
	return "1883"
}

func (s *Store) Close() {
	s.close <- true
}

func (s *Store) startQoS() {
	if s.startedQoS {
		return
	}

	ticker := time.NewTicker(s.RetryInterval)

	go func() {
		for {
			select {
			case <-s.close:
				ticker.Stop()
				return
			case <-ticker.C:
				for _, c := range s.Clients() {
					c.ResendInflight(s.RetryInterval)
				}
			}
		}
	}()

	s.startedQoS = true
}

func (s *Store) Clients() []*Client {
	s.m.RLock()
	defer s.m.RUnlock()

	return s.clientList()
}

// clientList returns a snapshot, the caller must hold s.m.
func (s *Store) clientList() []*Client {
	var result []*Client
	for _, c := range s.clients {
		result = append(result, c)
	}
	return result
}
