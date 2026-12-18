package generator

import (
	"fmt"
	"mokapi/schema/json/schema"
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
		"companyName": "/company/companyName",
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

func TestPersonAgeAndBirthDate(t *testing.T) {
	person := func(props ...string) *schema.Schema {
		return schematest.New("object", schematest.WithRequired(props...))
	}
	generate := func(t *testing.T, s *schema.Schema, seed int64) map[string]any {
		t.Helper()
		Seed(seed)
		v, err := New(NewRequest(nil, s, nil))
		require.NoError(t, err)
		return v.(map[string]any)
	}
	// birthOf parses a birth date given as date or date-time
	birthOf := func(t *testing.T, v any) time.Time {
		t.Helper()
		s := v.(string)
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			d, err = time.Parse(time.RFC3339, s)
		}
		require.NoError(t, err, s)
		return d
	}
	fits := func(t *testing.T, obj map[string]any, birthName string) {
		t.Helper()
		today := time.Now()
		if time.Now().Day() != today.Day() {
			t.Skip("midnight")
		}
		require.EqualValues(t, ageOn(birthOf(t, obj[birthName]), today), obj["age"], "%v", obj)
	}

	for _, birthName := range []string{"birthDate", "birthday", "dateOfBirth"} {
		for _, order := range [][]string{{birthName, "age"}, {"age", birthName}} {
			t.Run(birthName+" fits the age, order "+strings.Join(order, ","), func(t *testing.T) {
				s := person(order...)
				schematest.WithProperty("age", schematest.New("integer"))(s)
				schematest.WithProperty(birthName, schematest.New("string", schematest.WithFormat("date")))(s)

				for seed := int64(1); seed <= 50; seed++ {
					fits(t, generate(t, s, seed), birthName)
				}
			})
		}
	}

	t.Run("format date-time", func(t *testing.T) {
		s := person("dateOfBirth", "age")
		schematest.WithProperty("age", schematest.New("integer"))(s)
		schematest.WithProperty("dateOfBirth", schematest.New("string", schematest.WithFormat("date-time")))(s)

		for seed := int64(1); seed <= 50; seed++ {
			obj := generate(t, s, seed)
			_, err := time.Parse(time.RFC3339, obj["dateOfBirth"].(string))
			require.NoError(t, err, "%v", obj)
			fits(t, obj, "dateOfBirth")
		}
	})

	t.Run("no format gives a date", func(t *testing.T) {
		s := person("birthDate", "age")
		schematest.WithProperty("age", schematest.New("integer"))(s)
		schematest.WithProperty("birthDate", schematest.New("string"))(s)

		obj := generate(t, s, 1)
		_, err := time.Parse("2006-01-02", obj["birthDate"].(string))
		require.NoError(t, err, "%v", obj)
		fits(t, obj, "birthDate")
	})

	t.Run("age as number", func(t *testing.T) {
		s := person("birthDate", "age")
		schematest.WithProperty("age", schematest.New("number"))(s)
		schematest.WithProperty("birthDate", schematest.New("string", schematest.WithFormat("date")))(s)

		for seed := int64(1); seed <= 20; seed++ {
			obj := generate(t, s, seed)
			require.IsType(t, float64(0), obj["age"], "%v", obj)
			fits(t, obj, "birthDate")
		}
	})

	t.Run("limits of the age hold in both orders", func(t *testing.T) {
		limits := map[string]*schema.Schema{
			"minimum and maximum": schematest.New("integer", schematest.WithMinimum(18), schematest.WithMaximum(65)),
			"exclusiveMinimum":    schematest.New("integer", schematest.WithExclusiveMinimum(59), schematest.WithMaximum(61)),
		}
		for name, ageSchema := range limits {
			for _, order := range [][]string{{"birthDate", "age"}, {"age", "birthDate"}} {
				t.Run(name+" "+strings.Join(order, ","), func(t *testing.T) {
					s := person(order...)
					schematest.WithProperty("age", ageSchema)(s)
					schematest.WithProperty("birthDate", schematest.New("string", schematest.WithFormat("date")))(s)

					for seed := int64(1); seed <= 50; seed++ {
						obj := generate(t, s, seed)
						age := obj["age"].(int64)
						if name == "exclusiveMinimum" {
							require.Contains(t, []int64{60, 61}, age, "%v", obj)
						} else {
							require.GreaterOrEqual(t, age, int64(18), "%v", obj)
							require.LessOrEqual(t, age, int64(65), "%v", obj)
						}
						fits(t, obj, "birthDate")
					}
				})
			}
		}
	})

	t.Run("birth date without an age is drawn as before", func(t *testing.T) {
		s := person("birthDate")
		schematest.WithProperty("birthDate", schematest.New("string", schematest.WithFormat("date")))(s)

		obj := generate(t, s, 1)
		d := birthOf(t, obj["birthDate"])
		require.GreaterOrEqual(t, d.Year(), 1940, "%v", obj)
	})

	t.Run("age of a person without a birth date is between 1 and 100", func(t *testing.T) {
		for seed := int64(1); seed <= 300; seed++ {
			s := person("firstName", "age")
			schematest.WithProperty("firstName", schematest.New("string"))(s)
			schematest.WithProperty("age", schematest.New("integer"))(s)
			age := generate(t, s, seed)["age"].(int64)
			require.GreaterOrEqual(t, age, int64(1))
			require.LessOrEqual(t, age, int64(100))
		}
	})

	t.Run("a nested birth date does not use the age of the parent", func(t *testing.T) {
		parent := person("age", "child")
		schematest.WithProperty("age", schematest.New("integer", schematest.WithMinimum(90), schematest.WithMaximum(100)))(parent)
		child := person("birthDate")
		schematest.WithProperty("birthDate", schematest.New("string", schematest.WithFormat("date")))(child)
		schematest.WithProperty("child", child)(parent)

		young := false
		for seed := int64(1); seed <= 50; seed++ {
			obj := generate(t, parent, seed)
			childBirth := birthOf(t, obj["child"].(map[string]any)["birthDate"])
			if ageOn(childBirth, time.Now()) < 90 {
				young = true
			}
		}
		require.True(t, young, "the nested birth date followed the age of the parent")
	})

	t.Run("a retry draws a new age that fits the birth date", func(t *testing.T) {
		// fails whenever the age is 50 or less: the condition adds a third property, maxProperties allows two
		s := person("birthDate", "age")
		schematest.WithProperty("age", schematest.New("integer"))(s)
		schematest.WithProperty("birthDate", schematest.New("string", schematest.WithFormat("date")))(s)
		schematest.WithMaxProperties(2)(s)
		schematest.WithIf(schematest.NewTypes(nil,
			schematest.WithProperty("age", schematest.New("integer", schematest.WithMaximum(50))),
			schematest.WithRequired("age"),
		))(s)
		schematest.WithThen(schematest.NewTypes(nil,
			schematest.WithProperty("extra", schematest.New("string")),
			schematest.WithRequired("extra"),
		))(s)

		for seed := int64(1); seed <= 30; seed++ {
			obj := generate(t, s, seed)
			require.Greater(t, obj["age"], int64(50), "%v", obj)
			fits(t, obj, "birthDate")
		}
	})
}
