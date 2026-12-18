package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mokapi/config/static"
	"mokapi/ldap"
	"mokapi/try"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/stretchr/testify/require"
)

// LdapScriptSuite is a mock developer who scripts two LDAP APIs with app.ldap():
//   - Company LDAP has people, groups and a few subtrees the script treats specially
//   - Other LDAP is a second API to scope handlers by API
//
// Every test uses its own DNs, because all tests share one Mokapi.
type LdapScriptSuite struct {
	BaseSuite
	httpPort, companyPort, otherPort int
}

// receivedLdap is an LDAP request as a handler of script.js has seen it.
type receivedLdap struct {
	Handler   string `json:"handler"`
	Operation string `json:"operation"`
	Api       string `json:"api"`
	Dn        string `json:"dn"`
}

const (
	people = "ou=people,dc=example,dc=com"
	groups = "ou=groups,dc=example,dc=com"
	locked = "ou=locked,dc=example,dc=com"
)

func (suite *LdapScriptSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.companyPort, suite.otherPort = try.GetFreePort(), try.GetFreePort(), try.GetFreePort()
	ports := map[string]int{"HTTP": suite.httpPort, "LDAP_COMPANY": suite.companyPort, "LDAP_OTHER": suite.otherPort}

	// the ports are only known at runtime
	dir := t.TempDir()
	for _, file := range []string{"api.yml", "ldap-company.yml", "ldap-other.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("ldap-script", file))
		require.NoError(t, err)
		for name, port := range ports {
			content = bytes.ReplaceAll(content, []byte("__"+name+"__"), []byte(fmt.Sprint(port)))
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	waitForScript(t, suite.baseUrl())
	for _, title := range []string{"Company LDAP", "Other LDAP"} {
		try.WaitFor(t, func() bool {
			info := suite.cmd.App.Ldap.Get(title)
			return info != nil && info.Config() != nil
		})
	}
	try.WaitFor(t, func() bool { return isListening(suite.companyPort) && isListening(suite.otherPort) })
}

func (suite *LdapScriptSuite) baseUrl() string {
	return fmt.Sprintf("http://127.0.0.1:%d", suite.httpPort)
}

func (suite *LdapScriptSuite) getJSON(url string, v any) {
	t := suite.T()
	t.Helper()
	res, err := http.Get(url)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, http.StatusOK, res.StatusCode, url)
	require.NoError(t, json.NewDecoder(res.Body).Decode(v))
}

// client is an LDAP client of the given API, closed when the test ends.
func (suite *LdapScriptSuite) client(port int) *ldap.Client {
	t := suite.T()
	t.Helper()
	c := ldap.NewClient(fmt.Sprintf("127.0.0.1:%d", port))
	require.NoError(t, c.Dial())
	t.Cleanup(c.Close)
	return c
}

func (suite *LdapScriptSuite) company() *ldap.Client { return suite.client(suite.companyPort) }

// seen returns the requests the handler of script.js with the given name has seen for an
// operation and DN.
func (suite *LdapScriptSuite) seen(handler, operation, dn string) []receivedLdap {
	suite.T().Helper()
	var all []receivedLdap
	suite.getJSON(suite.baseUrl()+"/received", &all)
	var result []receivedLdap
	for _, r := range all {
		if r.Handler == handler && r.Operation == operation && r.Dn == dn {
			result = append(result, r)
		}
	}
	return result
}

func (suite *LdapScriptSuite) requireSeen(handler, operation, dn string) receivedLdap {
	suite.T().Helper()
	requests := suite.seen(handler, operation, dn)
	require.Len(suite.T(), requests, 1, "handler %s should have seen %s %s once", handler, operation, dn)
	return requests[0]
}

// logEntry returns the data of the dashboard log entry of an LDAP API for an operation
// ("Bind", "Search", ..., "ModifyDN") on a DN.
func (suite *LdapScriptSuite) logEntry(api, operation, dn string) map[string]any {
	t := suite.T()
	t.Helper()
	var page struct {
		Items []struct {
			Data map[string]any `json:"data"`
		} `json:"items"`
	}
	suite.getJSON(fmt.Sprintf("http://127.0.0.1:%d/api/events?traits[namespace]=ldap&traits[name]=%s&size=1000",
		suite.cfg.Api.Port, url.QueryEscape(api)), &page)
	for _, e := range page.Items {
		request, _ := e.Data["request"].(map[string]any)
		if request["operation"] != operation {
			continue
		}
		for _, key := range []string{"name", "baseDN", "dn"} {
			if request[key] == dn {
				return e.Data
			}
		}
	}
	t.Fatalf("no %s log entry for %q in %q", operation, dn, api)
	return nil
}

func (suite *LdapScriptSuite) logStatus(operation, dn string) (status, message string) {
	response := suite.logEntry("Company LDAP", operation, dn)["response"].(map[string]any)
	message, _ = response["message"].(string)
	return response["status"].(string), message
}

// exists searches the whole subtree below a DN for the entry.
func (suite *LdapScriptSuite) exists(dn string) bool {
	suite.T().Helper()
	res, err := suite.company().Search(&ldap.SearchRequest{BaseDN: dn, Scope: ldap.ScopeBaseObject, Filter: "(objectClass=*)"})
	require.NoError(suite.T(), err)
	return len(res.Results) == 1
}

func (suite *LdapScriptSuite) add(dn string) *ldap.AddResponse {
	suite.T().Helper()
	res, err := suite.company().Add(&ldap.AddRequest{Dn: dn, Attributes: []ldap.Attribute{{Type: "uid", Values: []string{"x"}}}})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptSuite) replace(dn, attribute, value string) *ldap.ModifyResponse {
	suite.T().Helper()
	res, err := suite.company().Modify(&ldap.ModifyRequest{Dn: dn, Items: []ldap.ModificationItem{
		{Operation: ldap.ReplaceOperation, Modification: ldap.Modification{Type: attribute, Values: []string{value}}},
	}})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptSuite) delete(dn string) *ldap.DeleteResponse {
	suite.T().Helper()
	res, err := suite.company().Delete(&ldap.DeleteRequest{Dn: dn})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptSuite) rename(dn, newRdn string) *ldap.ModifyDNResponse {
	suite.T().Helper()
	res, err := suite.company().ModifyDn(&ldap.ModifyDNRequest{Dn: dn, NewRdn: newRdn, DeleteOldDn: true})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptSuite) bind(c *ldap.Client, dn, password string) *ldap.BindResponse {
	suite.T().Helper()
	res, err := c.Bind(dn, password)
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptSuite) compare(dn, attribute, value string) *ldap.CompareResponse {
	suite.T().Helper()
	res, err := suite.company().Compare(&ldap.CompareRequest{Dn: dn, Attribute: attribute, Value: value})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptSuite) search(c *ldap.Client, baseDN, filter string) *ldap.SearchResponse {
	suite.T().Helper()
	res, err := c.Search(&ldap.SearchRequest{BaseDN: baseDN, Scope: ldap.ScopeWholeSubtree, Filter: filter})
	require.NoError(suite.T(), err)
	return res
}

// TestHandlerReceivesApi verifies that app.ldap() handlers run for all seven operations and
// that every request names the API.
func (suite *LdapScriptSuite) TestHandlerReceivesApi() {
	t := suite.T()
	entry := "uid=api-test," + groups
	renamed := "uid=api-test-renamed," + groups

	suite.bind(suite.company(), "uid=api-bind,"+groups, "secret")
	suite.search(suite.company(), "cn=api-search,"+groups, "(objectClass=*)")
	suite.compare("cn=api-compare,"+groups, "cn", "admins")
	require.Equal(t, ldap.Success, suite.add(entry).ResultCode)
	require.Equal(t, ldap.Success, suite.replace(entry, "mail", "api@example.com").ResultCode)
	require.Equal(t, ldap.Success, suite.rename(entry, "uid=api-test-renamed").ResultCode)
	require.Equal(t, ldap.Success, suite.delete(renamed).ResultCode)

	for operation, dn := range map[string]string{
		"bind":     "uid=api-bind," + groups,
		"search":   "cn=api-search," + groups,
		"compare":  "cn=api-compare," + groups,
		"add":      entry,
		"modify":   entry,
		"modifyDn": entry,
		"delete":   renamed,
	} {
		seen := suite.requireSeen("all", operation, dn)
		require.Equal(t, "Company LDAP", seen.Api, operation)
	}
}

// TestHandlerScopedByApi verifies that app.api(title).ldap() handlers run only for operations of
// that API.
func (suite *LdapScriptSuite) TestHandlerScopedByApi() {
	t := suite.T()
	suite.bind(suite.client(suite.otherPort), "uid=dave,dc=other,dc=org", "secret")
	suite.bind(suite.company(), "uid=scoped,"+people, "secret")

	require.Equal(t, "Other LDAP", suite.requireSeen("other", "bind", "uid=dave,dc=other,dc=org").Api)
	require.Empty(t, suite.seen("other", "bind", "uid=scoped,"+people))
	require.Empty(t, suite.seen("company", "bind", "uid=dave,dc=other,dc=org"))
	require.Equal(t, "Company LDAP", suite.requireSeen("company", "bind", "uid=scoped,"+people).Api)
	require.Equal(t, "Other LDAP", suite.requireSeen("all", "bind", "uid=dave,dc=other,dc=org").Api)
}

// TestOnLdapAndSearchHandlerRunTogether verifies that on('ldap') and app.ldap().search() both run
// for a search and both see the API.
func (suite *LdapScriptSuite) TestOnLdapAndSearchHandlerRunTogether() {
	dn := "cn=on-ldap," + groups

	suite.search(suite.company(), dn, "(cn=admins)")

	require.Equal(suite.T(), "Company LDAP", suite.requireSeen("all", "search", dn).Api)
	require.Equal(suite.T(), "Company LDAP", suite.requireSeen("on-ldap", "search", dn).Api)
}

// TestRejectedAddIsNotApplied verifies that a handler can refuse an add: the client gets the
// status and message, the entry is not created and the dashboard log shows the refusal.
func (suite *LdapScriptSuite) TestRejectedAddIsNotApplied() {
	t := suite.T()
	dn := "uid=rejected-add," + locked

	res := suite.add(dn)

	require.Equal(t, ldap.InsufficientAccessRights, res.ResultCode)
	require.Equal(t, "ou=locked is read only", res.Message)
	require.False(t, suite.exists(dn))
	status, message := suite.logStatus("Add", dn)
	require.Equal(t, "InsufficientAccessRights", status)
	require.Equal(t, "ou=locked is read only", message)
}

// TestPriorityTagsTrackActionsOnAllOperations verifies that the handlers of all seven operations
// show up as actions of their dashboard log entry, highest priority first, with their tags.
func (suite *LdapScriptSuite) TestPriorityTagsTrackActionsOnAllOperations() {
	t := suite.T()
	tracked := "ou=tracked,dc=example,dc=com"
	c := suite.company()

	suite.bind(c, "uid=t,"+tracked, "secret")
	suite.search(c, tracked, "(uid=t)")
	suite.compare("uid=t,"+tracked, "mail", "t@example.com")
	require.Equal(t, ldap.Success, suite.add("uid=t-new,"+tracked).ResultCode)
	require.Equal(t, ldap.Success, suite.replace("uid=t,"+tracked, "mail", "t2@example.com").ResultCode)
	require.Equal(t, ldap.Success, suite.delete("uid=t-delete,"+tracked).ResultCode)
	require.Equal(t, ldap.Success, suite.rename("uid=t-rename,"+tracked, "uid=t-renamed").ResultCode)

	for operation, dn := range map[string]string{
		"Bind":     "uid=t," + tracked,
		"Search":   tracked,
		"Compare":  "uid=t," + tracked,
		"Add":      "uid=t-new," + tracked,
		"Modify":   "uid=t," + tracked,
		"Delete":   "uid=t-delete," + tracked,
		"ModifyDN": "uid=t-rename," + tracked,
	} {
		var order []any
		for _, a := range suite.logEntry("Company LDAP", operation, dn)["actions"].([]any) {
			order = append(order, a.(map[string]any)["tags"].(map[string]any)["order"])
		}
		require.Equal(t, []any{"first", "second"}, order, operation)
	}
}
