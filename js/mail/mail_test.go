package mail_test

import (
	"bufio"
	"fmt"
	"io"
	"mokapi/config/dynamic"
	"mokapi/engine/enginetest"
	"mokapi/js"
	"mokapi/js/eventloop"
	mod "mokapi/js/mail"
	"mokapi/js/require"
	"mokapi/providers/mail"
	"mokapi/runtime/events/eventstest"
	"mokapi/smtp"
	"mokapi/smtp/smtptest"
	"net"
	netmail "net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dop251/goja"
	"github.com/sirupsen/logrus"
	r "github.com/stretchr/testify/require"
)

func TestMailModule(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		cfg  *mail.Config
		run  func(t *testing.T, vm *goja.Runtime, addr string)
		test func(t *testing.T, store *mail.Store)
	}{
		{
			name: "Send anonymous mail",
			run: func(t *testing.T, vm *goja.Runtime, addr string) {
				_, err := vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: {name: 'Alice', address: 'alice@mokapi.io'}, to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello Bob'})
`, addr))
				r.NoError(t, err)
			},
			test: func(t *testing.T, store *mail.Store) {
				bob, _ := store.Mailbox("bob@mokapi.io")
				msg := bob.Folders["INBOX"].Messages[0]
				r.Equal(t, "A test mail", msg.Subject)
				r.Equal(t, "Hello Bob", msg.Body)
				r.Equal(t, "Alice", msg.From[0].Name)
				r.Equal(t, "alice@mokapi.io", msg.From[0].Address)
			},
		},
		{
			name: "Send mail with timeout option",
			run: func(t *testing.T, vm *goja.Runtime, addr string) {
				_, err := vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: 'alice@mokapi.io', to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello Bob'}, undefined, {timeout: '5s'})
`, addr))
				r.NoError(t, err)
			},
			test: func(t *testing.T, store *mail.Store) {
				bob, _ := store.Mailbox("bob@mokapi.io")
				r.Equal(t, "Hello Bob", bob.Folders["INBOX"].Messages[0].Body)
			},
		},
		{
			name: "Send mail with timeout 0 (no deadline)",
			run: func(t *testing.T, vm *goja.Runtime, addr string) {
				_, err := vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: 'alice@mokapi.io', to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello Bob'}, undefined, {timeout: 0})
`, addr))
				r.NoError(t, err)
			},
			test: func(t *testing.T, store *mail.Store) {
				bob, _ := store.Mailbox("bob@mokapi.io")
				r.Equal(t, "Hello Bob", bob.Folders["INBOX"].Messages[0].Body)
			},
		},
		{
			name: "Send mail with address values of a received mail",
			run: func(t *testing.T, vm *goja.Runtime, addr string) {
				received := struct {
					From   []smtp.Address `json:"from"`
					Sender *smtp.Address  `json:"sender"`
				}{
					From:   []smtp.Address{{Name: "Bob", Address: "bob@mokapi.io"}},
					Sender: &smtp.Address{Address: "bob@mokapi.io"},
				}
				_ = vm.Set("received", &received)
				_, err := vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: [{address: 'alice@mokapi.io'}], to: received.from, subject: 'A test mail', body: 'Hello Bob'})
`, addr))
				r.NoError(t, err)
			},
			test: func(t *testing.T, store *mail.Store) {
				bob, _ := store.Mailbox("bob@mokapi.io")
				r.Equal(t, []smtp.Address{{Name: "Bob", Address: "bob@mokapi.io"}}, bob.Folders["INBOX"].Messages[0].To)
			},
		},
		{
			name: "Send mail with auth login",
			cfg: &mail.Config{Mailboxes: map[string]*mail.MailboxConfig{
				"alice@mokapi.io": {
					Username: "alice",
					Password: "secret",
				},
				"bob@mokapi.io": {},
			}},
			run: func(t *testing.T, vm *goja.Runtime, addr string) {
				_, err := vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: {name: 'Alice', address: 'alice@mokapi.io'}, to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello Bob'},
{ login: { username: 'alice', password: 'secret' } })
`, addr))
				r.NoError(t, err)
			},
			test: func(t *testing.T, store *mail.Store) {
				bob, _ := store.Mailbox("bob@mokapi.io")
				msg := bob.Folders["INBOX"].Messages[0]
				r.Equal(t, "A test mail", msg.Subject)
				r.Equal(t, "Hello Bob", msg.Body)
				r.Equal(t, "Alice", msg.From[0].Name)
				r.Equal(t, "alice@mokapi.io", msg.From[0].Address)
			},
		},
		{
			name: "Send mail with auth plain",
			cfg: &mail.Config{Mailboxes: map[string]*mail.MailboxConfig{
				"alice@mokapi.io": {
					Username: "alice",
					Password: "secret",
				},
				"bob@mokapi.io": {},
			}},
			run: func(t *testing.T, vm *goja.Runtime, addr string) {
				_, err := vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: {name: 'Alice', address: 'alice@mokapi.io'}, to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello Bob'},
{ plain: { username: 'alice', password: 'secret' } })
`, addr))
				r.NoError(t, err)
			},
			test: func(t *testing.T, store *mail.Store) {
				bob, _ := store.Mailbox("bob@mokapi.io")
				msg := bob.Folders["INBOX"].Messages[0]
				r.Equal(t, "A test mail", msg.Subject)
				r.Equal(t, "Hello Bob", msg.Body)
				r.Equal(t, "Alice", msg.From[0].Name)
				r.Equal(t, "alice@mokapi.io", msg.From[0].Address)
			},
		},
	}

	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			if cfg == nil {
				cfg = &mail.Config{Settings: &mail.Settings{AutoCreateMailbox: true}}
			}
			s := mail.NewStore(cfg)
			h := mail.NewHandler(cfg, s, enginetest.NewEngine(), &eventstest.Handler{})
			server, _, err := smtptest.NewServer(h.ServeSMTP)
			r.NoError(t, err)
			defer server.Close()

			vm := goja.New()
			vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
			host := &enginetest.Host{}
			js.EnableInternal(vm, host, &eventloop.EventLoop{}, &dynamic.Config{})
			req, err := require.NewRegistry(nil)
			r.NoError(t, err)
			req.Enable(vm)
			req.RegisterNativeModule("mokapi/smtp", mod.Require)

			tc.run(t, vm, server.Addr)
			tc.test(t, s)
		})
	}
}

func TestMail_ToMessage(t *testing.T) {
	testcases := []struct {
		name string
		mail *mod.Mail
		host *enginetest.Host
		test func(t *testing.T, msg *smtp.Message, err error)
	}{
		{
			name: "fields are converted",
			mail: &mod.Mail{
				From:        []interface{}{map[string]interface{}{"name": "Alice", "address": "alice@mokapi.io"}},
				To:          "bob@mokapi.io",
				ReplyTo:     []interface{}{"reply@mokapi.io"},
				InReplyTo:   "<1@mokapi.io>",
				Subject:     "Hello",
				Body:        "Hi",
				ContentType: "text/html",
				Encoding:    "7bit",
			},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Equal(t, []smtp.Address{{Name: "Alice", Address: "alice@mokapi.io"}}, msg.From)
				r.Equal(t, []smtp.Address{{Address: "bob@mokapi.io"}}, msg.To)
				r.Equal(t, []smtp.Address{{Address: "reply@mokapi.io"}}, msg.ReplyTo)
				r.Equal(t, "<1@mokapi.io>", msg.InReplyTo)
				r.Equal(t, "Hello", msg.Subject)
				r.Equal(t, "Hi", msg.Body)
				r.Equal(t, "text/html", msg.ContentType)
				r.Equal(t, "7bit", msg.ContentTransferEncoding)
				r.Nil(t, msg.Sender)
			},
		},
		{
			name: "messageId and time are generated",
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io"},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.NotEmpty(t, msg.MessageId)
				r.WithinDuration(t, time.Now(), msg.Date, time.Minute)
			},
		},
		{
			name: "messageId and time are kept",
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io", MessageId: "<id@mokapi.io>", Time: time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Equal(t, "<id@mokapi.io>", msg.MessageId)
				r.Equal(t, time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC), msg.Date)
			},
		},
		{
			name: "cc and bcc",
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io", Cc: []interface{}{"cc@mokapi.io"}, Bcc: []interface{}{"bcc@mokapi.io"}},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Equal(t, []smtp.Address{{Address: "cc@mokapi.io"}}, msg.Cc)
				r.Equal(t, []smtp.Address{{Address: "bcc@mokapi.io"}}, msg.Bcc)
			},
		},
		{
			name: "addresses as values of a received mail",
			mail: &mod.Mail{
				From:    &[]smtp.Address{{Name: "Alice", Address: "alice@mokapi.io"}},
				Sender:  &smtp.Address{Name: "Alice", Address: "alice@mokapi.io"},
				To:      &[]smtp.Address{{Address: "bob@mokapi.io"}},
				ReplyTo: &[]smtp.Address{{Address: "reply@mokapi.io"}},
			},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Equal(t, []smtp.Address{{Address: "bob@mokapi.io"}}, msg.To)
				r.Equal(t, []smtp.Address{{Address: "reply@mokapi.io"}}, msg.ReplyTo)
				r.Equal(t, "alice@mokapi.io", msg.Sender.Address)
			},
		},
		{
			name: "nil address list of a received mail",
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io", Cc: (*[]smtp.Address)(nil)},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Empty(t, msg.Cc)
			},
		},
		{
			name: "nil sender pointer is rejected",
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io", Sender: (*smtp.Address)(nil)},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.Error(t, err)
			},
		},
		{
			name: "sender as address object",
			mail: &mod.Mail{
				From:   []interface{}{"alice@mokapi.io", "carol@mokapi.io"},
				Sender: map[string]interface{}{"name": "Carol", "address": "carol@mokapi.io"},
				To:     "bob@mokapi.io",
			},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Equal(t, &smtp.Address{Name: "Carol", Address: "carol@mokapi.io"}, msg.Sender)
			},
		},
		{
			name: "sender as string",
			mail: &mod.Mail{From: []interface{}{"alice@mokapi.io", "carol@mokapi.io"}, Sender: "carol@mokapi.io", To: "bob@mokapi.io"},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Equal(t, "carol@mokapi.io", msg.Sender.Address)
			},
		},
		{
			name: "several from without sender",
			mail: &mod.Mail{From: []interface{}{"alice@mokapi.io", "carol@mokapi.io"}, To: "bob@mokapi.io"},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.EqualError(t, err, "sender required if using multiple from addresses")
			},
		},
		{
			name: "no from and no sender",
			mail: &mod.Mail{To: "bob@mokapi.io"},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.EqualError(t, err, "a sender or from address must be specified")
			},
		},
		{
			name: "invalid address",
			mail: &mod.Mail{From: "alice@mokapi.io", To: []interface{}{map[string]interface{}{"name": "Bob"}}},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.Error(t, err)
			},
		},
		{
			name: "attachment with data",
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io", Attachments: []*mod.Attachment{
				{Name: "a.txt", Data: "hello", ContentType: "text/plain", Disposition: "attachment"},
			}},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Len(t, msg.Attachments, 1)
				r.Equal(t, "a.txt", msg.Attachments[0].Name)
				r.Equal(t, "text/plain", msg.Attachments[0].ContentType)
				r.Equal(t, "attachment", msg.Attachments[0].Disposition)
				r.Equal(t, []byte("hello"), msg.Attachments[0].Data)
			},
		},
		{
			name: "attachment with path",
			host: &enginetest.Host{OpenFunc: func(file, hint string) (*dynamic.Config, error) {
				return &dynamic.Config{Raw: []byte("file content")}, nil
			}},
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io", Attachments: []*mod.Attachment{{Path: "dir/report.txt"}}},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.NoError(t, err)
				r.Equal(t, "report.txt", msg.Attachments[0].Name)
				r.Equal(t, []byte("file content"), msg.Attachments[0].Data)
				r.Contains(t, msg.Attachments[0].ContentType, "text/plain")
			},
		},
		{
			name: "attachment file not found",
			mail: &mod.Mail{From: "alice@mokapi.io", To: "bob@mokapi.io", Attachments: []*mod.Attachment{{Path: "missing.txt"}}},
			test: func(t *testing.T, msg *smtp.Message, err error) {
				r.Error(t, err)
			},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			host := tc.host
			if host == nil {
				host = &enginetest.Host{}
			}
			msg, err := tc.mail.ToMessage(host)
			tc.test(t, msg, err)
		})
	}
}

func TestMail_ExportedFromScript(t *testing.T) {
	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	v, err := vm.RunString(`({from: 'a@b.io', to: ['c@d.io'], sender: {address: 'a@b.io'}, time: new Date(0), subject: 's'})`)
	r.NoError(t, err)
	var m mod.Mail
	r.NoError(t, vm.ExportTo(v, &m))

	msg, err := m.ToMessage(&enginetest.Host{})

	r.NoError(t, err)
	r.Equal(t, "a@b.io", msg.Sender.Address)
	r.True(t, msg.Date.Equal(time.Unix(0, 0)))
}

func TestMailModule_Send_EnvelopeRecipients(t *testing.T) {
	logrus.SetOutput(io.Discard)

	testcases := []struct {
		name string
		mail string
		want []string
	}{
		{
			name: "to, cc and bcc",
			mail: `to: ['bob@mokapi.io'], cc: ['carol@mokapi.io'], bcc: ['dave@mokapi.io']`,
			want: []string{"bob@mokapi.io", "carol@mokapi.io", "dave@mokapi.io"},
		},
		{
			name: "bcc only",
			mail: `bcc: ['dave@mokapi.io']`,
			want: []string{"dave@mokapi.io"},
		},
		{
			name: "several bcc addresses",
			mail: `to: ['bob@mokapi.io'], bcc: ['dave@mokapi.io', 'erin@mokapi.io']`,
			want: []string{"bob@mokapi.io", "dave@mokapi.io", "erin@mokapi.io"},
		},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &mail.Config{Settings: &mail.Settings{AutoCreateMailbox: true}}
			h := mail.NewHandler(cfg, mail.NewStore(cfg), enginetest.NewEngine(), &eventstest.Handler{})
			var mu sync.Mutex
			var recipients []string
			server, _, err := smtptest.NewServer(func(rw smtp.ResponseWriter, req smtp.Request) {
				if rcpt, ok := req.(*smtp.RcptRequest); ok {
					mu.Lock()
					recipients = append(recipients, rcpt.To)
					mu.Unlock()
				}
				h.ServeSMTP(rw, req)
			})
			r.NoError(t, err)
			defer server.Close()

			vm := goja.New()
			vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
			js.EnableInternal(vm, &enginetest.Host{}, &eventloop.EventLoop{}, &dynamic.Config{})
			req, err := require.NewRegistry(nil)
			r.NoError(t, err)
			req.Enable(vm)
			req.RegisterNativeModule("mokapi/smtp", mod.Require)

			_, err = vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: 'alice@mokapi.io', %v, subject: 'A test mail', body: 'Hello'})
`, server.Addr, tc.mail))
			r.NoError(t, err)

			mu.Lock()
			defer mu.Unlock()
			r.Equal(t, tc.want, recipients)
		})
	}
}

func TestMailModule_Send_DialError(t *testing.T) {
	logrus.SetOutput(io.Discard)

	for _, scheme := range []string{"smtp", "smtps"} {
		t.Run(scheme, func(t *testing.T) {
			// reserve a free port and release it, so nothing listens on it
			l, err := net.Listen("tcp", "127.0.0.1:0")
			r.NoError(t, err)
			addr := l.Addr().String()
			r.NoError(t, l.Close())

			var runErr error
			r.NotPanics(t, func() {
				runErr = runSend(t, scheme, addr, "")
			})

			r.Error(t, runErr)
			r.Contains(t, runErr.Error(), "connection refused")
		})
	}
}

func TestMailModule_Send_ClosesConnectionOnError(t *testing.T) {
	logrus.SetOutput(io.Discard)

	// rejects MAIL FROM and then waits for the client to hang up
	closed := make(chan error, 1)
	addr := startFakeServer(t, func(conn net.Conn) {
		closed <- serveSMTP(conn, func(line string) string {
			switch {
			case strings.HasPrefix(line, "EHLO"):
				return "250 localhost\r\n"
			case strings.HasPrefix(line, "MAIL"):
				return "550 rejected\r\n"
			}
			return ""
		})
	})

	err := runSend(t, "smtp", addr, "")
	r.Error(t, err)
	r.Contains(t, err.Error(), "rejected")

	select {
	case err := <-closed:
		r.Equal(t, io.EOF, err)
	case <-time.After(5 * time.Second):
		t.Fatal("connection was not closed after send() failed")
	}
}

func TestMailModule_SendTimeout(t *testing.T) {
	testcases := []struct {
		name    string
		options string
		want    time.Duration
		wantErr string
	}{
		{name: "undefined", options: "undefined", want: 60 * time.Second},
		{name: "null", options: "null", want: 60 * time.Second},
		{name: "empty options", options: "({})", want: 60 * time.Second},
		{name: "number is milliseconds", options: "({timeout: 50})", want: 50 * time.Millisecond},
		{name: "duration string", options: "({timeout: '2s'})", want: 2 * time.Second},
		{name: "zero turns the limit off", options: "({timeout: 0})", want: 0},
		{name: "negative turns the limit off", options: "({timeout: -1})", want: -1 * time.Millisecond},
		{name: "options are not an object", options: "5", wantErr: "unexpected type for options"},
		{name: "boolean", options: "({timeout: true})", wantErr: "unexpected type for 'timeout'"},
		{name: "invalid duration", options: "({timeout: 'abc'})", wantErr: "expected duration for timeout"},
	}

	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			vm := goja.New()
			opts, err := vm.RunString(tc.options)
			r.NoError(t, err)

			got, err := mod.SendTimeout(opts)

			if tc.wantErr != "" {
				r.ErrorContains(t, err, tc.wantErr)
				return
			}
			r.NoError(t, err)
			r.Equal(t, tc.want, got)
		})
	}
}

func TestMailModule_Send_InvalidTimeoutDoesNotConnect(t *testing.T) {
	logrus.SetOutput(io.Discard)

	accepted := make(chan struct{}, 1)
	addr := startFakeServer(t, func(net.Conn) { accepted <- struct{}{} })

	err := runSend(t, "smtp", addr, ", undefined, {timeout: true}")

	r.ErrorContains(t, err, "unexpected type for 'timeout'")
	select {
	case <-accepted:
		t.Fatal("send() connected although the timeout option is invalid")
	case <-time.After(100 * time.Millisecond):
	}
}

// A server that accepts the connection but never answers must not block send() (and with it the
// event loop of the script) forever. For smtps the TLS handshake is the part that never finishes.
func TestMailModule_Send_SilentServerTimesOut(t *testing.T) {
	logrus.SetOutput(io.Discard)

	for _, scheme := range []string{"smtp", "smtps"} {
		t.Run(scheme, func(t *testing.T) {
			addr := startFakeServer(t, func(net.Conn) {})

			err := runSend(t, scheme, addr, ", undefined, {timeout: '100ms'}")

			r.Error(t, err)
			r.Contains(t, err.Error(), "send to "+addr+" timed out")
		})
	}
}

func TestMailModule_Send_ServerStopsAnsweringMidConversation(t *testing.T) {
	logrus.SetOutput(io.Discard)

	// answers EHLO and then ignores MAIL FROM
	closed := make(chan error, 1)
	addr := startFakeServer(t, func(conn net.Conn) {
		closed <- serveSMTP(conn, func(line string) string {
			if strings.HasPrefix(line, "EHLO") {
				return "250 localhost\r\n"
			}
			return ""
		})
	})

	err := runSend(t, "smtp", addr, ", undefined, {timeout: '100ms'}")

	r.Error(t, err)
	r.Contains(t, err.Error(), "timed out")
	select {
	case err := <-closed:
		r.Equal(t, io.EOF, err, "connection must be closed after the timeout")
	case <-time.After(2 * time.Second):
		t.Fatal("connection was not closed after send() timed out")
	}
}

// Once the server accepted the mail (250 after the DATA terminator) the mail is delivered. What
// the server does on QUIT must not turn send() into a failure.
func TestMailModule_Send_QuitFailsAfterDelivery(t *testing.T) {
	logrus.SetOutput(io.Discard)

	tests := []struct {
		name string
		quit func(conn net.Conn) string
	}{
		{name: "no answer", quit: func(net.Conn) string { return "" }},
		{name: "421", quit: func(net.Conn) string { return "421 service not available\r\n" }},
		{name: "connection closed", quit: func(conn net.Conn) string { _ = conn.Close(); return "" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr := startFakeServer(t, func(conn net.Conn) {
				inData := false
				_ = serveSMTP(conn, func(line string) string {
					switch {
					case inData:
						if line == ".\r\n" {
							inData = false
							return "250 queued\r\n"
						}
						return ""
					case strings.HasPrefix(line, "EHLO"):
						return "250 localhost\r\n"
					case strings.HasPrefix(line, "DATA"):
						inData = true
						return "354 go ahead\r\n"
					case strings.HasPrefix(line, "QUIT"):
						return tc.quit(conn)
					default:
						return "250 ok\r\n"
					}
				})
			})

			err := runSend(t, "smtp", addr, ", undefined, {timeout: '300ms'}")

			r.NoError(t, err)
		})
	}
}

// send() must write an origination date (RFC 5322 3.6.1): the date of the script if given, else now.
func TestMailModule_Send_DateHeader(t *testing.T) {
	logrus.SetOutput(io.Discard)

	t.Run("defaults to now", func(t *testing.T) {
		header := sendAndReadHeader(t, "")

		date := header.Get("Date")
		r.NotEmpty(t, date, "Date header is missing")
		parsed, err := netmail.ParseDate(date)
		r.NoError(t, err)
		r.WithinDuration(t, time.Now(), parsed, time.Minute)
	})
	t.Run("time of the script", func(t *testing.T) {
		header := sendAndReadHeader(t, ", time: new Date('2020-01-02T03:04:05Z')")

		date := header.Get("Date")
		r.NotEmpty(t, date, "Date header is missing")
		parsed, err := netmail.ParseDate(date)
		r.NoError(t, err)
		r.True(t, time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC).Equal(parsed), "got %v", date)
	})
}

// sendAndReadHeader sends a mail with send() to a fake server and returns the header of the
// received DATA. extraFields is JavaScript source added to the mail object.
func sendAndReadHeader(t *testing.T, extraFields string) netmail.Header {
	t.Helper()

	var mu sync.Mutex
	var data strings.Builder
	addr := startFakeServer(t, func(conn net.Conn) {
		inData := false
		_ = serveSMTP(conn, func(line string) string {
			switch {
			case inData:
				if line == ".\r\n" {
					inData = false
					return "250 queued\r\n"
				}
				mu.Lock()
				data.WriteString(line)
				mu.Unlock()
				return ""
			case strings.HasPrefix(line, "EHLO"):
				return "250 localhost\r\n"
			case strings.HasPrefix(line, "DATA"):
				inData = true
				return "354 go ahead\r\n"
			default:
				return "250 ok\r\n"
			}
		})
	})

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	js.EnableInternal(vm, &enginetest.Host{}, &eventloop.EventLoop{}, &dynamic.Config{})
	req, err := require.NewRegistry(nil)
	r.NoError(t, err)
	req.Enable(vm)
	req.RegisterNativeModule("mokapi/smtp", mod.Require)

	_, err = vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('smtp://%v', {from: 'alice@mokapi.io', to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello'%v})
`, addr, extraFields))
	r.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	msg, err := netmail.ReadMessage(strings.NewReader(data.String()))
	r.NoError(t, err)
	return msg.Header
}

// startFakeServer accepts one connection and hands it to serve. The connection stays open after
// serve returns, so a server can stay silent. Connection and listener are closed when the test
// is over; this also ends a client that is still blocked.
func startFakeServer(t *testing.T, serve func(conn net.Conn)) (addr string) {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	r.NoError(t, err)

	var mu sync.Mutex
	var conn net.Conn
	served := make(chan struct{})
	go func() {
		defer close(served)
		c, err := l.Accept()
		if err != nil {
			return
		}
		mu.Lock()
		conn = c
		mu.Unlock()
		serve(c)
	}()
	t.Cleanup(func() {
		_ = l.Close()
		mu.Lock()
		if conn != nil {
			_ = conn.Close()
		}
		mu.Unlock()
		<-served
	})
	return l.Addr().String()
}

// serveSMTP greets the client and answers every command line with reply(line). An empty reply
// means the server stays silent. It returns the error that ended reading, io.EOF when the client
// hung up.
func serveSMTP(conn net.Conn, reply func(line string) string) error {
	_, _ = conn.Write([]byte("220 localhost ready\r\n"))
	rd := bufio.NewReader(conn)
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			return err
		}
		if res := reply(line); res != "" {
			_, _ = conn.Write([]byte(res))
		}
	}
}

// runSend executes send() of the mokapi/smtp module against scheme://addr in a new VM and fails
// the test if it is still blocked after 2s.
// extraArgs is JavaScript source appended after the message, e.g. ", undefined, {timeout: 50}".
func runSend(t *testing.T, scheme, addr, extraArgs string) error {
	t.Helper()

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	js.EnableInternal(vm, &enginetest.Host{}, &eventloop.EventLoop{}, &dynamic.Config{})
	req, err := require.NewRegistry(nil)
	r.NoError(t, err)
	req.Enable(vm)
	req.RegisterNativeModule("mokapi/smtp", mod.Require)

	script := fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('%v://%v', {from: 'alice@mokapi.io', to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello'}%v)
`, scheme, addr, extraArgs)
	done := make(chan error, 1)
	go func() {
		_, err := vm.RunString(script)
		done <- err
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("send() is still blocked after 2s")
		return nil
	}
}
