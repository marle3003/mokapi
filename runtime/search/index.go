package search

type Index interface {
	Add(id string, data any)
	Delete(id string)
}

type Result struct {
	Results []ResultItem            `json:"results"`
	Facets  map[string][]FacetValue `json:"facets,omitempty"`
	Total   uint64                  `json:"total"`
}

type ResultItem struct {
	Type        string            `json:"type"`
	Domain      string            `json:"domain,omitempty"`
	Title       string            `json:"title"`
	Description string            `json:"description,omitempty"`
	Fragments   []string          `json:"fragments,omitempty"`
	Params      map[string]string `json:"params"`
	Time        string            `json:"time,omitempty"`
}

type ErrNotEnabled struct{}

func (e *ErrNotEnabled) Error() string {
	return "search is not enabled"
}

// ErrInvalidRequest is returned if the request can't be answered because of what the caller sent,
// e.g. a query text that can't be read or an unknown group.
type ErrInvalidRequest struct {
	Message string
}

func (e *ErrInvalidRequest) Error() string {
	return e.Message
}

// The groups of a result. Recorded are the events, files the configuration files and defined is
// everything else, e.g. services, paths, topics and LDAP entries.
const (
	GroupRecorded = "recorded"
	GroupDefined  = "defined"
	GroupFiles    = "files"
)

type Request struct {
	QueryText string
	Index     int
	Limit     int
	Facets    map[string]string
	// Group limits the results to one group, empty for all. Recorded is sorted newest first, the
	// other groups by score.
	Group string
	// Protocol limits the results to the definitions and events of one protocol (http, kafka,
	// mqtt, websocket, ldap or mail), empty for all.
	Protocol string
}

type FacetValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}
