package runtime_test

import (
	"io"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/config/static"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// eventStoreSizeCases are the entries of event.store and the number of events an API named "foo"
// keeps for them, one rule for all protocols: its own entry, else the default entry, else 100.
var eventStoreSizeCases = []struct {
	name     string
	store    map[string]static.Store
	expected int
}{
	{"entry with size", map[string]static.Store{"default": {Size: 100}, "foo": {Size: 2}}, 2},
	{"entry with only streamSize takes size of default", map[string]static.Store{"default": {Size: 3}, "foo": {StreamSize: 50}}, 3},
	{"default with only streamSize takes the built-in size", map[string]static.Store{"default": {StreamSize: 50}}, 100},
	{"negative size takes size of default", map[string]static.Store{"default": {Size: 4}, "foo": {Size: -1}}, 4},
	{"size 0 takes size of default", map[string]static.Store{"default": {Size: 5}, "foo": {Size: 0}}, 5},
	{"no entry takes size of default", map[string]static.Store{"default": {Size: 6}}, 6},
	{"no entries take the built-in size", nil, 100},
}

// pushesAndKeeps pushes more events than expected into the store of traits and returns how many
// the store keeps.
func pushesAndKeeps(t *testing.T, app *runtime.App, traits events.Traits, expected int) int {
	t.Helper()
	for range expected + 3 {
		require.NoError(t, app.Events.Push(&eventstest.Event{Name: "bar"}, traits))
	}
	return len(app.Events.GetEvents(traits))
}

func TestEventStoreSize(t *testing.T) {
	logrus.SetOutput(io.Discard)

	protocols := []struct {
		name string
		// add registers the API "foo" with the topic or channel "bar" (if the protocol has them)
		add func(app *runtime.App)
		// traits of the events of the API, the second one with the topic or channel
		api, inner events.Traits
	}{
		{
			name: "kafka",
			add: func(app *runtime.App) {
				_, err := app.Kafka.Add(getConfig("https://mokapi.io/a.yml", asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"), asyncapi3test.WithChannel("bar"))), enginetest.NewEngine())
				require.NoError(t, err)
			},
			api:   serviceTraits("kafka"),
			inner: serviceTraits("kafka").With("topic", "bar"),
		},
		{
			name: "mqtt",
			add: func(app *runtime.App) {
				_, err := app.Mqtt.Add(getConfig("https://mokapi.io/a.yml", asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"), asyncapi3test.WithChannel("bar"))), enginetest.NewEngine())
				require.NoError(t, err)
			},
			api:   serviceTraits("mqtt"),
			inner: serviceTraits("mqtt").With("topic", "bar"),
		},
		{
			name: "websocket",
			add: func(app *runtime.App) {
				_, err := app.Websocket.Add(getConfig("https://mokapi.io/a.yml", asyncapi3test.NewConfig(asyncapi3test.WithTitle("foo"), asyncapi3test.WithChannel("bar"))), enginetest.NewEngine())
				require.NoError(t, err)
			},
			api:   serviceTraits("websocket"),
			inner: serviceTraits("websocket").With("channel", "bar"),
		},
		{
			name: "ldap",
			add: func(app *runtime.App) {
				app.Ldap.Add(newLdapConfig("https://mokapi.io", &directory.Config{Info: directory.Info{Name: "foo"}}), enginetest.NewEngine())
			},
			api: serviceTraits("ldap"),
		},
		{
			name: "mail",
			add: func(app *runtime.App) {
				app.Mail.Add(newSmtpConfig("https://mokapi.io", &mail.Config{Info: mail.Info{Name: "foo"}}))
			},
			api: serviceTraits("mail"),
		},
	}

	for _, p := range protocols {
		for _, tc := range eventStoreSizeCases {
			t.Run(p.name+"/"+tc.name, func(t *testing.T) {
				app := runtime.New(&static.Config{Event: static.Event{Store: tc.store}}, &dynamictest.Reader{})
				p.add(app)

				require.Equal(t, tc.expected, pushesAndKeeps(t, app, p.api, tc.expected))
			})
			if p.inner.GetName() == "" {
				continue
			}
			t.Run(p.name+" topic or channel/"+tc.name, func(t *testing.T) {
				app := runtime.New(&static.Config{Event: static.Event{Store: tc.store}}, &dynamictest.Reader{})
				p.add(app)

				require.Equal(t, tc.expected, pushesAndKeeps(t, app, p.inner, tc.expected))
			})
		}
	}
}

// TestEventStoreSize_DefaultStores covers the stores that belong to no API (logs, jobs and the
// namespaces): they use the default entry.
func TestEventStoreSize_DefaultStores(t *testing.T) {
	testcases := []struct {
		name     string
		store    map[string]static.Store
		expected int
	}{
		{"default with size", map[string]static.Store{"default": {Size: 6}}, 6},
		{"default with only streamSize", map[string]static.Store{"default": {StreamSize: 50}}, 100},
		{"default with negative size", map[string]static.Store{"default": {Size: -1}}, 100},
		{"no entries", nil, 100},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			app := runtime.New(&static.Config{Event: static.Event{Store: tc.store}}, &dynamictest.Reader{})

			for _, namespace := range []string{"kafka", "mqtt", "websocket", "ldap", "mail", "job", "logs"} {
				require.Equal(t, tc.expected, pushesAndKeeps(t, app, events.NewTraits().WithNamespace(namespace), tc.expected), namespace)
			}
		})
	}
}
