package runtime_test

import (
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"sync"
	"testing"

	"mokapi/engine/enginetest"

	"github.com/stretchr/testify/require"
)

func TestApp_EventStores_SameNameInTwoProtocols(t *testing.T) {
	app := newEventStoreApp()
	app.Http.Add(newConfig(openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""),
		openapitest.WithPath("/pet"))))
	_, err := app.Kafka.Add(getConfig("https://mokapi.io/a.yml", asyncapi3test.NewConfig(
		asyncapi3test.WithTitle("foo"),
		asyncapi3test.WithChannel("orders"),
	)), enginetest.NewEngine())
	require.NoError(t, err)
	require.NoError(t, app.Events.Push(&eventstest.Event{Name: "get pet"}, events.NewTraits().WithNamespace("http").WithType("request").WithName("foo").With("path", "/pet")))
	require.NoError(t, app.Events.Push(&eventstest.Event{Name: "order"}, events.NewTraits().WithNamespace("kafka").WithName("foo").With("topic", "orders")))

	stores := app.EventStores()

	require.Equal(t, int64(10), stores.Default.Size)
	var kinds []string
	for _, g := range stores.Groups {
		if g.Name != "foo" {
			continue
		}
		require.Equal(t, int64(10), g.Size)
		require.Equal(t, "default", g.SizeFrom.Entry)
		for _, s := range g.Stores {
			if s.Events > 0 {
				kinds = append(kinds, g.Type+" "+s.Kind+" "+s.Name)
				require.Equal(t, 10, s.Max)
				require.Positive(t, s.Bytes)
			}
		}
	}
	require.ElementsMatch(t, []string{"http path /pet", "kafka topic orders"}, kinds)
}

func TestApp_EventStores_WhileEventsArePushed(t *testing.T) {
	app := newEventStoreApp()
	app.Http.Add(newConfig(openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""),
		openapitest.WithPath("/pet"))))
	traits := events.NewTraits().WithNamespace("http").WithType("request").WithName("foo").With("path", "/pet")

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			_ = app.Events.Push(&eventstest.Event{Name: "get pet"}, traits)
		}
	}()
	for i := 0; i < 200; i++ {
		_ = app.EventStores()
	}
	wg.Wait()
}
