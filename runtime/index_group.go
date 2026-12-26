package runtime

import (
	"fmt"
	"mokapi/runtime/search"
	"regexp"
	"slices"
	"strings"

	"github.com/blevesearch/bleve/v2"
	bleveSearch "github.com/blevesearch/bleve/v2/search"
	"github.com/blevesearch/bleve/v2/search/query"
)

// The groups come from the indexed field type, no document needs a field of its own: an event has
// the type "event", a configuration file "config" and everything else is defined.
const (
	typeEvent  = "event"
	typeConfig = "config"
)

// searchProtocols are the protocols of the filter. A definition has the protocol as its type, an
// event as its namespace. Other namespaces, e.g. of job runs, belong to no protocol.
var searchProtocols = []string{"http", "kafka", "mqtt", "websocket", "ldap", "mail"}

// namespaceFacetSize leaves room for the namespaces that are no protocol.
const namespaceFacetSize = 20

// fieldsWithoutText are the filters of a search. They are no text that matched the query.
var fieldsWithoutText = []string{"type", "traits.namespace"}

var urlWord = regexp.MustCompile(`(?i)(^|\s)([+-]?)(https?://\S+)`)

// quoteUrls makes a word that starts with http:// or https:// a phrase, because the query syntax
// reads the colon as the end of a field name. Words inside quotes and after a field name stay.
func quoteUrls(text string) string {
	parts := strings.Split(text, `"`)
	// every second part is inside quotes
	for i := 0; i < len(parts); i += 2 {
		parts[i] = urlWord.ReplaceAllString(parts[i], `$1$2"$3"`)
	}
	return strings.Join(parts, `"`)
}

// groupOf returns the group of the documents that have the type.
func groupOf(docType string) string {
	switch docType {
	case typeEvent:
		return search.GroupRecorded
	case typeConfig:
		return search.GroupFiles
	default:
		return search.GroupDefined
	}
}

func groupQuery(group string) (query.Query, error) {
	switch group {
	case search.GroupRecorded:
		return typeQuery(typeEvent), nil
	case search.GroupFiles:
		return typeQuery(typeConfig), nil
	case search.GroupDefined:
		defined := bleve.NewBooleanQuery()
		defined.AddMust(bleve.NewMatchAllQuery())
		defined.AddMustNot(bleve.NewDisjunctionQuery(typeQuery(typeEvent), typeQuery(typeConfig)))
		return defined, nil
	default:
		return nil, &search.ErrInvalidRequest{Message: fmt.Sprintf("unknown group %q", group)}
	}
}

func typeQuery(docType string) query.Query {
	q := bleve.NewMatchPhraseQuery(docType)
	q.SetField("type")
	return q
}

// protocolQuery matches the definitions and the events of the protocol. Something that is no
// protocol matches nothing.
func protocolQuery(protocol string) query.Query {
	protocol = strings.ToLower(protocol)
	if !slices.Contains(searchProtocols, protocol) {
		return bleve.NewMatchNoneQuery()
	}
	namespace := bleve.NewMatchPhraseQuery(protocol)
	namespace.SetField("traits.namespace")
	return bleve.NewDisjunctionQuery(typeQuery(protocol), namespace)
}

// requestFilters returns the queries of the group, the protocol and the facets of the request.
func requestFilters(r search.Request) ([]query.Query, error) {
	var filters []query.Query
	if r.Group != "" {
		q, err := groupQuery(r.Group)
		if err != nil {
			return nil, err
		}
		filters = append(filters, q)
	}
	if r.Protocol != "" {
		filters = append(filters, protocolQuery(r.Protocol))
	}
	for name, val := range r.Facets {
		facet := bleve.NewMatchPhraseQuery(val)
		facet.SetField(name)
		filters = append(filters, facet)
	}
	return filters, nil
}

// sortOrder sorts the recorded events newest first and everything else by score.
func sortOrder(group string) bleveSearch.SortOrder {
	if group == search.GroupRecorded {
		return bleveSearch.SortOrder{
			&bleveSearch.SortField{Field: "_time", Desc: true, Type: bleveSearch.SortFieldAsDate},
			&bleveSearch.SortDocID{},
		}
	}
	return bleveSearch.SortOrder{&bleveSearch.SortScore{Desc: true}, &bleveSearch.SortDocID{}}
}

// matchedText returns the text that matched the query. The fields come in the same order for
// every search, and the filters give no text.
func matchedText(fragments bleveSearch.FieldFragmentMap) []string {
	const maxFields = 4

	var text []string
	for _, field := range sortedKeys(fragments) {
		if slices.Contains(fieldsWithoutText, field) {
			continue
		}
		if len(text) >= maxFields {
			break
		}
		text = append(text, fragments[field]...)
	}
	return text
}

func sortedKeys(fragments bleveSearch.FieldFragmentMap) []string {
	keys := make([]string, 0, len(fragments))
	for k := range fragments {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// searchFacets counts the results of the query. type is the old facet, group follows the
// protocol, protocol only the query.
func (s *SearchIndex) searchFacets(queryClauses []query.Query, protocol string) (map[string][]search.FacetValue, error) {
	sr := bleve.NewSearchRequest(bleve.NewConjunctionQuery(queryClauses...))
	sr.Size = 0
	sr.AddFacet("type", bleve.NewFacetRequest("type", typeFacetSize))
	sr.AddFacet("traits.namespace", bleve.NewFacetRequest("traits.namespace", namespaceFacetSize))
	result, err := s.idx.Search(sr)
	if err != nil {
		return nil, err
	}
	typeFacet := result.Facets["type"]
	types := termCounts(typeFacet)

	groups := types
	if protocol != "" {
		sr := bleve.NewSearchRequest(bleve.NewConjunctionQuery(append(slices.Clone(queryClauses), protocolQuery(protocol))...))
		sr.Size = 0
		sr.AddFacet("type", bleve.NewFacetRequest("type", typeFacetSize))
		result, err := s.idx.Search(sr)
		if err != nil {
			return nil, err
		}
		groups = termCounts(result.Facets["type"])
	}

	return map[string][]search.FacetValue{
		"type":     typeFacetValues(typeFacet),
		"group":    groupFacetValues(groups),
		"protocol": protocolFacetValues(types, termCounts(result.Facets["traits.namespace"])),
	}, nil
}

// typeFacetValues lists the types in the order of the facet, the most results first.
func typeFacetValues(facet *bleveSearch.FacetResult) []search.FacetValue {
	if facet == nil {
		return nil
	}
	var values []search.FacetValue
	for _, term := range facet.Terms.Terms() {
		values = append(values, getTypeFacet(term))
	}
	return values
}

func termCounts(facet *bleveSearch.FacetResult) map[string]int {
	counts := map[string]int{}
	if facet == nil {
		return counts
	}
	for _, term := range facet.Terms.Terms() {
		counts[term.Term] = term.Count
	}
	return counts
}

func groupFacetValues(types map[string]int) []search.FacetValue {
	counts := map[string]int{}
	for docType, count := range types {
		counts[groupOf(docType)] += count
	}
	groups := []string{search.GroupRecorded, search.GroupDefined, search.GroupFiles}
	values := make([]search.FacetValue, len(groups))
	for i, g := range groups {
		values[i] = search.FacetValue{Value: g, Count: counts[g]}
	}
	return values
}

// protocolFacetValues counts the definitions of a protocol (its type) and its events (its namespace).
func protocolFacetValues(types, namespaces map[string]int) []search.FacetValue {
	var values []search.FacetValue
	for _, p := range searchProtocols {
		if count := types[p] + namespaces[p]; count > 0 {
			values = append(values, search.FacetValue{Value: p, Count: count})
		}
	}
	return values
}
