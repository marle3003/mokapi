package events_test

import (
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestStoreManager_Usage(t *testing.T) {
	t.Run("store without events", func(t *testing.T) {
		sm := &events.StoreManager{}
		traits := events.NewTraits().WithNamespace("foo")
		sm.SetStore(5, traits)

		usage := sm.Usage()

		require.Equal(t, []events.StoreUsage{{Traits: traits, Max: 5}}, usage)
	})

	t.Run("events, bytes and traits of the newest event", func(t *testing.T) {
		sm := &events.StoreManager{}
		store := events.NewTraits().WithNamespace("foo").WithName("api")
		sm.SetStore(5, store)
		require.NoError(t, sm.Push(&eventstest.Event{Name: "first", Api: "a"}, events.NewTraits().WithNamespace("foo").WithName("api").With("n", "1")))
		require.NoError(t, sm.Push(&eventstest.Event{Name: "second", Api: "ab"}, events.NewTraits().WithNamespace("foo").WithName("api").With("n", "2")))

		usage := sm.Usage()

		require.Len(t, usage, 1)
		require.Equal(t, 2, usage[0].Events)
		require.Equal(t, len("first")+1+len("second")+2, usage[0].Bytes)
		require.Equal(t, "2", usage[0].Newest.Get("n"))
	})

	t.Run("event without data counts no bytes", func(t *testing.T) {
		sm := &events.StoreManager{}
		traits := events.NewTraits().WithNamespace("foo")
		sm.SetStore(5, traits)
		require.NoError(t, sm.Push(nil, traits))

		usage := sm.Usage()

		require.Equal(t, 1, usage[0].Events)
		require.Equal(t, 0, usage[0].Bytes)
	})

	t.Run("maximum is the one the store uses", func(t *testing.T) {
		sm := &events.StoreManager{}
		sm.SetStore(0, events.NewTraits().WithNamespace("a"))
		sm.SetStore(-1, events.NewTraits().WithNamespace("b"))
		sm.SetStreamStore(7, events.NewTraits().WithNamespace("c"))

		usage := sm.Usage()

		require.Equal(t, 20, usage[0].Max)
		require.Equal(t, -1, usage[1].Max)
		require.Equal(t, 7, usage[2].Max)
		require.True(t, usage[2].Stream)
		require.False(t, usage[0].Stream)
	})

	t.Run("evicted events are not counted", func(t *testing.T) {
		sm := &events.StoreManager{}
		traits := events.NewTraits().WithNamespace("foo")
		sm.SetStore(1, traits)
		require.NoError(t, sm.Push(&eventstest.Event{Name: "old"}, traits))
		require.NoError(t, sm.Push(&eventstest.Event{Name: "new"}, traits))

		usage := sm.Usage()

		require.Equal(t, 1, usage[0].Events)
		require.Equal(t, len("new"), usage[0].Bytes)
	})

	t.Run("while events are pushed and stores reset", func(t *testing.T) {
		sm := &events.StoreManager{}
		traits := events.NewTraits().WithNamespace("foo")
		sm.SetStore(10, traits)

		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				_ = sm.Push(&eventstest.Event{Name: "event"}, traits)
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				sm.ResetStores(events.NewTraits().WithNamespace("bar"))
				sm.SetStore(10, events.NewTraits().WithNamespace("bar"))
			}
		}()
		for i := 0; i < 500; i++ {
			_ = sm.Usage()
		}
		wg.Wait()
	})
}
