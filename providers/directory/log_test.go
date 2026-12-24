package directory_test

import (
	"encoding/json"
	"io"
	"mokapi/engine/common"
	"mokapi/ldap"
	"mokapi/ldap/ldaptest"
	"mokapi/providers/directory"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

type eventLog interface {
	SetDuration(int64)
	SetActions([]*common.Action)
}

// finished sets duration and actions the way the handler does after the log has been pushed.
func finished[T eventLog](l T) T {
	l.SetDuration(12)
	l.SetActions([]*common.Action{{Duration: 2}})
	return l
}

func TestLog_MarshalJSON(t *testing.T) {
	const action = `[{"duration":2,"tags":null,"parameters":null,"logs":null,"error":null}]`
	response := &directory.Response{Status: "Success", MatchedDn: "cn=foo", Message: "done"}
	const responseJson = `{"status":"Success","matchedDn":"cn=foo","message":"done"}`

	testcases := []struct {
		name string
		log  any
		json string
	}{
		{
			name: "search",
			log: finished(&directory.SearchLog{
				Request: &directory.SearchRequest{Operation: "Search", BaseDN: "dc=foo", Scope: "WholeSubtree", Filter: "(cn=*)"},
				Response: &directory.SearchResponse{Status: "Success", Results: []directory.SearchResult{
					{Dn: "cn=foo", Attributes: map[string][]string{"mail": {"foo@bar"}}},
				}},
			}),
			json: `{"request":{"operation":"Search","baseDN":"dc=foo","scope":"WholeSubtree","dereferencePolicy":0,"sizeLimit":0,"timeLimit":0,"typesOnly":false,"filter":"(cn=*)","attributes":null,"controls":null},"response":{"status":"Success","results":[{"dn":"cn=foo","attributes":{"mail":["foo@bar"]}}]},"duration":12,"actions":` + action + `}`,
		},
		{
			name: "search without results",
			log: &directory.SearchLog{
				Request:  &directory.SearchRequest{Operation: "Search"},
				Response: &directory.SearchResponse{},
			},
			json: `{"request":{"operation":"Search","baseDN":"","scope":"","dereferencePolicy":0,"sizeLimit":0,"timeLimit":0,"typesOnly":false,"filter":"","attributes":null,"controls":null},"response":{"status":"","results":null},"duration":0,"actions":null}`,
		},
		{
			name: "bind",
			log: finished(&directory.BindLog{
				Request:  &directory.BindRequest{Operation: "Bind", Version: 3, Name: "cn=foo", Password: "secret", Auth: "Simple"},
				Response: response,
			}),
			json: `{"request":{"operation":"Bind","version":3,"name":"cn=foo","password":"secret","auth":"Simple"},"response":` + responseJson + `,"duration":12,"actions":` + action + `}`,
		},
		{
			name: "unbind",
			log: finished(&directory.UnbindLog{
				Request: &directory.UnbindRequest{Operation: "Unbind"},
			}),
			json: `{"request":{"operation":"Unbind"},"duration":12,"actions":` + action + `}`,
		},
		{
			name: "add",
			log: finished(&directory.AddLog{
				Request:  &directory.AddRequest{Operation: "Add", Dn: "cn=foo", Attributes: []directory.Attribute{{Type: "mail", Values: []string{"foo@bar"}}}},
				Response: response,
			}),
			json: `{"request":{"operation":"Add","dn":"cn=foo","attributes":[{"type":"mail","values":["foo@bar"]}]},"response":` + responseJson + `,"duration":12,"actions":` + action + `}`,
		},
		{
			name: "modify",
			log: finished(&directory.ModifyLog{
				Request: &directory.ModifyRequest{Operation: "Modify", Dn: "cn=foo", Items: []directory.Modify{
					{Modification: "Replace", Attribute: &directory.Attribute{Type: "mail", Values: []string{"foo@bar"}}},
				}},
				Response: response,
			}),
			json: `{"request":{"operation":"Modify","dn":"cn=foo","items":[{"modification":"Replace","attribute":{"type":"mail","values":["foo@bar"]}}]},"response":` + responseJson + `,"duration":12,"actions":` + action + `}`,
		},
		{
			name: "delete",
			log: finished(&directory.DeleteLog{
				Request:  &directory.DeleteRequest{Operation: "Delete", Dn: "cn=foo"},
				Response: response,
			}),
			json: `{"request":{"operation":"Delete","dn":"cn=foo"},"response":` + responseJson + `,"duration":12,"actions":` + action + `}`,
		},
		{
			name: "modifydn",
			log: finished(&directory.ModifyDNLog{
				Request:  &directory.ModifyDNRequest{Operation: "ModifyDN", Dn: "cn=foo", NewRdn: "cn=bar", DeleteOldDn: true, NewSuperiorDn: "dc=x"},
				Response: response,
			}),
			json: `{"request":{"operation":"ModifyDN","dn":"cn=foo","newRdn":"cn=bar","deleteOldDn":true,"newSuperiorDn":"dc=x"},"response":` + responseJson + `,"duration":12,"actions":` + action + `}`,
		},
		{
			name: "compare",
			log: finished(&directory.CompareLog{
				Request:  &directory.CompareRequest{Operation: "Compare", Dn: "cn=foo", Attribute: "mail", Value: "foo@bar"},
				Response: response,
			}),
			json: `{"request":{"operation":"Compare","dn":"cn=foo","attribute":"mail","value":"foo@bar"},"response":` + responseJson + `,"duration":12,"actions":` + action + `}`,
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(tc.log)
			require.NoError(t, err)
			require.Equal(t, tc.json, string(b))
		})
	}
}

func TestSearchLog_SetResponse(t *testing.T) {
	l := directory.NewSearchLogEvent(events.Begin(""), &ldap.SearchRequest{BaseDN: "dc=foo"}, &eventstest.Handler{}, events.NewTraits())

	l.SetResponse(&ldap.SearchResponse{Status: ldap.Success, Results: []ldap.SearchResult{{Dn: "cn=foo"}}}, "", false)

	b, err := json.Marshal(l)
	require.NoError(t, err)
	require.Contains(t, string(b), `"response":{"status":"Success","results":[{"dn":"cn=foo","attributes":null}]}`)
}

func TestSearchLog_IndexFieldsDoesNotAliasResults(t *testing.T) {
	l := directory.NewSearchLogEvent(events.Begin(""), &ldap.SearchRequest{}, &eventstest.Handler{}, events.NewTraits())
	l.SetResponse(&ldap.SearchResponse{Status: ldap.SizeLimitExceeded, Results: []ldap.SearchResult{{Dn: "cn=foo"}}}, "", false)

	fields := l.IndexFields()
	l.SetResponse(&ldap.SearchResponse{Status: ldap.Success, Results: []ldap.SearchResult{{Dn: "cn=bar"}, {Dn: "cn=baz"}}}, "", false)

	response := fields["response"].(*directory.SearchResponse)
	require.Equal(t, ldap.StatusText[ldap.SizeLimitExceeded], response.Status)
	require.Len(t, response.Results, 1)
	require.Equal(t, "cn=foo", response.Results[0].Dn)
}

// updateRecorder records the events handed to Update, as the event store would re-index them.
type updateRecorder struct {
	eventstest.Handler
	updated []events.EventData
}

func (r *updateRecorder) Update(data events.EventData) {
	r.updated = append(r.updated, data)
}

func TestSearchLog_SetResponseUpdatesEvent(t *testing.T) {
	eh := &updateRecorder{}
	l := directory.NewSearchLogEvent(events.Begin(""), &ldap.SearchRequest{}, eh, events.NewTraits())

	l.SetResponse(&ldap.SearchResponse{Status: ldap.Success, Results: []ldap.SearchResult{{Dn: "cn=bob"}}}, "", false)

	require.Len(t, eh.updated, 1)
	require.Same(t, l, eh.updated[0])
	response := l.IndexFields()["response"].(*directory.SearchResponse)
	require.Equal(t, "cn=bob", response.Results[0].Dn)
}

func TestSearchLog_SetStatusUpdatesEvent(t *testing.T) {
	eh := &updateRecorder{}
	l := directory.NewSearchLogEvent(events.Begin(""), &ldap.SearchRequest{}, eh, events.NewTraits())

	l.SetStatus(ldap.ProtocolError, "unsupported search scope")

	require.Len(t, eh.updated, 1)
	require.Same(t, l, eh.updated[0])
	response := l.IndexFields()["response"].(*directory.SearchResponse)
	require.Equal(t, ldap.StatusText[ldap.ProtocolError], response.Status)
}

// Only an error status of the directory and a failed handler are failures. Regular answers of a
// directory and a status that a script sets on purpose are none.
func TestDirectory_Failure(t *testing.T) {
	const bob = "cn=bob,ou=people,dc=foo,dc=com"
	bind := func(password string) ldap.Message {
		return &ldap.BindRequest{Version: 3, Name: bob, Password: password, Auth: ldap.Simple}
	}
	search := func(filter string) *ldap.SearchRequest {
		return &ldap.SearchRequest{BaseDN: "dc=foo,dc=com", Scope: ldap.ScopeWholeSubtree, Filter: filter}
	}
	compare := func(value string) ldap.Message {
		return &ldap.CompareRequest{Dn: bob, Attribute: "cn", Value: value}
	}
	throwing := func(*common.LdapEvent) []*common.Action {
		return []*common.Action{{Error: &common.Error{Message: "boom"}}}
	}
	scripted := func(status uint8, message string) func(*common.LdapEvent) []*common.Action {
		return func(e *common.LdapEvent) []*common.Action {
			setStatus(status, message)(e)
			return []*common.Action{{}}
		}
	}
	scriptFailure := &events.Failure{Status: "Script error", Reason: "boom"}

	testcases := []struct {
		name      string
		request   ldap.Message
		handler   func(*common.LdapEvent) []*common.Action
		sizeLimit int64
		failure   *events.Failure
	}{
		{name: "successful bind", request: bind("secret")},
		{name: "rejected bind", request: bind("wrong"), failure: &events.Failure{Status: "InvalidCredentials"}},
		{name: "unsupported bind method", request: &ldap.BindRequest{Version: 3, Auth: 3},
			failure: &events.Failure{Status: "AuthMethodNotSupported", Reason: "server supports only simple auth method"}},
		{name: "compare true", request: compare("bob")},
		{name: "compare false", request: compare("amy")},
		{name: "delete of unknown entry", request: &ldap.DeleteRequest{Dn: "cn=nobody,dc=foo,dc=com"}},
		{name: "modify of unknown entry", request: &ldap.ModifyRequest{Dn: "cn=nobody,dc=foo,dc=com"}},
		{name: "modify rejected by a failed handler", request: &ldap.ModifyRequest{Dn: bob}, handler: throwing, failure: scriptFailure},
		{name: "modifyDn of unknown entry", request: &ldap.ModifyDNRequest{Dn: "cn=nobody,dc=foo,dc=com", NewRdn: "cn=other"}},
		{name: "add of an existing entry", request: &ldap.AddRequest{Dn: bob},
			failure: &events.Failure{Status: "EntryAlreadyExists", Reason: "record dn='" + bob + "' already exists"}},
		{name: "status set by a script", request: &ldap.DeleteRequest{Dn: bob}, handler: scripted(ldap.UnwillingToPerform, "no writes")},
		{name: "bind rejected by a script", request: bind("secret"), handler: scripted(ldap.InvalidCredentials, "")},
		{name: "compare status set by a script", request: compare("bob"), handler: scripted(ldap.Busy, "")},
		{name: "search status set by a script", request: search("(cn=*)"), handler: scripted(ldap.Busy, "")},
		{name: "unknown status set by a script", request: search("(cn=*)"), handler: scripted(200, "")},
		{name: "handler message keeps the status of the directory", request: bind("wrong"),
			handler: scripted(ldap.InvalidCredentials, "account locked"),
			failure: &events.Failure{Status: "InvalidCredentials", Reason: "account locked"}},
		{name: "failed handler", request: bind("secret"), handler: throwing, failure: scriptFailure},
		{name: "failed handler of a search", request: search("(cn=*)"), handler: throwing, failure: scriptFailure},
		{name: "failed handler after a regular answer", request: compare("amy"), handler: throwing, failure: scriptFailure},
		{name: "error of the directory wins over failed handler", request: bind("wrong"), handler: throwing,
			failure: &events.Failure{Status: "InvalidCredentials"}},
		{name: "successful search", request: search("(cn=*)")},
		{name: "invalid filter", request: search("cn=bob"),
			failure: &events.Failure{Status: "OperationsError", Reason: "filter syntax error: expected starting with ( got cn=bob"}},
		{name: "unsupported filter", request: search("(cn=bob)x"),
			failure: &events.Failure{Status: "OperationsError", Reason: "unsupported filter: (cn=bob)x"}},
		{name: "unsupported scope", request: &ldap.SearchRequest{BaseDN: "dc=foo,dc=com", Scope: 9, Filter: "(cn=*)"},
			failure: &events.Failure{Status: "ProtocolError", Reason: "unsupported search scope"}},
		{name: "size limit of the directory", request: search("(cn=*)"), sizeLimit: 1,
			failure: &events.Failure{Status: "SizeLimitExceeded", Reason: "size limit of 1 exceeded"}},
		{name: "size limit with a handler", request: search("(cn=*)"), sizeLimit: 1, handler: scripted(ldap.SizeLimitExceeded, "too many"),
			failure: &events.Failure{Status: "SizeLimitExceeded", Reason: "too many"}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			eh := &eventstest.Handler{}
			h := directory.NewHandler(
				&directory.Config{Info: directory.Info{Name: "foo"}, SizeLimit: tc.sizeLimit, Entries: peopleEntries()},
				ldapEmitterFunc(func(e *common.LdapEvent) []*common.Action {
					if tc.handler == nil {
						return nil
					}
					return tc.handler(e)
				}), eh)

			h.ServeLDAP(ldaptest.NewRecorder(), monitoredRequest(tc.request))

			require.Len(t, eh.Events, 1)
			require.Equal(t, tc.failure, eh.Events[0].Data.(events.FailureReporter).Failure())
		})
	}
}

// A status without a name is shown with its number.
func TestSearchLog_UnknownStatus(t *testing.T) {
	l := directory.NewSearchLogEvent(events.Begin(""), &ldap.SearchRequest{}, &eventstest.Handler{}, events.NewTraits())

	l.SetResponse(&ldap.SearchResponse{Status: 80}, "other", false)

	require.Equal(t, &events.Failure{Status: "Status 80", Reason: "other"}, l.Failure())
}

// A search is stored before it has finished, which is no failure yet.
func TestSearchLog_RunningSearchIsNoFailure(t *testing.T) {
	l := directory.NewSearchLogEvent(events.Begin(""), &ldap.SearchRequest{}, &eventstest.Handler{}, events.NewTraits())

	require.Nil(t, l.Failure())
}
