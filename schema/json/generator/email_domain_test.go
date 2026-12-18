package generator

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHostOf(t *testing.T) {
	testcases := []struct {
		input string
		host  string
	}{
		{"example.com", "example.com"},
		{"Example.COM", "example.com"},
		{"www.example.com", "example.com"},
		{"https://www.golden-helix.com/x", "golden-helix.com"},
		{"http://example.com:8080/a/b?c=d", "example.com"},
		{"example.com:8080", "example.com"},
		{"example.com/path", "example.com"},
		{"  example.com  ", "example.com"},
		{"", ""},
		{"https://", ""},
		{"://", ""},
	}
	for _, tc := range testcases {
		t.Run(tc.input, func(t *testing.T) {
			require.Equal(t, tc.host, hostOf(tc.input))
		})
	}
}

func TestDomainFromCompany(t *testing.T) {
	testcases := []struct {
		name   string
		domain string
	}{
		{"Golden Helix", "goldenhelix.com"},
		{"Müller GmbH", "muller.com"},
		{"Smith & Sons Inc.", "smithsons.com"},
		{"Acme Co. Ltd", "acme.com"},
		{"Golden-Helix", "goldenhelix.com"},
		{"Route 66 Diner", "route66diner.com"},
		{"Nestlé SA", "nestle.com"},
		{"Smith LLC", "smith.com"},
		{"Fabrikam AG", "fabrikam.com"},
		{"Initech Corp", "initech.com"},
		{"Philips BV", "philips.com"},
		{"Incredible Ideas", "incredibleideas.com"},
		{"Inc", ""},
		{"", ""},
		{"& $ !", ""},
		{"東京", ""},
		{strings.Repeat("a", 40), strings.Repeat("a", 30) + ".com"},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.domain, domainFromCompany(tc.name))
		})
	}
}
