package directory_test

import (
	"mokapi/engine/common"
	"mokapi/ldap"
	"mokapi/providers/directory"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLdapLogs_Size(t *testing.T) {
	origin := events.Begin("")
	eh := &eventstest.Handler{}
	traits := events.NewTraits()
	handlerLog := []*common.Action{{Error: &common.Error{Message: "boom"}}}

	testcases := []struct {
		name string
		log  events.EventData
		size int
	}{
		{
			"bind",
			directory.NewBindLogEvent(origin, &ldap.BindRequest{Name: "cn=admin", Password: "secret"}, &ldap.BindResponse{Message: "ok"}, false, eh, traits),
			8 + 6 + 2,
		},
		{
			"unbind",
			directory.NewUnbindEvent(origin, eh, traits),
			0,
		},
		{
			"add",
			directory.NewAddLogEvent(origin, &ldap.AddRequest{Dn: "cn=foo", Attributes: []ldap.Attribute{{Type: "mail", Values: []string{"a@b.c", "d@e.f"}}}}, &ldap.AddResponse{MatchedDn: "dc=x", Message: "added"}, false, eh, traits),
			6 + 4 + 10 + 4 + 5,
		},
		{
			"modify",
			directory.NewModifyLogEvent(origin, &ldap.ModifyRequest{Dn: "cn=foo", Items: []ldap.ModificationItem{{Operation: ldap.AddOperation, Modification: ldap.Modification{Type: "sn", Values: []string{"Smith"}}}}}, &ldap.ModifyResponse{}, false, eh, traits),
			6 + 2 + 5,
		},
		{
			"modify DN",
			directory.NewModifyDNLogEvent(origin, &ldap.ModifyDNRequest{Dn: "cn=foo", NewRdn: "cn=bar", NewSuperiorDn: "dc=y"}, &ldap.ModifyDNResponse{}, false, eh, traits),
			6 + 6 + 4,
		},
		{
			"delete",
			directory.NewDeleteLogEvent(origin, &ldap.DeleteRequest{Dn: "cn=foo"}, &ldap.DeleteResponse{Message: "gone"}, false, eh, traits),
			6 + 4,
		},
		{
			"compare",
			directory.NewCompareLogEvent(origin, &ldap.CompareRequest{Dn: "cn=foo", Attribute: "sn", Value: "Smith"}, &ldap.CompareResponse{}, false, eh, traits),
			6 + 2 + 5,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.size, tc.log.Size())
		})
	}

	t.Run("handler logs are part of the size", func(t *testing.T) {
		l := directory.NewDeleteLogEvent(origin, &ldap.DeleteRequest{Dn: "cn=foo"}, &ldap.DeleteResponse{}, false, eh, traits)
		l.SetActions(handlerLog)
		require.Equal(t, 6+4, l.Size())
	})
}

func TestSearchLog_Size(t *testing.T) {
	newLog := func() *directory.SearchLog {
		req := &ldap.SearchRequest{BaseDN: "dc=foo", Filter: "(cn=*)", Attributes: []string{"cn", "mail"}}
		return directory.NewSearchLogEvent(events.Begin(""), req, &eventstest.Handler{}, events.NewTraits())
	}

	t.Run("request while the search is running", func(t *testing.T) {
		require.Equal(t, 6+6+2+4, newLog().Size())
	})

	t.Run("results of the response", func(t *testing.T) {
		l := newLog()
		l.SetResponse(&ldap.SearchResponse{Results: []ldap.SearchResult{
			{Dn: "cn=a", Attributes: map[string][]string{"mail": {"a@b.c"}}},
			{Dn: "cn=b"},
		}}, "why", false)
		require.Equal(t, 6+6+2+4+3+4+4+5+4, l.Size())
	})

	t.Run("is safe during the search", func(t *testing.T) {
		l := newLog()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				l.SetResponse(&ldap.SearchResponse{Results: []ldap.SearchResult{{Dn: "cn=a"}}}, "", false)
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = l.Size()
			}
		}()
		wg.Wait()
		require.Equal(t, 6+6+2+4+4, l.Size())
	})
}
