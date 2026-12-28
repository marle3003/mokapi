package api

import "mokapi/runtime"

// StartupReport is the answer of GET /api/system/config: how Mokapi was started. Its values are masked,
// the API answers every origin and must never see a secret.
type StartupReport struct {
	// ConfigFile is the config file that was read, it is only set if there was one.
	ConfigFile string `json:"configFile,omitempty"`
	// Searched are the places where Mokapi looked for a config file, only set if it found none.
	Searched []string       `json:"searched,omitempty"`
	Values   []StartupValue `json:"values"`
}

// StartupValue is a value of the config, where it comes from and which values it replaced.
type StartupValue struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	// Secret tells that the value was masked, fully or partly
	Secret bool `json:"secret,omitempty"`
	// Source is cli, env, file, arg or default
	Source string `json:"source"`
	// Name is the flag or the environment variable
	Name     string          `json:"name,omitempty"`
	Replaces []ReplacedValue `json:"replaces,omitempty"`
}

type ReplacedValue struct {
	Source string `json:"source"`
	Name   string `json:"name,omitempty"`
	Value  string `json:"value"`
}

// Option changes how New builds the handler.
type Option func(*handler)

// WithStartupReport tells the handler how Mokapi was started. Without it the report has no values.
func WithStartupReport(report StartupReport) Option {
	return func(h *handler) {
		h.startup = report
	}
}

// withSource tells where the size of an event store comes from, if the report knows the value at its key.
// A key is the same text for the same value, also if the name of an API has a dot.
func (r StartupReport) withSource(size *runtime.EventStoreSize) {
	for _, v := range r.Values {
		if v.Key == size.SizeFrom.Key {
			size.SizeFrom.Source, size.SizeFrom.Name = v.Source, v.Name
			return
		}
	}
}

func (h *handler) eventStores() runtime.EventStores {
	stores := h.app.EventStores()
	h.startup.withSource(&stores.Default)
	for i := range stores.Groups {
		h.startup.withSource(&stores.Groups[i].EventStoreSize)
	}
	return stores
}
