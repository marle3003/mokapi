package acceptance

import (
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// countryFacts describe what a mock developer expects from a country, written down independently
// of Mokapi's dataset.
type countryFacts struct {
	name        string
	zip         *regexp.Regexp
	callingCode string
	currency    string
	states      []string
}

var countryFactsByCode = map[string]countryFacts{
	"US": {"United States", regexp.MustCompile(`^\d{5}$`), "1", "USD", states("New York", "California", "Illinois", "Texas", "Arizona", "Washington", "Florida", "Massachusetts")},
	"CA": {"Canada", regexp.MustCompile(`^[A-Z]\d[A-Z] \d[A-Z]\d$`), "1", "CAD", states("Ontario", "Quebec", "British Columbia", "Alberta", "Manitoba", "Nova Scotia")},
	"MX": {"Mexico", regexp.MustCompile(`^\d{5}$`), "52", "MXN", states("Ciudad de México", "Jalisco", "Nuevo León", "Puebla", "Baja California", "Guanajuato", "Quintana Roo", "Yucatán")},
	"BR": {"Brazil", regexp.MustCompile(`^\d{5}-\d{3}$`), "55", "BRL", states("São Paulo", "Rio de Janeiro", "Distrito Federal", "Bahia", "Ceará", "Minas Gerais", "Paraná", "Rio Grande do Sul")},
	"GB": {"United Kingdom", regexp.MustCompile(`^[A-Z]{1,2}\d[A-Z\d]? \d[A-Z]{2}$`), "44", "GBP", states("England", "Scotland")},
	"DE": {"Germany", regexp.MustCompile(`^\d{5}$`), "49", "EUR", states("Berlin", "Hamburg", "Bayern", "Nordrhein-Westfalen", "Hessen", "Baden-Württemberg", "Sachsen", "Niedersachsen")},
	"FR": {"France", regexp.MustCompile(`^\d{5}$`), "33", "EUR", states("Île-de-France", "Provence-Alpes-Côte d'Azur", "Auvergne-Rhône-Alpes", "Occitanie", "Pays de la Loire", "Nouvelle-Aquitaine", "Hauts-de-France")},
	"CH": {"Switzerland", regexp.MustCompile(`^\d{4}$`), "41", "CHF", states("Zürich", "Genève", "Basel-Stadt", "Bern", "Vaud", "Luzern", "St. Gallen", "Ticino")},
	"IT": {"Italy", regexp.MustCompile(`^\d{5}$`), "39", "EUR", states("Roma", "Milano", "Napoli", "Torino", "Palermo", "Genova", "Bologna", "Firenze")},
	"ES": {"Spain", regexp.MustCompile(`^\d{5}$`), "34", "EUR", states("Madrid", "Barcelona", "Valencia", "Sevilla", "Zaragoza", "Málaga", "Bizkaia", "Alicante")},
	"NL": {"Netherlands", regexp.MustCompile(`^\d{4} [A-Z]{2}$`), "31", "EUR", states("Noord-Holland", "Zuid-Holland", "Utrecht", "Noord-Brabant", "Groningen", "Limburg", "Gelderland")},
	"SE": {"Sweden", regexp.MustCompile(`^\d{3} \d{2}$`), "46", "SEK", states("Stockholms län", "Västra Götalands län", "Skåne län", "Uppsala län", "Västmanlands län", "Örebro län", "Östergötlands län")},
	"IN": {"India", regexp.MustCompile(`^\d{6}$`), "91", "INR", states("Maharashtra", "Delhi", "Karnataka", "Tamil Nadu", "West Bengal", "Telangana", "Gujarat")},
	"JP": {"Japan", regexp.MustCompile(`^\d{3}-\d{4}$`), "81", "JPY", states("Tokyo", "Osaka", "Kanagawa", "Aichi", "Hokkaido", "Kyoto", "Fukuoka", "Hyogo")},
	"AU": {"Australia", regexp.MustCompile(`^\d{4}$`), "61", "AUD", states("New South Wales", "Victoria", "Queensland", "Western Australia", "South Australia", "Tasmania", "Australian Capital Territory", "Northern Territory")},
}

func states(names ...string) []string { return names }

func countryCodeOfName(name string) (string, bool) {
	for code, facts := range countryFactsByCode {
		if facts.name == name {
			return code, true
		}
	}
	return "", false
}

type FakerLocationSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *FakerLocationSuite) SetupSuite() {
	port := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://localhost:%d", port)
	dir := writeFixtures(suite.T(), "faker-location", map[string]int{"HTTP": port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

// TestCustomerAddressFitsOneCountry verifies that the address, phone and currency of a generated
// customer belong to the same country.
func (suite *FakerLocationSuite) TestCustomerAddressFitsOneCountry() {
	for i := 0; i < 10; i++ {
		try.GetRequest(suite.T(), suite.baseUrl+"/customer", nil,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(func(t *testing.T, body string) {
				var customer struct {
					Phone    string `json:"phone"`
					Currency string `json:"currency"`
					Address  struct {
						State       string `json:"state"`
						ZipCode     string `json:"zipCode"`
						Country     string `json:"country"`
						CountryCode string `json:"countryCode"`
					} `json:"address"`
				}
				require.NoError(t, json.Unmarshal([]byte(body), &customer), body)

				code := customer.Address.CountryCode
				facts, ok := countryFactsByCode[code]
				require.True(t, ok, "unknown country code in %v", body)
				require.Equal(t, facts.name, customer.Address.Country, body)
				require.Regexp(t, facts.zip, customer.Address.ZipCode, body)
				require.True(t, strings.HasPrefix(customer.Phone, "+"+facts.callingCode), "phone %v does not fit %v", customer.Phone, code)
				require.Equal(t, facts.currency, customer.Currency, body)
				require.Contains(t, facts.states, customer.Address.State, body)
			}))
	}
}

// TestBillingAndShippingAreEachConsistent verifies that every address of an order is consistent
// in itself and that billing and shipping may be in different countries.
func (suite *FakerLocationSuite) TestBillingAndShippingAreEachConsistent() {
	differ := false
	for i := 0; i < 20; i++ {
		try.GetRequest(suite.T(), suite.baseUrl+"/order", nil,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(func(t *testing.T, body string) {
				type address struct {
					Country     string `json:"country"`
					CountryCode string `json:"countryCode"`
				}
				var order struct {
					Billing  address `json:"billingAddress"`
					Shipping address `json:"shippingAddress"`
				}
				require.NoError(t, json.Unmarshal([]byte(body), &order), body)
				for _, a := range []address{order.Billing, order.Shipping} {
					code, ok := countryCodeOfName(a.Country)
					require.True(t, ok, "unknown country in %v", body)
					require.Equal(t, code, a.CountryCode, body)
				}
				if order.Billing.CountryCode != order.Shipping.CountryCode {
					differ = true
				}
			}))
	}
	require.True(suite.T(), differ, "billing and shipping had the same country in all orders")
}

// TestSchemaConstraintsWinOverTheCountry verifies that enum, pattern and maxLength of a schema are respected by the location properties.
func (suite *FakerLocationSuite) TestSchemaConstraintsWinOverTheCountry() {
	for i := 0; i < 10; i++ {
		try.GetRequest(suite.T(), suite.baseUrl+"/constrained", nil,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(func(t *testing.T, body string) {
				var res map[string]string
				require.NoError(t, json.Unmarshal([]byte(body), &res), body)
				require.Contains(t, []string{"Atlantis", "Narnia"}, res["country"], body)
				require.Regexp(t, `^[0-9]{4}$`, res["zipCode"], body)
				require.LessOrEqual(t, len(res["city"]), 3, body)
				require.Regexp(t, `^[A-Z]{2}$`, res["countryCode"], body)
			}))
	}
}

// TestStandaloneCountryCodeIsAnIsoCode verifies that a lone countryCode property holds a country
// code and not random letters.
func (suite *FakerLocationSuite) TestStandaloneCountryCodeIsAnIsoCode() {
	for i := 0; i < 10; i++ {
		try.GetRequest(suite.T(), suite.baseUrl+"/country-code", nil,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(func(t *testing.T, body string) {
				var res map[string]string
				require.NoError(t, json.Unmarshal([]byte(body), &res), body)
				_, ok := countryFactsByCode[res["countryCode"]]
				require.True(t, ok, fmt.Sprintf("not an ISO country code: %v", body))
			}))
	}
}
