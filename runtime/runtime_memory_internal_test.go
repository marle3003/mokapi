package runtime

import (
	"mokapi/config/static"
	"mokapi/engine/common"
	"mokapi/runtime/events"
	"testing"

	"github.com/stretchr/testify/require"
)

func usageOf(traits events.Traits, eventCount, max, bytes int) events.StoreUsage {
	return events.StoreUsage{Traits: traits, Events: eventCount, Max: max, Bytes: bytes}
}

func apiTraits(namespace, name string) events.Traits {
	return events.NewTraits().WithNamespace(namespace).WithName(name)
}

func findGroup(t *testing.T, groups []EventStoreGroup, typ, name string) EventStoreGroup {
	t.Helper()
	for _, g := range groups {
		if g.Type == typ && g.Name == name {
			return g
		}
	}
	require.FailNow(t, "group not found", "%s %q", typ, name)
	return EventStoreGroup{}
}

func TestGroupEventStores_PerTypeAndName(t *testing.T) {
	usage := []events.StoreUsage{
		usageOf(apiTraits("http", "Shop").With("type", "request"), 1, 100, 10),
		usageOf(apiTraits("kafka", "Shop"), 2, 100, 20),
		usageOf(apiTraits("mqtt", "Shop"), 3, 100, 30),
	}

	groups := groupEventStores(usage, static.Event{}, nil)

	require.Len(t, groups, 3)
	require.Equal(t, 10, findGroup(t, groups, "http", "Shop").Stores[0].Bytes)
	require.Equal(t, 20, findGroup(t, groups, "kafka", "Shop").Stores[0].Bytes)
	require.Equal(t, 30, findGroup(t, groups, "mqtt", "Shop").Stores[0].Bytes)
}

func TestGroupEventStores_Kinds(t *testing.T) {
	testcases := []struct {
		name   string
		usage  events.StoreUsage
		typ    string
		group  string
		kind   string
		store  string
		events int
		max    int
		bytes  int
	}{
		{
			name:  "http path",
			usage: usageOf(apiTraits("http", "Shop").With("type", "request").With("path", "/pet"), 90, 500, 5000),
			typ:   "http", group: "Shop", kind: "path", store: "/pet", events: 90, max: 500, bytes: 5000,
		},
		{
			name:  "http webhook",
			usage: usageOf(apiTraits("http", "Shop").With("type", "request").With("webhook", "newPet"), 1, 500, 5),
			typ:   "http", group: "Shop", kind: "webhook", store: "newPet", events: 1, max: 500, bytes: 5,
		},
		{
			name:  "http requests without a path",
			usage: usageOf(apiTraits("http", "Shop").With("type", "request"), 3, 500, 6144),
			typ:   "http", group: "Shop", kind: "none", events: 3, max: 500, bytes: 6144,
		},
		{
			name:  "kafka topic",
			usage: usageOf(apiTraits("kafka", "Orders").With("topic", "orders"), 2, 50, 20),
			typ:   "kafka", group: "Orders", kind: "topic", store: "orders", events: 2, max: 50, bytes: 20,
		},
		{
			name:  "kafka events without a topic",
			usage: usageOf(apiTraits("kafka", "Orders"), 0, 50, 0),
			typ:   "kafka", group: "Orders", kind: "none", max: 50,
		},
		{
			name:  "mqtt topic",
			usage: usageOf(apiTraits("mqtt", "Sensors").With("topic", "a/b"), 1, 50, 7),
			typ:   "mqtt", group: "Sensors", kind: "topic", store: "a/b", events: 1, max: 50, bytes: 7,
		},
		{
			name:  "websocket channel",
			usage: usageOf(apiTraits("websocket", "Chat").With("channel", "room"), 1, 50, 7),
			typ:   "websocket", group: "Chat", kind: "channel", store: "room", events: 1, max: 50, bytes: 7,
		},
		{
			name:  "ldap",
			usage: usageOf(apiTraits("ldap", "Directory"), 1, 50, 7),
			typ:   "ldap", group: "Directory", kind: "none", events: 1, max: 50, bytes: 7,
		},
		{
			name:  "mail",
			usage: usageOf(apiTraits("mail", "Mailserver"), 1, 50, 7),
			typ:   "mail", group: "Mailserver", kind: "none", events: 1, max: 50, bytes: 7,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			groups := groupEventStores([]events.StoreUsage{tc.usage}, static.Event{}, nil)

			g := findGroup(t, groups, tc.typ, tc.group)
			require.Equal(t, []EventStoreUsage{{Kind: tc.kind, Name: tc.store, Events: tc.events, Max: tc.max, Bytes: tc.bytes}}, g.Stores)
		})
	}
}

func TestGroupEventStores_StreamStoreHasStreamSizeAsMaximum(t *testing.T) {
	u := usageOf(apiTraits("http", "Chat").With("type", "stream").With("path", "/events"), 640, 1000, 524288)
	u.Stream = true

	groups := groupEventStores([]events.StoreUsage{u}, static.Event{}, nil)

	require.Equal(t, []EventStoreUsage{{Kind: "stream", Name: "/events", Events: 640, Max: 1000, Bytes: 524288}}, findGroup(t, groups, "http", "Chat").Stores)
}

func TestGroupEventStores_StoresOfOneApiShareAGroup(t *testing.T) {
	usage := []events.StoreUsage{
		usageOf(apiTraits("http", "Shop").With("type", "request"), 1, 10, 1),
		usageOf(apiTraits("http", "Shop").With("type", "request").With("path", "/a"), 2, 10, 2),
		usageOf(apiTraits("http", "Shop").With("type", "request").With("path", "/b"), 3, 10, 3),
	}

	groups := groupEventStores(usage, static.Event{}, nil)

	require.Len(t, groups, 1)
	require.Len(t, groups[0].Stores, 3)
}

func TestGroupEventStores_StoresWithoutAnApi(t *testing.T) {
	usage := []events.StoreUsage{
		usageOf(events.NewTraits(), 4, 100, 40),                       // log lines without a namespace
		usageOf(events.NewTraits().WithNamespace("logs"), 5, 100, 50), // log lines with it
		usageOf(events.NewTraits().WithNamespace("http").WithType("client"), 6, 100, 60),
		usageOf(events.NewTraits().WithNamespace("http").WithType("request"), 7, 100, 70),
		usageOf(events.NewTraits().WithNamespace("kafka"), 8, 100, 80),
		usageOf(events.NewTraits().WithNamespace("job"), 9, 100, 90), // the shared store of jobs has no jobId
	}

	groups := groupEventStores(usage, static.Event{}, nil)

	log := findGroup(t, groups, "log", "")
	require.Equal(t, []EventStoreUsage{
		{Kind: "none", Events: 4, Max: 100, Bytes: 40},
		{Kind: "none", Events: 5, Max: 100, Bytes: 50},
	}, log.Stores)

	client := findGroup(t, groups, "httpClient", "")
	require.Equal(t, []EventStoreUsage{{Kind: "none", Events: 6, Max: 100, Bytes: 60}}, client.Stores)

	other := findGroup(t, groups, "other", "")
	require.Equal(t, []EventStoreUsage{
		{Kind: "none", Name: "http", Events: 7, Max: 100, Bytes: 70},
		{Kind: "none", Name: "kafka", Events: 8, Max: 100, Bytes: 80},
		{Kind: "none", Name: "job", Events: 9, Max: 100, Bytes: 90},
	}, other.Stores)
	require.Len(t, groups, 3)
}

func TestGroupEventStores_Jobs(t *testing.T) {
	jobTraits := func(id string) events.Traits { return events.NewTraits().WithNamespace("job").With("jobId", id) }
	removed := usageOf(jobTraits("old-0"), 2, 100, 20)
	removed.Newest = events.NewTraits().WithNamespace("job").WithName("cleanup").With("jobId", "old-0")
	removedWithoutEvents := usageOf(jobTraits("gone-0"), 0, 100, 0)

	usage := []events.StoreUsage{
		usageOf(jobTraits("a-0"), 1, 100, 10),
		usageOf(jobTraits("b-0"), 1, 100, 11),
		usageOf(jobTraits("b-1"), 1, 100, 12),
		removed,
		removedWithoutEvents,
	}
	jobs := []common.JobInfo{
		{Id: "a-0", Name: "sync"},
		{Id: "b-0", Name: "report"},
		{Id: "b-1", Name: "report"},
	}

	groups := groupEventStores(usage, static.Event{}, jobs)

	require.Equal(t, []EventStoreUsage{{Kind: "job", Name: "sync", Events: 1, Max: 100, Bytes: 10}}, findGroup(t, groups, "job", "sync").Stores)
	require.Len(t, findGroup(t, groups, "job", "report").Stores, 2)
	require.Equal(t, 20, findGroup(t, groups, "job", "cleanup").Stores[0].Bytes, "removed job is named by its newest event")
	require.Equal(t, 0, findGroup(t, groups, "job", "gone-0").Stores[0].Bytes, "removed job without events is named by its id")
}

func TestGroupEventStores_SizeAndOrigin(t *testing.T) {
	cfg := static.Event{Store: map[string]static.Store{
		"default": {Size: 500, StreamSize: 2000},
		"Shop":    {Size: 20},
		"Chat":    {Size: 0, StreamSize: 30},
	}}
	usage := []events.StoreUsage{
		usageOf(apiTraits("http", "Shop").With("type", "request"), 0, 20, 0),
		usageOf(apiTraits("kafka", "Orders"), 0, 500, 0),
		usageOf(apiTraits("http", "Chat").With("type", "request"), 0, 500, 0),
		usageOf(events.NewTraits().WithNamespace("logs"), 0, 500, 0),
	}

	groups := groupEventStores(usage, cfg, nil)

	shop := findGroup(t, groups, "http", "Shop")
	require.Equal(t, int64(20), shop.Size)
	require.Equal(t, int64(2000), shop.StreamSize)
	require.Equal(t, SizeFrom{Entry: "api", Key: "event.store.Shop.size"}, shop.SizeFrom)

	orders := findGroup(t, groups, "kafka", "Orders")
	require.Equal(t, int64(500), orders.Size)
	require.Equal(t, int64(0), orders.StreamSize, "only HTTP has a stream size")
	require.Equal(t, SizeFrom{Entry: "default", Key: "event.store.default.size"}, orders.SizeFrom)

	chat := findGroup(t, groups, "http", "Chat")
	require.Equal(t, int64(30), chat.StreamSize)
	require.Equal(t, "default", chat.SizeFrom.Entry)

	logs := findGroup(t, groups, "log", "")
	require.Equal(t, int64(500), logs.Size, "stores without an API use the default")
	require.Equal(t, "default", logs.SizeFrom.Entry)
}

func TestGroupEventStores_BuiltInSizeHasNoKey(t *testing.T) {
	usage := []events.StoreUsage{usageOf(apiTraits("kafka", "Orders"), 0, 100, 0)}

	groups := groupEventStores(usage, static.Event{}, nil)

	require.Equal(t, SizeFrom{Entry: "builtin"}, groups[0].SizeFrom)
	require.Equal(t, int64(100), groups[0].Size)
}

func TestDefaultEventStoreSize(t *testing.T) {
	t.Run("entry", func(t *testing.T) {
		s := defaultEventStoreSize(static.Event{Store: map[string]static.Store{"default": {Size: 500, StreamSize: 2000}}})
		require.Equal(t, EventStoreSize{Size: 500, StreamSize: 2000, SizeFrom: SizeFrom{Entry: "default", Key: "event.store.default.size"}}, s)
	})
	t.Run("built in", func(t *testing.T) {
		s := defaultEventStoreSize(static.Event{})
		require.Equal(t, EventStoreSize{Size: 100, StreamSize: 1000, SizeFrom: SizeFrom{Entry: "builtin"}}, s)
	})
}
