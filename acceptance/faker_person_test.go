package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type FakerPersonSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *FakerPersonSuite) SetupSuite() {
	port := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://localhost:%d", port)
	dir := writeFixtures(suite.T(), "faker-person", map[string]int{"HTTP": port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

var nonAlphanumeric = regexp.MustCompile(`[^a-z0-9]`)

// domainOf returns the part of an email address after the @.
func domainOf(t *testing.T, address string) string {
	t.Helper()
	parsed, err := mail.ParseAddress(address)
	require.NoError(t, err, address)
	return parsed.Address[strings.LastIndex(parsed.Address, "@")+1:]
}

// companyLabel reduces a company name to the letters and digits a domain can hold, the way a
// mock developer would expect "Golden Helix" to become "goldenhelix".
func companyLabel(company string) string {
	return nonAlphanumeric.ReplaceAllString(strings.ToLower(company), "")
}

func getPersonJson(suite *FakerPersonSuite, path string, check func(t *testing.T, body string)) {
	for i := 0; i < 20; i++ {
		try.GetRequest(suite.T(), suite.baseUrl+path, nil,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(check))
	}
}

// yearsSince returns the full years between a birth date and today.
func yearsSince(birth time.Time, today time.Time) int {
	years := today.Year() - birth.Year()
	if today.Month() < birth.Month() || (today.Month() == birth.Month() && today.Day() < birth.Day()) {
		years--
	}
	return years
}

// TestEmailUsesTheCompanyDomain verifies that the email of an employee ends with the domain of
// the company, e.g. Golden Helix gives goldenhelix.com.
func (suite *FakerPersonSuite) TestEmailUsesTheCompanyDomain() {
	getPersonJson(suite, "/employee", func(t *testing.T, body string) {
		var res struct {
			Company string `json:"company"`
			Email   string `json:"email"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)

		domain := domainOf(t, res.Email)
		require.True(t, strings.HasSuffix(domain, ".com"), body)
		label := strings.TrimSuffix(domain, ".com")
		require.NotEmpty(t, label, body)
		// legal suffixes such as Inc or LLC are dropped, so the label is a prefix of the company
		require.True(t, strings.HasPrefix(companyLabel(res.Company), label), "email %v does not fit company %v", res.Email, res.Company)
	})
}

// TestWebsiteWinsOverCompany verifies that the email uses the host of the website when the
// object has a website and a company.
func (suite *FakerPersonSuite) TestWebsiteWinsOverCompany() {
	getPersonJson(suite, "/employee-website", func(t *testing.T, body string) {
		var res struct {
			Website string `json:"website"`
			Email   string `json:"email"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.Equal(t, strings.TrimPrefix(strings.ToLower(res.Website), "www."), domainOf(t, res.Email), body)
	})
}

// TestDomainWinsOverCompany verifies that the email uses the domain property when the object has
// a domain and a company.
func (suite *FakerPersonSuite) TestDomainWinsOverCompany() {
	getPersonJson(suite, "/employee-domain", func(t *testing.T, body string) {
		var res struct {
			Domain string `json:"domain"`
			Email  string `json:"email"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.NotEmpty(t, res.Domain, body)
		require.Equal(t, strings.ToLower(res.Domain), domainOf(t, res.Email), body)
	})
}

// TestNestedContactUsesTheCompanyOfTheParent verifies that the email of a nested contact uses
// the company of the enclosing object.
func (suite *FakerPersonSuite) TestNestedContactUsesTheCompanyOfTheParent() {
	getPersonJson(suite, "/account", func(t *testing.T, body string) {
		var res struct {
			Company string `json:"company"`
			Contact struct {
				Email string `json:"email"`
			} `json:"contact"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)

		label := strings.TrimSuffix(domainOf(t, res.Contact.Email), ".com")
		require.NotEmpty(t, label, body)
		require.True(t, strings.HasPrefix(companyLabel(res.Company), label), "email %v does not fit company %v", res.Contact.Email, res.Company)
	})
}

// TestAgeFitsTheBirthDate verifies that the age of a person equals the years since the birth
// date, although the birth date is listed first.
func (suite *FakerPersonSuite) TestAgeFitsTheBirthDate() {
	getPersonJson(suite, "/person", func(t *testing.T, body string) {
		var res struct {
			BirthDate string `json:"birthDate"`
			Age       int    `json:"age"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		birth, err := time.Parse("2006-01-02", res.BirthDate)
		require.NoError(t, err, body)
		require.Equal(t, yearsSince(birth, time.Now()), res.Age, body)
	})
}

// TestAgeFitsDateOfBirthWithTime verifies that dateOfBirth with format date-time fits the age.
func (suite *FakerPersonSuite) TestAgeFitsDateOfBirthWithTime() {
	getPersonJson(suite, "/person-date-time", func(t *testing.T, body string) {
		var res struct {
			DateOfBirth string `json:"dateOfBirth"`
			Age         int    `json:"age"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		birth, err := time.Parse(time.RFC3339, res.DateOfBirth)
		require.NoError(t, err, body)
		require.Equal(t, yearsSince(birth, time.Now()), res.Age, body)
	})
}

// TestAgeLimitsHold verifies that minimum and maximum of the age are respected and that the birth
// date still fits.
func (suite *FakerPersonSuite) TestAgeLimitsHold() {
	getPersonJson(suite, "/adult", func(t *testing.T, body string) {
		var res struct {
			BirthDate string `json:"birthDate"`
			Age       int    `json:"age"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.GreaterOrEqual(t, res.Age, 18, body)
		require.LessOrEqual(t, res.Age, 65, body)
		birth, err := time.Parse("2006-01-02", res.BirthDate)
		require.NoError(t, err, body)
		require.Equal(t, yearsSince(birth, time.Now()), res.Age, body)
	})
}

// TestPlainEmailStaysValid verifies that an email without any other property is a valid address.
func (suite *FakerPersonSuite) TestPlainEmailStaysValid() {
	getPersonJson(suite, "/plain", func(t *testing.T, body string) {
		var res struct {
			Email string `json:"email"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		_, err := mail.ParseAddress(res.Email)
		require.NoError(t, err, body)
	})
}
