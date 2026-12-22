package eventstest_test

import (
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHandler_PushAndGetEventsAreSafeForConcurrentUse(t *testing.T) {
	h := &eventstest.Handler{}
	traits := events.NewTraits().WithNamespace("test")

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			require.NoError(t, h.Push(&eventstest.Event{Name: "foo"}, traits))
		}()
		go func() {
			defer wg.Done()
			_ = h.GetEvents(traits)
		}()
	}
	wg.Wait()

	require.Len(t, h.GetEvents(traits), 10)
}

func TestHandler_GetEventsFiltersByTraits(t *testing.T) {
	h := &eventstest.Handler{}
	require.NoError(t, h.Push(&eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("a")))
	require.NoError(t, h.Push(&eventstest.Event{Name: "bar"}, events.NewTraits().WithNamespace("b")))

	result := h.GetEvents(events.NewTraits().WithNamespace("b"))

	require.Len(t, result, 1)
	require.Equal(t, "bar", result[0].Data.(*eventstest.Event).Name)
}

func TestHandler_PushFromKeepsTheOrigin(t *testing.T) {
	h := &eventstest.Handler{}
	origin := events.Begin("cause")

	evt, err := h.PushFrom(origin, &eventstest.Event{Name: "foo"}, events.NewTraits().WithNamespace("a"))

	require.NoError(t, err)
	require.Equal(t, origin.Id, evt.Id)
	require.Equal(t, "cause", evt.CausedBy)
	require.Equal(t, origin.Time, evt.Time)
	require.Equal(t, "cause", h.GetEvents(events.NewTraits().WithNamespace("a"))[0].CausedBy)
}
