package server

import (
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/providers/asyncapi3"
	"mokapi/runtime"
	"mokapi/runtime/monitor"
	"mokapi/server/service"
	"mokapi/sortedmap"
	"net/url"
	"slices"
	"sync"

	log "github.com/sirupsen/logrus"
)

type Broker interface {
	Addr() string
	Start() error
	Stop()
}

type kafkaCluster struct {
	brokers map[string]Broker
	monitor *monitor.Kafka
}

type KafkaManager struct {
	clusters map[string]*kafkaCluster
	emitter  common.EventEmitter
	app      *runtime.App
	pending  pendingFiles
	m        sync.Mutex
}

func NewKafkaManager(emitter common.EventEmitter, app *runtime.App) *KafkaManager {
	return &KafkaManager{
		clusters: map[string]*kafkaCluster{},
		emitter:  emitter,
		app:      app,
	}
}

func (m *KafkaManager) UpdateConfig(e dynamic.ConfigEvent) {
	m.m.Lock()
	defer m.m.Unlock()

	if e.Event == dynamic.Delete {
		m.pending.forget(e.Config)
	}
	cfg, mode := runtime.ShouldStartKafka(e.Config)
	if cfg == nil {
		return
	}

	// A file that doesn't start a kafka service on its own (e.g. a patch with only info) is
	// merged into the service with the same title, see routeFile.
	info := m.app.Kafka.Get(cfg.Info.Name)
	var files []*dynamic.Config
	if info != nil {
		_, files = info.Snapshot()
	}
	action := routeFile(e, mode != runtime.KafkaNone, info != nil, files, isKafkaStartable)
	switch action {
	case fileIgnore:
		return
	case fileRemember:
		m.pending.remember(e.Config)
		return
	}
	var servers *sortedmap.LinkedHashMap[string, *asyncapi3.ServerRef]
	if info != nil {
		if old := info.Config(); old != nil {
			servers = old.Servers
		}
	}

	if action == fileRemove {
		m.app.Kafka.Remove(e.Config)
		// Without a startable file the service stops, as when its only file is deleted.
		if _, files = info.Snapshot(); !hasStartableFile(files, isKafkaStartable) {
			m.removeCluster(cfg.Info.Name)
			return
		}
	} else {
		isNewService := info == nil
		var err error
		info, err = m.app.Kafka.Add(e.Config, m.emitter)
		if err != nil {
			log.Errorf("add kafka config %v failed: %v", e.Config.Info.Url, err)
			return
		}
		if isNewService {
			m.pending.replay(e.Config, isKafkaStartable, func(f *dynamic.Config) error {
				_, err := m.app.Kafka.Add(f, m.emitter)
				return err
			})
		}
	}

	m.getOrCreateCluster(cfg.Info.Name).updateBrokers(info, servers)

	log.Debugf("processed %v", e.Config.Info.Path())
}

// getOrCreateCluster expects the caller to hold m.m.
func (m *KafkaManager) getOrCreateCluster(name string) *kafkaCluster {
	c, ok := m.clusters[name]
	if !ok {
		log.Infof("adding new kafka cluster '%v'", name)
		c = &kafkaCluster{brokers: make(map[string]Broker), monitor: m.app.Monitor.Kafka}
		m.clusters[name] = c
	}
	return c
}

// removeCluster expects the caller to hold m.m.
func (m *KafkaManager) removeCluster(name string) {
	c, ok := m.clusters[name]
	if !ok {
		return
	}
	log.Infof("removing kafka cluster '%v'", name)
	c.close()
	delete(m.clusters, name)
}

func (c *kafkaCluster) updateBrokers(info *runtime.KafkaInfo, old *sortedmap.LinkedHashMap[string, *asyncapi3.ServerRef]) {
	cfg := info.Config()
	if cfg == nil {
		return
	}
	servers := cfg.Servers.Values()

	for it := old.Iter(); it.Next(); {
		name := it.Key()
		server := it.Value()
		if !slices.ContainsFunc(servers, func(s *asyncapi3.ServerRef) bool {
			return s.Value != nil && server.Value != nil && s.Value.Host == server.Value.Host
		}) {
			port, _ := getPortFromUrl(server.Value.Host, "9092")
			if b, ok := c.brokers[port]; ok {
				log.Infof("removing kafka broker '%v' on port %v from cluster '%v'", name, b.Addr(), cfg.Info.Name)
				b.Stop()
				delete(c.brokers, port)
			}
		}
	}

	for it := cfg.Servers.Iter(); it.Next(); {
		name := it.Key()
		server := it.Value()
		if server == nil || server.Value == nil {
			continue
		}
		port, err := getPortFromUrl(server.Value.Host, "9092")
		if err != nil {
			log.Errorf("unable to start broker %v for cluster %v: ", server.Value.Host, cfg.Info.Name)
			continue
		}

		broker, found := c.brokers[port]
		if !found {
			log.Infof("adding new kafka broker '%v' on port %v to cluster '%v'", name, port, cfg.Info.Name)
			broker = service.NewKafkaBroker(port, info.Handler(c.monitor))
			startAndLogError(broker)
		}
		c.brokers[port] = broker
	}
}

func (c *kafkaCluster) close() {
	for _, b := range c.brokers {
		b.Stop()
	}
}

func (m *KafkaManager) Stop() {
	m.m.Lock()
	defer m.m.Unlock()

	for _, c := range m.clusters {
		c.close()
	}
}

func getPortFromUrl(urlString, defaultPort string) (string, error) {
	u, err := url.Parse(urlString)
	if err != nil || len(u.Host) == 0 {
		u, err = url.Parse("//" + urlString)
		if err != nil {
			return "", err
		}
	}

	port := u.Port()
	if len(port) == 0 {
		port = defaultPort
	}

	return port, nil
}

func isKafkaStartable(c *dynamic.Config) bool {
	cfg, mode := runtime.ShouldStartKafka(c)
	return cfg != nil && mode != runtime.KafkaNone
}
