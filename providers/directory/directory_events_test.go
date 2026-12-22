package directory_test

import (
	"context"
	"encoding/json"
	"io"
	"mokapi/engine/common"
	"mokapi/ldap"
	"mokapi/ldap/ldaptest"
	"mokapi/providers/directory"
	"mokapi/runtime/events/eventstest"
	"mokapi/runtime/monitor"
	"sync"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

// ldapEmitterFunc is a script engine whose handlers are a Go function.
type ldapEmitterFunc func(e *common.LdapEvent) []*common.Action

func (f ldapEmitterFunc) EmitLdap(_ string, e *common.LdapEvent) []*common.Action { return f(e) }

// recordingEmitter keeps the events it was asked to emit and lets one handler change the response.
type recordingEmitter struct {
	m       sync.Mutex
	events  []*common.LdapEvent
	ids     []string
	handler func(e *common.LdapEvent)
}

func (r *recordingEmitter) EmitLdap(id string, e *common.LdapEvent) []*common.Action {
	r.m.Lock()
	r.events = append(r.events, e)
	r.ids = append(r.ids, id)
	r.m.Unlock()
	if r.handler != nil {
		r.handler(e)
		return []*common.Action{{Tags: map[string]string{"name": "handler"}}}
	}
	return nil
}

func setStatus(status uint8, message string) func(e *common.LdapEvent) {
	return func(e *common.LdapEvent) {
		switch res := e.Response.(type) {
		case *common.LdapResponse:
			res.Status = int64(status)
			if message != "" {
				res.Message = message
			}
		case *ldap.SearchResponse:
			res.Status = status
			if message != "" {
				res.Message = message
			}
		}
	}
}

func peopleEntries() *directory.EntryStore {
	return convertArray([]directory.Entry{
		{Dn: "cn=bob,ou=people,dc=foo,dc=com", Attributes: map[string][]string{"cn": {"bob"}, "userPassword": {"secret"}, "mail": {"bob@foo.com"}}},
		{Dn: "cn=amy,ou=people,dc=foo,dc=com", Attributes: map[string][]string{"cn": {"amy"}}},
	})
}

func newTestHandler(emitter common.LdapEventEmitter) (ldap.Handler, *directory.EntryStore, *eventstest.Handler) {
	logrus.SetOutput(io.Discard)
	entries := peopleEntries()
	eh := &eventstest.Handler{}
	return directory.NewHandler(&directory.Config{Info: directory.Info{Name: "Company LDAP"}, Entries: entries}, emitter, eh), entries, eh
}

func monitoredRequest(msg ldap.Message) *ldap.Request {
	return ldaptest.NewRequestWithContext(1, msg, monitor.NewLdapContext(context.Background(), monitor.NewLdap()))
}

func TestDirectory_ServeBind_HandlerOverridesResult(t *testing.T) {
	testcases := []struct {
		name     string
		password string
		set      func(e *common.LdapEvent)
		status   uint8
		message  string
	}{
		{name: "success becomes invalid credentials with standard message", password: "secret",
			set: setStatus(ldap.InvalidCredentials, ""), status: ldap.InvalidCredentials, message: "InvalidCredentials"},
		{name: "handler message wins", password: "secret",
			set: setStatus(ldap.InvalidCredentials, "account locked"), status: ldap.InvalidCredentials, message: "account locked"},
		{name: "failure becomes success", password: "wrong",
			set: setStatus(ldap.Success, ""), status: ldap.Success, message: "Success"},
		{name: "handler leaves result", password: "secret", set: func(*common.LdapEvent) {}, status: ldap.Success},
		{name: "handler leaves a refused bind", password: "wrong", set: func(*common.LdapEvent) {}, status: ldap.InvalidCredentials},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			emitter := &recordingEmitter{handler: tc.set}
			h, _, _ := newTestHandler(emitter)
			rr := ldaptest.NewRecorder()

			h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.BindRequest{Version: 3, Name: "cn=bob,ou=people,dc=foo,dc=com", Password: tc.password, Auth: ldap.Simple}))

			res := rr.Message.(*ldap.BindResponse)
			require.Equal(t, tc.status, res.Result)
			require.Equal(t, tc.message, res.Message)

			require.Len(t, emitter.events, 1)
			e := emitter.events[0]
			require.Equal(t, common.LdapBind, e.Operation)
			require.Equal(t, "Company LDAP", e.Api)
			require.Equal(t, "cn=bob,ou=people,dc=foo,dc=com", e.Dn)
			req := e.Request.(*common.LdapBindRequest)
			require.Equal(t, tc.password, req.Password)
			require.Equal(t, "Company LDAP", req.Api)
		})
	}
}

func TestDirectory_ServeBind_HandlerSeesDirectoryResult(t *testing.T) {
	var seen *common.LdapResponse
	h, _, _ := newTestHandler(ldapEmitterFunc(func(e *common.LdapEvent) []*common.Action {
		copied := *e.Response.(*common.LdapResponse)
		seen = &copied
		return nil
	}))

	h.ServeLDAP(ldaptest.NewRecorder(), ldaptest.NewRequest(1, &ldap.BindRequest{Version: 3, Name: "cn=bob,ou=people,dc=foo,dc=com", Password: "wrong", Auth: ldap.Simple}))

	require.Equal(t, int64(ldap.InvalidCredentials), seen.Status)
}

func TestDirectory_ServeBind_LogShowsHandlerStatus(t *testing.T) {
	h, _, eh := newTestHandler(&recordingEmitter{handler: setStatus(ldap.InvalidCredentials, "account locked")})

	h.ServeLDAP(ldaptest.NewRecorder(), monitoredRequest(&ldap.BindRequest{Version: 3, Name: "cn=bob,ou=people,dc=foo,dc=com", Password: "secret", Auth: ldap.Simple}))

	l := eh.Events[0].Data.(*directory.BindLog)
	require.Equal(t, "InvalidCredentials", l.Response.Status)
	require.Equal(t, "account locked", l.Response.Message)
}

func TestDirectory_ServeBind_AnonymousBindRunsHandler(t *testing.T) {
	emitter := &recordingEmitter{handler: setStatus(ldap.UnwillingToPerform, "")}
	h, _, _ := newTestHandler(emitter)
	rr := ldaptest.NewRecorder()

	h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.BindRequest{Version: 3, Auth: ldap.Simple}))

	require.Len(t, emitter.events, 1)
	require.Equal(t, "", emitter.events[0].Dn)
	require.Equal(t, "", emitter.events[0].Request.(*common.LdapBindRequest).Password)
	res := rr.Message.(*ldap.BindResponse)
	require.Equal(t, ldap.UnwillingToPerform, res.Result)
	require.Equal(t, "UnwillingToPerform", res.Message)
}

func TestDirectory_ServeBind_SaslBindRunsNoHandler(t *testing.T) {
	testcases := []struct {
		name    string
		request *ldap.BindRequest
		status  uint8
	}{
		{name: "sasl", request: &ldap.BindRequest{Version: 3, Auth: ldap.AuthType(3)}, status: ldap.AuthMethodNotSupported},
		{name: "ldap v2", request: &ldap.BindRequest{Version: 2, Auth: ldap.Simple}, status: ldap.ProtocolError},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			emitter := &recordingEmitter{handler: setStatus(ldap.Success, "")}
			h, _, _ := newTestHandler(emitter)
			rr := ldaptest.NewRecorder()

			h.ServeLDAP(rr, ldaptest.NewRequest(1, tc.request))

			require.Empty(t, emitter.events)
			require.Equal(t, tc.status, rr.Message.(*ldap.BindResponse).Result)
		})
	}
}

func TestDirectory_ServeCompare_HandlerOverrides(t *testing.T) {
	var before int64
	emitter := &recordingEmitter{handler: func(e *common.LdapEvent) {
		before = e.Response.(*common.LdapResponse).Status
		setStatus(ldap.CompareTrue, "")(e)
	}}
	h, _, _ := newTestHandler(emitter)
	rr := ldaptest.NewRecorder()

	h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.CompareRequest{Dn: "cn=bob,ou=people,dc=foo,dc=com", Attribute: "mail", Value: "other@foo.com"}))

	res := rr.Message.(*ldap.CompareResponse)
	require.Equal(t, ldap.CompareTrue, res.ResultCode)
	require.Equal(t, "CompareTrue", res.Message)
	e := emitter.events[0]
	require.Equal(t, common.LdapCompare, e.Operation)
	require.Equal(t, "cn=bob,ou=people,dc=foo,dc=com", e.Dn)
	require.Equal(t, &common.LdapCompareRequest{Api: "Company LDAP", Dn: "cn=bob,ou=people,dc=foo,dc=com", Attribute: "mail", Value: "other@foo.com"}, e.Request)
	require.Equal(t, int64(ldap.CompareFalse), before, "handler sees the directory's own answer")
}

func TestDirectory_ServeCompare_HandlerChangesResult(t *testing.T) {
	testcases := []struct {
		name   string
		value  string
		set    func(e *common.LdapEvent)
		status uint8
	}{
		{name: "false becomes true", value: "other@foo.com", set: setStatus(ldap.CompareTrue, ""), status: ldap.CompareTrue},
		{name: "true becomes false", value: "bob@foo.com", set: setStatus(ldap.CompareFalse, ""), status: ldap.CompareFalse},
		{name: "handler leaves result", value: "bob@foo.com", set: func(*common.LdapEvent) {}, status: ldap.CompareTrue},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h, _, _ := newTestHandler(&recordingEmitter{handler: tc.set})
			rr := ldaptest.NewRecorder()

			h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.CompareRequest{Dn: "cn=bob,ou=people,dc=foo,dc=com", Attribute: "mail", Value: tc.value}))

			require.Equal(t, tc.status, rr.Message.(*ldap.CompareResponse).ResultCode)
		})
	}
}

func TestDirectory_ServeSearch_EventHasApi(t *testing.T) {
	emitter := &recordingEmitter{}
	h, _, _ := newTestHandler(emitter)

	h.ServeLDAP(ldaptest.NewRecorder(), ldaptest.NewRequest(1, &ldap.SearchRequest{
		BaseDN: "ou=people,dc=foo,dc=com", Scope: ldap.ScopeWholeSubtree, Filter: "(cn=*)",
	}))

	require.Len(t, emitter.events, 1)
	e := emitter.events[0]
	require.Equal(t, common.LdapSearch, e.Operation)
	require.Equal(t, "Company LDAP", e.Api)
	require.Equal(t, "ou=people,dc=foo,dc=com", e.Dn)
	req := e.Request.(*common.LdapSearchRequest)
	require.Equal(t, "Company LDAP", req.Api)
	require.Equal(t, "ou=people,dc=foo,dc=com", req.BaseDN)
	require.Len(t, e.Response.(*ldap.SearchResponse).Results, 2)
}

func TestDirectory_ServeSearch_StatusOnlyGetsStandardMessage(t *testing.T) {
	h, _, _ := newTestHandler(&recordingEmitter{handler: setStatus(ldap.NoSuchObject, "")})
	rr := ldaptest.NewRecorder()

	h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.SearchRequest{BaseDN: "dc=foo,dc=com", Scope: ldap.ScopeWholeSubtree, Filter: "(cn=*)"}))

	res := rr.Message.(*ldap.SearchResponse)
	require.Equal(t, ldap.NoSuchObject, res.Status)
	require.Equal(t, "NoSuchObject", res.Message)
}

type writeOperation struct {
	name    string
	request ldap.Message
	op      common.LdapOperation
	// dn is the DN of the entry the event is about
	dn string
	// applied reports whether the directory applied the request
	applied func(entries *directory.EntryStore) bool
	// result reads the result code and message the client gets
	result func(m ldap.Message) (uint8, string, string)
}

func writeOperations() []writeOperation {
	return []writeOperation{
		{
			name:    "add",
			request: &ldap.AddRequest{Dn: "cn=new,ou=people,dc=foo,dc=com", Attributes: []ldap.Attribute{{Type: "cn", Values: []string{"new"}}}},
			op:      common.LdapAdd,
			dn:      "cn=new,ou=people,dc=foo,dc=com",
			applied: func(s *directory.EntryStore) bool { _, ok := s.Get("cn=new,ou=people,dc=foo,dc=com"); return ok },
			result: func(m ldap.Message) (uint8, string, string) {
				r := m.(*ldap.AddResponse)
				return r.ResultCode, r.Message, r.MatchedDn
			},
		},
		{
			name: "modify",
			request: &ldap.ModifyRequest{Dn: "cn=amy,ou=people,dc=foo,dc=com", Items: []ldap.ModificationItem{
				{Operation: ldap.ReplaceOperation, Modification: ldap.Modification{Type: "mail", Values: []string{"amy@foo.com"}}},
			}},
			op: common.LdapModify,
			dn: "cn=amy,ou=people,dc=foo,dc=com",
			applied: func(s *directory.EntryStore) bool {
				e, _ := s.Get("cn=amy,ou=people,dc=foo,dc=com")
				return len(e.Attributes["mail"]) > 0
			},
			result: func(m ldap.Message) (uint8, string, string) {
				r := m.(*ldap.ModifyResponse)
				return r.ResultCode, r.Message, r.MatchedDn
			},
		},
		{
			name:    "delete",
			request: &ldap.DeleteRequest{Dn: "cn=amy,ou=people,dc=foo,dc=com"},
			op:      common.LdapDelete,
			dn:      "cn=amy,ou=people,dc=foo,dc=com",
			applied: func(s *directory.EntryStore) bool { _, ok := s.Get("cn=amy,ou=people,dc=foo,dc=com"); return !ok },
			result: func(m ldap.Message) (uint8, string, string) {
				r := m.(*ldap.DeleteResponse)
				return r.ResultCode, r.Message, r.MatchedDn
			},
		},
		{
			name:    "modifyDn",
			request: &ldap.ModifyDNRequest{Dn: "cn=amy,ou=people,dc=foo,dc=com", NewRdn: "cn=amelia", DeleteOldDn: true},
			op:      common.LdapModifyDn,
			dn:      "cn=amy,ou=people,dc=foo,dc=com",
			applied: func(s *directory.EntryStore) bool { _, ok := s.Get("cn=amelia,ou=people,dc=foo,dc=com"); return ok },
			result: func(m ldap.Message) (uint8, string, string) {
				r := m.(*ldap.ModifyDNResponse)
				return r.ResultCode, r.Message, r.MatchedDn
			},
		},
	}
}

func TestDirectory_WriteOperation_HandlerRejects_NotApplied(t *testing.T) {
	for _, tc := range writeOperations() {
		t.Run(tc.name, func(t *testing.T) {
			emitter := &recordingEmitter{handler: setStatus(ldap.InsufficientAccessRights, "read only")}
			h, entries, _ := newTestHandler(emitter)
			rr := ldaptest.NewRecorder()

			h.ServeLDAP(rr, ldaptest.NewRequest(1, tc.request))

			status, message, matchedDn := tc.result(rr.Message)
			require.Equal(t, ldap.InsufficientAccessRights, status)
			require.Equal(t, "read only", message)
			require.Empty(t, matchedDn)
			require.False(t, tc.applied(entries), "the change must not be applied")
			require.Equal(t, tc.op, emitter.events[0].Operation)
			require.Equal(t, tc.dn, emitter.events[0].Dn)
		})
	}
}

func TestDirectory_WriteOperation_HandlerSuccess_DirectoryAnswers(t *testing.T) {
	for _, tc := range writeOperations() {
		t.Run(tc.name, func(t *testing.T) {
			var seenStatus int64 = -1
			h, entries, _ := newTestHandler(ldapEmitterFunc(func(e *common.LdapEvent) []*common.Action {
				seenStatus = e.Response.(*common.LdapResponse).Status
				return nil
			}))
			rr := ldaptest.NewRecorder()

			h.ServeLDAP(rr, ldaptest.NewRequest(1, tc.request))

			status, _, _ := tc.result(rr.Message)
			require.Equal(t, ldap.Success, status)
			require.Equal(t, int64(ldap.Success), seenStatus, "status starts as Success")
			require.True(t, tc.applied(entries), "the change must be applied")
		})
	}
}

func TestDirectory_WriteOperation_HandlerSuccess_DirectoryErrorIsReturned(t *testing.T) {
	h, _, _ := newTestHandler(&recordingEmitter{handler: setStatus(ldap.Success, "")})
	rr := ldaptest.NewRecorder()

	h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.AddRequest{Dn: "cn=bob,ou=people,dc=foo,dc=com"}))

	require.Equal(t, ldap.EntryAlreadyExists, rr.Message.(*ldap.AddResponse).ResultCode)
}

func TestDirectory_WriteOperation_RequestShape(t *testing.T) {
	var requests []any
	h, _, _ := newTestHandler(ldapEmitterFunc(func(e *common.LdapEvent) []*common.Action {
		requests = append(requests, e.Request)
		return nil
	}))
	for _, tc := range writeOperations() {
		h.ServeLDAP(ldaptest.NewRecorder(), ldaptest.NewRequest(1, tc.request))
	}

	require.Equal(t, []any{
		&common.LdapAddRequest{Api: "Company LDAP", Dn: "cn=new,ou=people,dc=foo,dc=com", Attributes: []common.LdapAttribute{{Type: "cn", Values: []string{"new"}}}},
		&common.LdapModifyRequest{Api: "Company LDAP", Dn: "cn=amy,ou=people,dc=foo,dc=com", Changes: []common.LdapModifyChange{{Operation: "replace", Attribute: "mail", Values: []string{"amy@foo.com"}}}},
		&common.LdapDeleteRequest{Api: "Company LDAP", Dn: "cn=amy,ou=people,dc=foo,dc=com"},
		&common.LdapModifyDnRequest{Api: "Company LDAP", Dn: "cn=amy,ou=people,dc=foo,dc=com", NewRdn: "cn=amelia", DeleteOldRdn: true},
	}, requests[:4])
}

func TestDirectory_Handler_StatusOutOfRange(t *testing.T) {
	for _, status := range []int64{-1, 256, 1000} {
		h, entries, eh := newTestHandler(ldapEmitterFunc(func(e *common.LdapEvent) []*common.Action {
			e.Response.(*common.LdapResponse).Status = status
			return nil
		}))
		rr := ldaptest.NewRecorder()

		h.ServeLDAP(rr, monitoredRequest(&ldap.AddRequest{Dn: "cn=new,ou=people,dc=foo,dc=com"}))

		// the response is unchanged, so the directory answers
		require.Equal(t, ldap.Success, rr.Message.(*ldap.AddResponse).ResultCode)
		_, ok := entries.Get("cn=new,ou=people,dc=foo,dc=com")
		require.True(t, ok)

		actions := eh.Events[0].Data.(*directory.AddLog).GetActions()
		require.Len(t, actions, 1)
		require.Contains(t, actions[0].Error.Message, "invalid status")
	}
}

func TestDirectory_Handler_StatusOnlyGetsStandardMessage(t *testing.T) {
	h, _, _ := newTestHandler(&recordingEmitter{handler: setStatus(ldap.Busy, "")})
	rr := ldaptest.NewRecorder()

	h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.DeleteRequest{Dn: "cn=amy,ou=people,dc=foo,dc=com"}))

	res := rr.Message.(*ldap.DeleteResponse)
	require.Equal(t, ldap.Busy, res.ResultCode)
	require.Equal(t, "Busy", res.Message)
}

func TestDirectory_Log_ActionsOnAllOperations(t *testing.T) {
	requests := []ldap.Message{
		&ldap.BindRequest{Version: 3, Name: "cn=bob,ou=people,dc=foo,dc=com", Password: "secret", Auth: ldap.Simple},
		&ldap.SearchRequest{BaseDN: "dc=foo,dc=com", Scope: ldap.ScopeWholeSubtree, Filter: "(cn=*)"},
		&ldap.CompareRequest{Dn: "cn=bob,ou=people,dc=foo,dc=com", Attribute: "cn", Value: "bob"},
		&ldap.AddRequest{Dn: "cn=new,ou=people,dc=foo,dc=com"},
		&ldap.ModifyRequest{Dn: "cn=bob,ou=people,dc=foo,dc=com"},
		&ldap.DeleteRequest{Dn: "cn=amy,ou=people,dc=foo,dc=com"},
		&ldap.ModifyDNRequest{Dn: "cn=bob,ou=people,dc=foo,dc=com", NewRdn: "cn=robert"},
	}
	names := []string{"bind", "search", "compare", "add", "modify", "delete", "modifyDn"}

	for i, req := range requests {
		t.Run(names[i], func(t *testing.T) {
			h, _, eh := newTestHandler(&recordingEmitter{handler: func(*common.LdapEvent) {}})

			h.ServeLDAP(ldaptest.NewRecorder(), monitoredRequest(req))

			require.Len(t, eh.Events, 1)
			data, err := json.Marshal(eh.Events[0].Data)
			require.NoError(t, err)
			var log struct {
				Actions []struct {
					Tags map[string]string `json:"tags"`
				} `json:"actions"`
			}
			require.NoError(t, json.Unmarshal(data, &log))
			require.Len(t, log.Actions, 1)
			require.Equal(t, "handler", log.Actions[0].Tags["name"])
		})
	}
}

func TestDirectory_RejectedWrite_LogShowsHandlerStatus(t *testing.T) {
	logResponse := map[string]func(data any) *directory.Response{
		"add":      func(data any) *directory.Response { return data.(*directory.AddLog).Response },
		"modify":   func(data any) *directory.Response { return data.(*directory.ModifyLog).Response },
		"delete":   func(data any) *directory.Response { return data.(*directory.DeleteLog).Response },
		"modifyDn": func(data any) *directory.Response { return data.(*directory.ModifyDNLog).Response },
	}

	for _, tc := range writeOperations() {
		t.Run(tc.name, func(t *testing.T) {
			h, _, eh := newTestHandler(&recordingEmitter{handler: setStatus(ldap.UnwillingToPerform, "no writes")})

			h.ServeLDAP(ldaptest.NewRecorder(), monitoredRequest(tc.request))

			require.Len(t, eh.Events, 1)
			res := logResponse[tc.name](eh.Events[0].Data)
			require.Equal(t, "UnwillingToPerform", res.Status)
			require.Equal(t, "no writes", res.Message)
			require.Empty(t, res.MatchedDn)
		})
	}
}

func TestDirectory_HandlersRunWithoutMonitor(t *testing.T) {
	emitter := &recordingEmitter{handler: setStatus(ldap.InvalidCredentials, "")}
	h, _, eh := newTestHandler(emitter)
	rr := ldaptest.NewRecorder()

	h.ServeLDAP(rr, ldaptest.NewRequest(1, &ldap.BindRequest{Version: 3, Name: "cn=bob,ou=people,dc=foo,dc=com", Password: "secret", Auth: ldap.Simple}))

	require.Equal(t, ldap.InvalidCredentials, rr.Message.(*ldap.BindResponse).Result)
	require.Empty(t, eh.Events, "no log without monitor")
}

// Handlers run without a lock of the directory, so they can take as long as they need while
// other clients add entries. Run with -race.
func TestDirectory_Race_ConcurrentAddsWithHandler(t *testing.T) {
	var calls sync.WaitGroup
	h, entries, _ := newTestHandler(ldapEmitterFunc(func(e *common.LdapEvent) []*common.Action {
		// reading the request while others write the directory
		_ = e.Request.(*common.LdapAddRequest).Dn
		return []*common.Action{{}}
	}))

	for i := 0; i < 20; i++ {
		calls.Add(1)
		go func() {
			defer calls.Done()
			dn := "cn=user" + string(rune('a'+i)) + ",ou=people,dc=foo,dc=com"
			rr := ldaptest.NewRecorder()
			h.ServeLDAP(rr, monitoredRequest(&ldap.AddRequest{Dn: dn, Attributes: []ldap.Attribute{{Type: "cn", Values: []string{"x"}}}}))
			require.Equal(t, ldap.Success, rr.Message.(*ldap.AddResponse).ResultCode)
		}()
	}
	calls.Wait()

	require.Equal(t, 22, entries.Len())
}

// The handlers get the id the log of the request is stored with, so what they start points to it.
func TestDirectory_HandlerGetsTheIdOfTheStoredEvent(t *testing.T) {
	testcases := []struct {
		name    string
		message ldap.Message
	}{
		{"bind", &ldap.BindRequest{Version: 3, Name: "cn=bob,ou=people,dc=foo,dc=com", Password: "secret", Auth: ldap.Simple}},
		{"search", &ldap.SearchRequest{BaseDN: "dc=foo,dc=com", Scope: ldap.ScopeWholeSubtree, Filter: "(cn=bob)"}},
		{"add", &ldap.AddRequest{Dn: "cn=new,ou=people,dc=foo,dc=com", Attributes: []ldap.Attribute{{Type: "cn", Values: []string{"new"}}}}},
		{"modify", &ldap.ModifyRequest{Dn: "cn=amy,ou=people,dc=foo,dc=com"}},
		{"delete", &ldap.DeleteRequest{Dn: "cn=amy,ou=people,dc=foo,dc=com"}},
		{"compare", &ldap.CompareRequest{Dn: "cn=bob,ou=people,dc=foo,dc=com", Attribute: "cn", Value: "bob"}},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			emitter := &recordingEmitter{}
			h, _, eh := newTestHandler(emitter)

			h.ServeLDAP(ldaptest.NewRecorder(), monitoredRequest(tc.message))

			require.Len(t, emitter.ids, 1)
			require.Len(t, eh.Events, 1)
			require.NotEmpty(t, emitter.ids[0])
			require.Equal(t, eh.Events[0].Id, emitter.ids[0])
			require.Empty(t, eh.Events[0].CausedBy)
		})
	}
}
