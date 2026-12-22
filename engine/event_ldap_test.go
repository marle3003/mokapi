package engine_test

import (
	"fmt"
	"mokapi/engine"
	"mokapi/engine/common"
	"mokapi/ldap"
	"testing"

	"github.com/stretchr/testify/require"
)

func registerLdapHandler(d *engine.LdapEventDispatcher, name string, filter common.LdapFilter, priority int, do func(ctx *common.EventContext)) {
	d.Register(name, &engine.LdapEventHandler{
		Filter: filter,
		Args:   common.EventArgs{Priority: priority},
		Execute: func(ctx *common.EventContext) (bool, error) {
			if do != nil {
				do(ctx)
			}
			return true, nil
		},
	})
}

func ldapEvent(api string, op common.LdapOperation, dn string) *common.LdapEvent {
	return &common.LdapEvent{
		Api:       api,
		Operation: op,
		Dn:        dn,
		Request:   &common.LdapBindRequest{Api: api, Dn: dn},
		Response:  &common.LdapResponse{},
	}
}

func TestLdapEventDispatcher_FilterByApi(t *testing.T) {
	d := &engine.LdapEventDispatcher{}
	var called []string
	for name, api := range map[string]string{"all": "", "a": "Ldap A", "b": "Ldap B"} {
		registerLdapHandler(d, name, common.LdapFilter{Api: api, Operation: common.LdapBind}, 0,
			func(*common.EventContext) { called = append(called, name) })
	}

	d.EmitLdap("", ldapEvent("Ldap A", common.LdapBind, "cn=bob"))

	require.ElementsMatch(t, []string{"all", "a"}, called)
}

func TestLdapEventDispatcher_FilterByDn_Subtree(t *testing.T) {
	testcases := []struct {
		name   string
		filter string
		dn     string
		called bool
	}{
		{name: "equal", filter: "ou=people,dc=x", dn: "ou=people,dc=x", called: true},
		{name: "below", filter: "ou=people,dc=x", dn: "uid=bob,ou=people,dc=x", called: true},
		{name: "case and spaces", filter: "OU = People, DC=x", dn: "uid=bob, ou=people ,dc=x", called: true},
		{name: "sibling", filter: "ou=people,dc=x", dn: "ou=groups,dc=x", called: false},
		{name: "above", filter: "ou=people,dc=x", dn: "dc=x", called: false},
		{name: "RDN prefix", filter: "ou=people,dc=x", dn: "xou=people,dc=x", called: false},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			d := &engine.LdapEventDispatcher{}
			called := false
			registerLdapHandler(d, "h", common.LdapFilter{Dn: tc.filter, Operation: common.LdapSearch}, 0,
				func(*common.EventContext) { called = true })

			d.EmitLdap("", ldapEvent("", common.LdapSearch, tc.dn))

			require.Equal(t, tc.called, called)
		})
	}
}

func TestLdapEventDispatcher_NoDnFilterMatchesAll(t *testing.T) {
	d := &engine.LdapEventDispatcher{}
	calls := 0
	registerLdapHandler(d, "h", common.LdapFilter{Operation: common.LdapDelete}, 0, func(*common.EventContext) { calls++ })

	d.EmitLdap("", ldapEvent("", common.LdapDelete, ""))
	d.EmitLdap("", ldapEvent("", common.LdapDelete, "cn=bob,dc=x"))

	require.Equal(t, 2, calls)
}

func TestLdapEventDispatcher_FilterByOperation(t *testing.T) {
	d := &engine.LdapEventDispatcher{}
	var called []common.LdapOperation
	for _, op := range []common.LdapOperation{common.LdapBind, common.LdapSearch, common.LdapCompare,
		common.LdapAdd, common.LdapModify, common.LdapDelete, common.LdapModifyDn} {
		registerLdapHandler(d, string(op), common.LdapFilter{Operation: op}, 0,
			func(*common.EventContext) { called = append(called, op) })
	}

	d.EmitLdap("", ldapEvent("", common.LdapModifyDn, "cn=bob"))
	require.Equal(t, []common.LdapOperation{common.LdapModifyDn}, called)

	called = nil
	d.EmitLdap("", ldapEvent("", common.LdapCompare, "cn=bob"))
	require.Equal(t, []common.LdapOperation{common.LdapCompare}, called)
}

// on('ldap') registers with the search operation and neither API nor DN, so it runs together
// with a router handler for every search and for nothing else.
func TestLdapEventDispatcher_OnLdapRunsForSearch(t *testing.T) {
	d := &engine.LdapEventDispatcher{}
	var called []string
	registerLdapHandler(d, "on", common.LdapFilter{Operation: common.LdapSearch}, 0, func(*common.EventContext) { called = append(called, "on") })
	registerLdapHandler(d, "router", common.LdapFilter{Api: "Ldap A", Dn: "dc=x", Operation: common.LdapSearch}, 0,
		func(*common.EventContext) { called = append(called, "router") })

	d.EmitLdap("", ldapEvent("Ldap A", common.LdapSearch, "dc=x"))
	require.ElementsMatch(t, []string{"on", "router"}, called)

	called = nil
	d.EmitLdap("", ldapEvent("Ldap A", common.LdapBind, "dc=x"))
	require.Empty(t, called)
}

func TestLdapEventDispatcher_PriorityOrder(t *testing.T) {
	d := &engine.LdapEventDispatcher{}
	var order []int
	for _, p := range []int{0, 10, -5} {
		registerLdapHandler(d, fmt.Sprint(p), common.LdapFilter{Operation: common.LdapBind}, p,
			func(*common.EventContext) { order = append(order, p) })
	}

	d.EmitLdap("", ldapEvent("", common.LdapBind, "cn=bob"))

	require.Equal(t, []int{10, 0, -5}, order)
}

func TestLdapEventDispatcher_HandlerGetsRequestAndResponse(t *testing.T) {
	d := &engine.LdapEventDispatcher{}
	registerLdapHandler(d, "h", common.LdapFilter{Operation: common.LdapBind}, 0, func(ctx *common.EventContext) {
		require.Equal(t, "cn=bob", ctx.Args[0].(*common.LdapBindRequest).Dn)
		ctx.Args[1].(*common.LdapResponse).Status = int64(ldap.InvalidCredentials)
	})
	event := ldapEvent("", common.LdapBind, "cn=bob")

	actions := d.EmitLdap("", event)

	require.Len(t, actions, 1)
	require.Equal(t, int64(ldap.InvalidCredentials), event.Response.(*common.LdapResponse).Status)
}

func TestLdapEventDispatcher_FailingHandlerIsRecordedAndOthersRun(t *testing.T) {
	d := &engine.LdapEventDispatcher{}
	d.Register("failing", &engine.LdapEventHandler{
		Filter: common.LdapFilter{Operation: common.LdapBind},
		Args:   common.EventArgs{Priority: 10},
		Execute: func(*common.EventContext) (bool, error) {
			return false, fmt.Errorf("boom")
		},
	})
	d.Register("next", &engine.LdapEventHandler{
		Filter:  common.LdapFilter{Operation: common.LdapBind},
		Args:    common.EventArgs{Tags: map[string]string{"name": "next"}},
		Execute: func(*common.EventContext) (bool, error) { return true, nil },
	})

	actions := d.EmitLdap("", ldapEvent("", common.LdapBind, "cn=bob"))

	require.Len(t, actions, 2)
	require.Contains(t, actions[0].Error.Message, "boom")
	require.Nil(t, actions[1].Error)
	require.Equal(t, map[string]string{"name": "next"}, actions[1].Tags)
}
