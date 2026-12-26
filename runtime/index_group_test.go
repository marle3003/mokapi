package runtime_test

import (
	"errors"
	"mokapi/config/dynamic"
	"mokapi/config/dynamic/dynamictest"
	"mokapi/engine/enginetest"
	"mokapi/providers/asyncapi3/asyncapi3test"
	"mokapi/providers/directory"
	"mokapi/providers/mail"
	"mokapi/providers/openapi"
	"mokapi/providers/openapi/openapitest"
	"mokapi/runtime"
	"mokapi/runtime/events"
	"mokapi/runtime/search"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fieldsEvent is an event with the indexed fields the test names.
type fieldsEvent struct {
	title  string
	fields map[string]any
}

func (e *fieldsEvent) Title() string { return e.title }

func (e *fieldsEvent) IndexFields() map[string]any { return e.fields }

// newGroupApp is an app with a service of every protocol and one config file (11 documents:
// 6 defined, 4 recorded, 1 file). The recorded events belong to http, kafka and mqtt, the fourth
// is a job run without a protocol. Every document contains the word "foo".
func newGroupApp(t *testing.T) *runtime.App {
	app := newReloadApp(t)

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

	// the oldest first, so the newest is "job"
	start := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	for i, namespace := range []string{"http", "kafka", "mqtt", "job"} {
		traits := events.NewTraits().WithNamespace(namespace).WithName("foo")
		app.Events.SetStore(10, traits)
		origin := events.Origin{Id: namespace, Time: start.Add(time.Duration(i) * time.Microsecond)}
		_, err := app.Events.PushFrom(origin, &fieldsEvent{title: namespace + " event", fields: map[string]any{"name": "foo"}}, traits)
		require.NoError(t, err)
	}

	app.UpdateConfig(dynamic.ConfigEvent{
		Config: dynamictest.NewConfig(&openapi.Config{}, dynamictest.WithInfo(dynamictest.NewConfigInfo()), dynamictest.WithRaw([]byte(`{"name":"foo"}`))),
		Event:  dynamic.Create,
	})

	waitSearchIndex(t, func() bool {
		r, err := app.Search(search.Request{Limit: 20})
		require.NoError(t, err)
		return r.Total == 11
	})
	return app
}

func searchGroup(t *testing.T, app *runtime.App, group, protocol string) search.Result {
	t.Helper()
	r, err := app.Search(search.Request{Limit: 20, Group: group, Protocol: protocol})
	require.NoError(t, err)
	return r
}

func titlesOf(r search.Result) []string {
	var titles []string
	for _, item := range r.Results {
		titles = append(titles, item.Title)
	}
	return titles
}

func TestIndex_Group(t *testing.T) {
	app := newGroupApp(t)

	testcases := []struct {
		group string
		total uint64
		types map[string]int
	}{
		{group: "recorded", total: 4, types: map[string]int{"Event": 4}},
		{group: "defined", total: 6, types: map[string]int{"HTTP": 1, "Kafka": 1, "MQTT": 1, "Websocket": 1, "LDAP": 1, "Mail": 1}},
		{group: "files", total: 1, types: map[string]int{"Config": 1}},
		{group: "", total: 11},
	}

	for _, tc := range testcases {
		t.Run("group "+tc.group, func(t *testing.T) {
			r := searchGroup(t, app, tc.group, "")

			require.Equal(t, tc.total, r.Total)
			require.Len(t, r.Results, int(tc.total))
			types := map[string]int{}
			for _, item := range r.Results {
				types[item.Type]++
			}
			if tc.types != nil {
				require.Equal(t, tc.types, types)
			}
		})
	}
}

func TestIndex_Protocol(t *testing.T) {
	app := newGroupApp(t)

	testcases := []struct {
		name     string
		group    string
		protocol string
		want     []string
	}{
		{name: "http is the service and its event", protocol: "http", want: []string{"foo", "http event"}},
		{name: "kafka", protocol: "kafka", want: []string{"foo", "kafka event"}},
		{name: "websocket has no event", protocol: "websocket", want: []string{"foo"}},
		{name: "case is ignored", protocol: "HTTP", want: []string{"foo", "http event"}},
		{name: "protocol and recorded", group: "recorded", protocol: "mqtt", want: []string{"mqtt event"}},
		{name: "protocol and defined", group: "defined", protocol: "mqtt", want: []string{"foo"}},
		{name: "protocol and files", group: "files", protocol: "http", want: nil},
		{name: "a job run is no protocol", protocol: "job", want: nil},
		{name: "unknown protocol", protocol: "gopher", want: nil},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			r := searchGroup(t, app, tc.group, tc.protocol)

			require.ElementsMatch(t, tc.want, titlesOf(r))
			require.Equal(t, uint64(len(tc.want)), r.Total)
		})
	}
}

// the parameter group and a type in the text restrict the results together
func TestIndex_GroupAndTypeInTheText(t *testing.T) {
	app := newGroupApp(t)

	r, err := app.Search(search.Request{QueryText: "+type:event", Group: search.GroupRecorded, Limit: 20})
	require.NoError(t, err)
	require.Equal(t, uint64(4), r.Total)

	r, err = app.Search(search.Request{QueryText: "+type:event", Group: search.GroupDefined, Limit: 20})
	require.NoError(t, err)
	require.Equal(t, uint64(0), r.Total)
}

func TestIndex_UnknownGroup(t *testing.T) {
	app := newGroupApp(t)

	_, err := app.Search(search.Request{Limit: 10, Group: "archived"})

	var invalid *search.ErrInvalidRequest
	require.True(t, errors.As(err, &invalid), "got %v", err)
	require.Contains(t, err.Error(), "archived")
}

func TestIndex_InvalidQuery(t *testing.T) {
	app := newGroupApp(t)

	for _, text := range []string{`"foo`, "type:"} {
		t.Run(text, func(t *testing.T) {
			_, err := app.Search(search.Request{QueryText: text, Limit: 10})

			var invalid *search.ErrInvalidRequest
			require.True(t, errors.As(err, &invalid), "got %v", err)
		})
	}
}

func TestIndex_GroupAndProtocolFacets(t *testing.T) {
	app := newGroupApp(t)

	groupCounts := func(r search.Result) map[string]int {
		counts := map[string]int{}
		for _, f := range r.Facets["group"] {
			counts[f.Value] = f.Count
		}
		return counts
	}
	protocolCounts := func(r search.Result) map[string]int {
		counts := map[string]int{}
		for _, f := range r.Facets["protocol"] {
			counts[f.Value] = f.Count
		}
		return counts
	}
	allProtocols := map[string]int{"http": 2, "kafka": 2, "mqtt": 2, "websocket": 1, "ldap": 1, "mail": 1}

	t.Run("without a protocol", func(t *testing.T) {
		r := searchGroup(t, app, "", "")

		require.Equal(t, map[string]int{"recorded": 4, "defined": 6, "files": 1}, groupCounts(r))
		require.Equal(t, allProtocols, protocolCounts(r))
	})

	t.Run("group is listed in a fixed order", func(t *testing.T) {
		r := searchGroup(t, app, "", "")

		require.Equal(t, []search.FacetValue{
			{Value: "recorded", Count: 4},
			{Value: "defined", Count: 6},
			{Value: "files", Count: 1},
		}, r.Facets["group"])
	})

	t.Run("group respects the protocol, protocol does not", func(t *testing.T) {
		r := searchGroup(t, app, "recorded", "http")

		require.Equal(t, map[string]int{"recorded": 1, "defined": 1, "files": 0}, groupCounts(r))
		require.Equal(t, allProtocols, protocolCounts(r))
	})

	t.Run("both respect the query", func(t *testing.T) {
		r, err := app.Search(search.Request{QueryText: "kafka", Limit: 20, Protocol: "kafka"})
		require.NoError(t, err)

		require.Equal(t, map[string]int{"recorded": 1, "defined": 1, "files": 0}, groupCounts(r))
		require.Equal(t, map[string]int{"kafka": 2}, protocolCounts(r))
	})

	t.Run("the number of a chip is the number of its results", func(t *testing.T) {
		for _, protocol := range []string{"", "http", "kafka", "mqtt", "websocket", "ldap", "mail", "unknown"} {
			for _, group := range []string{"recorded", "defined", "files"} {
				r := searchGroup(t, app, group, protocol)
				chips := groupCounts(searchGroup(t, app, "", protocol))

				require.Equal(t, chips[group], int(r.Total), "group %s, protocol %q", group, protocol)
				require.Len(t, r.Results, int(r.Total), "group %s, protocol %q", group, protocol)
			}
		}
	})
}

func TestIndex_RecordedIsSortedNewestFirst(t *testing.T) {
	app := newGroupApp(t)

	// the four events are 1 µs apart, the job run is the newest
	r := searchGroup(t, app, "recorded", "")

	require.Equal(t, []string{"job event", "mqtt event", "kafka event", "http event"}, titlesOf(r))
}

func TestIndex_DefinedIsSortedByScore(t *testing.T) {
	app := newReloadApp(t)
	app.Http.Add(reloadedFile(openapitest.NewConfig("3.0",
		openapitest.WithInfo("other", "", "mentions pets once"),
		openapitest.WithPath("/pets", openapitest.WithOperation("get"))), "file:///a.yml"))
	app.Http.Add(reloadedFile(openapitest.NewConfig("3.0", openapitest.WithInfo("pets pets pets", "", "")), "file:///b.yml"))
	awaitFound(t, app, "pets", true)
	waitSearchIndex(t, func() bool {
		r, err := app.Search(search.Request{QueryText: "pets", Limit: 20, Group: "defined"})
		require.NoError(t, err)
		return r.Total == 4
	})

	r, err := app.Search(search.Request{QueryText: "pets", Limit: 20, Group: "defined"})
	require.NoError(t, err)

	require.Equal(t, "pets pets pets", r.Results[0].Title)
}

func TestIndex_Paging(t *testing.T) {
	app := newGroupApp(t)

	first, err := app.Search(search.Request{Limit: 3, Index: 0, Group: "recorded"})
	require.NoError(t, err)
	second, err := app.Search(search.Request{Limit: 3, Index: 1, Group: "recorded"})
	require.NoError(t, err)

	require.Equal(t, []string{"job event", "mqtt event", "kafka event"}, titlesOf(first))
	require.Equal(t, []string{"http event"}, titlesOf(second))
	require.Equal(t, uint64(4), second.Total)
}

func TestIndex_MatchedText(t *testing.T) {
	app := newGroupApp(t)

	t.Run("a filter gives no text", func(t *testing.T) {
		for _, tc := range []struct{ group, protocol string }{{"recorded", ""}, {"", "http"}, {"files", ""}, {"defined", "kafka"}} {
			r := searchGroup(t, app, tc.group, tc.protocol)
			require.NotEmpty(t, r.Results)
			for _, item := range r.Results {
				require.Empty(t, item.Fragments, "%v", item)
			}
		}
	})

	t.Run("the text of the query stays", func(t *testing.T) {
		r, err := app.Search(search.Request{QueryText: "foo", Limit: 20, Protocol: "http", Group: "recorded"})
		require.NoError(t, err)

		require.Len(t, r.Results, 1)
		require.NotEmpty(t, r.Results[0].Fragments)
		for _, fragment := range r.Results[0].Fragments {
			require.Equal(t, "<mark>foo</mark>", fragment)
		}
	})

	t.Run("type and namespace as a field of the query give no text", func(t *testing.T) {
		r, err := app.Search(search.Request{QueryText: "+type:event +traits.namespace:http", Limit: 20})
		require.NoError(t, err)

		require.Len(t, r.Results, 1)
		require.Empty(t, r.Results[0].Fragments)
	})

	t.Run("the text keeps its order between two searches", func(t *testing.T) {
		traits := events.NewTraits().WithNamespace("test").WithName("fields")
		app.Events.SetStore(10, traits)
		require.NoError(t, app.Events.Push(&fieldsEvent{title: "fields", fields: map[string]any{
			"charlie": "charlie text", "alpha": "alpha text", "bravo": "bravo text", "delta": "delta text",
		}}, traits))
		waitSearchIndex(t, func() bool {
			r, err := app.Search(search.Request{QueryText: "text", Limit: 20})
			require.NoError(t, err)
			return len(r.Results) == 1
		})

		for i := 0; i < 30; i++ {
			r, err := app.Search(search.Request{QueryText: "text", Limit: 20})
			require.NoError(t, err)
			require.Equal(t, []string{
				"alpha <mark>text</mark>",
				"bravo <mark>text</mark>",
				"charlie <mark>text</mark>",
				"delta <mark>text</mark>",
			}, r.Results[0].Fragments, "search %d", i)
		}
	})
}

func TestIndex_UrlInText(t *testing.T) {
	app := newReloadApp(t)
	traits := events.NewTraits().WithNamespace("http").WithName("foo")
	app.Events.SetStore(10, traits)
	require.NoError(t, app.Events.Push(&fieldsEvent{title: "pets", fields: map[string]any{
		"url": "http://localhost:8080/pets", "note": "alpha",
	}}, traits))
	require.NoError(t, app.Events.Push(&fieldsEvent{title: "orders", fields: map[string]any{
		"url": "https://example.com/orders", "note": "beta",
	}}, traits))
	waitSearchIndex(t, func() bool {
		r, err := app.Search(search.Request{Limit: 20})
		require.NoError(t, err)
		return r.Total == 2
	})

	testcases := []struct {
		query string
		want  []string
	}{
		{query: "http://localhost:8080/pets", want: []string{"pets"}},
		{query: "https://example.com/orders", want: []string{"orders"}},
		{query: "+http://localhost:8080/pets", want: []string{"pets"}},
		{query: "-http://localhost:8080/pets", want: []string{"orders"}},
		{query: "+https://example.com/orders +alpha", want: nil},
		{query: `"http://localhost:8080/pets"`, want: []string{"pets"}},
		{query: `url:"http://localhost:8080/pets"`, want: []string{"pets"}},
		{query: "+beta -https://example.com/orders", want: nil},
		{query: "beta http://localhost:8080/pets", want: []string{"orders", "pets"}},
		{query: "http://localhost:8080/pets beta", want: []string{"orders", "pets"}},
		{query: `+alpha +"http://localhost:8080/pets"`, want: []string{"pets"}},
		{query: "note:alpha http://localhost:8080/pets", want: []string{"pets"}},
	}
	for _, tc := range testcases {
		t.Run(tc.query, func(t *testing.T) {
			r, err := app.Search(search.Request{QueryText: tc.query, Limit: 20, Group: "recorded"})
			require.NoError(t, err)

			require.ElementsMatch(t, tc.want, titlesOf(r))
		})
	}
}

func TestIndex_LdapEntry(t *testing.T) {
	app := newReloadApp(t)
	entries := directory.NewEntryStore()
	entries.Set("root", directory.Entry{Dn: "", Attributes: map[string][]string{"objectClass": {"top"}, "namingContexts": {"dc=foo,dc=com"}}})
	entries.Set("alice", directory.Entry{Dn: "cn=alice,dc=foo,dc=com", Attributes: map[string][]string{
		"cn":                    {"alice"},
		"userPassword":          {"s3cret-one", "s3cret-two"},
		"USERPASSWORD":          {"s3cret-upper"},
		"userPassword;x-foo":    {"s3cret-option"},
		"description":           {"a plain user"},
		"authenticationHistory": {"none"},
	}})
	app.Ldap.Add(reloadedFile(&directory.Config{Info: directory.Info{Name: "foo"}, Entries: entries}, "file:///ldap.yml"), enginetest.NewEngine())
	awaitFound(t, app, "alice", true)
	awaitFound(t, app, "namingContexts", true)

	t.Run("the password can't be found", func(t *testing.T) {
		for _, text := range []string{"s3cret*", "s3cret-one", "s3cret-two", "s3cret-upper", "s3cret-option", "attributes.name:userpassword"} {
			require.Empty(t, searchTitles(t, app, text), text)
		}
	})

	t.Run("it is never in the matched text", func(t *testing.T) {
		r, err := app.Search(search.Request{QueryText: "alice", Limit: 20})
		require.NoError(t, err)

		require.Len(t, r.Results, 1)
		for _, fragment := range r.Results[0].Fragments {
			require.NotContains(t, fragment, "s3cret")
		}
	})

	t.Run("other attributes are found", func(t *testing.T) {
		require.Equal(t, []string{"cn=alice,dc=foo,dc=com"}, searchTitles(t, app, "plain"))
		require.Equal(t, []string{"cn=alice,dc=foo,dc=com"}, searchTitles(t, app, "authenticationHistory"))
	})

	t.Run("an entry without a DN is the root entry", func(t *testing.T) {
		r, err := app.Search(search.Request{QueryText: "namingContexts", Limit: 20})
		require.NoError(t, err)

		require.Len(t, r.Results, 1)
		require.Equal(t, "Root entry", r.Results[0].Title)
		require.Equal(t, "foo", r.Results[0].Domain)
		require.Equal(t, "", r.Results[0].Params["entry"])
	})
}
