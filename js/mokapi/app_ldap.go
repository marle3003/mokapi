package mokapi

import (
	"mokapi/engine/common"
	"mokapi/ldap"

	"github.com/dop251/goja"
)

// Ldap is the router of app.ldap(). It registers handlers per operation, limited to an LDAP
// API and the subtree below a DN. The request in a handler is a copy: writes to it are
// accepted by the runtime and ignored.
type Ldap struct {
	filter common.LdapFilter
	// matchesNothing is set when dn() was chained to a DN outside the current subtree.
	matchesNothing bool
	m              *Module
}

// Dn limits the handlers to operations whose target DN is dn or below it. On a router that
// already has a DN it can only narrow the subtree: any other DN matches nothing.
func (l *Ldap) Dn(dn string) *Ldap {
	narrowed := *l
	dn = ldap.NormalizeDN(dn)
	if !ldap.IsWithin(dn, l.filter.Dn) {
		narrowed.matchesNothing = true
	}
	narrowed.filter.Dn = dn
	return &narrowed
}

func (l *Ldap) Bind(do goja.Value, vArgs goja.Value) *Ldap {
	return l.on(common.LdapBind, do, vArgs)
}

func (l *Ldap) Search(do goja.Value, vArgs goja.Value) *Ldap {
	return l.on(common.LdapSearch, do, vArgs)
}

func (l *Ldap) Compare(do goja.Value, vArgs goja.Value) *Ldap {
	return l.on(common.LdapCompare, do, vArgs)
}

func (l *Ldap) Add(do goja.Value, vArgs goja.Value) *Ldap {
	return l.on(common.LdapAdd, do, vArgs)
}

func (l *Ldap) Modify(do goja.Value, vArgs goja.Value) *Ldap {
	return l.on(common.LdapModify, do, vArgs)
}

func (l *Ldap) Delete(do goja.Value, vArgs goja.Value) *Ldap {
	return l.on(common.LdapDelete, do, vArgs)
}

func (l *Ldap) ModifyDn(do goja.Value, vArgs goja.Value) *Ldap {
	return l.on(common.LdapModifyDn, do, vArgs)
}

func (l *Ldap) on(operation common.LdapOperation, do goja.Value, vArgs goja.Value) *Ldap {
	args, err := getOnArgs(l.m.vm, vArgs)
	if err != nil {
		panic(l.m.vm.ToValue(err.Error()))
	}
	if l.matchesNothing {
		return l
	}
	f := getHandler(do, args, l.m.vm, l.m.loop)
	filter := l.filter
	filter.Operation = operation
	l.m.host.OnLdap(filter, f, common.EventArgs{Tags: args.tags, Priority: args.priority})
	return l
}
