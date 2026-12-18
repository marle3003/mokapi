package generator

import (
	"fmt"
	"strings"

	"github.com/brianvoe/gofakeit/v7"
)

// emailDependencies are the nodes an email follows, so they are generated before it.
var emailDependencies = []string{"firstname", "lastname", "website", "domain", "company", "companyName",
	"organization", "organizationName"}

func newEmailNode() *Node {
	return &Node{
		Name:       "email",
		Attributes: []string{"email", "emailAddress"},
		DependsOn:  emailDependencies,
		Fake:       fakeEmail,
	}
}

// fakeEmail returns an address that fits the record: the local part is built from the first and
// last name if the object has one, the domain comes from the website, the domain or the company
// of the object, see emailDomain.
func fakeEmail(r *Request) (any, error) {
	choosePersonEmail := false
	first, ok := r.Context.Values["firstname"]
	if ok {
		choosePersonEmail = true
	}
	last, ok := r.Context.Values["lastname"]
	if ok {
		choosePersonEmail = true

	}
	domain := emailDomain(r)

	if choosePersonEmail {
		if first == nil {
			first, _ = fakeFirstname(r)
		}
		if last == nil {
			last, _ = fakeLastname(r)
		}
		if domain == "" {
			domain = gofakeit.DomainName()
		}
		return strings.ToLower(fmt.Sprintf("%s.%s@%s", first, last, domain)), nil
	}

	email := gofakeit.Email()
	if domain != "" {
		local, _, _ := strings.Cut(email, "@")
		return local + "@" + domain, nil
	}
	return email, nil
}

// emailDomain returns the domain for an email of the current record: the host of the website,
// else the domain, else one derived from the company. It returns an empty string if the record
// has none of them.
func emailDomain(r *Request) string {
	for _, source := range []struct {
		key    string
		domain func(string) string
	}{
		{"website", hostOf},
		{"domain", hostOf},
		{"company", domainFromCompany},
	} {
		v, ok := r.Context.valueAt(source.key, r.level)
		if !ok {
			continue
		}
		if text, ok := v.(string); ok {
			if d := source.domain(text); d != "" {
				return d
			}
		}
	}
	return ""
}
