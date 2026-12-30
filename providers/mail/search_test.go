package mail_test

import (
	"context"
	"fmt"
	"github.com/stretchr/testify/require"
	"mokapi/engine/enginetest"
	"mokapi/imap"
	"mokapi/providers/mail"
	"mokapi/runtime/events/eventstest"
	"mokapi/smtp"
	"mokapi/try"
	"net"
	"net/textproto"
	"testing"
	"time"
)

func TestImapHandler_Search(t *testing.T) {
	mustTime := func(s string) time.Time {
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			panic(err)
		}
		return t
	}

	cfg := &mail.Config{
		Mailboxes: map[string]*mail.MailboxConfig{
			"alice@mokapi.io": {
				Username: "alice",
				Password: "foo",
			},
		},
	}

	addMail := func(s *mail.Store, m *mail.Mail) {
		mb, _ := s.Mailbox("alice@mokapi.io")
		inbox := mb.Folders["INBOX"]
		inbox.Messages = append(inbox.Messages, m)
	}

	testcases := []struct {
		name string
		cfg  *mail.Config
		test func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context)
	}{
		{
			name: "Search Sequence Number: 1",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId:     uint32(10849681),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagSeen},
				})

				set := &imap.IdSet{}
				set.AddId(1)
				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Seq: set,
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1}, r)
			},
		},
		{
			name: "Search Sequence Number: 1:*",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId:     uint32(10849681),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagSeen},
				})
				addMail(s, &mail.Mail{
					UId:     uint32(10849682),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagSeen},
				})

				set := &imap.IdSet{}
				set.AddRange(imap.SeqNum{Value: 1}, imap.SeqNum{Star: true})
				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Seq: set,
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1, 2}, r)
			},
		},
		{
			name: "Search Uid Number: 10849681",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId:     uint32(10849681),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagSeen},
				})
				addMail(s, &mail.Mail{
					UId:     uint32(1084962),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagSeen},
				})

				set := &imap.IdSet{}
				set.AddId(10849681)
				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						UID: set,
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1}, r)
			},
		},
		{
			name: "UID Search Uid Number: 10849681",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId:     uint32(10849681),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagSeen},
				})

				set := &imap.IdSet{}
				set.AddId(10849681)
				res, err := h.Search(&imap.SearchRequest{
					IsUid: true,
					Criteria: &imap.SearchCriteria{
						UID: set,
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{10849681}, r)
			},
		},
		{
			name: "Search flag \\Answered",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId:     uint32(10849681),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId:     uint32(10849682),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{},
				})

				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Flag: []imap.Flag{imap.FlagAnswered},
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1}, r)
			},
		},
		{
			name: "Search has not flag \\Answered",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId:     uint32(10849681),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId:     uint32(10849682),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{},
				})

				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						NotFlag: []imap.Flag{imap.FlagAnswered},
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{2}, r)
			},
		},
		{
			name: "search from name",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId: uint32(10849681),
					Message: &smtp.Message{
						Headers: map[string]string{"From": "Bob <bob@mokapi.io>"},
					},
					Flags: []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId:     uint32(10849682),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{},
				})

				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Headers: []imap.HeaderCriteria{{Name: "From", Value: "bob"}},
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1}, r)
			},
		},
		{
			name: "search from name is case insensitive",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId: uint32(10849681),
					Message: &smtp.Message{
						Headers: map[string]string{"From": "Bob <support@mokapi.io>"},
					},
					Flags: []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId:     uint32(10849682),
					Message: &smtp.Message{},
					Flags:   []imap.Flag{},
				})

				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Headers: []imap.HeaderCriteria{{Name: "From", Value: "bob"}},
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1}, r)
			},
		},
		{
			name: "search by before",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId:      uint32(10849681),
					Message:  &smtp.Message{},
					Flags:    []imap.Flag{imap.FlagAnswered},
					Received: mustTime("2025-07-27T13:01:30+00:00"),
				})
				addMail(s, &mail.Mail{
					UId:      uint32(10849682),
					Message:  &smtp.Message{},
					Flags:    []imap.Flag{},
					Received: mustTime("2025-07-22T13:01:30+00:00"),
				})

				before, _ := time.Parse(imap.SearchDateLayout, "27-Jul-2025")
				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Before: before,
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{2}, r)
			},
		},
		{
			name: "search by sent before",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId: uint32(10849681),
					Message: &smtp.Message{
						Date: mustTime("2025-07-27T13:01:30+00:00"),
					},
					Flags: []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId: uint32(10849682),
					Message: &smtp.Message{
						Date: mustTime("2025-07-22T13:01:30+00:00"),
					},
					Flags: []imap.Flag{},
				})

				before, _ := time.Parse(imap.SearchDateLayout, "27-Jul-2025")
				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						SentBefore: before,
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{2}, r)
			},
		},
		{
			name: "search by body",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId: uint32(10849681),
					Message: &smtp.Message{
						Body: "Hello World",
					},
					Flags: []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId: uint32(10849682),
					Message: &smtp.Message{
						Body: "Foo",
					},
					Flags: []imap.Flag{},
				})

				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Body: []string{"hello"},
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1}, r)
			},
		},
		{
			name: "search not body",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId: uint32(10849681),
					Message: &smtp.Message{
						Body: "Hello World",
					},
					Flags: []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId: uint32(10849682),
					Message: &smtp.Message{
						Body: "Foo",
					},
					Flags: []imap.Flag{},
				})

				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Not: []imap.SearchCriteria{
							{Body: []string{"hello"}},
						},
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{2}, r)
			},
		},
		{
			name: "search or",
			cfg:  cfg,
			test: func(t *testing.T, h *mail.Handler, s *mail.Store, ctx context.Context) {
				_ = h.Login("alice", "foo", ctx)
				_, err := h.Select("Inbox", false, ctx)
				require.NoError(t, err)

				addMail(s, &mail.Mail{
					UId: uint32(10849681),
					Message: &smtp.Message{
						Body: "Hello World",
					},
					Flags: []imap.Flag{imap.FlagAnswered},
				})
				addMail(s, &mail.Mail{
					UId: uint32(10849682),
					Message: &smtp.Message{
						Body: "Foo",
					},
					Flags: []imap.Flag{},
				})

				res, err := h.Search(&imap.SearchRequest{
					Criteria: &imap.SearchCriteria{
						Or: [][2]imap.SearchCriteria{
							{
								{Body: []string{"hello"}},
								{Body: []string{"foo"}},
							},
						},
					},
				}, ctx)
				require.NoError(t, err)
				r, ok := res.All.Nums()
				require.True(t, ok)
				require.Equal(t, []uint32{1, 2}, r)
			},
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := imap.NewClientContext(context.Background(), "127.0.0.1:84793")
			s := mail.NewStore(tc.cfg)
			h := mail.NewHandler(tc.cfg, s, enginetest.NewEngine(), &eventstest.Handler{})
			tc.test(t, h, s, ctx)
		})
	}
}

// searchReceivedMail lets deliver put a mail into the INBOX of alice (the SMTP server of the handler
// listens on the given address) and returns the numbers of the mails a SEARCH with the criteria finds.
func searchReceivedMail(t *testing.T, deliver func(t *testing.T, h *mail.Handler, smtpAddr string), criteria *imap.SearchCriteria) []uint32 {
	t.Helper()
	cfg := &mail.Config{
		Mailboxes: map[string]*mail.MailboxConfig{"alice@mokapi.io": {Username: "alice", Password: "foo"}},
		Settings:  &mail.Settings{AllowUnknownSenders: true},
	}
	s := mail.NewStore(cfg)
	h := mail.NewHandler(cfg, s, enginetest.NewEngine(), &eventstest.Handler{})

	srv := &smtp.Server{Addr: fmt.Sprintf("127.0.0.1:%d", try.GetFreePort()), Handler: h}
	go func() { _ = srv.ListenAndServe() }()
	defer srv.Close()
	try.WaitFor(t, func() bool {
		c, err := net.Dial("tcp", srv.Addr)
		if err == nil {
			_ = c.Close()
		}
		return err == nil
	})

	deliver(t, h, srv.Addr)

	ctx := imap.NewClientContext(context.Background(), "127.0.0.1:84793")
	require.NoError(t, h.Login("alice", "foo", ctx))
	_, err := h.Select("Inbox", false, ctx)
	require.NoError(t, err)
	res, err := h.Search(&imap.SearchRequest{Criteria: criteria}, ctx)
	require.NoError(t, err)
	nums, ok := res.All.Nums()
	require.True(t, ok)
	return nums
}

// sendOverSmtp writes the header lines and the body as an SMTP client does.
func sendOverSmtp(t *testing.T, addr string, headers []string, body string) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	tc := textproto.NewConn(conn)

	_, err = tc.ReadLine() // greeting
	require.NoError(t, err)
	require.NoError(t, tc.PrintfLine("EHLO client"))
	for {
		line, err := tc.ReadLine()
		require.NoError(t, err)
		if len(line) > 3 && line[3] == ' ' {
			break
		}
	}
	for _, cmd := range []string{"MAIL FROM:<bob@mokapi.io>", "RCPT TO:<alice@mokapi.io>", "DATA"} {
		require.NoError(t, tc.PrintfLine("%s", cmd))
		_, err = tc.ReadLine()
		require.NoError(t, err)
	}
	for _, h := range headers {
		require.NoError(t, tc.PrintfLine("%s", h))
	}
	require.NoError(t, tc.PrintfLine(""))
	require.NoError(t, tc.PrintfLine("%s", body))
	require.NoError(t, tc.PrintfLine("."))
	_, err = tc.ReadLine()
	require.NoError(t, err)
}

func TestImapHandler_Search_ReceivedMail(t *testing.T) {
	smtpMail := func(t *testing.T, h *mail.Handler, addr string) {
		sendOverSmtp(t, addr, []string{
			"From: Bob <bob@mokapi.io>",
			"To: alice@mokapi.io",
			"Subject: Hello World",
			"Date: Mon, 02 Jan 2006 15:04:05 +0000",
			"Message-ID: <abc@mokapi.io>",
			"X-My-Header: foo",
		}, "body text")
	}
	// send() of a script hands over the fields of the mail, there are no raw headers
	scriptMail := func(t *testing.T, h *mail.Handler, addr string) {
		err := h.Deliver("bob@mokapi.io", &smtp.Message{
			From:      []smtp.Address{{Name: "Bob", Address: "bob@mokapi.io"}},
			To:        []smtp.Address{{Address: "alice@mokapi.io"}},
			Subject:   "Hello World",
			MessageId: "<abc@mokapi.io>",
			Date:      time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC),
			Body:      "body text",
		}, []string{"alice@mokapi.io"}, nil)
		require.NoError(t, err)
	}

	header := func(name, value string) *imap.SearchCriteria {
		return &imap.SearchCriteria{Headers: []imap.HeaderCriteria{{Name: name, Value: value}}}
	}

	testcases := []struct {
		name     string
		deliver  func(t *testing.T, h *mail.Handler, addr string)
		criteria *imap.SearchCriteria
		expected []uint32
	}{
		{name: "smtp: SUBJECT", deliver: smtpMail, criteria: header("Subject", "hello"), expected: []uint32{1}},
		{name: "smtp: FROM", deliver: smtpMail, criteria: header("From", "bob"), expected: []uint32{1}},
		{name: "smtp: HEADER name in other case", deliver: smtpMail, criteria: header("x-my-header", "foo"), expected: []uint32{1}},
		{name: "smtp: HEADER Message-ID", deliver: smtpMail, criteria: header("Message-ID", "abc"), expected: []uint32{1}},
		{name: "script send(): SUBJECT", deliver: scriptMail, criteria: header("Subject", "hello"), expected: []uint32{1}},
		{name: "script send(): FROM", deliver: scriptMail, criteria: header("From", "bob"), expected: []uint32{1}},
		{name: "script send(): TO", deliver: scriptMail, criteria: header("To", "alice"), expected: []uint32{1}},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.expected, searchReceivedMail(t, tc.deliver, tc.criteria))
		})
	}
}
