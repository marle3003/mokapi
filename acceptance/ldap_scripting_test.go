package acceptance

import (
	"bytes"
	"fmt"
	"mokapi/config/static"
	"mokapi/ldap"
	"mokapi/try"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	reports = "ou=reports,dc=example,dc=com"
	archive = "ou=archive,dc=example,dc=com"
)

// LdapScriptingSuite runs the script of the LDAP scripting page (docs/ldap/scripting.md)
// unchanged and checks it with a real LDAP client, as a mock developer would. Tests that
// count failed binds use their own user, because all tests share one Mokapi.
type LdapScriptingSuite struct {
	BaseSuite
	port int
}

func (suite *LdapScriptingSuite) SetupSuite() {
	t := suite.T()
	suite.port = try.GetFreePort()

	// the port is only known at runtime
	dir := t.TempDir()
	for _, file := range []string{"ldap.yml", "users.ldif", "script.js"} {
		content, err := os.ReadFile(filepath.Join("ldap-scripting", file))
		require.NoError(t, err)
		content = bytes.ReplaceAll(content, []byte("__LDAP__"), []byte(fmt.Sprint(suite.port)))
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	try.WaitFor(t, func() bool {
		info := suite.cmd.App.Ldap.Get("Company Directory")
		return info != nil && info.Config() != nil
	})
	try.WaitFor(t, func() bool { return isListening(suite.port) })
	// the script accepts the guest with any password, the directory alone doesn't
	try.WaitFor(t, func() bool { return suite.tryBind("uid=guest,"+people, "wrong") == ldap.Success })
}

func (suite *LdapScriptingSuite) tryBind(dn, password string) uint8 {
	c := ldap.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.port))
	if err := c.Dial(); err != nil {
		return 255
	}
	defer c.Close()
	res, err := c.Bind(dn, password)
	if err != nil {
		return 255
	}
	return res.Result
}

// connect is an LDAP client, closed when the test ends.
func (suite *LdapScriptingSuite) connect() *ldap.Client {
	t := suite.T()
	t.Helper()
	c := ldap.NewClient(fmt.Sprintf("127.0.0.1:%d", suite.port))
	require.NoError(t, c.Dial())
	t.Cleanup(c.Close)
	return c
}

func (suite *LdapScriptingSuite) bind(uid, password string) *ldap.BindResponse {
	suite.T().Helper()
	res, err := suite.connect().Bind("uid="+uid+","+people, password)
	require.NoError(suite.T(), err)
	return res
}

// search returns the whole subtree below the base DN, without an attribute list.
func (suite *LdapScriptingSuite) search(baseDN string) *ldap.SearchResponse {
	suite.T().Helper()
	res, err := suite.connect().Search(&ldap.SearchRequest{BaseDN: baseDN, Scope: ldap.ScopeWholeSubtree, Filter: "(objectClass=*)"})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptingSuite) entry(dn string) (ldap.SearchResult, bool) {
	suite.T().Helper()
	res, err := suite.connect().Search(&ldap.SearchRequest{BaseDN: dn, Scope: ldap.ScopeBaseObject, Filter: "(objectClass=*)"})
	require.NoError(suite.T(), err)
	if len(res.Results) == 0 {
		return ldap.SearchResult{}, false
	}
	return res.Results[0], true
}

func (suite *LdapScriptingSuite) add(dn string) *ldap.AddResponse {
	suite.T().Helper()
	res, err := suite.connect().Add(&ldap.AddRequest{Dn: dn, Attributes: []ldap.Attribute{{Type: "uid", Values: []string{"x"}}}})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptingSuite) replace(dn, attribute, value string) *ldap.ModifyResponse {
	suite.T().Helper()
	res, err := suite.connect().Modify(&ldap.ModifyRequest{Dn: dn, Items: []ldap.ModificationItem{
		{Operation: ldap.ReplaceOperation, Modification: ldap.Modification{Type: attribute, Values: []string{value}}},
	}})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptingSuite) delete(dn string) *ldap.DeleteResponse {
	suite.T().Helper()
	res, err := suite.connect().Delete(&ldap.DeleteRequest{Dn: dn})
	require.NoError(suite.T(), err)
	return res
}

func (suite *LdapScriptingSuite) rename(dn, newRdn string) *ldap.ModifyDNResponse {
	suite.T().Helper()
	res, err := suite.connect().ModifyDn(&ldap.ModifyDNRequest{Dn: dn, NewRdn: newRdn, DeleteOldDn: true})
	require.NoError(suite.T(), err)
	return res
}

// requireResult checks the status and message the client got.
func (suite *LdapScriptingSuite) requireResult(status uint8, message string, gotStatus uint8, gotMessage string) {
	suite.T().Helper()
	suite.Require().Equal(status, gotStatus)
	suite.Require().Equal(message, gotMessage)
}

func dns(results []ldap.SearchResult) []string {
	var all []string
	for _, r := range results {
		all = append(all, r.Dn)
	}
	return all
}

// TestLockedAccountRejectedWithCorrectPassword verifies task 1: the directory accepts the
// password, the script rejects the locked account.
func (suite *LdapScriptingSuite) TestLockedAccountRejectedWithCorrectPassword() {
	res := suite.bind("locked", "secret")

	suite.requireResult(ldap.InvalidCredentials, "account locked", res.Result, res.Message)
}

// TestGuestAcceptedWithAnyPassword verifies task 1: the script accepts the guest although
// the password is wrong.
func (suite *LdapScriptingSuite) TestGuestAcceptedWithAnyPassword() {
	suite.Equal(ldap.Success, suite.bind("guest", "anything").Result)
}

// TestRegularLoginWorks verifies that users the script doesn't mention keep the answer of the directory.
func (suite *LdapScriptingSuite) TestRegularLoginWorks() {
	suite.Equal(ldap.Success, suite.bind("alice", "secret").Result)
	suite.Equal(ldap.InvalidCredentials, suite.bind("alice", "wrong").Result)
}

// TestSearchHidesDisabledUsers verifies task 2: a user with nsAccountLock is not in the result.
func (suite *LdapScriptingSuite) TestSearchHidesDisabledUsers() {
	res := suite.search("dc=example,dc=com")

	suite.Contains(dns(res.Results), "uid=alice,"+people)
	suite.NotContains(dns(res.Results), "uid=dave,"+people)
}

// TestSearchAddsDisplayName verifies task 2: the script adds displayName to entries with
// givenName and sn.
func (suite *LdapScriptingSuite) TestSearchAddsDisplayName() {
	alice, ok := suite.entry("uid=alice," + people)

	suite.Require().True(ok)
	suite.Equal([]string{"Alice Smith"}, alice.Attributes["displayName"])
}

// TestSubtreeReturnsBusy verifies task 3: a search below ou=reports fails, other subtrees work.
func (suite *LdapScriptingSuite) TestSubtreeReturnsBusy() {
	res := suite.search(reports)

	suite.requireResult(ldap.Busy, "try again later", res.Status, res.Message)
	suite.Empty(res.Results)
	suite.Equal(ldap.Success, suite.search(people).Status)
}

// TestArchiveIsReadOnly verifies task 4: all four write operations are rejected and the
// entry below ou=archive stays as it is.
func (suite *LdapScriptingSuite) TestArchiveIsReadOnly() {
	const message = "ou=archive is read only"
	oldUser := "uid=old-user," + archive
	newUser := "uid=new-user," + archive
	before, ok := suite.entry(oldUser)
	suite.Require().True(ok)

	added := suite.add(newUser)
	suite.requireResult(ldap.InsufficientAccessRights, message, added.ResultCode, added.Message)
	modified := suite.replace(oldUser, "mail", "changed@example.com")
	suite.requireResult(ldap.InsufficientAccessRights, message, modified.ResultCode, modified.Message)
	deleted := suite.delete(oldUser)
	suite.requireResult(ldap.InsufficientAccessRights, message, deleted.ResultCode, deleted.Message)
	renamed := suite.rename(oldUser, "uid=renamed")
	suite.requireResult(ldap.InsufficientAccessRights, message, renamed.ResultCode, renamed.Message)

	after, ok := suite.entry(oldUser)
	suite.Require().True(ok)
	suite.Equal(before, after)
	_, ok = suite.entry(newUser)
	suite.False(ok)
}

// TestWritesOutsideArchiveWork verifies that the read-only rule is limited to ou=archive.
func (suite *LdapScriptingSuite) TestWritesOutsideArchiveWork() {
	dn := "uid=new-user," + people

	suite.Equal(ldap.Success, suite.add(dn).ResultCode)

	_, ok := suite.entry(dn)
	suite.True(ok)
}

// TestGroupSearchIsDelayed verifies task 5: the search below ou=groups answers after two
// seconds, a search below ou=people meanwhile doesn't wait.
func (suite *LdapScriptingSuite) TestGroupSearchIsDelayed() {
	var groupResult *ldap.SearchResponse
	var groupDuration time.Duration
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		start := time.Now()
		groupResult = suite.search(groups)
		groupDuration = time.Since(start)
	}()
	time.Sleep(200 * time.Millisecond)

	start := time.Now()
	peopleResult := suite.search(people)
	peopleDuration := time.Since(start)
	wg.Wait()

	suite.Equal(ldap.Success, peopleResult.Status)
	suite.Less(peopleDuration, time.Second)
	suite.Equal(ldap.Success, groupResult.Status)
	suite.NotEmpty(groupResult.Results)
	suite.GreaterOrEqual(groupDuration, 2*time.Second)
}

// TestAccountLockedAfterThreeFailedBinds verifies task 6: bob is locked even with the
// correct password, alice is not affected.
func (suite *LdapScriptingSuite) TestAccountLockedAfterThreeFailedBinds() {
	for range 3 {
		suite.Equal(ldap.InvalidCredentials, suite.bind("bob", "wrong").Result)
	}

	res := suite.bind("bob", "secret")

	suite.requireResult(ldap.InvalidCredentials, "account locked", res.Result, res.Message)
	suite.Equal(ldap.Success, suite.bind("alice", "secret").Result)
}

// TestSuccessfulBindResetsFailedBinds verifies task 6: only failed binds in a row lock the account.
func (suite *LdapScriptingSuite) TestSuccessfulBindResetsFailedBinds() {
	for range 2 {
		suite.Equal(ldap.InvalidCredentials, suite.bind("carol", "wrong").Result)
	}
	suite.Equal(ldap.Success, suite.bind("carol", "secret").Result)
	for range 2 {
		suite.Equal(ldap.InvalidCredentials, suite.bind("carol", "wrong").Result)
	}

	suite.Equal(ldap.Success, suite.bind("carol", "secret").Result)
}
