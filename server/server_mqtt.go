package server

import (
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/runtime"
	"mokapi/runtime/monitor"
	"mokapi/server/service"
	"sync"

	log "github.com/sirupsen/logrus"
)

type MqttManager struct {
	clusters map[string]*mqttCluster
	emitter  common.EventEmitter
	app      *runtime.App
	pending  pendingFiles
	m        sync.Mutex
}

type mqttCluster struct {
	brokers map[string]*service.MqttBroker
}

func NewMqttManager(emitter common.EventEmitter, app *runtime.App) *MqttManager {
	return &MqttManager{
		clusters: map[string]*mqttCluster{},
		emitter:  emitter,
		app:      app,
	}
}

func (m *MqttManager) UpdateConfig(e dynamic.ConfigEvent) {
	m.m.Lock()
	defer m.m.Unlock()

	if e.Event == dynamic.Delete {
		m.pending.forget(e.Config)
	}
	cfg, mode := runtime.ShouldStartMqtt(e.Config)
	if cfg == nil {
		return
	}

	// A file that doesn't start a MQTT service on its own (e.g. a patch with only info) is
	// merged into the service with the same title, see routeFile.
	info := m.app.Mqtt.Get(cfg.Info.Name)
	var files []*dynamic.Config
	if info != nil {
		_, files = info.Snapshot()
	}
	action := routeFile(e, mode != runtime.MqttNone, info != nil, files, isMqttStartable)
	switch action {
	case fileIgnore:
		return
	case fileRemember:
		m.pending.remember(e.Config)
		return
	}

	if action == fileRemove {
		m.app.Mqtt.Remove(e.Config)
		// Without a startable file the service stops, as when its only file is deleted.
		if _, files = info.Snapshot(); !hasStartableFile(files, isMqttStartable) {
			m.removeCluster(cfg.Info.Name)
			return
		}
	} else {
		isNewService := info == nil
		var err error
		info, err = m.app.Mqtt.Add(e.Config, m.emitter)
		if err != nil {
			log.Errorf("add MQTT config %v failed: %v", e.Config.Info.Url, err)
			return
		}
		if isNewService {
			m.pending.replay(e.Config, isMqttStartable, func(f *dynamic.Config) error {
				_, err := m.app.Mqtt.Add(f, m.emitter)
				return err
			})
		}
	}

	m.addOrUpdateCluster(cfg.Info.Name, info)
	log.Debugf("processed %v", e.Config.Info.Path())
}

func (m *MqttManager) addOrUpdateCluster(name string, info *runtime.MqttInfo) {
	c := m.getOrCreateCluster(name)
	c.update(info, m.app.Monitor.Mqtt)
}

// getOrCreateCluster expects the caller to hold m.m.
func (m *MqttManager) getOrCreateCluster(name string) *mqttCluster {
	c, ok := m.clusters[name]
	if !ok {
		c = &mqttCluster{brokers: make(map[string]*service.MqttBroker)}
		m.clusters[name] = c
	}
	return c
}

// removeCluster expects the caller to hold m.m.
func (m *MqttManager) removeCluster(name string) {
	c, ok := m.clusters[name]
	if !ok {
		return
	}
	log.Infof("removing MQTT cluster '%v'", name)
	c.close()
	delete(m.clusters, name)
}

func (c *mqttCluster) update(info *runtime.MqttInfo, monitor *monitor.Mqtt) {
	c.updateBrokers(info, monitor)
}

func (c *mqttCluster) updateBrokers(info *runtime.MqttInfo, monitor *monitor.Mqtt) {
	cfg := info.Config()
	if cfg == nil {
		return
	}
	brokers := c.brokers
	c.brokers = make(map[string]*service.MqttBroker)
	for it := cfg.Servers.Iter(); it.Next(); {
		name := it.Key()
		server := it.Value()
		if server == nil || server.Value == nil || server.Value.Protocol != "mqtt" {
			continue
		}
		port, err := getPortFromUrl(server.Value.Host, "1883")
		if err != nil {
			log.Errorf("unable to start MQTT broker %v for cluster %v: ", server.Value.Host, cfg.Info.Name)
			continue
		}

		broker, found := brokers[port]
		if found {
			delete(brokers, port)
		} else {
			log.Infof("adding new MQTT broker '%v' on port %v to '%v'", name, port, cfg.Info.Name)
			broker = service.NewMqttBroker(port, info.Handler(monitor))
			startAndLogError(broker)
		}
		c.brokers[port] = broker
	}

	for name, broker := range brokers {
		log.Infof("removing MQTT broker '%v' on port %v from '%v'", name, broker.Addr(), cfg.Info.Name)
		broker.Remove()
	}
}

func (c *mqttCluster) close() {
	for _, b := range c.brokers {
		b.Stop()
	}
}

func (m *MqttManager) Stop() {
	m.m.Lock()
	defer m.m.Unlock()

	for _, c := range m.clusters {
		c.close()
	}
}

func isMqttStartable(c *dynamic.Config) bool {
	cfg, mode := runtime.ShouldStartMqtt(c)
	return cfg != nil && mode != runtime.MqttNone
}
