package runtime

import "mokapi/runtime/search"

// document is one entry of the search index.
type document struct {
	id   string
	data any
}

// documents keeps the order in which they were added.
type documents []document

func (d *documents) add(id string, data any) {
	*d = append(*d, document{id: id, data: data})
}

// serviceDocuments remembers which documents each service has in the search index, so a
// reload can delete exactly those that are gone. It has no lock: a store calls it only
// while holding its own.
type serviceDocuments struct {
	index search.Index
	ids   map[string]map[string]struct{}
}

func newServiceDocuments(index search.Index) *serviceDocuments {
	return &serviceDocuments{index: index, ids: map[string]map[string]struct{}{}}
}

// replace makes docs the only documents of service. Without documents the service is forgotten.
func (s *serviceDocuments) replace(service string, docs documents) {
	current := make(map[string]struct{}, len(docs))
	for _, d := range docs {
		current[d.id] = struct{}{}
	}

	for id := range s.ids[service] {
		if _, ok := current[id]; !ok {
			s.index.Delete(id)
		}
	}
	for _, d := range docs {
		s.index.Add(d.id, d.data)
	}

	if len(current) == 0 {
		delete(s.ids, service)
	} else {
		s.ids[service] = current
	}
}
