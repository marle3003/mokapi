package generator

import (
	"net/url"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// maxCompanyDomainLabel is the longest label a domain derived from a company name gets.
const maxCompanyDomainLabel = 30

// legalSuffixes are the trailing words of a company name that no one puts into a domain.
var legalSuffixes = []string{"inc", "llc", "gmbh", "ag", "ltd", "corp", "co", "sa", "bv"}

// hostOf returns the lower-case host of a bare host or a URL without a leading "www." and
// without port, or an empty string if s has no host.
func hostOf(s string) string {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "//" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// domainFromCompany derives a domain from a company name, e.g. "Golden Helix" gives
// "goldenhelix.com". Diacritics, punctuation and legal suffixes are dropped. It returns an
// empty string if nothing is left.
func domainFromCompany(name string) string {
	words := strings.Fields(asciiWords(name))
	for len(words) > 0 && slices.Contains(legalSuffixes, words[len(words)-1]) {
		words = words[:len(words)-1]
	}

	label := strings.Join(words, "")
	if len(label) > maxCompanyDomainLabel {
		label = label[:maxCompanyDomainLabel]
	}
	if label == "" {
		return ""
	}
	return label + ".com"
}

// asciiWords lower-cases s, removes diacritics and replaces everything that is not an ASCII
// letter or digit with a space, so the result can be split into words.
func asciiWords(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return b.String()
}
