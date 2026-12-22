package server

import (
	"fmt"
	"mokapi/config/dynamic"
	"mokapi/engine/common"
	"mokapi/providers/asyncapi3/websocket"
	"mokapi/runtime"
	"mokapi/runtime/monitor"
	"mokapi/server/service"
	"net/http"
	"sync"

	log "github.com/sirupsen/logrus"
)

type WebsocketManager struct {
	services map[string]*websocketService
	emitter  common.EventEmitter
	app      *runtime.App
	pending  pendingFiles
	m        sync.Mutex
}

type websocketService struct {
	servers map[string]*service.WebsocketServer
	cfg     *runtime.WebsocketInfo
}

func NewWebsocketManager(emitter common.EventEmitter, app *runtime.App) *WebsocketManager {
	return &WebsocketManager{
		services: map[string]*websocketService{},
		emitter:  emitter,
		app:      app,
	}
}

func (m *WebsocketManager) UpdateConfig(e dynamic.ConfigEvent) {
	m.m.Lock()
	defer m.m.Unlock()

	if e.Event == dynamic.Delete {
		m.pending.forget(e.Config)
	}
	cfg, mode := runtime.ShouldStartWebsocket(e.Config)
	if cfg == nil {
		return
	}

	// A file that doesn't start a Websocket service on its own (e.g. a patch with only info) is
	// merged into the service with the same title, see routeFile.
	info := m.app.Websocket.Get(cfg.Info.Name)
	var files []*dynamic.Config
	if info != nil {
		_, files = info.Snapshot()
	}
	action := routeFile(e, mode != runtime.WebsocketNone, info != nil, files, isWebsocketStartable)
	switch action {
	case fileIgnore:
		return
	case fileRemember:
		m.pending.remember(e.Config)
		return
	}

	if action == fileRemove {
		m.app.Websocket.Remove(e.Config)
		// Without a startable file the service stops, as when its only file is deleted.
		if _, files = info.Snapshot(); !hasStartableFile(files, isWebsocketStartable) {
			m.removeService(cfg.Info.Name)
			return
		}
	} else {
		isNewService := info == nil
		var err error
		info, err = m.app.Websocket.Add(e.Config, m.emitter)
		if err != nil {
			log.Errorf("add Websocket config %v failed: %v", e.Config.Info.Url, err)
			return
		}
		if isNewService {
			m.pending.replay(e.Config, isWebsocketStartable, func(f *dynamic.Config) error {
				_, err := m.app.Websocket.Add(f, m.emitter)
				return err
			})
		}
	}

	m.addOrUpdateService(cfg.Info.Name, info)
	log.Debugf("processed %v", e.Config.Info.Path())
}

func (m *WebsocketManager) addOrUpdateService(name string, info *runtime.WebsocketInfo) {
	c := m.getOrCreateService(name, info)
	c.update(info, m.app.Monitor.Websocket)
}

// getOrCreateService expects the caller to hold m.m.
func (m *WebsocketManager) getOrCreateService(name string, info *runtime.WebsocketInfo) *websocketService {
	c, ok := m.services[name]
	if !ok {
		c = &websocketService{cfg: info, servers: make(map[string]*service.WebsocketServer)}
		m.services[name] = c
	}
	return c
}

// removeService expects the caller to hold m.m.
func (m *WebsocketManager) removeService(name string) {
	c, ok := m.services[name]
	if !ok {
		return
	}
	log.Infof("removing Websocket service '%v'", name)
	c.close()
	delete(m.services, name)
}

func (c *websocketService) update(info *runtime.WebsocketInfo, monitor *monitor.Websocket) {
	c.updateServers(info, monitor)
}

func (c *websocketService) updateServers(info *runtime.WebsocketInfo, monitor *monitor.Websocket) {
	cfg := info.Config()
	if cfg == nil {
		return
	}
	servers := c.servers
	c.servers = make(map[string]*service.WebsocketServer)
	for it := cfg.Servers.Iter(); it.Next(); {
		name := it.Key()
		server := it.Value()
		if server == nil || server.Value == nil || server.Value.Protocol != "ws" {
			continue
		}
		port, err := getPortFromUrl(server.Value.Host, fmt.Sprint(DefaultHttpPort))
		if err != nil {
			log.Errorf("unable to start Websocket server %v for service %v: ", server.Value.Host, cfg.Info.Name)
			continue
		}

		broker, found := servers[port]
		if found {
			delete(servers, port)
		} else {
			log.Infof("adding new Websocket server '%v' on port %v to '%v'", name, port, cfg.Info.Name)
			h := info.Handler(monitor)
			broker = service.NewWebsocketServer(port, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				req = req.WithContext(websocket.NewServerContext(req.Context(), server.Value))
				h.ServeHTTP(w, req)
			}))
			startAndLogError(broker)
		}
		c.servers[port] = broker
	}

	for name, broker := range servers {
		log.Infof("removing Websocket server '%v' on port %v from '%v'", name, broker.Addr(), cfg.Info.Name)
		broker.Stop()
	}
}

func (c *websocketService) close() {
	for _, b := range c.servers {
		b.Stop()
	}
}

func (m *WebsocketManager) Stop() {
	m.m.Lock()
	defer m.m.Unlock()

	for _, c := range m.services {
		c.close()
	}
}

func isWebsocketStartable(c *dynamic.Config) bool {
	cfg, mode := runtime.ShouldStartWebsocket(c)
	return cfg != nil && mode != runtime.WebsocketNone
}
