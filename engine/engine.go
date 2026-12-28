package engine

import (
	"mokapi/config/dynamic"
	"mokapi/config/static"
	"mokapi/engine/common"
	"mokapi/runtime"
	"sort"
	"sync"

	"github.com/pkg/errors"

	log "github.com/sirupsen/logrus"
)

type Options func(e *Engine)

type Engine struct {
	app             *runtime.App
	scripts         map[string]*scriptHost
	scheduler       Scheduler
	logger          common.Logger
	reader          dynamic.Reader
	kafkaClient     common.KafkaClient
	mqttClient      common.MqttClient
	mailClient      common.MailClient
	websocketClient common.WebsocketClient
	httpFeedClient  common.HttpFeedClient
	m               sync.Mutex
	loader          ScriptLoader
	parallel        bool
	cfgEvent        static.Event
	store           *Store
	EventHandlerDispatcher
}

type Store struct {
	data map[string]any
	mu   sync.RWMutex
}

func New(reader dynamic.Reader, app *runtime.App, config *static.Config, parallel bool) *Engine {
	e := &Engine{
		app:             app,
		scripts:         make(map[string]*scriptHost),
		scheduler:       NewDefaultScheduler(),
		logger:          newLogger(log.StandardLogger()),
		reader:          reader,
		kafkaClient:     NewKafkaClient(app),
		mqttClient:      NewMqttClient(app),
		websocketClient: NewWebsocketClient(app),
		httpFeedClient:  NewHttpFeedClient(app),
		parallel:        parallel,
		loader:          NewDefaultScriptLoader(config),
		cfgEvent:        config.Event,
		store:           &Store{data: make(map[string]any)},
	}
	e.mailClient = NewMailClient(app, e)
	return e
}

func NewEngine(opts ...Options) *Engine {
	e := &Engine{
		scripts:   make(map[string]*scriptHost),
		scheduler: NewDefaultScheduler(),
		logger:    newLogger(log.StandardLogger()),
		store:     &Store{data: make(map[string]any)},
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

func (e *Engine) AddScript(evt dynamic.ConfigEvent) error {
	if _, ok := evt.Config.Data().(string); !ok {
		return nil
	}

	e.m.Lock()
	defer e.m.Unlock()

	if evt.Event == dynamic.Delete {
		e.removeScript(evt.Config.Info.Path())
		return nil
	}

	load := evt.Load
	if load == nil {
		load = evt.Config.BeginLoad()
	}
	// listeners run concurrently: the event of a newer version can be here first
	if load.Superseded() {
		return nil
	}

	host := newScriptHost(evt, load, e)
	e.addOrUpdate(host)

	if e.parallel {
		go func() {
			err := e.run(host)
			if err != nil {
				if errors.Is(err, UnsupportedError) {
					log.Debugf(
						"skipping script execution: JavaScript runner does not support this file type: %s",
						evt.Config.Info.Url,
					)
				} else {
					log.Errorf("error executing script %s: %v", evt.Config.Info.Url, err)
				}
			}
		}()
	} else {
		err := e.run(host)
		if errors.Is(err, UnsupportedError) {
			return nil
		}
		return err
	}

	return nil
}

func (e *Engine) Start() {
	e.scheduler.Start()
}

func (e *Engine) Close() {
	for _, s := range e.scripts {
		s.close()
	}
	e.scheduler.Close()
}

func (e *Engine) addOrUpdate(host *scriptHost) {
	if _, ok := e.scripts[host.name]; ok {
		log.Debugf("updating script %v", host.name)
		e.removeScript(host.name)
	} else {
		log.Debugf("parsing script %v", host.name)
	}
	e.scripts[host.name] = host
}

func (e *Engine) removeScript(name string) {
	if h, ok := e.scripts[name]; ok {
		h.close()
		delete(e.scripts, name)
	}
}

func (e *Engine) run(host *scriptHost) error {
	err := host.Run()
	host.reportLoadResult(err)
	host.endLoad(err)

	if host.CanClose() {
		if e.parallel {
			e.m.Lock()
			defer e.m.Unlock()
		}

		// a run that ends late must not remove the host of a newer one, which already closed this one
		if e.scripts[host.name] == host {
			e.removeScript(host.name)
		}
	}

	return err
}

func (e *Engine) Scripts() int {
	e.m.Lock()
	defer e.m.Unlock()
	return len(e.scripts)
}

// Jobs lists the jobs of all scripts ordered by name, then file, then job index.
func (e *Engine) Jobs() []common.JobInfo {
	e.m.Lock()
	hosts := make([]*scriptHost, 0, len(e.scripts))
	for _, h := range e.scripts {
		hosts = append(hosts, h)
	}
	e.m.Unlock()

	var jobs []common.JobInfo
	for _, h := range hosts {
		jobs = append(jobs, h.listJobs()...)
	}
	// stable: the jobs of one script are already ordered by index
	sort.SliceStable(jobs, func(i, j int) bool {
		if jobs[i].Name != jobs[j].Name {
			return jobs[i].Name < jobs[j].Name
		}
		return jobs[i].Tags["file"] < jobs[j].Tags["file"]
	})
	return jobs
}

func (e *Engine) IsLevelEnabled(level string) bool {
	return e.logger.IsLevelEnabled(level)
}

func NewStore() *Store {
	return &Store{data: make(map[string]any)}
}

func (s *Store) Get(key string) any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data[key]
}

func (s *Store) Set(key string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = value
}

func (s *Store) Has(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.data[key]
	return ok
}

func (s *Store) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
}

func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = make(map[string]any)
}

func (s *Store) Keys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func (s *Store) Update(key string, fn func(v any) any) any {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := fn(s.data[key])
	s.data[key] = v
	return v
}

func (s *Store) Namespace(name string) common.Store {
	s.mu.Lock()
	v, ok := s.data[name]
	s.mu.Unlock()
	if ok {
		ns, ok := v.(*Store)

		if !ok {
			return nil
		}
		return ns
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	ns := &Store{data: make(map[string]any)}
	s.data[name] = ns
	return ns
}
