package mail_test

import (
	"context"
	"encoding/base64"
	"io"
	"mokapi/engine/enginetest"
	"mokapi/providers/mail"
	"mokapi/runtime/events"
	"mokapi/smtp"
	"mokapi/smtp/smtptest"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestHandler_ServeSMTP(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name   string
		config *mail.Config
		test   func(t *testing.T, h *mail.Handler, s *mail.Store, eh events.Handler)
	}{
		{
			name:   "no auth required",
			config: &mail.Config{},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
			},
		},
		{
			name: "auth required without login",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {
						Username: "foo",
						Password: "bar",
					},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				require.Equal(t, &smtp.AuthRequired, r.Result)
			},
		},
		{
			name: "auth invalid credentials",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {Username: "alice", Password: "foo"},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendLogin(t, h, ctx, "foo", "foo")
				require.Equal(t, &smtp.InvalidAuthCredentials, r.Result)
			},
		},
		{
			name: "auth valid",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {Username: "alice", Password: "foo"},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendLogin(t, h, ctx, "alice", "foo")
				require.Equal(t, &smtp.InvalidAuthCredentials, r.Result)
			},
		},
		{
			name: "mail unknown mailbox with not allowing unknown mailbox",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"bob@foo.bar": {},
				},
				Settings: &mail.Settings{AllowUnknownSenders: false},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				exp := smtp.AddressRejected
				exp.Message = "Unknown mailbox alice@foo.bar"
				require.Equal(t, &exp, r.Result)
			},
		},
		{
			name: "mail unknown mailbox and allowing unknown mailbox",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"bob@foo.bar": {},
				},
				Settings: &mail.Settings{AllowUnknownSenders: true},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				exp := smtp.Ok
				exp.Message = "OK"
				require.Equal(t, exp, r.Result)
			},
		},
		{
			name: "mail valid mailbox",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
			},
		},
		{
			name:   "mail any is valid",
			config: &mail.Config{},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
			},
		},
		{
			name: "rcpt invalid mailbox",
			config: &mail.Config{
				Settings: &mail.Settings{AutoCreateMailbox: false},
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendRcpt(t, h, ctx)
				exp := smtp.AddressRejected
				exp.Message = "Unknown mailbox bob@foo.bar"
				require.Equal(t, &exp, r.Result)
			},
		},
		{
			name: "rcpt valid mailbox",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {},
					"bob@foo.bar":   {},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendRcpt(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
			},
		},
		{
			name:   "rcpt any is valid",
			config: &mail.Config{Settings: &mail.Settings{AutoCreateMailbox: true}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendRcpt(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
			},
		},
		{
			name:   "no rcpt is valid",
			config: &mail.Config{Settings: &mail.Settings{AutoCreateMailbox: false}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendRcpt(t, h, ctx)
				require.Equal(t, smtp.AddressRejected.StatusCode, r.Result.StatusCode)
				require.Equal(t, smtp.AddressRejected.EnhancedStatusCode, r.Result.EnhancedStatusCode)
				require.Equal(t, "Unknown mailbox bob@foo.bar", r.Result.Message)
			},
		},
		{
			name: "rcpt is not valid against rule",
			config: &mail.Config{
				Settings: &mail.Settings{AutoCreateMailbox: true},
				Rules: map[string]*mail.Rule{
					"rcpt": {Recipient: mail.NewRuleExpr("^support"), Action: mail.Allow},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendRcpt(t, h, ctx)
				require.Equal(t, smtp.AddressRejected.StatusCode, r.Result.StatusCode)
				require.Equal(t, smtp.AddressRejected.EnhancedStatusCode, r.Result.EnhancedStatusCode)
				require.Equal(t, "Recipient bob@foo.bar does not match allow rule: ^support", r.Result.Message)
			},
		},
		{
			name:   "max recipients valid",
			config: &mail.Config{Settings: &mail.Settings{AutoCreateMailbox: true, MaxRecipients: 5}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendRcpt(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
				r = sendThisRcpt(t, h, ctx, "carol@foo.bar")
				require.Equal(t, smtp.Ok, r.Result)
				r = sendThisRcpt(t, h, ctx, "charlie@foo.bar")
				require.Equal(t, smtp.Ok, r.Result)
			},
		},
		{
			name:   "max recipients not valid",
			config: &mail.Config{Settings: &mail.Settings{AutoCreateMailbox: true, MaxRecipients: 2}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendRcpt(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
				r = sendThisRcpt(t, h, ctx, "carol@foo.bar")
				require.Equal(t, smtp.Ok, r.Result)
				r = sendThisRcpt(t, h, ctx, "charlie@foo.bar")
				exp := smtp.TooManyRecipients
				exp.Message = "Too many recipients of 2 reached"
				require.Equal(t, &exp, r.Result)
			},
		},
		{
			name:   "data",
			config: &mail.Config{Info: mail.Info{Name: "Testing Mail Server"}, Settings: &mail.Settings{AutoCreateMailbox: true}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, eh events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendData(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
				logs := eh.GetEvents(events.NewTraits().WithNamespace("mail"))
				require.Len(t, logs, 1)
				require.Equal(t, "namespace=mail, name=Testing Mail Server", logs[0].Traits.String())
			},
		},
		{
			name:   "server should add message into mailbox",
			config: &mail.Config{Settings: &mail.Settings{AutoCreateMailbox: true}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendData(t, h, ctx)
				require.Equal(t, smtp.Ok, r.Result)
				box, ok := s.Mailbox("bob@foo.bar")
				require.True(t, ok)
				require.Len(t, box.Folders["INBOX"].Messages, 1)
			},
		},
		{
			name: "data with allow rule not match sender",
			config: &mail.Config{Rules: map[string]*mail.Rule{
				"foo": {
					Sender: mail.NewRuleExpr(".*@mokapi.io"),
					Action: mail.Allow,
				}}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				require.Equal(t, "Sender alice@foo.bar does not match allow rule: .*@mokapi.io", r.Result.Message)
			},
		},
		{
			name: "data with deny rule",
			config: &mail.Config{Rules: map[string]*mail.Rule{
				"foo": {
					Sender: mail.NewRuleExpr("@foo.bar"),
					Action: mail.Deny,
				}}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				require.Equal(t, "Sender alice@foo.bar does match deny rule: @foo.bar", r.Result.Message)
				require.Equal(t, smtp.StatusCode(550), r.Result.StatusCode)
				require.Equal(t, smtp.EnhancedStatusCode{5, 1, 0}, r.Result.EnhancedStatusCode)
			},
		},
		{
			name: "data with deny rule custom response",
			config: &mail.Config{Rules: map[string]*mail.Rule{
				"foo": {
					Sender: mail.NewRuleExpr(".*@foo.bar"),
					Action: mail.Deny,
					RejectResponse: &mail.RejectResponse{
						StatusCode:         500,
						EnhancedStatusCode: smtp.EnhancedStatusCode{5, 1, 2},
						Message:            "custom error message",
					},
				}}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMail(t, h, ctx)
				require.Equal(t, "custom error message", r.Result.Message)
				require.Equal(t, smtp.StatusCode(500), r.Result.StatusCode)
				require.Equal(t, smtp.EnhancedStatusCode{5, 1, 2}, r.Result.EnhancedStatusCode)
			},
		},
		{
			name: "deny subject",
			config: &mail.Config{Rules: map[string]*mail.Rule{
				"foo": {
					Subject: mail.NewRuleExpr("^Hello"),
					Action:  mail.Deny,
				}}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMailWithSubjectAndBody(t, h, "Hello World", "", ctx)
				require.Equal(t, "Subject Hello World does match deny rule: ^Hello", r.Result.Message)
				require.Equal(t, smtp.StatusCode(550), r.Result.StatusCode)
				require.Equal(t, smtp.EnhancedStatusCode{5, 7, 1}, r.Result.EnhancedStatusCode)
			},
		},
		{
			name: "allow subject",
			config: &mail.Config{Rules: map[string]*mail.Rule{
				"foo": {
					Subject: mail.NewRuleExpr("^Hello"),
					Action:  mail.Allow,
				}}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMailWithSubjectAndBody(t, h, "foo", "", ctx)
				require.Equal(t, "Subject foo does not match allow rule: ^Hello", r.Result.Message)
				require.Equal(t, smtp.StatusCode(550), r.Result.StatusCode)
				require.Equal(t, smtp.EnhancedStatusCode{5, 7, 1}, r.Result.EnhancedStatusCode)
			},
		},
		{
			name: "deny body",
			config: &mail.Config{Rules: map[string]*mail.Rule{
				"foo": {
					Body:   mail.NewRuleExpr("^Hello"),
					Action: mail.Deny,
				}}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMailWithSubjectAndBody(t, h, "Hello World", "Hello", ctx)
				require.Equal(t, "Body Hello does match deny rule: ^Hello", r.Result.Message)
				require.Equal(t, smtp.StatusCode(550), r.Result.StatusCode)
				require.Equal(t, smtp.EnhancedStatusCode{5, 7, 1}, r.Result.EnhancedStatusCode)
			},
		},
		{
			name: "allow body",
			config: &mail.Config{Rules: map[string]*mail.Rule{
				"foo": {
					Body:   mail.NewRuleExpr("^Hello"),
					Action: mail.Allow,
				}}},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, _ events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				r := sendMailWithSubjectAndBody(t, h, "Hello World", "foo", ctx)
				require.Equal(t, "Body foo does not match allow rule: ^Hello", r.Result.Message)
				require.Equal(t, smtp.StatusCode(550), r.Result.StatusCode)
				require.Equal(t, smtp.EnhancedStatusCode{5, 7, 1}, r.Result.EnhancedStatusCode)
			},
		},
		{
			name: "log has subject",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, eh events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				sendMailWithSubjectAndBody(t, h, "foo", "", ctx)
				logs := eh.GetEvents(events.NewTraits().WithNamespace("mail"))
				require.Len(t, logs, 1)
				require.Equal(t, "foo", logs[0].Data.(*mail.Log).Subject)
			},
		},
		{
			name: "encoded subject",
			config: &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{
					"alice@foo.bar": {},
				},
			},
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, eh events.Handler) {
				ctx := smtp.NewClientContext(context.Background(), "")
				sendMailWithSubjectAndBody(t, h, "=?UTF-8?Q?=C2=A1Buenos_d=C3=ADas!?=", "", ctx)
				logs := eh.GetEvents(events.NewTraits().WithNamespace("mail"))
				require.Len(t, logs, 1)
				require.Equal(t, "¡Buenos días!", logs[0].Data.(*mail.Log).Subject)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			s := mail.NewStore(tc.config)
			sm := events.NewStoreManager(nil)
			sm.SetStore(10, events.NewTraits().WithNamespace("mail"))
			h := mail.NewHandler(tc.config, s, enginetest.NewEngine(), sm)
			tc.test(t, h, s, sm)
		})
	}
}

func sendMail(t *testing.T, h smtp.Handler, ctx context.Context) *smtp.MailResponse {
	rr := smtptest.NewRecorder()
	h.ServeSMTP(rr, smtp.NewMailRequest("alice@foo.bar", ctx))
	return expectMailResponse(t, rr.Response)
}

func sendRcpt(t *testing.T, h smtp.Handler, ctx context.Context) *smtp.RcptResponse {
	r := sendMail(t, h, ctx)
	require.Equal(t, smtp.Ok, r.Result)
	rr := smtptest.NewRecorder()
	h.ServeSMTP(rr, smtp.NewRcptRequest("bob@foo.bar", ctx))
	return expectRcptResponse(t, rr.Response)
}

func sendThisRcpt(t *testing.T, h smtp.Handler, ctx context.Context, address string) *smtp.RcptResponse {
	r := sendMail(t, h, ctx)
	require.Equal(t, smtp.Ok, r.Result)
	rr := smtptest.NewRecorder()
	h.ServeSMTP(rr, smtp.NewRcptRequest(address, ctx))
	return expectRcptResponse(t, rr.Response)
}

func sendData(t *testing.T, h smtp.Handler, ctx context.Context) *smtp.DataResponse {
	r := sendMail(t, h, ctx)
	require.Equal(t, smtp.Ok, r.Result)
	rcpt := sendRcpt(t, h, ctx)
	require.Equal(t, smtp.Ok, rcpt.Result)
	rr := smtptest.NewRecorder()
	h.ServeSMTP(rr, smtp.NewDataRequest(&smtp.Message{
		From:    []smtp.Address{{Address: "alice@foo.bar"}},
		To:      []smtp.Address{{Address: "bob@foo.bar"}},
		Date:    time.Now(),
		Subject: "A mail message",
	}, ctx))
	return expectDataesponse(t, rr.Response)
}

func sendMailWithSubjectAndBody(t *testing.T, h smtp.Handler, subject, body string, ctx context.Context) *smtp.DataResponse {
	r := sendMail(t, h, ctx)
	require.Equal(t, smtp.Ok, r.Result)
	rcpt := sendRcpt(t, h, ctx)
	require.Equal(t, smtp.Ok, rcpt.Result)
	rr := smtptest.NewRecorder()
	h.ServeSMTP(rr, smtp.NewDataRequest(&smtp.Message{
		From:    []smtp.Address{{Address: "alice@foo.bar"}},
		To:      []smtp.Address{{Address: "bob@foo.bar"}},
		Date:    time.Now(),
		Subject: subject,
		Body:    body,
	}, ctx))
	return expectDataesponse(t, rr.Response)
}

func sendLogin(t *testing.T, h smtp.Handler, ctx context.Context, username, password string) *smtp.LoginResponse {
	rr := smtptest.NewRecorder()
	username = base64.StdEncoding.EncodeToString([]byte(username))
	password = base64.StdEncoding.EncodeToString([]byte(password))
	h.ServeSMTP(rr, smtp.NewLoginRequest(username, password, ctx))
	return expectLoginResponse(t, rr.Response)
}

func expectLoginResponse(t *testing.T, r smtp.Response) *smtp.LoginResponse {
	require.IsType(t, &smtp.LoginResponse{}, r)
	return r.(*smtp.LoginResponse)
}

func expectMailResponse(t *testing.T, r smtp.Response) *smtp.MailResponse {
	require.IsType(t, &smtp.MailResponse{}, r)
	return r.(*smtp.MailResponse)
}

func expectRcptResponse(t *testing.T, r smtp.Response) *smtp.RcptResponse {
	require.IsType(t, &smtp.RcptResponse{}, r)
	return r.(*smtp.RcptResponse)
}

func expectDataesponse(t *testing.T, r smtp.Response) *smtp.DataResponse {
	require.IsType(t, &smtp.DataResponse{}, r)
	return r.(*smtp.DataResponse)
}

// A reload can remove a mailbox between RCPT and DATA. The mail is still accepted for the other
// recipients.
func TestHandler_MailboxRemovedBetweenRcptAndData(t *testing.T) {
	logrus.SetOutput(io.Discard)
	cfg := &mail.Config{Mailboxes: map[string]*mail.MailboxConfig{"bob@foo.bar": {}, "carol@foo.bar": {}}}
	s := mail.NewStore(cfg)
	sm := events.NewStoreManager(nil)
	sm.SetStore(10, events.NewTraits().WithNamespace("mail"))
	h := mail.NewHandler(cfg, s, enginetest.NewEngine(), sm)

	ctx := smtp.NewClientContext(context.Background(), "")
	sendMail(t, h, ctx)
	sendThisRcpt(t, h, ctx, "bob@foo.bar")
	sendThisRcpt(t, h, ctx, "carol@foo.bar")

	s.Update(&mail.Config{Mailboxes: map[string]*mail.MailboxConfig{"carol@foo.bar": {}}})

	rr := smtptest.NewRecorder()
	require.NotPanics(t, func() {
		h.ServeSMTP(rr, smtp.NewDataRequest(&smtp.Message{
			From:    []smtp.Address{{Address: "alice@foo.bar"}},
			To:      []smtp.Address{{Address: "bob@foo.bar"}, {Address: "carol@foo.bar"}},
			Subject: "hello",
		}, ctx))
	})

	require.Equal(t, smtp.Ok, expectDataesponse(t, rr.Response).Result)
	carol, _ := s.Mailbox("carol@foo.bar")
	require.Len(t, carol.Folders["INBOX"].Messages, 1)
}

// A recipient is accepted at RCPT, but its mailbox is created on delivery, so a recipient
// rejected by a rule leaves no mailbox behind.
func TestHandler_RejectedRecipientCreatesNoMailbox(t *testing.T) {
	logrus.SetOutput(io.Discard)
	cfg := &mail.Config{
		Settings: &mail.Settings{AutoCreateMailbox: true},
		Rules:    map[string]*mail.Rule{"rcpt": {Recipient: mail.NewRuleExpr("^blocked"), Action: mail.Deny}},
	}
	s := mail.NewStore(cfg)
	sm := events.NewStoreManager(nil)
	sm.SetStore(10, events.NewTraits().WithNamespace("mail"))
	h := mail.NewHandler(cfg, s, enginetest.NewEngine(), sm)
	ctx := smtp.NewClientContext(context.Background(), "")

	rejected := sendThisRcpt(t, h, ctx, "blocked@foo.bar")
	require.Equal(t, smtp.AddressRejected.StatusCode, rejected.Result.StatusCode)
	_, ok := s.Mailbox("blocked@foo.bar")
	require.False(t, ok)

	accepted := sendThisRcpt(t, h, ctx, "bob@foo.bar")
	require.Equal(t, smtp.Ok, accepted.Result)
	_, ok = s.Mailbox("bob@foo.bar")
	require.False(t, ok, "created on delivery, not at RCPT")

	rr := smtptest.NewRecorder()
	h.ServeSMTP(rr, smtp.NewDataRequest(&smtp.Message{Subject: "hello"}, ctx))
	require.Equal(t, smtp.Ok, expectDataesponse(t, rr.Response).Result)
	box, ok := s.Mailbox("bob@foo.bar")
	require.True(t, ok)
	require.Len(t, box.Folders["INBOX"].Messages, 1)
}

// A mail received over SMTP is a root event, and its handlers get the id it is stored with.
func TestHandler_SmtpMailHandlerGetsTheIdOfTheStoredEvent(t *testing.T) {
	config := &mail.Config{Mailboxes: map[string]*mail.MailboxConfig{"alice@foo.bar": {}, "bob@foo.bar": {}}}
	sm := events.NewStoreManager(nil)
	sm.SetStore(10, events.NewTraits().WithNamespace("mail"))
	emitter := &idEmitter{}
	h := mail.NewHandler(config, mail.NewStore(config), emitter, sm)
	ctx := smtp.NewClientContext(context.Background(), "")

	sendMailWithSubjectAndBody(t, h, "hello", "body", ctx)

	evts := sm.GetEvents(events.NewTraits().WithNamespace("mail"))
	require.Len(t, evts, 1)
	require.Equal(t, []string{evts[0].Id}, emitter.ids)
	require.Empty(t, evts[0].CausedBy)
}

// A mail rejected after DATA is one event, so the log does not show it a second time as accepted.
func TestHandler_MailRejectedAfterDataIsOneFailedEvent(t *testing.T) {
	logrus.SetOutput(io.Discard)
	cfg := &mail.Config{
		Settings: &mail.Settings{AutoCreateMailbox: true},
		Rules:    map[string]*mail.Rule{"spam": {Subject: mail.NewRuleExpr("spam"), Action: mail.Deny}},
	}
	sm := events.NewStoreManager(nil)
	sm.SetStore(10, events.NewTraits().WithNamespace("mail"))
	h := mail.NewHandler(cfg, mail.NewStore(cfg), enginetest.NewEngine(), sm)
	ctx := context.WithValue(smtp.NewClientContext(context.Background(), ""), "time", time.Now())

	res := sendMailWithSubjectAndBody(t, h, "buy spam", "body", ctx)

	require.Equal(t, smtp.MailReject.StatusCode, res.Result.StatusCode)
	evts := sm.GetEvents(events.NewTraits().WithNamespace("mail"))
	require.Len(t, evts, 1)
	l := evts[0].Data.(*mail.Log)
	require.Equal(t, "buy spam", l.Subject)
	require.Equal(t, "Subject buy spam does match deny rule: spam", l.Error)
	require.Equal(t, events.Rejected(l.Error), l.Failure())
}

func TestHandler_RejectionBeforeDataHasItsOwnEvent(t *testing.T) {
	testcases := []struct {
		name  string
		send  func(t *testing.T, h smtp.Handler, ctx context.Context)
		error string
	}{
		{
			name: "login",
			send: func(t *testing.T, h smtp.Handler, ctx context.Context) {
				sendLogin(t, h, ctx, "bob", "wrong")
			},
			error: smtp.InvalidAuthCredentials.Message,
		},
		{
			name: "sender",
			send: func(t *testing.T, h smtp.Handler, ctx context.Context) {
				h.ServeSMTP(smtptest.NewRecorder(), smtp.NewMailRequest("unknown@foo.bar", ctx))
			},
			error: "Unknown mailbox unknown@foo.bar",
		},
		{
			name: "recipient",
			send: func(t *testing.T, h smtp.Handler, ctx context.Context) {
				sendThisRcpt(t, h, ctx, "unknown@foo.bar")
			},
			error: "Unknown mailbox unknown@foo.bar",
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			cfg := &mail.Config{
				Mailboxes: map[string]*mail.MailboxConfig{"alice@foo.bar": {}},
				Settings:  &mail.Settings{},
			}
			sm := events.NewStoreManager(nil)
			sm.SetStore(10, events.NewTraits().WithNamespace("mail"))
			h := mail.NewHandler(cfg, mail.NewStore(cfg), enginetest.NewEngine(), sm)

			tc.send(t, h, smtp.NewClientContext(context.Background(), ""))

			evts := sm.GetEvents(events.NewTraits().WithNamespace("mail"))
			require.Len(t, evts, 1)
			require.Equal(t, events.Rejected(tc.error), evts[0].Data.(*mail.Log).Failure())
		})
	}
}

// Without a message the error of the event would be empty and the mail would look accepted.
func TestHandler_RejectionWithoutMessageNamesTheStatus(t *testing.T) {
	rejection := &mail.RejectResponse{StatusCode: 550, EnhancedStatusCode: smtp.EnhancedStatusCode{5, 7, 1}}
	denySender := &mail.Rule{Sender: mail.NewRuleExpr("spam"), Action: mail.Deny, RejectResponse: rejection}
	denySubject := &mail.Rule{Subject: mail.NewRuleExpr("spam"), Action: mail.Deny, RejectResponse: rejection}

	testcases := []struct {
		name string
		rule *mail.Rule
		send func(t *testing.T, h *mail.Handler, ctx context.Context)
	}{
		{
			name: "before DATA",
			rule: denySender,
			send: func(t *testing.T, h *mail.Handler, ctx context.Context) {
				rec := smtptest.NewRecorder()
				h.ServeSMTP(rec, smtp.NewMailRequest("spam@foo.bar", ctx))
				res := rec.Response.(*smtp.MailResponse)
				require.Equal(t, smtp.StatusCode(550), res.Result.StatusCode)
				require.Empty(t, res.Result.Message)
			},
		},
		{
			name: "after DATA",
			rule: denySubject,
			send: func(t *testing.T, h *mail.Handler, ctx context.Context) {
				res := sendMailWithSubjectAndBody(t, h, "spam", "body", context.WithValue(ctx, "time", time.Now()))
				require.Equal(t, smtp.StatusCode(550), res.Result.StatusCode)
				require.Empty(t, res.Result.Message)
			},
		},
		{
			name: "Deliver",
			rule: denySubject,
			send: func(t *testing.T, h *mail.Handler, _ context.Context) {
				err := h.Deliver("alice@foo.bar", &smtp.Message{Subject: "spam"}, []string{"bob@foo.bar"}, nil)
				require.Error(t, err)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			logrus.SetOutput(io.Discard)
			cfg := &mail.Config{
				Settings: &mail.Settings{AutoCreateMailbox: true},
				Rules:    map[string]*mail.Rule{"spam": tc.rule},
			}
			sm := events.NewStoreManager(nil)
			sm.SetStore(10, events.NewTraits().WithNamespace("mail"))
			h := mail.NewHandler(cfg, mail.NewStore(cfg), enginetest.NewEngine(), sm)

			tc.send(t, h, smtp.NewClientContext(context.Background(), ""))

			evts := sm.GetEvents(events.NewTraits().WithNamespace("mail"))
			require.Len(t, evts, 1)
			require.Equal(t, events.Rejected("rejected with status 550"), evts[0].Data.(*mail.Log).Failure())
		})
	}
}
