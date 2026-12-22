package store

import (
	"fmt"
	"mokapi/engine/common"
	"mokapi/kafka"
	"mokapi/kafka/apiVersion"
	"mokapi/kafka/createTopics"
	"mokapi/kafka/fetch"
	"mokapi/kafka/findCoordinator"
	"mokapi/kafka/heartbeat"
	"mokapi/kafka/initProducerId"
	"mokapi/kafka/joinGroup"
	"mokapi/kafka/listgroup"
	"mokapi/kafka/metaData"
	"mokapi/kafka/offset"
	"mokapi/kafka/offsetCommit"
	"mokapi/kafka/offsetFetch"
	"mokapi/kafka/produce"
	"mokapi/kafka/syncGroup"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"net"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
)

type Store struct {
	brokers      []*Broker
	topics       map[string]*Topic
	groups       map[string]*Group
	eventEmitter common.KafkaEventEmitter
	eh           events.Handler
	monitor      *monitor.Kafka
	clients      map[string]*kafka.ClientContext
	// config is replaced as a whole by Update and read lock-free through cfg().
	config atomic.Pointer[asyncapi3.Config]

	nextPID int64
	// guards producers; a leaf lock, never held while taking another lock.
	producersM sync.RWMutex
	producers  map[int64]*ProducerState
	// guards topics, brokers, groups and clients; first in the lock order Store.m, Topic.m, Partition.m.
	// Methods ending in Locked expect the caller to hold it.
	m sync.RWMutex
}

type ProducerState struct {
	ProducerId    int64
	ProducerEpoch int16
}

func NewEmpty(eventEmitter common.KafkaEventEmitter, eh events.Handler, monitor *monitor.Kafka) *Store {
	return &Store{
		topics:       make(map[string]*Topic),
		brokers:      []*Broker{},
		groups:       make(map[string]*Group),
		eventEmitter: eventEmitter,
		eh:           eh,
		monitor:      monitor,
		producers:    make(map[int64]*ProducerState),
		clients:      make(map[string]*kafka.ClientContext),
	}
}

func New(config *asyncapi3.Config, eventEmitter common.KafkaEventEmitter, eh events.Handler, monitor *monitor.Kafka) *Store {
	s := NewEmpty(eventEmitter, eh, monitor)
	s.Update(config)
	return s
}

func (s *Store) Close() {
	for _, g := range s.Groups() {
		g.balancer.Stop()
	}
	for _, b := range s.Brokers() {
		b.stopCleaner()
	}
}

func (s *Store) Topic(name string) *Topic {
	if s == nil {
		return nil
	}

	s.m.RLock()
	defer s.m.RUnlock()

	if s.topics == nil {
		return nil
	}

	if t, ok := s.topics[name]; ok {
		return t
	}

	return nil
}

// cfg returns the current config, which Update replaces as a whole.
func (s *Store) cfg() *asyncapi3.Config {
	return s.config.Load()
}

func (s *Store) NewTopic(name string, b *Broker) (*Topic, error) {
	var errs []error
	for _, ref := range s.cfg().Channels {
		if ref.Value == nil {
			continue
		}
		ch := ref.Value
		if len(ch.Parameters) == 0 {
			continue
		}
		if err := ch.IsNameValid(name); err != nil {
			errs = append(errs, err)
			continue
		}
		if !ch.IsChannelAvailable("kafka") {
			errs = append(errs, fmt.Errorf("channel '%s' is not available for Kafka protocol", ch.Name))
			continue
		}
		if b != nil {
			if !isChannelAvailable(ch, b) {
				errs = append(errs, fmt.Errorf("channel '%s' is not available on server '%s'", ch.Name, b.Name))
			}
		}

		return s.addTopic(name, ch, s.getOperations(ch))
	}

	switch len(errs) {
	case 0:
		return nil, fmt.Errorf("topic '%s' does not match any channel available on server '%s'", name, b.Name)
	case 1:
		return nil, errs[0]
	default:
		list := slices.Collect(func(yield func(string) bool) {
			for _, err := range errs {
				yield(fmt.Sprintf("- %s", err.Error()))
			}
		})
		slices.SortStableFunc(list, func(s1 string, s2 string) int {
			return strings.Compare(s1, s2)
		})
		return nil, fmt.Errorf("topic '%s' does not match any channel available on server '%s':\n%s", name, b.Name, strings.Join(list, "\n"))
	}

}

func (s *Store) Topics() []*Topic {
	s.m.RLock()
	defer s.m.RUnlock()

	topics := make([]*Topic, 0, len(s.topics))
	for _, t := range s.topics {
		topics = append(topics, t)
	}
	return topics
}

func (s *Store) Brokers() []*Broker {
	s.m.RLock()
	defer s.m.RUnlock()

	brokers := make([]*Broker, 0, len(s.brokers))
	for _, b := range s.brokers {
		brokers = append(brokers, b)
	}
	return brokers
}

func (s *Store) Groups() []*Group {
	s.m.RLock()
	defer s.m.RUnlock()

	groups := make([]*Group, 0, len(s.groups))
	for _, g := range s.groups {
		groups = append(groups, g)
	}
	return groups
}

func (s *Store) Group(name string) (*Group, bool) {
	s.m.Lock()
	defer s.m.Unlock()

	g, ok := s.groups[name]
	return g, ok
}

func (s *Store) GetOrCreateGroup(name string, broker *Broker) *Group {
	s.m.Lock()
	defer s.m.Unlock()

	if g, ok := s.groups[name]; ok {
		return g
	}

	g := s.newGroup(name, broker)
	s.groups[name] = g
	return g
}

func (s *Store) Update(c *asyncapi3.Config) {
	// Brokers and partitions are stopped after the store lock is released: stopping the log cleaner
	// and deleting partitions must not wait for goroutines that need the store.
	s.m.Lock()
	afterUnlock := s.updateLocked(c)
	s.m.Unlock()

	for _, f := range afterUnlock {
		f()
	}
}

func (s *Store) updateLocked(c *asyncapi3.Config) (afterUnlock []func()) {
	s.config.Store(c)
	if c.Servers != nil {
		for it := c.Servers.Iter(); it.Next(); {
			name := it.Key()
			server := it.Value()
			if server.Value.Protocol != "" && server.Value.Protocol != "kafka" {
				continue
			}
			if b := s.getBrokerLocked(name); b != nil {
				host, port := parseHostAndPort(server.Value.Host)
				if len(host) == 0 {
					log.Errorf("unable to update broker '%v' to cluster '%v': missing host in url '%v'", name, c.Info.Name, server.Value.Host)
					continue
				}
				b.setHostPort(host, port)
			} else {
				s.addBrokerLocked(name, server.Value)
			}
		}
		s.brokers = slices.DeleteFunc(s.brokers, func(b *Broker) bool {
			if _, ok := c.Servers.Get(b.Name); ok {
				return false
			}
			afterUnlock = append(afterUnlock, b.stopCleaner)
			return true
		})
	}

	for n, ch := range c.Channels {
		if ch.Value == nil {
			continue
		}
		if !ch.Value.IsChannelAvailable("kafka") {
			continue
		}
		if len(ch.Value.Parameters) > 0 {
			continue
		}

		if ch.Value.Address != "" {
			n = ch.Value.Address
		}

		if t, ok := s.topics[n]; ok {
			removed := t.update(ch.Value)
			afterUnlock = append(afterUnlock, func() { deletePartitions(removed) })
		} else {
			if _, err := s.addTopicLocked(n, ch.Value, s.getOperations(ch.Value)); err != nil {
				log.Errorf("unable to add topic '%v' to broker '%v': %v", n, s.cfg().Info.Name, err)
			}
		}
	}
	for name, t := range s.topics {
		foundConfig := false
		for n, ch := range c.Channels {
			if ch.Value == nil {
				continue
			}
			if n == name || ch.Value.Address == name {
				foundConfig = true
			}
		}
		if !foundConfig {
			delete(s.topics, name)
			afterUnlock = append(afterUnlock, t.delete)
		}
	}
	return afterUnlock
}

func (s *Store) ServeMessage(rw kafka.ResponseWriter, req *kafka.Request) {
	var err error

	client := kafka.ClientFromContext(req.Context)
	if client != nil {
		s.m.Lock()
		if _, ok := s.clients[client.ClientId()]; !ok {
			s.clients[client.ClientId()] = client
			client.Close = func() {
				s.m.Lock()
				defer s.m.Unlock()

				delete(s.clients, client.ClientId())
			}
		}
		s.m.Unlock()
	}

	switch req.Message.(type) {
	case *produce.Request:
		err = s.produce(rw, req)
	case *fetch.Request:
		err = s.fetch(rw, req)
	case *offset.Request:
		err = s.offset(rw, req)
	case *metaData.Request:
		err = s.metadata(rw, req)
	case *offsetCommit.Request:
		err = s.offsetCommit(rw, req)
	case *offsetFetch.Request:
		err = s.offsetFetch(rw, req)
	case *findCoordinator.Request:
		err = s.findCoordinator(rw, req)
	case *joinGroup.Request:
		err = s.joingroup(rw, req)
	case *heartbeat.Request:
		err = s.heartbeat(rw, req)
	case *syncGroup.Request:
		err = s.syncgroup(rw, req)
	case *listgroup.Request:
		err = s.listgroup(rw, req)
	case *apiVersion.Request:
		err = s.apiversion(rw, req)
	case *createTopics.Request:
		err = s.createTopics(rw, req)
	case *initProducerId.Request:
		err = s.initProducerID(rw, req)
	default:
		err = fmt.Errorf("kafka: unsupported api key: %v", req.Header.ApiKey)
	}

	if err != nil && !errors.Is(err, net.ErrClosed) {
		panic(fmt.Sprintf("kafka broker: %v", err))
	}
}

func (s *Store) addTopic(name string, channel *asyncapi3.Channel, ops []*asyncapi3.Operation) (*Topic, error) {
	s.m.Lock()
	defer s.m.Unlock()
	return s.addTopicLocked(name, channel, ops)
}

func (s *Store) addTopicLocked(name string, channel *asyncapi3.Channel, ops []*asyncapi3.Operation) (*Topic, error) {
	if _, ok := s.topics[name]; ok {
		return nil, fmt.Errorf("topic %v already exists", name)
	}
	t := newTopic(name, channel, ops, s)
	s.topics[name] = t
	return t, nil
}

func (s *Store) addBrokerLocked(name string, config *asyncapi3.Server) {
	id := len(s.brokers)
	b := newBroker(id, name, config)

	s.brokers = append(s.brokers, b)
	b.startCleaner(s.cleanLog)
}

// getBrokerLocked requires s.m.
func (s *Store) getBrokerLocked(name string) *Broker {
	for _, b := range s.brokers {
		if b.Name == name {
			return b
		}
	}
	return nil
}

func (s *Store) getBrokerByPort(addr string) *Broker {
	s.m.RLock()
	defer s.m.RUnlock()

	for _, b := range s.brokers {
		_, p := parseHostAndPort(addr)
		if host, port := b.HostPort(); port == p && host != "" {
			return b
		}
	}
	return nil
}

func (s *Store) log(origin events.Origin, log *KafkaMessageLog, traits events.Traits) {
	name := s.cfg().Info.Name
	log.Api = name
	t := traits.WithNamespace("kafka").
		WithName(name).
		With("type", "message")
	if log.ClientId != "" {
		t = t.With("clientId", log.ClientId)
	}
	_, _ = s.eh.PushFrom(origin, log, t)
}

func (s *Store) trigger(eventId string, topic string, partition int, record *kafka.Record, schemaId int) []*common.Action {
	h := map[string]string{}
	for _, v := range record.Headers {
		h[v.Key] = string(v.Value)
	}

	r := &common.KafkaEventRecord{
		Api:       s.cfg().Info.Name,
		Topic:     topic,
		Partition: partition,
		Offset:    record.Offset,
		Headers:   h,
		SchemaId:  schemaId,
	}

	if record.Key != nil {
		r.Key = kafka.BytesToString(record.Key)
	}
	if record.Value != nil {
		r.Value = kafka.BytesToString(record.Value)
	}

	actions := s.eventEmitter.EmitKafka(eventId, r)
	if len(actions) == 0 {
		return nil
	}

	if record.Key != nil {
		_ = record.Key.Close()
	}
	if record.Value != nil {
		_ = record.Value.Close()
	}

	record.Key = kafka.NewBytes([]byte(r.Key))
	record.Value = kafka.NewBytes([]byte(r.Value))

	if r.Headers == nil {
		record.Headers = nil
	} else {
		// first loop trough array to ensure order of header values
		headers := record.Headers
		for _, h := range headers {
			v, ok := r.Headers[h.Key]
			if ok {
				h.Value = []byte(v)
				delete(r.Headers, h.Key)
			}
		}

		for k, v := range r.Headers {
			record.Headers = append(record.Headers, kafka.RecordHeader{
				Key:   k,
				Value: []byte(v),
			})
		}
	}

	return actions
}

func parseHostAndPort(s string) (host string, port int) {
	var err error
	var portString string
	host, portString, err = net.SplitHostPort(s)
	if err != nil {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			u, err = url.Parse("//" + s)
			if err != nil {
				return "", 9092
			}
		}

		host = u.Host
		portString = u.Port()
	}

	if len(portString) == 0 {
		port = 9092
	} else {
		var p int64
		p, err = strconv.ParseInt(portString, 10, 32)
		if err != nil {
			return
		}
		port = int(p)
	}

	ip := net.ParseIP(host)
	if ip != nil && ip.IsLoopback() {
		if host != "localhost" && host != "127.0.0.1" {
			// Some Kafka clients still have problems with IPv6 literals.
			// Docker / CI / older JVMs are safer with IPv4
			host = "127.0.0.1"
		}
	}

	return
}

func (s *Store) UpdateMetrics(m *monitor.Kafka, topic *Topic, partition *Partition, batch kafka.RecordBatch) {
	topicName := topic.Config().ResolveAddress()
	clusterName := s.cfg().Info.Name
	labels := []string{clusterName, topicName}
	if topic.Name != topicName {
		labels = append(labels, topic.Name)
	}

	m.Messages.WithLabel(labels...).Add(float64(len(batch.Records)))
	m.LastMessage.WithLabel(labels...).Set(float64(time.Now().Unix()))

	for _, g := range s.Groups() {
		commit, ok := g.committedOffset(topic.Name, partition.Index)
		if !ok {
			continue
		}
		lag := float64(partition.Offset() - commit)
		m.Lags.WithLabel(clusterName, g.Name, topic.Name, strconv.Itoa(partition.Index)).Set(lag)
	}
}

func (s *Store) getOperations(channel *asyncapi3.Channel) []*asyncapi3.Operation {
	var ops []*asyncapi3.Operation
	for _, op := range s.cfg().Operations {
		if op == nil || op.Value == nil {
			continue
		}
		v := op.Value
		if v.Channel == nil || v.Channel.Value == nil {
			continue
		}
		if v.Channel.Value == channel {
			ops = append(ops, v)
		}
	}
	return ops
}

func (s *Store) Clients() []*kafka.ClientContext {
	s.m.RLock()
	defer s.m.RUnlock()

	var result []*kafka.ClientContext
	for _, c := range s.clients {
		result = append(result, c)
	}
	return result
}

func (s *Store) Client(clientId string) (*kafka.ClientContext, bool) {
	s.m.RLock()
	defer s.m.RUnlock()

	c, ok := s.clients[clientId]
	return c, ok
}
