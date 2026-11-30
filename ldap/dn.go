package ldap

import "strings"

// NormalizeDN returns the form in which DNs are compared: lower case, without spaces around
// the commas between RDNs and the equals sign inside an RDN.
func NormalizeDN(dn string) string {
	rdns := strings.Split(dn, ",")
	for i, rdn := range rdns {
		attr, value, found := strings.Cut(rdn, "=")
		if found {
			rdn = strings.TrimSpace(attr) + "=" + strings.TrimSpace(value)
		}
		rdns[i] = strings.ToLower(strings.TrimSpace(rdn))
	}
	return strings.Join(rdns, ",")
}

// IsWithin reports whether dn is base or below it. The match is on an RDN boundary
// ("xou=people" is not below "ou=people") and an empty base contains every DN.
func IsWithin(dn, base string) bool {
	dn, base = NormalizeDN(dn), NormalizeDN(base)
	return base == "" || dn == base || strings.HasSuffix(dn, ","+base)
}
