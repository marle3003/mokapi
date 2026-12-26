package api

import (
	"fmt"
	"mokapi/providers/directory"
	"mokapi/runtime"
	"mokapi/runtime/metrics"
	"mokapi/runtime/monitor"
	"net/http"
	"strings"
)

type ldapInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Version     string   `json:"version,omitempty"`
	Server      string   `json:"server"`
	Configs     []config `json:"configs,omitempty"`
}

type ldapMetrics struct {
	NumRequests float64 `json:"requests_total"`
	LastRequest float64 `json:"request_timestamp"`
}

func getLdapServices(store *runtime.LdapStore, m *monitor.Monitor) []service {
	list := store.List()
	result := make([]service, 0, len(list))
	for _, li := range list {
		cfg := li.Config()
		if cfg == nil {
			continue
		}
		s := service{
			Name:        cfg.Info.Name,
			Description: cfg.Info.Description,
			Version:     cfg.Info.Version,
			Type:        ServiceLdap,
		}

		s.Metrics = ldapMetrics{
			NumRequests: m.Ldap.RequestCounter.Sum(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name))),
			LastRequest: m.Ldap.LastRequest.Max(metrics.NewQuery(metrics.ByLabel("service", cfg.Info.Name))),
		}

		result = append(result, s)
	}
	return result
}

func (h *handler) handleLdapService(w http.ResponseWriter, r *http.Request) {
	segments := strings.Split(r.URL.Path, "/")
	name := segments[4]
	if len(segments) == 6 && segments[5] == "entry" {
		h.getLdapEntry(w, r, name)
		return
	}

	s := h.app.Ldap.Get(name)
	if s == nil {
		w.WriteHeader(404)
		return
	}
	cfg, files := s.Snapshot()
	if cfg == nil {
		w.WriteHeader(404)
		return
	}
	result := &ldapInfo{
		Name:        cfg.Info.Name,
		Description: cfg.Info.Description,
		Version:     cfg.Info.Version,
		Server:      cfg.Address,
		Configs:     getConfigs(files),
	}

	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, result)
}

// maskedPassword replaces every value of a password attribute. Mokapi is a development tool
// without a login, so the dashboard shows an entry but not the secrets of the directory.
const maskedPassword = "********"

type ldapEntry struct {
	Dn         string              `json:"dn"`
	Attributes map[string][]string `json:"attributes"`
}

// getLdapEntry returns an entry of the running directory. The DN is compared like the directory
// compares it (EntryStore.Get): case and spaces around the parts don't matter.
func (h *handler) getLdapEntry(w http.ResponseWriter, r *http.Request, service string) {
	if !r.URL.Query().Has("dn") {
		writeError(w, fmt.Errorf("missing query parameter 'dn'"), http.StatusBadRequest)
		return
	}

	s := h.app.Ldap.Get(service)
	if s == nil {
		w.WriteHeader(404)
		return
	}
	cfg := s.Config()
	if cfg == nil {
		w.WriteHeader(404)
		return
	}
	e, ok := cfg.Entries.Get(r.URL.Query().Get("dn"))
	if !ok {
		w.WriteHeader(404)
		return
	}

	for name, values := range e.Attributes {
		if directory.IsPasswordAttribute(name) {
			for i := range values {
				values[i] = maskedPassword
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, ldapEntry{Dn: e.Dn, Attributes: e.Attributes})
}
