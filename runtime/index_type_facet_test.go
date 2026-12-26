package runtime_test

import (
	"context"
	"io"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/search"
	"mokapi/safe"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// An app with one entry of every type that the search knows: HTTP, Kafka, MQTT, Websocket, LDAP, mail,
// event and config.
func newAppWithEveryType(t *testing.T) *runtime.App {
	logrus.SetOutput(io.Discard)

	app := runtime.New(&static.Config{Api: static.Api{
		Search: static.Search{Enabled: true, InMemory: true},
	}}, &dynamictest.Reader{})
	pool := safe.NewPool(context.Background())
	app.Start(pool)
	t.Cleanup(pool.Stop)

	toConfig := func(c any) *dynamic.Config {
		return dynamictest.NewConfig(c, dynamictest.WithInfo(dynamictest.NewConfigInfo()))
	}

	app.Http.Add(toConfig(openapitest.NewConfig("3.0", openapitest.WithInfo("foo", "", ""))))
	_, err := app.Kafka.Add(toConfig(asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))), enginetest.NewEngine())
	require.NoError(t, err)
	_, err = app.Mqtt.Add(toConfig(asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))), enginetest.NewEngine())
	require.NoError(t, err)
	_, err = app.Websocket.Add(toConfig(asyncapi3test.NewConfig(asyncapi3test.WithInfo("foo", "", ""))), enginetest.NewEngine())
	require.NoError(t, err)
	app.Ldap.Add(toConfig(&directory.Config{Info: directory.Info{Name: "foo"}}), enginetest.NewEngine())
	app.Mail.Add(toConfig(&mail.Config{Info: mail.Info{Name: "foo"}}))

	trait := events.NewTraits().WithNamespace("test").WithName("foo")
	app.Events.SetStore(10, trait)
	require.NoError(t, app.Events.Push(&eventstest.Event{Name: "foo", Api: "foo"}, trait))

	app.UpdateConfig(dynamic.ConfigEvent{
		Config: dynamictest.NewConfig(&openapi.Config{}, dynamictest.WithInfo(dynamictest.NewConfigInfo()), dynamictest.WithRaw([]byte(`{"name":"foo"}`))),
		Event:  dynamic.Create,
	})

	// 8 entries, 1 of each type
	waitSearchIndex(t, func() bool {
		r, err := app.Search(search.Request{Limit: 10})
		require.NoError(t, err)
		return r.Total == 8
	})
	return app
}

func TestIndex_TypeFacet(t *testing.T) {
	app := newAppWithEveryType(t)

	r, err := app.Search(search.Request{Limit: 10})
	require.NoError(t, err)

	require.ElementsMatch(t, []search.FacetValue{
		{Value: "HTTP", Count: 1},
		{Value: "Kafka", Count: 1},
		{Value: "MQTT", Count: 1},
		{Value: "Websocket", Count: 1},
		{Value: "LDAP", Count: 1},
		{Value: "Mail", Count: 1},
		{Value: "Event", Count: 1},
		{Value: "Config", Count: 1},
	}, r.Facets["type"])
}

func TestIndex_FilterByConfigType(t *testing.T) {
	app := newAppWithEveryType(t)

	r, err := app.Search(search.Request{Limit: 10, Facets: map[string]string{"type": "Config"}})
	require.NoError(t, err)

	require.Len(t, r.Results, 1)
	require.Equal(t, "Config", r.Results[0].Type)
}
