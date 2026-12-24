package api

import (
	"fmt"
	"mokapi/media"
	"mokapi/providers/openapi"
	"mokapi/runtime/events"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

type httpFilter = func(d *openapi.HttpLog) bool

type EventInfo struct {
	Id     string        `json:"id"`
	Traits events.Traits `json:"traits"`
	Time   time.Time     `json:"time"`
	Data   any           `json:"data,omitempty"`
	// CausedBy is the id of the event that started this one, empty for a root event
	CausedBy string `json:"causedBy,omitempty"`
	// Failure is nil for an event that did not fail
	Failure *events.Failure `json:"failure,omitempty"`
}

type EventPage struct {
	Items []EventInfo `json:"items"`
	Page  int         `json:"page"`
	Size  int         `json:"size"`
	Total int         `json:"total"`
}

type eventQuery struct {
	// traits have one value each, the event store filters by them
	traits events.Traits
	// anyOfTraits have several values each, e.g. several API names, of which one has to match
	anyOfTraits map[string][]string
	http        map[string][]string
	page        int
	size        int
	// oldestFirst reverses the default order, which is newest first
	oldestFirst bool
	// failed is the value of the flag "failed", empty to keep all events
	failed []string
}

const maxEventPageSize = 1000

func (h *handler) setupEvents() {
	r := h.router.PathPrefix("/api/events").Subrouter()

	r.HandleFunc("", h.getEvents).Methods(http.MethodGet)
	r.HandleFunc("/{id}", h.getEvent).Methods(http.MethodGet)
}

func (h *handler) getEvents(w http.ResponseWriter, r *http.Request) {
	q, err := parseEventFilter(r.URL.Query())
	if err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}

	result := EventPage{Page: q.page, Size: q.size}

	data := h.app.Events.GetEvents(q.traits)
	data, err = filterEvents(data, q)
	if err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}

	if q.oldestFirst {
		slices.Reverse(data)
	}

	result.Total = len(data)
	start, end := paginate(q.page, q.size, len(data))

	result.Items = make([]EventInfo, 0, min(q.size, len(data)))
	for _, e := range data[start:end] {
		result.Items = append(result.Items, eventInfo(e))
	}

	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, result)
}

func (h *handler) getEvent(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	e := h.app.Events.GetEvent(vars["id"])
	if !e.IsValid() {
		w.WriteHeader(404)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	writeJsonBody(w, eventInfo(withSnapshot(e)))
}

// withSnapshot replaces the HTTP log of the event by a snapshot of it, because an open feed
// still writes to the stored log.
func withSnapshot(e events.Event) events.Event {
	if l, ok := e.Data.(*openapi.HttpLog); ok {
		e.Data = l.Snapshot()
	}
	return e
}

func paginate(page int, size int, len int) (int, int) {
	start := min((page-1)*size, len)
	return start, min(start+size, len)
}

func filterEvents(data []events.Event, q eventQuery) ([]events.Event, error) {
	var result []events.Event

	filterHttp, err := matchHttpEvent(q)
	if err != nil {
		return nil, err
	}

	for _, e := range data {
		if !matchAnyOf(e.Traits, q.anyOfTraits) {
			continue
		}
		e = withSnapshot(e)
		if !includeFlag(q.failed, failureOf(e) != nil) {
			continue
		}
		switch d := e.Data.(type) {
		case *openapi.HttpLog:
			// webhook calls are HTTP events with a webhook trait and without a path
			isWebhook := e.Traits.Get("webhook") != ""
			if !includeFlag(q.http["webhook"], isWebhook) || !includeFlag(q.http["stream"], isStream(d)) {
				continue
			}
			if filterHttp == nil || filterHttp(d) {
				result = append(result, e)
			}
		default:
			result = append(result, e)
		}
	}
	return result, nil
}

// matchAnyOf reports whether every trait has one of its values.
func matchAnyOf(traits events.Traits, anyOf map[string][]string) bool {
	for name, values := range anyOf {
		if !slices.Contains(values, traits.Get(name)) {
			return false
		}
	}
	return true
}

// includeFlag applies a true/false query parameter to a property of an event: "true" keeps
// events that have it, "false" keeps events that don't, without the parameter all are kept.
func includeFlag(values []string, is bool) bool {
	if is {
		return !slices.Contains(values, "false")
	}
	return !slices.Contains(values, "true")
}

// isStream reports whether the response was sent as a sequence of items, e.g. server-sent events.
// A call without response (a failed webhook call) is not a stream.
func isStream(d *openapi.HttpLog) bool {
	return d.Response != nil && media.ParseContentType(d.Response.Headers["Content-Type"]).IsStreaming()
}

// headerFilter is a parsed "name[:value]" filter. The name is compared
// case-insensitively, the value exactly; without a value only the presence counts.
type headerFilter struct {
	name     string
	value    string
	hasValue bool
}

func parseHeaderFilters(values []string) []headerFilter {
	filters := make([]headerFilter, 0, len(values))
	for _, v := range values {
		name, value, hasValue := strings.Cut(v, ":")
		filters = append(filters, headerFilter{name: name, value: value, hasValue: hasValue})
	}
	return filters
}

// matches reports whether a header with the given name and value satisfies the filter.
// A nil value is a header whose raw value was not recorded; it only matches a name-only filter.
func (f headerFilter) matches(name string, value *string) bool {
	if !strings.EqualFold(f.name, name) {
		return false
	}
	return !f.hasValue || (value != nil && *value == f.value)
}

func matchHttpEvent(q eventQuery) (httpFilter, error) {
	if q.http == nil {
		return nil, nil
	}

	var filters []func(d *openapi.HttpLog) bool
	for k, v := range q.http {
		switch k {
		case "method":
			if methods := splitQueryValues(v); len(methods) > 0 {
				filters = append(filters, func(d *openapi.HttpLog) bool {
					match := false
					for _, m := range methods {
						if strings.EqualFold(d.Request.Method, m) {
							match = true
						}
					}
					return match
				})
			}
		case "url":
			if len(v) > 0 {
				regex, err := regexp.Compile(v[0])
				if err != nil {
					return nil, fmt.Errorf("invalid url regex: %w", err)
				}
				filters = append(filters, func(d *openapi.HttpLog) bool {
					return regex.MatchString(d.Request.Url)
				})
			}
		case "requestHeader":
			headerFilters := parseHeaderFilters(v)
			filters = append(filters, func(d *openapi.HttpLog) bool {
				for _, hf := range headerFilters {
					match := false
					for _, p := range d.Request.Parameters {
						if p.Type == string(openapi.ParameterHeader) && hf.matches(p.Name, p.Raw) {
							match = true
							break
						}
					}
					if !match {
						return false
					}
				}
				return true
			})
		case "responseHeader":
			headerFilters := parseHeaderFilters(v)
			filters = append(filters, func(d *openapi.HttpLog) bool {
				if d.Response == nil {
					return false
				}
				for _, hf := range headerFilters {
					match := false
					for name, value := range d.Response.Headers {
						if hf.matches(name, &value) {
							match = true
							break
						}
					}
					if !match {
						return false
					}
				}
				return true
			})
		case "statusCode":
			matchStatus, err := parseValueList(v, parseStatusCode)
			if err != nil {
				return nil, err
			}
			filters = append(filters, func(d *openapi.HttpLog) bool {
				return d.Response != nil && matchStatus(d)
			})
		case "clientIP":
			matchClientIP, err := parseValueList(v, parseClientIP)
			if err != nil {
				return nil, err
			}
			filters = append(filters, matchClientIP)
		}
	}
	if len(filters) == 0 {
		return nil, nil
	}
	return func(d *openapi.HttpLog) bool {
		for _, f := range filters {
			if b := f(d); !b {
				return false
			}
		}
		return true
	}, nil
}

// parseValueList builds the filter for a value an event has only once (status code, client IP)
// from entries like "200,404" or "!127.0.0.1": one of the entries without "!" has to match, if
// there are any, and no entry with "!" may match. parse gets the value without "!" and the entry
// as written for its error message, it returns nil for an entry that is ignored.
func parseValueList(values []string, parse func(value, entry string) (httpFilter, error)) (httpFilter, error) {
	var includes, excludes []httpFilter
	for _, entry := range splitQueryValues(values) {
		value, excluded := strings.CutPrefix(entry, "!")
		filter, err := parse(value, entry)
		if err != nil {
			return nil, err
		}
		switch {
		case filter == nil:
		case excluded:
			excludes = append(excludes, filter)
		default:
			includes = append(includes, filter)
		}
	}
	return func(d *openapi.HttpLog) bool {
		matches := func(f httpFilter) bool { return f(d) }
		return (len(includes) == 0 || slices.ContainsFunc(includes, matches)) && !slices.ContainsFunc(excludes, matches)
	}, nil
}

// parseStatusCode parses a status code ("200"), a class ("2xx") or a range ("200-299").
// The filter needs an event with a response.
func parseStatusCode(value, entry string) (httpFilter, error) {
	if len(value) == 3 && strings.HasSuffix(value, "xx") {
		value = fmt.Sprintf("%c00-%c99", value[0], value[0])
	}
	if !strings.Contains(value, "-") {
		expect, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("invalid value in '%s'", entry)
		}
		return func(d *openapi.HttpLog) bool {
			return d.Response.StatusCode == expect
		}, nil
	}

	parts := strings.Split(value, "-")
	if len(parts) != 2 {
		return nil, nil
	}
	minValue, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, fmt.Errorf("invalid min value in '%s'", entry)
	}
	maxValue, err := strconv.Atoi(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid max value in '%s'", entry)
	}
	return func(d *openapi.HttpLog) bool {
		return d.Response.StatusCode >= minValue && d.Response.StatusCode <= maxValue
	}, nil
}

// parseClientIP parses an IP address or a prefix like "10.0.0.0/24".
func parseClientIP(value, entry string) (httpFilter, error) {
	if !strings.Contains(value, "/") {
		return func(d *openapi.HttpLog) bool {
			return d.ClientIP == value
		}, nil
	}

	prefix, err := netip.ParsePrefix(value)
	if err != nil {
		return nil, fmt.Errorf("invalid prefix in '%s'", entry)
	}
	return func(d *openapi.HttpLog) bool {
		// an event without a valid client IP (e.g. a webhook call) is in no prefix
		ip, err := netip.ParseAddr(d.ClientIP)
		return err == nil && prefix.Contains(ip)
	}, nil
}

func parseEventFilter(v url.Values) (eventQuery, error) {
	q := eventQuery{
		page:        1,
		size:        25,
		traits:      events.NewTraits(),
		anyOfTraits: map[string][]string{},
	}
	var err error

	s := v.Get("page")
	if s != "" {
		q.page, err = strconv.Atoi(s)
		if err != nil || q.page < 1 {
			return q, fmt.Errorf("invalid query parameter 'page'")
		}
	}

	s = v.Get("size")
	if s != "" {
		q.size, err = strconv.Atoi(s)
		if err != nil || q.size < 1 || q.size > maxEventPageSize {
			return q, fmt.Errorf("invalid query parameter 'size'")
		}
	}

	switch v.Get("order") {
	case "", "newest":
	case "oldest":
		q.oldestFirst = true
	default:
		return q, fmt.Errorf("invalid query parameter 'order'")
	}

	switch failed := v.Get("failed"); failed {
	case "", "true", "false":
		q.failed = []string{failed}
	default:
		return q, fmt.Errorf("invalid query parameter 'failed'")
	}

	q.http = deepObject(v, "http")

	/*if h := deepObject(q, "http"); len(h["method"]) > 0 {
		f.HTTPMethod = strings.ToUpper(h["method"][0])
	}*/
	for name, values := range deepObject(v, "traits") {
		switch len(values) {
		case 0:
		case 1:
			q.traits[name] = values[0]
		default:
			q.anyOfTraits[name] = values
		}
	}
	return q, nil
}

func deepObject(q url.Values, name string) map[string][]string {
	prefix := name + "["
	result := make(map[string][]string)

	for key, values := range q {
		if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, "]") {
			continue
		}
		prop := key[len(prefix) : len(key)-1]
		if prop == "" || strings.ContainsAny(prop, "[]") {
			continue
		}
		result[prop] = append(result[prop], trimmedValues(values)...)
	}
	return result
}

// trimmedValues leaves out empty values, which don't filter anything.
func trimmedValues(values []string) []string {
	var result []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			result = append(result, v)
		}
	}
	return result
}

// splitQueryValues reads each value as a comma separated list.
func splitQueryValues(values []string) []string {
	var result []string
	for _, v := range values {
		result = append(result, trimmedValues(strings.Split(v, ","))...)
	}
	return result
}

func eventInfo(e events.Event) EventInfo {
	return EventInfo{
		Id:       e.Id,
		Traits:   e.Traits,
		Time:     e.Time,
		Data:     e.Data,
		CausedBy: e.CausedBy,
		Failure:  failureOf(e),
	}
}

// failureOf returns why the event failed, nil if it did not.
func failureOf(e events.Event) *events.Failure {
	if r, ok := e.Data.(events.FailureReporter); ok {
		return r.Failure()
	}
	return nil
}
