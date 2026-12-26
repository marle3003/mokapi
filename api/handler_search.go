package api

import (
	"errors"
	"mokapi/runtime"
	"mokapi/runtime/search"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

const queryText = "q"
const searchLimit = "limit"
const searchIndex = "index"
const searchGroup = "group"
const searchProtocol = "protocol"

var searchFacetExcludeQueryParams = map[string]bool{
	queryText:   true,
	searchLimit: true,
	searchIndex: true,
}

// searchResponse is the answer of the search: the results of the index, a recorded one with its event.
type searchResponse struct {
	Results []searchResultItem             `json:"results"`
	Facets  map[string][]search.FacetValue `json:"facets,omitempty"`
	Total   uint64                         `json:"total"`
}

type searchResultItem struct {
	search.ResultItem
	// Event is built like an item of /api/events. It is nil for a result that is no event, and for
	// an event that the event store doesn't keep any more.
	Event *EventInfo `json:"event,omitempty"`
}

func (h *handler) getSearchResults(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	sr := search.Request{
		QueryText: getQueryParamInsensitive(r.URL.Query(), queryText),
		Group:     getQueryParamInsensitive(r.URL.Query(), searchGroup),
		Protocol:  getQueryParamInsensitive(r.URL.Query(), searchProtocol),
	}
	var err error
	sr.Index, sr.Limit, err = getPageInfo(r)
	if err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}

	sr.Facets = getFacets(r.URL.Query())

	results, err := h.app.Search(sr)
	if err != nil {
		writeError(w, err, searchErrorStatus(err))
		return
	}

	response := searchResponse{Facets: results.Facets, Total: results.Total}
	for _, item := range results.Results {
		response.Results = append(response.Results, h.searchResultItem(item))
	}
	writeJsonBody(w, response)
}

// searchErrorStatus is 400 if the caller can fix the request, otherwise 500.
func searchErrorStatus(err error) int {
	var invalid *search.ErrInvalidRequest
	var notEnabled *search.ErrNotEnabled
	if errors.As(err, &invalid) || errors.As(err, &notEnabled) {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func (h *handler) searchResultItem(item search.ResultItem) searchResultItem {
	result := searchResultItem{ResultItem: item}
	if item.Params["type"] != "event" {
		return result
	}
	if e := h.app.Events.GetEvent(item.Params["id"]); e.IsValid() {
		info := eventInfo(withSnapshot(e))
		result.Event = &info
	}
	return result
}

func getQueryParamInsensitive(values url.Values, key string) string {
	key = strings.ToLower(key)
	for k, v := range values {
		if strings.ToLower(k) == key && len(v) > 0 {
			return v[0]
		}
	}
	return ""
}

func getFacets(query url.Values) map[string]string {
	facets := make(map[string]string)
	for key, values := range query {
		if slices.Contains(runtime.SupportedFacets, key) {
			if !searchFacetExcludeQueryParams[key] {
				facets[key] = values[0]
			}
		}
	}
	return facets
}
