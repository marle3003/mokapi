package api

import (
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/monitor"
	"net/http"
	"strings"
)

// memoryResponse is the answer of GET /api/system/memory. Values that are not available are left
// out: no container or no limit, GOMEMLIMIT not set.
type memoryResponse struct {
	Go          monitor.GoMemory          `json:"go"`
	Container   *monitor.ContainerMemory  `json:"container,omitempty"`
	EventStores runtime.EventStores       `json:"eventStores"`
	SearchIndex runtime.SearchIndexStatus `json:"searchIndex"`
}

func (h *handler) serveSystem(w http.ResponseWriter, r *http.Request) {
	segments := strings.Split(r.URL.Path, "/")
	if len(segments) == 4 && segments[3] == "events" {
		traits := events.NewTraits()
		for k := range r.URL.Query() {
			traits.With(k, r.URL.Query().Get(k))
		}

		data := h.app.Events.GetStores(traits)
		if data == nil {
			w.WriteHeader(404)
		} else {
			w.Header().Set("Content-Type", "application/json")
			writeJsonBody(w, data)
		}
	} else if len(segments) == 4 && segments[3] == "memory" {
		w.Header().Set("Content-Type", "application/json")
		writeJsonBody(w, memoryResponse{
			Go:          monitor.ReadGoMemory(),
			Container:   monitor.ReadContainerMemory(h.rootFS),
			EventStores: h.eventStores(),
			SearchIndex: h.app.SearchIndexStatus(),
		})
	} else if len(segments) == 4 && segments[3] == "config" {
		w.Header().Set("Content-Type", "application/json")
		report := h.startup
		if report.Values == nil {
			report.Values = []StartupValue{}
		}
		writeJsonBody(w, report)
	} else {
		w.WriteHeader(404)
		return
	}
}
