package events

import (
	"fmt"
	"mokapi/runtime/search"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	log "github.com/sirupsen/logrus"
)

type Handler interface {
	Push(data EventData, traits Traits) error
	// PushEvent stores the event like Push and returns it, so the caller knows its id.
	PushEvent(data EventData, traits Traits) (Event, error)
	// PushFrom stores the event under the id, time and cause of an origin that was reserved with
	// Begin before the work of the event started.
	PushFrom(origin Origin, data EventData, traits Traits) (Event, error)
	// Update re-indexes an event that was pushed before its data was complete.
	Update(data EventData)
	GetEvents(traits Traits) []Event
}

type EventData interface {
	Title() string
	// Size is the estimate of the bytes of the data the event keeps: bodies, headers, keys and
	// values, messages. It is only called when the memory is shown, never when the event is
	// stored. It is safe to call while the data is still written to.
	Size() int
}

// Failure tells why an event failed: Mokapi rejected it, or it failed in Mokapi, in a script or
// on the way to its receiver. A response that a script or an example returns on purpose is none.
type Failure struct {
	// Status is the short outcome, e.g. "404 Not Found" or "Rejected"
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// Rejected is the failure of an event for something that Mokapi refused to accept.
func Rejected(reason string) *Failure {
	return &Failure{Status: "Rejected", Reason: reason}
}

// FailureReporter is event data that can fail.
type FailureReporter interface {
	// Failure returns nil if the event did not fail. It is asked when the event is read, because
	// a log can get its error after it was stored, so it must be safe while the log is written to.
	Failure() *Failure
}

type StoreManager struct {
	stores []*store
	index  search.Index
	m      sync.RWMutex
}

func NewStoreManager(index search.Index) *StoreManager {
	return &StoreManager{index: index}
}

func (m *StoreManager) Push(data EventData, traits Traits) error {
	_, err := m.PushEvent(data, traits)
	return err
}

// PushEvent stores the event like Push and returns it, so the caller knows its id and time.
func (m *StoreManager) PushEvent(data EventData, traits Traits) (Event, error) {
	return m.PushFrom(Begin(""), data, traits)
}

func (m *StoreManager) PushFrom(origin Origin, data EventData, traits Traits) (Event, error) {
	m.m.RLock()
	defer m.m.RUnlock()

	if len(traits) == 0 {
		return Event{}, fmt.Errorf("empty traits not allowed")
	}
	score := 0
	var bestStore *store
	for _, s := range m.stores {
		if s.traits.Match(traits) {
			if bestStore == nil || len(s.traits) > score {
				bestStore = s
				score = len(s.traits)
			}
		}
	}

	if bestStore == nil {
		return Event{}, fmt.Errorf("no store found for %s", traits)
	}

	evt := NewEvent(origin, data, traits)

	if bestStore.indexed() {
		m.addToIndex(&evt)
	}

	removed := bestStore.Push(evt)
	if removed != nil && bestStore.indexed() && m.index != nil {
		m.index.Delete(removed.Id)
	}

	return evt, nil
}

// Update indexes the stored event of data again, after data has changed since Push. The write
// lock keeps lookup and indexing atomic against the eviction in PushEvent, so the document of
// an evicted event is not resurrected.
func (m *StoreManager) Update(data EventData) {
	m.m.Lock()
	defer m.m.Unlock()

	// Update runs for every item of a feed, skip the lookup when there is nothing to index
	if m.index == nil {
		return
	}

	for _, s := range m.stores {
		if evt, ok := s.find(data); ok {
			m.addToIndex(&evt)
			return
		}
	}
}

// removeFromIndex deletes the documents of the events in the store, they have no service anymore.
func (m *StoreManager) removeFromIndex(s *store) {
	if m.index == nil || !s.indexed() {
		return
	}
	for _, id := range s.ids() {
		m.index.Delete(id)
	}
}

func (m *StoreManager) SetStore(size int, traits Traits) {
	m.m.Lock()
	defer m.m.Unlock()

	m.stores = append(m.stores, &store{
		size:   size,
		traits: traits,
	})
}

// SetStreamStore adds a store for the messages of a stream. Its events are not indexed and a
// query returns them only if it names a streamId, so they never show up in the events of their
// request.
func (m *StoreManager) SetStreamStore(size int, traits Traits) {
	m.m.Lock()
	defer m.m.Unlock()

	m.stores = append(m.stores, &store{
		size:   size,
		traits: traits,
		stream: true,
	})
}

// SetUnindexedStore adds a store like SetStore, but its events are not added to the search index.
// For events that are shown in the dashboard only next to the event that caused them.
func (m *StoreManager) SetUnindexedStore(size int, traits Traits) {
	m.m.Lock()
	defer m.m.Unlock()

	m.stores = append(m.stores, &store{
		size:      size,
		traits:    traits,
		unindexed: true,
	})
}

func (m *StoreManager) GetStores(traits Traits) []StoreInfo {
	m.m.RLock()
	defer m.m.RUnlock()

	var result []StoreInfo
	for _, s := range m.stores {
		if s.traits.Match(traits) {
			result = append(result, StoreInfo{
				Traits:    s.traits,
				Size:      s.size,
				NumEvents: s.count(),
			})
		}
	}
	return result
}

// StoreUsage is what a store holds at the moment of the call.
type StoreUsage struct {
	Traits Traits
	// Stream is true for a store of stream messages
	Stream bool
	Events int
	// Max is the number of events the store keeps, negative if it never drops one
	Max int
	// Bytes is the estimate of the data of all events
	Bytes int
	// Newest holds the traits of the newest event, nil if the store has none
	Newest Traits
}

// Usage returns the usage of every store. The estimate goes through the events of a store after
// its lock is released: Push always builds a new slice, so the one taken here stays valid and
// recording an event never waits for the estimate.
func (m *StoreManager) Usage() []StoreUsage {
	m.m.RLock()
	stores := slices.Clone(m.stores)
	m.m.RUnlock()

	usage := make([]StoreUsage, 0, len(stores))
	for _, s := range stores {
		evts := s.snapshot()
		u := StoreUsage{Traits: s.traits, Stream: s.stream, Events: len(evts), Max: s.max()}
		for _, e := range evts {
			if e.Data != nil {
				u.Bytes += e.Data.Size()
			}
		}
		if len(evts) > 0 {
			u.Newest = evts[0].Traits
		}
		usage = append(usage, u)
	}
	return usage
}

func (m *StoreManager) GetEvents(traits Traits) []Event {
	m.m.RLock()
	defer m.m.RUnlock()

	events := make([]Event, 0)

	for _, s := range m.stores {
		if s.some(traits) {
			events = append(events, s.Events(traits)...)
		}
	}

	sort.SliceStable(events, func(i, j int) bool {
		return events[i].Time.After(events[j].Time)
	})

	return events
}

func (m *StoreManager) GetEvent(id string) Event {
	m.m.RLock()
	defer m.m.RUnlock()

	for _, s := range m.stores {
		if e, ok := s.findById(id); ok {
			return e
		}
	}
	return Event{}
}

func (m *StoreManager) ResetStores(traits Traits) {
	m.m.Lock()
	defer m.m.Unlock()

	i := 0 // output index
	for _, s := range m.stores {
		if !traits.Match(s.traits) {
			// copy and increment index
			m.stores[i] = s
			i++
		} else {
			log.Debugf("reset store %s", traits.String())
			m.removeFromIndex(s)
		}
	}
	// Prevent memory leak by erasing truncated values
	for j := i; j < len(m.stores); j++ {
		m.stores[j] = nil
	}
	m.stores = m.stores[:i]
}

type Event struct {
	Id     string    `json:"id"`
	Traits Traits    `json:"traits"`
	Data   EventData `json:"data"`
	// Time is the start of the event, not the moment it was stored
	Time time.Time `json:"time"`
	// CausedBy is the id of the event whose handler or script started this event
	CausedBy string `json:"causedBy,omitempty"`
}

// Origin is the identity of an event that is known before the event is stored: its id, the time
// it started and the event that caused it. Handlers and scripts that run for the event get the
// id, so what they do can point back to it.
type Origin struct {
	Id       string
	Time     time.Time
	CausedBy string
}

// Begin reserves the id and the start time of an event. causedBy is empty for a root event.
func Begin(causedBy string) Origin {
	return Origin{Id: uuid.New().String(), Time: time.Now(), CausedBy: causedBy}
}

type StoreInfo struct {
	Traits    Traits  `json:"traits"`
	Events    []Event `json:"events,omitempty"`
	Size      int     `json:"size"`
	NumEvents int     `json:"numEvents"`
}

func (e *Event) IsValid() bool {
	return len(e.Id) > 0
}

func NewEvent(origin Origin, data EventData, traits Traits) Event {
	return Event{
		Id:       origin.Id,
		Traits:   traits,
		Data:     data,
		Time:     origin.Time,
		CausedBy: origin.CausedBy,
	}
}
