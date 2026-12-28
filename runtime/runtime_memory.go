package runtime

import (
	"fmt"
	"mokapi/config/static"
	"mokapi/engine/common"
	"mokapi/runtime/events"
)

// The types of the memory response follow its JSON, see GET /api/system/memory. A value that can be
// 0 has no omitempty: 0 events is an answer, a value that is not available is left out.

// EventStores is the usage of the event stores, grouped by API.
type EventStores struct {
	Default EventStoreSize    `json:"default"`
	Groups  []EventStoreGroup `json:"groups"`
}

// EventStoreSize is the size of the stores of an API and where it comes from.
type EventStoreSize struct {
	Size int64 `json:"size"`
	// StreamSize is only set for HTTP, the other protocols have no stream
	StreamSize int64    `json:"streamSize,omitempty"`
	SizeFrom   SizeFrom `json:"sizeFrom"`
}

// SizeFrom is the origin of a size: the entry of the API, the default entry or the built-in value.
// Key is the key in the config, the built-in value has none. Source and Name tell who set the value at that
// key, they are filled in by the API from how Mokapi was started.
type SizeFrom struct {
	Entry  string `json:"entry"`
	Key    string `json:"key,omitempty"`
	Source string `json:"source,omitempty"`
	Name   string `json:"name,omitempty"`
}

// EventStoreGroup holds the stores of one type and name. Two APIs of different protocols can have
// the same name, so the name alone is not enough. Stores without an API are groups of their own
// with the types job, log, httpClient and other.
type EventStoreGroup struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
	EventStoreSize
	Stores []EventStoreUsage `json:"stores"`
}

// EventStoreUsage is one store. Kind is path, webhook, stream, topic, channel, job or none for the
// store of the events without a path or topic.
type EventStoreUsage struct {
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	Events int    `json:"events"`
	Max    int    `json:"max"`
	Bytes  int    `json:"bytes"`
}

const (
	groupJob        = "job"
	groupLog        = "log"
	groupHttpClient = "httpClient"
	groupOther      = "other"

	defaultEntry = "default"
)

// EventStores returns the usage of all event stores. It never waits for a store: the estimate is
// built from the slices that the stores hold at the moment of the call.
func (a *App) EventStores() EventStores {
	return EventStores{
		Default: defaultEventStoreSize(a.cfg.Event),
		Groups:  groupEventStores(a.Events.Usage(), a.cfg.Event, a.Jobs()),
	}
}

// SearchIndexStatus is the state of the search index, it never waits for an index that is building.
func (a *App) SearchIndexStatus() SearchIndexStatus {
	return a.searchIndex.Status()
}

func defaultEventStoreSize(cfg static.Event) EventStoreSize {
	return eventStoreSizeOf(cfg, defaultEntry, true)
}

// eventStoreSizeOf resolves the size of the API with the same rule as the stores use, SizeOf.
func eventStoreSizeOf(cfg static.Event, api string, withStream bool) EventStoreSize {
	origin := cfg.SizeOriginOf(api)
	s := EventStoreSize{Size: cfg.SizeOf(api), SizeFrom: SizeFrom{Entry: string(origin)}}
	switch origin {
	case static.SizeFromApi:
		s.SizeFrom.Key = fmt.Sprintf("event.store.%s.size", api)
	case static.SizeFromDefault:
		s.SizeFrom.Key = fmt.Sprintf("event.store.%s.size", defaultEntry)
	}
	if withStream {
		s.StreamSize = cfg.StreamSizeOf(api)
	}
	return s
}

type groupKey struct{ typ, name string }

// groupEventStores sorts the stores into groups in the order the stores were created in.
func groupEventStores(usage []events.StoreUsage, cfg static.Event, jobs []common.JobInfo) []EventStoreGroup {
	jobNames := make(map[string]string, len(jobs))
	for _, j := range jobs {
		jobNames[j.Id] = j.Name
	}

	groups := []EventStoreGroup{}
	index := map[groupKey]int{}
	for _, u := range usage {
		key, store := classify(u, jobNames)
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, newEventStoreGroup(key, cfg))
		}
		groups[i].Stores = append(groups[i].Stores, store)
	}
	return groups
}

func newEventStoreGroup(key groupKey, cfg static.Event) EventStoreGroup {
	api := defaultEntry
	if isProtocol(key.typ) {
		api = key.name
	}
	return EventStoreGroup{
		Type:           key.typ,
		Name:           key.name,
		EventStoreSize: eventStoreSizeOf(cfg, api, key.typ == "http"),
	}
}

// classify finds the group of a store, and the entry the store has in it.
func classify(u events.StoreUsage, jobNames map[string]string) (groupKey, EventStoreUsage) {
	t := u.Traits
	ns, name := t.GetNamespace(), t.GetName()
	store := EventStoreUsage{Kind: "none", Events: u.Events, Max: u.Max, Bytes: u.Bytes}

	switch {
	case ns == "" || ns == "logs":
		return groupKey{typ: groupLog}, store
	case ns == "http" && t.Get("type") == "client":
		return groupKey{typ: groupHttpClient}, store
	case ns == "job" && t.Get("jobId") != "":
		jobName := jobNameOf(u, jobNames)
		store.Kind, store.Name = groupJob, jobName
		return groupKey{typ: groupJob, name: jobName}, store
	case name == "" || !isProtocol(ns):
		store.Name = ns
		if u.Stream {
			store.Kind = "stream"
		}
		return groupKey{typ: groupOther}, store
	}

	store.Kind, store.Name = kindOf(u)
	return groupKey{typ: ns, name: name}, store
}

func isProtocol(ns string) bool {
	switch ns {
	case "http", "kafka", "mqtt", "websocket", "ldap", "mail":
		return true
	}
	return false
}

// jobNameOf is the name of the job in the job list. A job that was removed with its script is not
// in the list, its name is the one of its newest run, or its id if it never ran.
func jobNameOf(u events.StoreUsage, jobNames map[string]string) string {
	id := u.Traits.Get("jobId")
	if name, ok := jobNames[id]; ok {
		return name
	}
	if name := u.Newest.GetName(); name != "" {
		return name
	}
	return id
}

// kindOf is the kind and name of a store of an API: its path, webhook, topic or channel. A store
// without one holds the events of the API that have none.
func kindOf(u events.StoreUsage) (kind, name string) {
	for _, k := range []string{"path", "webhook", "topic", "channel"} {
		if v, ok := u.Traits[k]; ok {
			if u.Stream {
				return "stream", v
			}
			return k, v
		}
	}
	return "none", ""
}
