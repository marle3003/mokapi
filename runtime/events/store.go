package events

import "sync"

const defaultSize = 20

type store struct {
	size   int
	events []Event
	traits Traits
	// stream marks a store of stream messages, see StoreManager.SetStreamStore
	stream bool
	// unindexed marks a store whose events stay out of the search index, see StoreManager.SetUnindexedStore
	unindexed bool
	m         sync.RWMutex
}

// indexed reports whether the events of the store are added to the search index.
func (s *store) indexed() bool {
	return !s.stream && !s.unindexed
}

// max is the number of events the store keeps. A store without a size keeps defaultSize events, a
// negative size never drops one.
func (s *store) max() int {
	if s.size == 0 {
		return defaultSize
	}
	return s.size
}

func (s *store) Push(e Event) *Event {
	s.m.Lock()
	defer s.m.Unlock()

	var removed *Event
	if len(s.events) == s.max() {
		removed = &s.events[len(s.events)-1]
		s.events = s.events[0 : len(s.events)-1]
	}
	// prepend
	s.events = append([]Event{e}, s.events...)

	return removed
}

// ids returns the ids of all stored events.
func (s *store) ids() []string {
	s.m.RLock()
	defer s.m.RUnlock()

	ids := make([]string, len(s.events))
	for i, e := range s.events {
		ids[i] = e.Id
	}
	return ids
}

func (s *store) Events(traits Traits) []Event {
	s.m.RLock()
	defer s.m.RUnlock()

	var events []Event
	for _, e := range s.events {
		if e.Traits.Contains(traits) {
			events = append(events, e)
		}
	}
	return events
}

// find returns the event that holds exactly this data (same pointer).
func (s *store) find(data EventData) (Event, bool) {
	s.m.RLock()
	defer s.m.RUnlock()

	for _, e := range s.events {
		if e.Data == data {
			return e, true
		}
	}
	return Event{}, false
}

func (s *store) findById(id string) (Event, bool) {
	s.m.RLock()
	defer s.m.RUnlock()

	for _, e := range s.events {
		if e.Id == id {
			return e, true
		}
	}
	return Event{}, false
}

// snapshot returns the stored events, newest first. The slice is never changed afterwards, Push
// builds a new one, so it is safe to read without the lock.
func (s *store) snapshot() []Event {
	s.m.RLock()
	defer s.m.RUnlock()

	return s.events
}

func (s *store) count() int {
	s.m.RLock()
	defer s.m.RUnlock()

	return len(s.events)
}

// some reports whether the store can hold events for the query: none of its traits contradicts
// the query and, for a stream store, the query names a stream.
func (s *store) some(traits Traits) bool {
	if s.stream {
		if _, ok := traits[streamId]; !ok {
			return false
		}
	}
	for key, value := range s.traits {
		if queried, ok := traits[key]; ok && queried != value {
			return false
		}
	}
	return true
}
