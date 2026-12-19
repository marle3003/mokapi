package generator

import "github.com/brianvoe/gofakeit/v7"

func companyNodes() []*Node {
	return []*Node{
		{
			Name:       "company",
			Attributes: []string{"company"},
			Fake:       fakeCompany,
			Children: []*Node{
				{
					Name:       "companyName",
					Attributes: []string{"name", "fullName"},
					Fake:       fakeCompany,
				},
			},
		},
		{
			Name:       "industry",
			Attributes: []string{"industry"},
			Fake:       fakeIndustry,
		},
		{
			Name:       "organization",
			Attributes: []string{"organization"},
			Fake:       fakeCompany,
			Children: []*Node{
				{
					Name:       "organizationName",
					Attributes: []string{"name", "fullName"},
					Fake:       fakeCompany,
				},
			},
		},
	}
}

func fakeCompany(r *Request) (any, error) {
	if r.Schema.IsString() || r.Schema.IsAny() {
		company := gofakeit.Company()
		r.Context.Values["company"] = company
		return company, nil
	}
	return nil, NotSupported
}

func fakeIndustry(_ *Request) (any, error) {
	index := gofakeit.Number(0, len(industry)-1)
	return industry[index], nil
}

var (
	industry = []string{
		"Information Technology", "Healthcare", "Finance", "Retail", "Manufacturing", "Education",
		"Transportation and Logistics", "Real Estate", "Telecommunications", "Energy and Utilities",
		"Hospitality", "Entertainment and Media", "Construction", "Agriculture", "Aerospace and Defense",
	}
)
