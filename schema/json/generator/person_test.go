package generator

import (
	"fmt"
	"mokapi/schema/json/schema/schematest"
	"strings"
	"testing"
	"time"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/stretchr/testify/require"
)

func TestPerson(t *testing.T) {
	// tests depends on current year so without this, all tests will break in next year
	isDateString := func(t *testing.T, s any) {
		_, err := time.Parse("2006-01-02", s.(string))
		require.NoError(t, err)
	}

	testcases := []struct {
		name string
		req  *Request
		test func(t *testing.T, v any, err error)
	}{
		{
			name: "person any",
			req: &Request{
				Path: []string{"person"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"firstname": "Aria",
					"lastname":  "Hernandez",
					"gender":    "female",
					"email":     "aria.hernandez@salesmorph.name",
				}, v)
			},
		},
		{
			name: "person object without properties",
			req: &Request{
				Path:   []string{"person"},
				Schema: schematest.New("object"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"firstname": "Aria",
					"gender":    "female",
					"lastname":  "Hernandez",
					"email":     "aria.hernandez@salesmorph.name",
				}, v)
			},
		},
		{
			name: "person name",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("object",
					schematest.WithProperty("name", nil),
					schematest.WithRequired("name"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"name": "Aria Hernandez"}, v)
			},
		},
		{
			name: "person dependent fields no gender field",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("object",
					schematest.WithProperty("name", schematest.New("string")),
					schematest.WithProperty("firstname", schematest.New("string")),
					schematest.WithProperty("lastname", schematest.New("string")),
					schematest.WithRequired("name", "firstname", "lastname"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"firstname": "Aria",
					"lastname":  "Hernandez",
					"name":      "Aria Hernandez",
				}, v)
			},
		},
		{
			name: "person dependent fields with gender field",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("object",
					schematest.WithProperty("firstname", schematest.New("string")),
					schematest.WithProperty("lastname", schematest.New("string")),
					schematest.WithProperty("sex", schematest.New("string")),
					schematest.WithRequired("firstname", "lastname", "sex"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"firstname": "Emily",
					"lastname":  "Jones",
					"sex":       "female",
				}, v)
			},
		},
		{
			name: "person with schema",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("object",
					schematest.WithProperty("firstname", schematest.New("string")),
					schematest.WithProperty("lastname", schematest.New("string")),
					schematest.WithProperty("gender", schematest.New("string")),
					schematest.WithProperty("sex", schematest.New("string")),
					schematest.WithProperty("email", schematest.New("string", schematest.WithFormat("email"))),
					schematest.WithProperty("phone", schematest.New("string")),
					schematest.WithProperty("username", schematest.New("string")),
					schematest.WithProperty("contact", nil),
					schematest.WithRequired("firstname", "lastname", "gender", "sex", "email", "phone", "username", "contact"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"contact": map[string]any{
						"email": "luna.jackson@customerportals.io",
						"phone": "+19115440653"},
					"email":     "luna.jackson@internationalnext-generation.name",
					"firstname": "Luna",
					"gender":    "female",
					"lastname":  "Jackson",
					"phone":     "+18241936002",
					"sex":       "female",
					"username":  "ljackson",
				}, v)
			},
		},
		{
			name: "persons as array",
			req: &Request{
				Path: []string{"persons"},
				Schema: schematest.New("array",
					schematest.WithMinItems(4),
					schematest.WithItems("object",
						schematest.WithProperty("name", nil),
						schematest.WithRequired("name"),
					),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{
					map[string]any{"name": "Emily Nelson"},
					map[string]any{"name": "Aiden Garcia"},
					map[string]any{"name": "Sebastian Wright"},
					map[string]any{"name": "Sophia Wilson"},
				},
					v)
			},
		},
		{
			name: "persons as any",
			req: &Request{
				Path:   []string{"persons"},
				Schema: schematest.NewTypes(nil, schematest.WithMinItems(1)),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{
					map[string]any{
						"email":     "emily.nelson@directend-to-end.com",
						"firstname": "Emily",
						"gender":    "female",
						"lastname":  "Nelson",
					},
				}, v)
			},
		},
		{
			name: "contact any",
			req: &Request{
				Path: []string{"contact"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"email": "allison-gleason@graham.name", "phone": "+13282419360"}, v)
			},
		},
		{
			name: "phone any schema",
			req: &Request{
				Path: []string{"phone"},
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "+13282419360", v)
			},
		},
		{
			name: "phone schema string",
			req: &Request{
				Path:   []string{"phone"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "+13282419360", v)
			},
		},
		{
			name: "notificationPhoneNumber schema string",
			req: &Request{
				Path:   []string{"notificationPhoneNumber"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "+13282419360", v)
			},
		},
		{
			name: "phone but expect object",
			req: &Request{
				Path:   []string{"phone"},
				Schema: schematest.New("boolean"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, false, v)
			},
		},
		{
			name: "windowsUserName",
			req: &Request{
				Path:   []string{"windowsUserName"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, "ahernandez", v)
			},
		},
		{
			name: "person data without person in parent name",
			req: &Request{
				Path: []string{"individual"},
				Schema: schematest.New("object",
					schematest.WithProperty("firstname", schematest.New("string")),
					schematest.WithProperty("lastname", schematest.New("string")),
					schematest.WithRequired("firstname", "lastname"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"firstname": "Aria", "lastname": "Hernandez"}, v)
			},
		},
		{
			name: "birthday",
			req: &Request{
				Path:   []string{"person", "birthday"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				isDateString(t, v)
			},
		},
		{
			name: "birthDate",
			req: &Request{
				Path:   []string{"person", "birthDate"},
				Schema: schematest.New("string"),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				isDateString(t, v)
			},
		},
		{
			name: "title depends on firstname",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("array",
					schematest.WithMinItems(5),
					schematest.WithItems("object",
						schematest.WithProperty("firstname", schematest.New("string")),
						schematest.WithProperty("title", schematest.New("string")),
						schematest.WithRequired("firstname", "title"),
					),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{
					map[string]any{"firstname": "Emily", "title": "Mrs."},
					map[string]any{"firstname": "Aiden", "title": "Mx."},
					map[string]any{"firstname": "Sebastian", "title": "Rev."},
					map[string]any{"firstname": "Sophia", "title": "Dr."},
					map[string]any{"firstname": "John", "title": "Prof."},
				}, v)
			},
		},
		{
			name: "username, firstname, lastname and sex",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("array",
					schematest.WithMinItems(5),
					schematest.WithItems("object",
						schematest.WithProperty("firstname", schematest.New("string")),
						schematest.WithProperty("lastname", schematest.New("string")),
						schematest.WithProperty("sex", schematest.New("string")),
						schematest.WithProperty("username", schematest.New("string")),
						schematest.WithProperty("alias", schematest.New("string")),
						schematest.WithRequired("firstname", "lastname", "sex", "username", "alias"),
					),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{
					map[string]any{"alias": "L. Jackson", "firstname": "Leah", "lastname": "Jackson", "sex": "female", "username": "ljackson"},
					map[string]any{"alias": "M. Hernandez", "firstname": "Mia", "lastname": "Hernandez", "sex": "female", "username": "mhernandez"},
					map[string]any{"alias": "V. Carter", "firstname": "Violet", "lastname": "Carter", "sex": "female", "username": "vcarter"},
					map[string]any{"alias": "C. Jones", "firstname": "Camila", "lastname": "Jones", "sex": "female", "username": "cjones"},
					map[string]any{"alias": "W. Anderson", "firstname": "Wyatt", "lastname": "Anderson", "sex": "male", "username": "wanderson"},
				}, v)
			},
		},
		{
			name: "person full name",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("object",
					schematest.WithProperty("fullName", nil),
					schematest.WithProperty("firstname", schematest.New("string")),
					schematest.WithRequired("name"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"firstname": "Aria", "fullName": "Aria Hernandez", "name": "Aria Hernandez"}, v)
			},
		},

		{
			name: "detect person domain",
			req: &Request{
				Path: []string{"test"},
				Schema: schematest.New("object",
					schematest.WithProperty("name", nil),
					schematest.WithProperty("firstName", nil),
					schematest.WithRequired("name", "firstName"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"firstName": "Aria", "name": "Aria Hernandez"}, v)
			},
		},
		{
			name: "middle name as firstName2",
			req: &Request{
				Path: []string{"person"},
				Schema: schematest.New("object",
					schematest.WithProperty("firstName2", nil),
					schematest.WithProperty("name", nil),
					schematest.WithRequired("name", "firstName2"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{"firstName2": "Aria", "name": "Aria Hernandez"}, v)
			},
		},
		{
			name: "personAliases",
			req: &Request{
				Path: []string{"personAliases"},
				Schema: schematest.New("array",
					schematest.WithItems("string"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, []any{"A. Hernandez", "A. H."}, v)
			},
		},
		{
			name: "sender and recipient",
			req: &Request{
				Schema: schematest.New("object",
					schematest.WithProperty("sender",
						schematest.New("object",
							schematest.WithProperty("firstname", nil),
						),
					),
					schematest.WithProperty("recipient",
						schematest.New("object",
							schematest.WithProperty("firstname", nil),
						),
					),
					schematest.WithRequired("sender", "recipient"),
				),
			},
			test: func(t *testing.T, v any, err error) {
				require.NoError(t, err)
				require.Equal(t, map[string]any{
					"recipient": map[string]any{"firstname": "Mason"},
					"sender":    map[string]any{"firstname": "Aria"},
				}, v)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			gofakeit.Seed(1234567)

			v, err := New(tc.req)
			tc.test(t, v, err)
		})
	}
}

func TestPersonNameSpellings(t *testing.T) {
	t.Run("object: email uses the person name", func(t *testing.T) {
		spellings := [][2]string{
			{"firstName", "lastName"},
			{"first_name", "last_name"},
			{"first-name", "last-name"},
			{"FirstName", "LastName"},
			{"givenName", "familyName"},
			{"given_name", "family_name"},
			{"givenName", "surname"},
		}

		for _, sp := range spellings {
			t.Run(sp[0]+","+sp[1], func(t *testing.T) {
				Seed(1234567)

				v, err := New(&Request{
					Schema: schematest.New("object",
						schematest.WithProperty("email", schematest.New("string")),
						schematest.WithProperty(sp[0], schematest.New("string")),
						schematest.WithProperty(sp[1], schematest.New("string")),
						schematest.WithRequired("email", sp[0], sp[1]),
					),
				})

				require.NoError(t, err)
				obj := v.(map[string]any)
				prefix := strings.ToLower(obj[sp[0]].(string)) + "." + strings.ToLower(obj[sp[1]].(string)) + "@"
				require.True(t, strings.HasPrefix(obj["email"].(string), prefix), "%v", obj)
			})
		}
	})

	t.Run("single path resolves to the person name node", func(t *testing.T) {
		paths := map[string]string{
			"firstName":         "/firstname",
			"first_name":        "/firstname",
			"first-name":        "/firstname",
			"FirstName":         "/firstname",
			"givenName":         "/firstname",
			"given_name":        "/firstname",
			"lastName":          "/lastname",
			"last_name":         "/lastname",
			"last-name":         "/lastname",
			"LastName":          "/lastname",
			"familyName":        "/lastname",
			"surname":           "/lastname",
			"customerFirstName": "/firstname",
			"billingLastName":   "/lastname",
		}

		for path, node := range paths {
			t.Run(path, func(t *testing.T) {
				Seed(1234567)

				result, err := Explain(NewRequest([]string{path}, nil, nil))

				require.NoError(t, err)
				require.Len(t, result.Matches, 1)
				require.True(t, strings.HasSuffix(result.Matches[0].Node, node), "node %v, value %v", result.Matches[0].Node, result.Value)
			})
		}
	})
}

func TestDetectDomain_IgnoresUnderscoreAndHyphen(t *testing.T) {
	for _, names := range [][]string{{"first_name", "last_name"}, {"first-name", "last-name"}, {"FirstName", "LastName"}} {
		s := schematest.New("object")
		for _, name := range names {
			schematest.WithProperty(name, schematest.New("string"))(s)
		}

		require.Equal(t, "person", detectDomain(s, g.root), "%v", names)
	}
}

func TestFirstAndLastNameNodesAreSharedWithRoot(t *testing.T) {
	for _, name := range []string{"firstname", "lastname"} {
		require.Same(t, g.root.child(name), personal[0].child(name), name)
		require.Same(t, g.root.child(name), FindByName(name), name)
	}
}

func TestPersonNameAttributesDoNotCaptureOtherNames(t *testing.T) {
	// guards the nodes these paths resolved to before the person name attributes were added
	paths := map[string]string{
		"name":        "/name",
		"productName": "/product/name",
		"companyName": "/company/name",
		"username":    "/username",
		"userName":    "/username",
		"fullName":    "/name",
		"displayName": "/name",
		"nickname":    "fakeBySchema",
		"lastLogin":   "/lastlogin",
	}

	for path, node := range paths {
		t.Run(path, func(t *testing.T) {
			Seed(1234567)

			result, err := Explain(NewRequest([]string{path}, nil, nil))

			require.NoError(t, err)
			require.Len(t, result.Matches, 1)
			require.Equal(t, node, result.Matches[0].Node, "tokens %v", result.Matches[0].Tokens)
		})
	}
}

func TestPhone_Location(t *testing.T) {
	t.Run("phone has the calling code and length of the country", func(t *testing.T) {
		for _, c := range countries {
			for _, name := range []string{"phone", "phoneNumber", "fax"} {
				v, err := New(requestIn(c.code, name, nil))
				require.NoError(t, err)
				require.Regexp(t, fmt.Sprintf(`^\+%s\d{%d}$`, c.callingCode, c.nationalPhoneLength), v, c.code)
			}
		}
	})

	t.Run("lone phone picks a country", func(t *testing.T) {
		r := NewRequest([]string{"phone"}, nil, nil)
		v, err := New(r)
		require.NoError(t, err)

		c := existingLocation(r)
		require.NotNil(t, c)
		require.Regexp(t, fmt.Sprintf(`^\+%s\d{%d}$`, c.callingCode, c.nationalPhoneLength), v)
	})

	t.Run("phone in the parent of an address fits the country of the address", func(t *testing.T) {
		s := schematest.New("object",
			schematest.WithProperty("phone", nil),
			schematest.WithProperty("address", schematest.New("object",
				schematest.WithProperty("country", nil),
				schematest.WithRequired("country"),
			)),
			schematest.WithRequired("phone", "address"),
		)
		for seed := int64(1); seed <= 30; seed++ {
			Seed(seed)
			v, err := New(NewRequest(nil, s, nil))
			require.NoError(t, err)
			m := v.(map[string]any)
			c := countryByName(t, m["address"].(map[string]any)["country"].(string))
			require.True(t, strings.HasPrefix(m["phone"].(string), "+"+c.callingCode), "%v", m)
		}
	})

	t.Run("contact phone has the calling code of the country", func(t *testing.T) {
		r := requestIn("CH", "contact", nil)
		v, err := New(r)
		require.NoError(t, err)
		require.Regexp(t, `^\+41\d{9}$`, v.(map[string]any)["phone"])
	})

	t.Run("maxLength shortens the national number", func(t *testing.T) {
		v, err := New(requestIn("CH", "phone", schematest.New("string", schematest.WithMaxLength(8))))
		require.NoError(t, err)
		require.Regexp(t, `^\+41\d{5}$`, v)
	})

	t.Run("minLength lengthens the national number", func(t *testing.T) {
		v, err := New(requestIn("CH", "phone", schematest.New("string", schematest.WithMinLength(15))))
		require.NoError(t, err)
		require.Regexp(t, `^\+41\d{12,}$`, v)
		require.GreaterOrEqual(t, len(v.(string)), 15)
	})

	t.Run("maxLength too short for the calling code falls back", func(t *testing.T) {
		v, err := New(requestIn("CH", "phone", schematest.New("string", schematest.WithMaxLength(3))))
		require.NoError(t, err)
		require.LessOrEqual(t, len(v.(string)), 3)
	})
}
