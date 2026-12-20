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
				runErr = runSend(t, scheme, addr)
			})

			r.Error(t, runErr)
			r.Contains(t, runErr.Error(), "connection refused")
		})
	}
}

func TestMailModule_Send_ClosesConnectionOnError(t *testing.T) {
	logrus.SetOutput(io.Discard)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	r.NoError(t, err)
	defer l.Close()

	// minimal SMTP server that rejects MAIL FROM and then waits for the client to hang up
	closed := make(chan error, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			closed <- err
			return
		}
		defer conn.Close()
		rd := bufio.NewReader(conn)
		_, _ = conn.Write([]byte("220 localhost ready\r\n"))
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				closed <- err
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				_, _ = conn.Write([]byte("250 localhost\r\n"))
			case strings.HasPrefix(line, "MAIL"):
				_, _ = conn.Write([]byte("550 rejected\r\n"))
			}
		}
	}()

	err = runSend(t, "smtp", l.Addr().String())
	r.Error(t, err)
	r.Contains(t, err.Error(), "rejected")

	select {
	case err := <-closed:
		r.Equal(t, io.EOF, err)
	case <-time.After(5 * time.Second):
		t.Fatal("connection was not closed after send() failed")
	}
}

// runSend executes send() of the mokapi/smtp module against scheme://addr in a new VM.
func runSend(t *testing.T, scheme, addr string) error {
	t.Helper()

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	js.EnableInternal(vm, &enginetest.Host{}, &eventloop.EventLoop{}, &dynamic.Config{})
	req, err := require.NewRegistry(nil)
	r.NoError(t, err)
	req.Enable(vm)
	req.RegisterNativeModule("mokapi/smtp", mod.Require)

	_, err = vm.RunString(fmt.Sprintf(`const m = require('mokapi/smtp')
m.send('%v://%v', {from: 'alice@mokapi.io', to: ['bob@mokapi.io'], subject: 'A test mail', body: 'Hello'})
`, scheme, addr))
	return err
}
