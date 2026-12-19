package api

import (
	"maps"
	"mokapi/providers/asyncapi3"
	"mokapi/providers/asyncapi3/mqtt/store"
	"mokapi/runtime"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/gorilla/mux"
)

type mqttInfo struct {
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Version     string       `json:"version"`
	Contact     *contact     `json:"contact,omitempty"`
	Servers     []mqttServer `json:"servers,omitempty"`
	Topics      []mqttTopic  `json:"topics,omitempty"`
	Configs     []config     `json:"configs,omitempty"`
	Clients     []mqttClient `json:"clients,omitempty"`
}

type mqttServer struct {
	Name        string         `json:"name"`
	Host        string         `json:"host"`
	Protocol    string         `json:"protocol"`
	Title       string         `json:"title"`
	Summary     string         `json:"summary"`
	Description string         `json:"description"`
	Configs     map[string]any `json:"configs,omitempty"`
	Tags        []kafkaTag     `json:"tags,omitempty"`
}

type mqttTopic struct {
	Name        string                   `json:"name"`
	Title       string                   `json:"title,omitempty"`
	Summary     string                   `json:"summary,omitempty"`
	Description string                   `json:"description,omitempty"`
	Messages    map[string]messageConfig `json:"messages,omitempty"`
	Tags        []kafkaTag               `json:"tags,omitempty"`
	Parameters  []string                 `json:"parameters,omitempty"`
	Instances   []mqttTopicInstance      `json:"instances,omitempty"`
	Operations  []mqttOperation          `json:"operations,omitempty"`
	Metrics     mqttTopicMetrics         `json:"metrics"`
}

type mqttOperation struct {
	Name     string                          `json:"name"`
	Action   string                          `json:"action"`
	Bindings asyncapi3.MqttOperationBindings `json:"bindings,omitzero"`
}

type mqttTopicInstance struct {
	Name       string            `json:"name"`
	Parameters map[string]string `json:"parameters,omitempty"`
	Metrics    mqttTopicMetrics  `json:"metrics"`
}

type mqttClient struct {
	ClientId        string `json:"clientId"`
	Address         string `json:"address"`
	BrokerAddress   string `json:"brokerAddress"`
	ProtocolVersion byte   `json:"protocolVersion"`
}

type mqttTopicMetrics struct {
	NumMessages     float64 `json:"messages_total"`
	LastMessageTime float64 `json:"message_timestamp"`
}

func getMqttServices(store *runtime.MqttStore, m *monitor.Monitor) []service {
	list := store.List()
	result := make([]service, 0, len(list))
	for _, mi := range list {
		cfg := mi.Config()
		if cfg == nil {
			continue
		}
		s := service{
			Name:        cfg.Info.Name,
			Description: cfg.Info.Description,
			Version:     cfg.Info.Version,
			Type:        ServiceMqtt,
			Items:       getChannelItems(cfg, "mqtt"),
		}

		if cfg.Info.Contact != nil {
			c := cfg.Info.Contact
			s.Contact = &contact{
				Name:  c.Name,
				Url:   c.Url,
				Email: c.Email,
			}
		}

		s.Metrics = mqttTopicMetrics{
			NumMessages:     m.Mqtt.Messages.Sum(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name))),
			LastMessageTime: m.Mqtt.LastMessage.Max(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name))),
		}

		result = append(result, s)
	}
	return result
}

func (h *handler) exportMqttAsyncApi(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	info := h.app.Mqtt.Get(vars["cluster"])
	if info == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	exportAsyncApi(w, vars["ext"], info.Config())
}

func (h *handler) setupMqtt() {
	r := h.router.PathPrefix("/api/services/mqtt").Subrouter()

	r.HandleFunc("", h.getMqttClusters).Methods(http.MethodGet)
	r.HandleFunc("/{cluster}", h.getMqttInfo).Methods(http.MethodGet)
	r.HandleFunc("/{cluster}/asyncapi.{ext}", h.exportMqttAsyncApi).Methods(http.MethodGet)
	r.HandleFunc("/{cluster}/topics", h.getMqttTopics).Methods(http.MethodGet)
}

func (h *handler) getMqttClusters(w http.ResponseWriter, _ *http.Request) {
	services := getMqttServices(h.app.Mqtt, h.app.Monitor)
	write(w, services)
}

func (h *handler) getMqttInfo(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	mi := h.app.Mqtt.Get(vars["cluster"])
	if mi == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	cfg, files := mi.Snapshot()
	if cfg == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	m := mqttInfo{
		Name:        cfg.Info.Name,
		Description: cfg.Info.Description,
		Version:     cfg.Info.Version,
	}

	if cfg.Info.Contact != nil {
		m.Contact = &contact{
			Name:  cfg.Info.Contact.Name,
			Url:   cfg.Info.Contact.Url,
			Email: cfg.Info.Contact.Email,
		}
	}

	for it := cfg.Servers.Iter(); it.Next(); {
		name := it.Key()
		s := it.Value()
		if s == nil || s.Value == nil || strings.ToLower(s.Value.Protocol) != "mqtt" {
			continue
		}

		ms := mqttServer{
			Name:        name,
			Host:        s.Value.Host,
			Title:       s.Value.Title,
			Summary:     s.Value.Summary,
			Description: s.Value.Description,
			Protocol:    s.Value.Protocol,
		}

		if s.Value.Bindings != nil {
			ms.Configs = s.Value.Bindings.Mqtt.Configs()
		}

		for _, r := range s.Value.Tags {
			if r.Value == nil {
				continue
			}
			t := r.Value
			ms.Tags = append(ms.Tags, kafkaTag{
				Name:        t.Name,
				Description: t.Description,
			})
		}
		m.Servers = append(m.Servers, ms)
	}
	sort.Slice(m.Servers, func(i, j int) bool {
		return strings.Compare(m.Servers[i].Name, m.Servers[j].Name) < 0
	})

	m.Topics = getMqttTopics(cfg, mi.Topics(), h.app.Monitor.Mqtt)

	for _, client := range mi.Store.Clients() {
		c := mqttClient{
			ClientId:        client.Id,
			Address:         client.Addr(),
			BrokerAddress:   client.ServerAddress(),
			ProtocolVersion: client.ProtocolVersion(),
		}
		m.Clients = append(m.Clients, c)
	}

	m.Configs = getConfigs(files)

	write(w, m)
}

func (h *handler) getMqttTopics(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	ki := h.app.Mqtt.Get(vars["cluster"])
	if ki == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	cfg := ki.Config()
	if cfg == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	write(w, getMqttTopics(cfg, ki.Topics(), h.app.Monitor.Mqtt))
}

func getMqttTopics(cfg *asyncapi3.Config, brokerTopics []*store.Topic, m *monitor.Mqtt) []mqttTopic {
	topics := make([]mqttTopic, 0, len(cfg.Channels))
	for _, ch := range cfg.Channels {
		if ch.Value == nil {
			continue
		}
		if !ch.Value.IsChannelAvailable("mqtt") {
			continue
		}
		addr := ch.Value.ResolveAddress()

		data := newMqttTopic(addr, ch.Value, cfg)
		if len(ch.Value.Parameters) > 0 {
			data.Parameters = slices.SortedFunc(maps.Keys(ch.Value.Parameters), func(a, b string) int {
				return strings.Compare(a, b)
			})
			for _, t := range brokerTopics {
				if err := ch.Value.IsNameValid(t.Name); err == nil {
					params, _ := ch.Value.ExtractParams(t.Name)
					inst := mqttTopicInstance{
						Name:       t.Name,
						Parameters: params,
					}
					inst.Metrics = mqttTopicMetrics{
						NumMessages:     m.Messages.Sum(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name), metrics.ByLabel("instance", t.Name))),
						LastMessageTime: m.LastMessage.Max(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name), metrics.ByLabel("instance", t.Name))),
					}
					data.Instances = append(data.Instances, inst)
				}
			}
		}

		data.Metrics = mqttTopicMetrics{
			NumMessages:     m.Messages.Sum(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name), metrics.ByLabel("topic", addr))),
			LastMessageTime: m.LastMessage.Max(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name), metrics.ByLabel("topic", addr))),
		}

		topics = append(topics, data)
	}
	slices.SortFunc(topics, func(a, b mqttTopic) int {
		return strings.Compare(a.Name, b.Name)
	})
	return topics
}

func newMqttTopic(name string, ch *asyncapi3.Channel, cfg *asyncapi3.Config) mqttTopic {
	result := mqttTopic{
		Name:        name,
		Title:       ch.Title,
		Summary:     ch.Summary,
		Description: ch.Description,
		Messages:    getMessageConfigs(ch, cfg),
		Operations:  getMqttOperations(ch, cfg),
	}

	for _, tRef := range ch.Tags {
		if tRef.Value == nil {
			continue
		}
		result.Tags = append(result.Tags, kafkaTag{
			Name:        tRef.Value.Name,
			Description: tRef.Value.Description,
		})
	}

	return result
}

// getMqttOperations lists the operations of the channel sorted by name, so the order doesn't
// depend on map iteration.
func getMqttOperations(ch *asyncapi3.Channel, cfg *asyncapi3.Config) []mqttOperation {
	var result []mqttOperation
	for name, ref := range cfg.Operations {
		if ref == nil || ref.Value == nil || ref.Value.Channel == nil || ref.Value.Channel.Value != ch {
			continue
		}
		op := mqttOperation{Name: name, Action: ref.Value.Action}
		if ref.Value.Bindings != nil {
			op.Bindings = ref.Value.Bindings.Mqtt
		}
		result = append(result, op)
	}
	slices.SortFunc(result, func(a, b mqttOperation) int {
		return strings.Compare(a.Name, b.Name)
	})
	return result
}
