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
	"testing"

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
	Password  string `json:"password"`
	Scope     int    `json:"scope"`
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

func (suite *LdapScriptSuite) attribute(dn, name string) []string {
	suite.T().Helper()
	res, err := suite.company().Search(&ldap.SearchRequest{BaseDN: dn, Scope: ldap.ScopeBaseObject, Filter: "(objectClass=*)"})
	require.NoError(suite.T(), err)
	require.Len(suite.T(), res.Results, 1)
	return res.Results[0].Attributes[name]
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

// TestDnHandlerRunsForSubtree verifies that dn() handlers run for the target DN of all seven
// operations when it is the DN or below it, and not for other subtrees.
func (suite *LdapScriptSuite) TestDnHandlerRunsForSubtree() {
	t := suite.T()
	entry := "uid=subtree," + people
	renamed := "uid=subtree-renamed," + people

	suite.bind(suite.company(), "uid=subtree-bind,"+people, "secret")
	suite.search(suite.company(), people, "(uid=alice)")
	suite.compare("uid=subtree-compare,"+people, "uid", "alice")
	require.Equal(t, ldap.Success, suite.add(entry).ResultCode)
	require.Equal(t, ldap.Success, suite.replace(entry, "mail", "subtree@example.com").ResultCode)
	require.Equal(t, ldap.Success, suite.rename(entry, "uid=subtree-renamed").ResultCode)
	require.Equal(t, ldap.Success, suite.delete(renamed).ResultCode)

	suite.requireSeen("people", "bind", "uid=subtree-bind,"+people)
	suite.requireSeen("people", "search", people)
	suite.requireSeen("people", "compare", "uid=subtree-compare,"+people)
	suite.requireSeen("people", "add", entry)
	suite.requireSeen("people", "modify", entry)
	suite.requireSeen("people", "modifyDn", entry)
	suite.requireSeen("people", "delete", renamed)

	suite.bind(suite.company(), "cn=admins,"+groups, "")
	suite.requireSeen("groups", "bind", "cn=admins,"+groups)
	require.Empty(t, suite.seen("people", "bind", "cn=admins,"+groups))
	require.Empty(t, suite.seen("groups", "bind", "uid=subtree-bind,"+people))
}

// TestDnMatchIsCaseInsensitiveAndNormalized verifies that dn() ignores case and spaces around ','
// and '=', but still matches on RDN boundaries.
func (suite *LdapScriptSuite) TestDnMatchIsCaseInsensitiveAndNormalized() {
	for name, dn := range map[string]string{
		"upper case":         "UID=Case,OU=People,DC=Example,DC=com",
		"spaces around ,":    "uid=comma , ou=people ,dc=example,dc=com",
		"spaces around =":    "uid = equals,ou = people,dc = example,dc = com",
		"base dn with space": "OU = People , dc=example, dc=com",
	} {
		suite.T().Run(name, func(t *testing.T) {
			suite.bind(suite.company(), dn, "")

			suite.requireSeen("people", "bind", dn)
			suite.requireSeen("people-spaced", "bind", dn)
		})
	}

	suite.T().Run("RDN boundary", func(t *testing.T) {
		dn := "uid=boundary,xou=people,dc=example,dc=com"
		suite.bind(suite.company(), dn, "")

		suite.requireSeen("all", "bind", dn)
		require.Empty(t, suite.seen("people", "bind", dn))
		require.Empty(t, suite.seen("people-spaced", "bind", dn))
	})
}

// TestSearchOnlyBaseDnCounts verifies that a search runs the dn() handlers of its base DN, not of
// the entries it finds: a search from the root finds users but doesn't run the people handler.
func (suite *LdapScriptSuite) TestSearchOnlyBaseDnCounts() {
	t := suite.T()
	res := suite.search(suite.company(), "dc=example,dc=com", "(uid=alice)")
	require.Len(t, res.Results, 1)
	suite.requireSeen("all", "search", "dc=example,dc=com")
	require.Empty(t, suite.seen("people", "search", "dc=example,dc=com"))
	require.Empty(t, suite.seen("groups", "search", "dc=example,dc=com"))

	suite.search(suite.company(), "uid=bob,"+people, "(uid=bob)")
	suite.requireSeen("people", "search", "uid=bob,"+people)
	require.Empty(t, suite.seen("groups", "search", "uid=bob,"+people))
}

// TestBindHandlerTurnsSuccessIntoInvalidCredentials verifies that a handler can refuse a bind the
// directory would accept, with its own message.
func (suite *LdapScriptSuite) TestBindHandlerTurnsSuccessIntoInvalidCredentials() {
	t := suite.T()
	dn := "uid=locked," + people

	res := suite.bind(suite.company(), dn, "secret")

	require.Equal(t, ldap.InvalidCredentials, res.Result)
	require.Equal(t, "account locked", res.Message)
	status, message := suite.logStatus("Bind", dn)
	require.Equal(t, "InvalidCredentials", status)
	require.Equal(t, "account locked", message)
}

// TestBindHandlerTurnsFailureIntoSuccess verifies that a handler can accept a bind the directory
// would refuse.
func (suite *LdapScriptSuite) TestBindHandlerTurnsFailureIntoSuccess() {
	t := suite.T()

	res := suite.bind(suite.company(), "uid=guest,"+people, "wrong")

	require.Equal(t, ldap.Success, res.Result)
	require.Equal(t, ldap.InvalidCredentials, suite.bind(suite.company(), "uid=bob,"+people, "wrong").Result, "other users keep their result")
}

// TestBindHandlerSeesPassword verifies that a bind handler gets the password of the bind request.
func (suite *LdapScriptSuite) TestBindHandlerSeesPassword() {
	suite.bind(suite.company(), "uid=carol,"+people, "carols-secret")

	require.Equal(suite.T(), "carols-secret", suite.requireSeen("all", "bind", "uid=carol,"+people).Password)
}

// TestAnonymousBindRunsHandler verifies that a bind without DN and password runs the bind
// handlers, so a script can forbid anonymous access.
func (suite *LdapScriptSuite) TestAnonymousBindRunsHandler() {
	t := suite.T()

	res := suite.bind(suite.company(), "", "")

	require.Equal(t, ldap.UnwillingToPerform, res.Result)
	require.Equal(t, "UnwillingToPerform", res.Message)
	seen := suite.seen("all", "bind", "")
	require.NotEmpty(t, seen)
	require.Equal(t, "", seen[0].Password)
}

// TestCompareHandlerChangesResult verifies that a compare handler can turn the result in both
// directions and leaves other comparisons alone.
func (suite *LdapScriptSuite) TestCompareHandlerChangesResult() {
	t := suite.T()

	require.Equal(t, ldap.CompareTrue, suite.compare("uid=bob,"+people, "mail", "fake@example.com").ResultCode)
	require.Equal(t, ldap.CompareFalse, suite.compare("uid=alice,"+people, "mail", "alice@example.com").ResultCode)
	require.Equal(t, ldap.CompareTrue, suite.compare("uid=carol,"+people, "mail", "carol@example.com").ResultCode)
	require.Equal(t, ldap.CompareFalse, suite.compare("uid=carol,"+people, "mail", "other@example.com").ResultCode)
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

// TestRejectedModifyIsNotApplied verifies that a handler can refuse a modify.
func (suite *LdapScriptSuite) TestRejectedModifyIsNotApplied() {
	t := suite.T()
	dn := "uid=reject-modify," + locked

	res := suite.replace(dn, "mail", "after@example.com")

	require.Equal(t, ldap.InsufficientAccessRights, res.ResultCode)
	require.Equal(t, "ou=locked is read only", res.Message)
	require.Equal(t, []string{"before@example.com"}, suite.attribute(dn, "mail"))
	status, _ := suite.logStatus("Modify", dn)
	require.Equal(t, "InsufficientAccessRights", status)
}

// TestRejectedDeleteIsNotApplied verifies that a handler can refuse a delete.
func (suite *LdapScriptSuite) TestRejectedDeleteIsNotApplied() {
	t := suite.T()
	dn := "uid=reject-delete," + locked

	res := suite.delete(dn)

	require.Equal(t, ldap.InsufficientAccessRights, res.ResultCode)
	require.Equal(t, "ou=locked is read only", res.Message)
	require.True(t, suite.exists(dn))
	status, _ := suite.logStatus("Delete", dn)
	require.Equal(t, "InsufficientAccessRights", status)
}

// TestRejectedModifyDnIsNotApplied verifies that a handler can refuse a rename.
func (suite *LdapScriptSuite) TestRejectedModifyDnIsNotApplied() {
	t := suite.T()
	dn := "uid=reject-rename," + locked

	res := suite.rename(dn, "uid=renamed")

	require.Equal(t, ldap.InsufficientAccessRights, res.ResultCode)
	require.Equal(t, "ou=locked is read only", res.Message)
	require.True(t, suite.exists(dn))
	require.False(t, suite.exists("uid=renamed,"+locked))
	status, _ := suite.logStatus("ModifyDN", dn)
	require.Equal(t, "InsufficientAccessRights", status)
}

// TestRejectWithoutMessageGetsStandardText verifies that a handler that sets only the status
// gives the client the name of the result code as message.
func (suite *LdapScriptSuite) TestRejectWithoutMessageGetsStandardText() {
	t := suite.T()
	dn := "uid=nomessage," + locked

	res := suite.delete(dn)

	require.Equal(t, ldap.UnwillingToPerform, res.ResultCode)
	require.Equal(t, "UnwillingToPerform", res.Message)
	require.True(t, suite.exists(dn))
}

// TestWriteHandlerSuccessLetsDirectoryAnswer verifies that a write handler that leaves Success
// doesn't stop the change and that the directory still reports its own errors.
func (suite *LdapScriptSuite) TestWriteHandlerSuccessLetsDirectoryAnswer() {
	t := suite.T()
	dn := "uid=allowed," + people

	require.Equal(t, ldap.Success, suite.add(dn).ResultCode)
	require.True(t, suite.exists(dn))

	again := suite.add(dn)
	require.Equal(t, ldap.EntryAlreadyExists, again.ResultCode)
	require.Len(t, suite.seen("people", "add", dn), 2, "the handler ran for both requests")
}

// TestThrowingHandlerIsRecordedAndOthersStillRun verifies that the error of a throwing handler is in
// the actions of the log entry, that the change it made before throwing stays and that the
// remaining handlers still run.
func (suite *LdapScriptSuite) TestThrowingHandlerIsRecordedAndOthersStillRun() {
	t := suite.T()
	dn := "uid=thrower,ou=throwing,dc=example,dc=com"

	res := suite.add(dn)

	require.Equal(t, ldap.InsufficientAccessRights, res.ResultCode, "the status set before the throw stays")
	require.False(t, suite.exists(dn))
	actions := suite.logEntry("Company LDAP", "Add", dn)["actions"].([]any)
	require.Len(t, actions, 2)
	require.Contains(t, actions[0].(map[string]any)["error"].(map[string]any)["message"], "boom")
	require.Equal(t, "second", actions[1].(map[string]any)["tags"].(map[string]any)["order"])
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

// TestResultCodeAndSearchScopeConstants verifies that the constants of mokapi/ldap have the
// values of the protocol and that a handler's SearchScope matches the scope of a search request.
func (suite *LdapScriptSuite) TestResultCodeAndSearchScopeConstants() {
	t := suite.T()
	var constants struct {
		ResultCode  map[string]int
		SearchScope map[string]int
	}
	suite.getJSON(suite.baseUrl()+"/constants", &constants)

	require.Equal(t, map[string]int{"BaseObject": 0, "SingleLevel": 1, "WholeSubtree": 2}, constants.SearchScope)
	for name, value := range map[string]int{
		"Success": 0, "CompareFalse": 5, "CompareTrue": 6, "ConstraintViolation": 19, "NoSuchObject": 32,
		"InvalidCredentials": 49, "InsufficientAccessRights": 50, "Busy": 51, "Unavailable": 52,
		"UnwillingToPerform": 53, "ObjectClassViolation": 65, "EntryAlreadyExists": 68,
	} {
		require.Equal(t, value, constants.ResultCode[name], name)
	}

	suite.search(suite.company(), "cn=scope,"+groups, "(cn=scope)")
	seen := suite.requireSeen("all", "search", "cn=scope,"+groups)
	require.Equal(t, constants.SearchScope["WholeSubtree"], seen.Scope)
}
