package generator

import "github.com/brianvoe/gofakeit/v7"

func newUrlNode() *Node {
	return &Node{
		Name:       "url",
		Attributes: []string{"url", "uri"},
		Fake:       fakeUrl,
	}
}

func fakeUrl(_ *Request) (any, error) {
	return gofakeit.URL(), nil
}

// fakeWebsite returns a bare host and stores it for the email of the same object.
func fakeWebsite(r *Request) (any, error) {
	website := gofakeit.DomainName()
	r.Context.Values["website"] = website
	return website, nil
}

// fakeDomain returns a domain name and stores it for the email of the same object.
func fakeDomain(r *Request) (any, error) {
	domain := gofakeit.DomainName()
	r.Context.Values["domain"] = domain
	return domain, nil
}
