package common_test

import (
	"mokapi/engine/common"
	"mokapi/ldap"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewLdapSearchRequest_IsACopy(t *testing.T) {
	r := &ldap.SearchRequest{BaseDN: "dc=x", Scope: ldap.ScopeWholeSubtree, Filter: "(cn=*)", Attributes: []string{"cn"}}

	req := common.NewLdapSearchRequest("Company LDAP", r)
	req.Attributes[0] = "changed"

	require.Equal(t, "Company LDAP", req.Api)
	require.Equal(t, "dc=x", req.BaseDN)
	require.Equal(t, int64(ldap.ScopeWholeSubtree), req.Scope)
	require.Equal(t, []string{"cn"}, r.Attributes)
}

func TestNewLdapAddRequest(t *testing.T) {
	r := &ldap.AddRequest{Dn: "cn=a", Attributes: []ldap.Attribute{{Type: "cn", Values: []string{"a"}}, {Type: "cn", Values: []string{"b"}}}}

	req := common.NewLdapAddRequest("api", r)
	req.Attributes[0].Values[0] = "changed"

	require.Equal(t, "cn=a", req.Dn)
	require.Len(t, req.Attributes, 2, "order and repeated types are kept")
	require.Equal(t, []string{"a"}, r.Attributes[0].Values)
}

func TestNewLdapModifyRequest_OperationNames(t *testing.T) {
	r := &ldap.ModifyRequest{Dn: "cn=a", Items: []ldap.ModificationItem{
		{Operation: ldap.AddOperation, Modification: ldap.Modification{Type: "mail", Values: []string{"a"}}},
		{Operation: ldap.DeleteOperation, Modification: ldap.Modification{Type: "phone"}},
		{Operation: ldap.ReplaceOperation, Modification: ldap.Modification{Type: "cn", Values: []string{"b"}}},
	}}

	req := common.NewLdapModifyRequest("api", r)

	require.Equal(t, []common.LdapModifyChange{
		{Operation: "add", Attribute: "mail", Values: []string{"a"}},
		{Operation: "delete", Attribute: "phone"},
		{Operation: "replace", Attribute: "cn", Values: []string{"b"}},
	}, req.Changes)
}
