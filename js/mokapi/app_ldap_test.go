package mokapi_test

import (
	"mokapi/engine/common"
	"mokapi/engine/enginetest"
	"mokapi/ldap"
	"sync"
	"testing"

	r "github.com/stretchr/testify/require"
)

type ldapHandler struct {
	Filter  common.LdapFilter
	Args    common.EventArgs
	Execute common.EventHandlerFunc
}

type ldapRecorder struct {
	mu       sync.Mutex
	handlers []ldapHandler
}

func (rec *ldapRecorder) attach(host *enginetest.Host) {
	host.OnLdapFunc = func(filter common.LdapFilter, do common.EventHandlerFunc, args common.EventArgs) {
		rec.mu.Lock()
		defer rec.mu.Unlock()
		rec.handlers = append(rec.handlers, ldapHandler{Filter: filter, Args: args, Execute: do})
	}
}

func (rec *ldapRecorder) registered() []ldapHandler {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return append([]ldapHandler(nil), rec.handlers...)
}

func TestLdap_Filter(t *testing.T) {
	testcases := []struct {
		name   string
		script string
		test   func(t *testing.T, handlers []ldapHandler)
	}{
		{
			name:   "all handlers of all APIs",
			script: `m.app.ldap().search((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Len(t, handlers, 1)
				r.Equal(t, common.LdapFilter{Operation: common.LdapSearch}, handlers[0].Filter)
			},
		},
		{
			name:   "api",
			script: `m.app.api('Company LDAP').ldap().bind((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Equal(t, common.LdapFilter{Api: "Company LDAP", Operation: common.LdapBind}, handlers[0].Filter)
			},
		},
		{
			name:   "dn is normalized",
			script: `m.app.ldap().dn('OU = People, DC=Example,dc=com').bind((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Equal(t, "ou=people,dc=example,dc=com", handlers[0].Filter.Dn)
			},
		},
		{
			name:   "api and dn",
			script: `m.app.api('Company LDAP').ldap().dn('ou=people,dc=example,dc=com').compare((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Equal(t, common.LdapFilter{Api: "Company LDAP", Dn: "ou=people,dc=example,dc=com", Operation: common.LdapCompare}, handlers[0].Filter)
			},
		},
		{
			name:   "empty dn matches all",
			script: `m.app.ldap().dn('').search((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Len(t, handlers, 1)
				r.Equal(t, "", handlers[0].Filter.Dn)
			},
		},
		{
			name:   "chained dn narrows the subtree",
			script: `m.app.ldap().dn('dc=example,dc=com').dn('ou=people,dc=example,dc=com').add((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Len(t, handlers, 1)
				r.Equal(t, "ou=people,dc=example,dc=com", handlers[0].Filter.Dn)
			},
		},
		{
			name:   "chained dn outside the subtree matches nothing",
			script: `m.app.ldap().dn('ou=people,dc=example,dc=com').dn('ou=groups,dc=example,dc=com').add((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Empty(t, handlers)
			},
		},
		{
			name:   "chained dn wider than the subtree matches nothing",
			script: `m.app.ldap().dn('ou=people,dc=example,dc=com').dn('dc=example,dc=com').add((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Empty(t, handlers)
			},
		},
		{
			name:   "chained dn on the same prefix is not a subtree",
			script: `m.app.ldap().dn('ou=people,dc=example,dc=com').dn('xou=people,dc=example,dc=com').add((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Empty(t, handlers)
			},
		},
		{
			name: "dn returns a new router and keeps the original",
			script: `
const ldap = m.app.ldap()
ldap.dn('dc=example,dc=com').bind((req, res) => {})
ldap.bind((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Len(t, handlers, 2)
				r.Equal(t, "dc=example,dc=com", handlers[0].Filter.Dn)
				r.Equal(t, "", handlers[1].Filter.Dn)
			},
		},
		{
			name: "operation per method",
			script: `
m.app.ldap()
  .bind((req, res) => {}).search((req, res) => {}).compare((req, res) => {})
  .add((req, res) => {}).modify((req, res) => {}).delete((req, res) => {}).modifyDn((req, res) => {})`,
			test: func(t *testing.T, handlers []ldapHandler) {
				var operations []common.LdapOperation
				for _, h := range handlers {
					operations = append(operations, h.Filter.Operation)
				}
				r.Equal(t, []common.LdapOperation{
					common.LdapBind, common.LdapSearch, common.LdapCompare,
					common.LdapAdd, common.LdapModify, common.LdapDelete, common.LdapModifyDn,
				}, operations)
			},
		},
		{
			name: "methods return the router",
			script: `
const ldap = m.app.ldap()
if (ldap.bind((req, res) => {}) !== ldap) throw new Error('not the router')
const people = ldap.dn('ou=people,dc=example,dc=com')
if (people.delete((req, res) => {}) !== people) throw new Error('not the dn router')`,
			test: func(t *testing.T, handlers []ldapHandler) {
				r.Len(t, handlers, 2)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			loop, host := newModuleLoop(t)
			rec := &ldapRecorder{}
			rec.attach(host)

			_, err := evalOnLoop(loop, "const m = require('mokapi')\n"+tc.script)

			r.NoError(t, err)
			tc.test(t, rec.registered())
		})
	}
}

func TestLdap_Opts(t *testing.T) {
	t.Run("priority and tags", func(t *testing.T) {
		loop, host := newModuleLoop(t)
		rec := &ldapRecorder{}
		rec.attach(host)

		_, err := evalOnLoop(loop, `require('mokapi').app.ldap().dn('dc=example,dc=com').bind((req, res) => {}, { priority: 5, tags: { name: 'foo' } })`)

		r.NoError(t, err)
		r.Equal(t, common.EventArgs{Priority: 5, Tags: map[string]string{"name": "foo"}}, rec.registered()[0].Args)
	})

	t.Run("invalid options throw", func(t *testing.T) {
		loop, host := newModuleLoop(t)
		(&ldapRecorder{}).attach(host)

		_, err := evalOnLoop(loop, `require('mokapi').app.ldap().bind((req, res) => {}, 'foo')`)

		r.ErrorContains(t, err, "unexpected type for args")
	})

	t.Run("invalid options throw on a router that matches nothing", func(t *testing.T) {
		loop, host := newModuleLoop(t)
		(&ldapRecorder{}).attach(host)

		_, err := evalOnLoop(loop, `require('mokapi').app.ldap().dn('dc=a').dn('dc=b').bind((req, res) => {}, 'foo')`)

		r.ErrorContains(t, err, "unexpected type for args")
	})

	t.Run("track marks the action", func(t *testing.T) {
		loop, host := newModuleLoop(t)
		rec := &ldapRecorder{}
		rec.attach(host)
		_, err := evalOnLoop(loop, `require('mokapi').app.ldap().bind((req, res) => {}, { track: true })`)
		r.NoError(t, err)

		tracked, err := rec.registered()[0].Execute(&common.EventContext{Args: []any{&common.LdapBindRequest{}, &common.LdapResponse{}}})

		r.NoError(t, err)
		r.True(t, tracked, "the handler changed nothing, but track forces the action to be recorded")
	})
}

func TestLdap_Handler_ChangesStatusAndMessage(t *testing.T) {
	loop, host := newModuleLoop(t)
	rec := &ldapRecorder{}
	rec.attach(host)
	_, err := evalOnLoop(loop, `
const m = require('mokapi')
let seen
m.app.ldap().bind((req, res) => {
  seen = [req.api, req.dn, req.password, res.status].join()
  res.status = 49
  res.message = 'account locked'
})`)
	r.NoError(t, err)

	response := &common.LdapResponse{Status: int64(ldap.Success)}
	changed, err := rec.registered()[0].Execute(&common.EventContext{Args: []any{
		&common.LdapBindRequest{Api: "Company LDAP", Dn: "uid=bob", Password: "secret"}, response,
	}})

	r.NoError(t, err)
	r.True(t, changed)
	r.Equal(t, int64(49), response.Status)
	r.Equal(t, "account locked", response.Message)
	seen, err := evalOnLoop(loop, "seen")
	r.NoError(t, err)
	r.Equal(t, "Company LDAP,uid=bob,secret,0", seen)
}

func TestLdap_Handler_Throws(t *testing.T) {
	loop, host := newModuleLoop(t)
	rec := &ldapRecorder{}
	rec.attach(host)
	_, err := evalOnLoop(loop, `require('mokapi').app.ldap().delete((req, res) => { throw new Error('boom') })`)
	r.NoError(t, err)

	response := &common.LdapResponse{}
	_, err = rec.registered()[0].Execute(&common.EventContext{Args: []any{&common.LdapDeleteRequest{Dn: "uid=bob"}, response}})

	r.ErrorContains(t, err, "boom")
	r.Equal(t, &common.LdapResponse{}, response)
}

// A handler that changes the response and then throws keeps its changes, like in every other
// protocol, and the remaining handlers still run.
func TestLdap_Handler_ThrowsAfterChangingResponse(t *testing.T) {
	loop, host := newModuleLoop(t)
	rec := &ldapRecorder{}
	rec.attach(host)
	_, err := evalOnLoop(loop, `
const dn = require('mokapi').app.ldap().dn('dc=example')
dn.add((req, res) => { res.message = 'second ran' })
dn.add((req, res) => { res.status = 50; throw new Error('boom') }, { priority: 10 })`)
	r.NoError(t, err)

	handlers := rec.registered()
	r.Len(t, handlers, 2)
	r.Equal(t, 10, handlers[1].Args.Priority, "the throwing handler has the higher priority and runs first")

	response := &common.LdapResponse{}
	ctx := &common.EventContext{Args: []any{&common.LdapAddRequest{Dn: "uid=bob"}, response}}
	_, errFirst := handlers[1].Execute(ctx)
	changed, errSecond := handlers[0].Execute(ctx)

	r.ErrorContains(t, errFirst, "boom")
	r.NoError(t, errSecond)
	r.True(t, changed)
	r.Equal(t, int64(ldap.InsufficientAccessRights), response.Status, "the status set before the throw stays")
	r.Equal(t, "second ran", response.Message)
}

func TestLdap_Handler_SearchResponse(t *testing.T) {
	loop, host := newModuleLoop(t)
	rec := &ldapRecorder{}
	rec.attach(host)
	_, err := evalOnLoop(loop, `
const m = require('mokapi')
let seen
m.app.ldap().search((req, res) => {
  seen = [req.api, req.baseDN, req.scope].join()
  res.status = 50
})`)
	r.NoError(t, err)

	response := &ldap.SearchResponse{}
	_, err = rec.registered()[0].Execute(&common.EventContext{Args: []any{
		common.NewLdapSearchRequest("Company LDAP", &ldap.SearchRequest{BaseDN: "dc=example", Scope: ldap.ScopeWholeSubtree}), response,
	}})

	r.NoError(t, err)
	r.Equal(t, ldap.InsufficientAccessRights, response.Status)
	seen, err := evalOnLoop(loop, "seen")
	r.NoError(t, err)
	r.Equal(t, "Company LDAP,dc=example,2", seen)
}

func TestLdap_RequestsAreReadOnlyCopies(t *testing.T) {
	loop, host := newModuleLoop(t)
	rec := &ldapRecorder{}
	rec.attach(host)
	_, err := evalOnLoop(loop, `
const m = require('mokapi')
m.app.ldap().modify((req, res) => { req.dn = 'cn=other'; req.changes[0].values = ['x'] })`)
	r.NoError(t, err)

	original := &ldap.ModifyRequest{Dn: "cn=a", Items: []ldap.ModificationItem{{
		Operation: ldap.ReplaceOperation, Modification: ldap.Modification{Type: "mail", Values: []string{"a@b.io"}},
	}}}
	_, err = rec.registered()[0].Execute(&common.EventContext{Args: []any{common.NewLdapModifyRequest("X", original), &common.LdapResponse{}}})

	r.NoError(t, err)
	r.Equal(t, "cn=a", original.Dn)
	r.Equal(t, []string{"a@b.io"}, original.Items[0].Modification.Values)
}

func TestLdap_ModifyChangesAndAddAttributesShape(t *testing.T) {
	loop, host := newModuleLoop(t)
	rec := &ldapRecorder{}
	rec.attach(host)
	_, err := evalOnLoop(loop, `
const m = require('mokapi')
let modify, add
m.app.ldap().modify((req, res) => {
  modify = req.changes.map(c => [c.operation, c.attribute, c.values.join('|')].join(':')).join()
})
m.app.ldap().add((req, res) => {
  add = req.attributes.map(a => a.type + '=' + a.values.join('|')).join()
})`)
	r.NoError(t, err)

	handlers := rec.registered()
	modifyReq := common.NewLdapModifyRequest("X", &ldap.ModifyRequest{Dn: "cn=a", Items: []ldap.ModificationItem{
		{Operation: ldap.AddOperation, Modification: ldap.Modification{Type: "mail", Values: []string{"a@b.io", "c@d.io"}}},
		{Operation: ldap.DeleteOperation, Modification: ldap.Modification{Type: "phone"}},
		{Operation: ldap.ReplaceOperation, Modification: ldap.Modification{Type: "sn", Values: []string{"Smith"}}},
	}})
	_, err = handlers[0].Execute(&common.EventContext{Args: []any{modifyReq, &common.LdapResponse{}}})
	r.NoError(t, err)
	addReq := common.NewLdapAddRequest("X", &ldap.AddRequest{Dn: "cn=a", Attributes: []ldap.Attribute{
		{Type: "cn", Values: []string{"a"}}, {Type: "mail", Values: []string{"a@b.io", "c@d.io"}},
	}})
	_, err = handlers[1].Execute(&common.EventContext{Args: []any{addReq, &common.LdapResponse{}}})
	r.NoError(t, err)

	v, err := evalOnLoop(loop, "modify")
	r.NoError(t, err)
	r.Equal(t, "add:mail:a@b.io|c@d.io,delete:phone:,replace:sn:Smith", v)
	v, err = evalOnLoop(loop, "add")
	r.NoError(t, err)
	r.Equal(t, "cn=a,mail=a@b.io|c@d.io", v)
}
