package ldap_test

import (
	"mokapi/ldap"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeDN(t *testing.T) {
	testcases := []struct {
		name string
		dn   string
		want string
	}{
		{name: "empty", dn: "", want: ""},
		{name: "lower case", dn: "CN=Bob,OU=People,DC=Example,DC=com", want: "cn=bob,ou=people,dc=example,dc=com"},
		{name: "spaces around comma", dn: "cn=bob , ou=people ,dc=example", want: "cn=bob,ou=people,dc=example"},
		{name: "spaces around equals", dn: "cn = bob,ou= people", want: "cn=bob,ou=people"},
		{name: "keeps spaces inside a value", dn: "cn=Bob  Builder,dc=x", want: "cn=bob  builder,dc=x"},
		{name: "value with equals sign", dn: "cn=a=b,dc=x", want: "cn=a=b,dc=x"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ldap.NormalizeDN(tc.dn))
		})
	}
}

func TestIsWithin(t *testing.T) {
	testcases := []struct {
		name string
		dn   string
		base string
		want bool
	}{
		{name: "equal", dn: "ou=people,dc=x", base: "ou=people,dc=x", want: true},
		{name: "child", dn: "uid=bob,ou=people,dc=x", base: "ou=people,dc=x", want: true},
		{name: "grandchild", dn: "uid=bob,ou=dev,ou=people,dc=x", base: "ou=people,dc=x", want: true},
		{name: "sibling", dn: "ou=groups,dc=x", base: "ou=people,dc=x", want: false},
		{name: "parent is not within child", dn: "dc=x", base: "ou=people,dc=x", want: false},
		{name: "prefix of an RDN is not a boundary", dn: "xou=people,dc=x", base: "ou=people,dc=x", want: false},
		{name: "empty base matches everything", dn: "uid=bob,ou=people,dc=x", base: "", want: true},
		{name: "empty base matches empty dn", dn: "", base: "", want: true},
		{name: "case and spaces are ignored", dn: "UID = bob , OU=People,dc=X", base: "ou=people, dc=x", want: true},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, ldap.IsWithin(tc.dn, tc.base))
		})
	}
}

func TestStatusText_NewResultCodes(t *testing.T) {
	require.Equal(t, "InsufficientAccessRights", ldap.StatusText[ldap.InsufficientAccessRights])
	require.Equal(t, "Busy", ldap.StatusText[ldap.Busy])
	require.Equal(t, "Unavailable", ldap.StatusText[ldap.Unavailable])
	require.Equal(t, "UnwillingToPerform", ldap.StatusText[ldap.UnwillingToPerform])
	require.Equal(t, "ObjectClassViolation", ldap.StatusText[ldap.ObjectClassViolation])
	require.Equal(t, uint8(50), ldap.InsufficientAccessRights)
	require.Equal(t, uint8(51), ldap.Busy)
	require.Equal(t, uint8(52), ldap.Unavailable)
	require.Equal(t, uint8(53), ldap.UnwillingToPerform)
	require.Equal(t, uint8(65), ldap.ObjectClassViolation)
}
