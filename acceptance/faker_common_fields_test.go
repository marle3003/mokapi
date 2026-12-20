package acceptance

import (
	"encoding/json"
	"fmt"
	"math"
	"mokapi/config/static"
	"mokapi/try"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/stretchr/testify/require"
)

// FakerCommonFieldsSuite verifies that status, timezone, locale and money fields of a generated
// response look like a mock developer expects: readable states, values that belong to the country
// of the address, and realistic amounts that still respect the constraints of the schema.
type FakerCommonFieldsSuite struct {
	BaseSuite
	baseUrl string
}

func (suite *FakerCommonFieldsSuite) SetupSuite() {
	port := try.GetFreePort()
	suite.baseUrl = fmt.Sprintf("http://localhost:%d", port)
	dir := writeFixtures(suite.T(), "faker-common", map[string]int{"HTTP": port})

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)
}

var (
	generalStates = []string{"active", "inactive", "pending"}
	orderStates   = []string{"pending", "paid", "shipped", "delivered", "cancelled"}
	twoDecimals   = regexp.MustCompile(`^\d+\.\d{2}$`)
	bcp47         = regexp.MustCompile(`^[a-z]{2,3}-[A-Z]{2}$`)

	// timezonesOf lists the zones a mock developer accepts for a country.
	timezonesOf = map[string][]string{
		"US": {"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Phoenix"},
		"CA": {"America/Toronto", "America/Vancouver", "America/Edmonton", "America/Winnipeg", "America/Halifax"},
		"MX": {"America/Mexico_City", "America/Cancun", "America/Tijuana"},
		"BR": {"America/Sao_Paulo", "America/Manaus", "America/Fortaleza"},
		"GB": {"Europe/London"},
		"DE": {"Europe/Berlin"},
		"FR": {"Europe/Paris"},
		"CH": {"Europe/Zurich"},
		"IT": {"Europe/Rome"},
		"ES": {"Europe/Madrid", "Atlantic/Canary"},
		"NL": {"Europe/Amsterdam"},
		"SE": {"Europe/Stockholm"},
		"IN": {"Asia/Kolkata"},
		"JP": {"Asia/Tokyo"},
		"AU": {"Australia/Sydney", "Australia/Melbourne", "Australia/Brisbane", "Australia/Perth", "Australia/Adelaide"},
	}
)

func getCommonJson(suite *FakerCommonFieldsSuite, path string, check func(t *testing.T, body string)) {
	for i := 0; i < 20; i++ {
		try.GetRequest(suite.T(), suite.baseUrl+path, nil,
			try.HasStatusCode(http.StatusOK),
			try.AssertBody(check))
	}
}

// requireMoney checks a price: between 1 and 1000 with at most two decimals.
func requireMoney(t *testing.T, v float64, body string) {
	t.Helper()
	require.GreaterOrEqual(t, v, 1.0, body)
	require.LessOrEqual(t, v, 1000.0, body)
	cents := v * 100
	require.InDelta(t, math.Round(cents), cents, 1e-6, "more than two decimals in "+body)
}

// TestPlainStatus verifies that a status of a user is active, inactive or pending.
func (suite *FakerCommonFieldsSuite) TestPlainStatus() {
	getCommonJson(suite, "/user", func(t *testing.T, body string) {
		var res struct {
			Status string `json:"status"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.Contains(t, generalStates, res.Status, body)
	})
}

// TestOrderStatusAndMoney verifies that an order has an order state and that its total and item
// prices are realistic amounts.
func (suite *FakerCommonFieldsSuite) TestOrderStatusAndMoney() {
	getCommonJson(suite, "/order", func(t *testing.T, body string) {
		var res struct {
			Status string  `json:"status"`
			Total  float64 `json:"total"`
			Items  []struct {
				Price float64 `json:"price"`
			} `json:"items"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.Contains(t, orderStates, res.Status, body)
		requireMoney(t, res.Total, body)
		for _, item := range res.Items {
			requireMoney(t, item.Price, body)
		}
	})
}

// TestOrderStatusByPath verifies that a status under /orders is an order state.
func (suite *FakerCommonFieldsSuite) TestOrderStatusByPath() {
	getCommonJson(suite, "/orders", func(t *testing.T, body string) {
		var res []struct {
			Status string `json:"status"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		for _, o := range res {
			require.Contains(t, orderStates, o.Status, body)
		}
	})
}

// TestEnumStatusWins verifies that an enum of the schema is used for status.
func (suite *FakerCommonFieldsSuite) TestEnumStatusWins() {
	getCommonJson(suite, "/status-enum", func(t *testing.T, body string) {
		var res struct {
			Status string `json:"status"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.Contains(t, []string{"open", "closed"}, res.Status, body)
	})
}

// TestIntegerStatusStaysNumber verifies that a status of type integer is still a number.
func (suite *FakerCommonFieldsSuite) TestIntegerStatusStaysNumber() {
	getCommonJson(suite, "/status-code", func(t *testing.T, body string) {
		var res struct {
			Status int `json:"status"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
	})
}

// TestTimezoneAndLocaleFollowTheCountry verifies that timezone and locale belong to the country
// of the address, and that the country varies between requests.
func (suite *FakerCommonFieldsSuite) TestTimezoneAndLocaleFollowTheCountry() {
	countries := map[string]struct{}{}
	getCommonJson(suite, "/account", func(t *testing.T, body string) {
		var res struct {
			Timezone string `json:"timezone"`
			Locale   string `json:"locale"`
			Address  struct {
				CountryCode string `json:"countryCode"`
			} `json:"address"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		code := strings.ToUpper(res.Address.CountryCode)
		countries[code] = struct{}{}

		_, err := time.LoadLocation(res.Timezone)
		require.NoError(t, err, body)
		require.Contains(t, timezonesOf[code], res.Timezone, body)

		require.Regexp(t, bcp47, res.Locale, body)
		require.True(t, strings.HasSuffix(res.Locale, "-"+code), "locale %v does not fit country %v", res.Locale, code)
	})
	require.Greater(suite.T(), len(countries), 1, "the country should vary")
}

// TestStandaloneTimezoneAndLocale verifies that timezone and locale without an address fit
// each other.
func (suite *FakerCommonFieldsSuite) TestStandaloneTimezoneAndLocale() {
	getCommonJson(suite, "/settings", func(t *testing.T, body string) {
		var res struct {
			Timezone string `json:"timezone"`
			Locale   string `json:"locale"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		_, err := time.LoadLocation(res.Timezone)
		require.NoError(t, err, body)
		require.Regexp(t, bcp47, res.Locale, body)

		code := res.Locale[strings.Index(res.Locale, "-")+1:]
		require.Contains(t, timezonesOf[code], res.Timezone, body)
	})
}

// TestMoneyConstraintsWin verifies that minimum, maximum, multipleOf and integer type of the
// schema win over the default range.
func (suite *FakerCommonFieldsSuite) TestMoneyConstraintsWin() {
	getCommonJson(suite, "/money", func(t *testing.T, body string) {
		var res struct {
			Price  float64 `json:"price"`
			Amount float64 `json:"amount"`
			Total  int     `json:"total"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.GreaterOrEqual(t, res.Price, 5000.0, body)
		require.LessOrEqual(t, res.Price, 6000.0, body)
		require.Equal(t, 0.0, math.Mod(res.Amount, 5), body)
		require.GreaterOrEqual(t, res.Total, 0, body)
	})
}

// TestStringPriceHasTwoDecimals verifies that a price of type string is written with two decimals.
func (suite *FakerCommonFieldsSuite) TestStringPriceHasTwoDecimals() {
	getCommonJson(suite, "/money-string", func(t *testing.T, body string) {
		var res struct {
			Price string `json:"price"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.Regexp(t, twoDecimals, res.Price, body)
	})
}

// TestExclusiveMinimumIsNotReached verifies that an exclusive minimum of 0 never gives 0.
func (suite *FakerCommonFieldsSuite) TestExclusiveMinimumIsNotReached() {
	getCommonJson(suite, "/money-exclusive", func(t *testing.T, body string) {
		var res struct {
			Total float64 `json:"total"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &res), body)
		require.Greater(t, res.Total, 0.0, body)
		require.LessOrEqual(t, res.Total, 1.0, body)
	})
}
