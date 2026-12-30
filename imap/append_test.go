package imap_test

import (
	"fmt"
	"io"
	"mokapi/imap"
	"mokapi/imap/imaptest"
	"mokapi/smtp"
	"mokapi/try"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
)

func TestAppend(t *testing.T) {
	logrus.SetOutput(io.Discard)

	handler := &imaptest.Handler{
		AppendFunc: func(mailbox string, msg *smtp.Message, opt imap.AppendOptions) error {
			require.Equal(t, "1994-02-07 21:52:25 -0800 -0800", msg.Date.String())
			require.Equal(t, []smtp.Address{{Name: "Fred Foobar", Address: "foobar@Blurdybloop.COM"}}, msg.From)
			require.Equal(t, "afternoon meeting", msg.Subject)
			require.Equal(t, []smtp.Address{{Address: "mooch@owatagu.siam.edu"}}, msg.To)
			require.Equal(t, "<B27397-0100000@Blurdybloop.COM>", msg.MessageId)
			require.Equal(t, "TEXT/PLAIN; CHARSET=US-ASCII", msg.ContentType)
			require.Equal(t, "Hello Joe, do you think we can meet at 3:30 tomorrow?", msg.Body)
			return nil
		},
	}

	p := try.GetFreePort()
	s := &imap.Server{
		Addr:    fmt.Sprintf(":%v", p),
		Handler: handler,
	}
	defer s.Close()
	go func() {
		err := s.ListenAndServe()
		require.ErrorIs(t, err, imap.ErrServerClosed)
	}()

	c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
	defer func() { _ = c.Close() }()

	_, err := c.Dial()
	require.NoError(t, err)

	err = c.PlainAuth("", "", "")
	require.NoError(t, err)

	res, err := c.SendRaw("A003 APPEND Sent {310}")
	require.NoError(t, err)
	require.Equal(t, "+ Ready for literal data", res)

	request := []string{
		"Date: Mon, 7 Feb 1994 21:52:25 -0800 (PST)",
		"From: Fred Foobar <foobar@Blurdybloop.COM>",
		"Subject: afternoon meeting",
		"To: mooch@owatagu.siam.edu",
		"Message-Id: <B27397-0100000@Blurdybloop.COM>",
		"MIME-Version: 1.0",
		"Content-Type: TEXT/PLAIN; CHARSET=US-ASCII",
		"",
		"Hello Joe, do you think we can meet at 3:30 tomorrow?",
		"",
	}

	res2, err := c.SendRawLines(request)
	require.NoError(t, err)
	require.Equal(t, "A003 OK APPEND completed", res2)

}

func TestAppend_Flags(t *testing.T) {

	handler := &imaptest.Handler{
		AppendFunc: func(mailbox string, msg *smtp.Message, opt imap.AppendOptions) error {
			require.Equal(t, []imap.Flag{imap.FlagSeen}, opt.Flags)
			require.Greater(t, opt.Date, time.Time{})
			return nil
		},
	}

	p := try.GetFreePort()
	s := &imap.Server{
		Addr:    fmt.Sprintf(":%v", p),
		Handler: handler,
	}
	defer s.Close()
	go func() {
		err := s.ListenAndServe()
		require.ErrorIs(t, err, imap.ErrServerClosed)
	}()

	c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
	defer func() { _ = c.Close() }()

	_, err := c.Dial()
	require.NoError(t, err)

	err = c.PlainAuth("", "", "")
	require.NoError(t, err)

	res, err := c.SendRaw("A003 APPEND Sent (\\Seen) {310}")
	require.NoError(t, err)
	require.Equal(t, "+ Ready for literal data", res)

	request := []string{
		"Date: Mon, 7 Feb 1994 21:52:25 -0800 (PST)",
		"From: Fred Foobar <foobar@Blurdybloop.COM>",
		"Subject: afternoon meeting",
		"To: mooch@owatagu.siam.edu",
		"Message-Id: <B27397-0100000@Blurdybloop.COM>",
		"MIME-Version: 1.0",
		"Content-Type: TEXT/PLAIN; CHARSET=US-ASCII",
		"",
		"Hello Joe, do you think we can meet at 3:30 tomorrow?",
		"",
	}

	res2, err := c.SendRawLines(request)
	require.NoError(t, err)
	require.Equal(t, "A003 OK APPEND completed", res2)

}

func TestAppend_Flags_And_Time(t *testing.T) {

	handler := &imaptest.Handler{
		AppendFunc: func(mailbox string, msg *smtp.Message, opt imap.AppendOptions) error {
			require.Equal(t, []imap.Flag{imap.FlagSeen}, opt.Flags)
			require.Equal(t, "2026-04-26T14:20:31+02:00", opt.Date.Format(time.RFC3339))
			return nil
		},
	}

	p := try.GetFreePort()
	s := &imap.Server{
		Addr:    fmt.Sprintf(":%v", p),
		Handler: handler,
	}
	defer s.Close()
	go func() {
		err := s.ListenAndServe()
		require.ErrorIs(t, err, imap.ErrServerClosed)
	}()

	c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
	defer func() { _ = c.Close() }()

	_, err := c.Dial()
	require.NoError(t, err)

	err = c.PlainAuth("", "", "")
	require.NoError(t, err)

	res, err := c.SendRaw("A003 APPEND Sent (\\Seen) \"26-Apr-2026 14:20:31 +0200\" {310}")
	require.NoError(t, err)
	require.Equal(t, "+ Ready for literal data", res)

	request := []string{
		"Date: Mon, 7 Feb 1994 21:52:25 -0800 (PST)",
		"From: Fred Foobar <foobar@Blurdybloop.COM>",
		"Subject: afternoon meeting",
		"To: mooch@owatagu.siam.edu",
		"Message-Id: <B27397-0100000@Blurdybloop.COM>",
		"MIME-Version: 1.0",
		"Content-Type: TEXT/PLAIN; CHARSET=US-ASCII",
		"",
		"Hello Joe, do you think we can meet at 3:30 tomorrow?",
		"",
	}

	res2, err := c.SendRawLines(request)
	require.NoError(t, err)
	require.Equal(t, "A003 OK APPEND completed", res2)

}

// A client that follows the RFC ends the APPEND with a line end after the literal.
// It arrives as an empty line and must not end the connection.
func TestAppend_LineEndAfterLiteral_KeepsConnection(t *testing.T) {
	logrus.SetOutput(io.Discard)

	var stored []*smtp.Message
	p := try.GetFreePort()
	s := &imap.Server{
		Addr: fmt.Sprintf(":%v", p),
		Handler: &imaptest.Handler{AppendFunc: func(_ string, msg *smtp.Message, _ imap.AppendOptions) error {
			stored = append(stored, msg)
			return nil
		}},
	}
	defer s.Close()
	go func() { _ = s.ListenAndServe() }()

	c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
	defer func() { _ = c.Close() }()
	_, err := c.Dial()
	require.NoError(t, err)
	require.NoError(t, c.PlainAuth("", "", ""))

	msg := "Subject: hi\r\n\r\nhello"
	res, err := c.SendRaw(fmt.Sprintf("A003 APPEND Sent {%d}", len(msg)))
	require.NoError(t, err)
	require.Equal(t, "+ Ready for literal data", res)

	// the line end of the message is the one PrintfLine adds
	res, err = c.SendRawLines([]string{msg})
	require.NoError(t, err)
	require.Equal(t, "A003 OK APPEND completed", res)

	res, err = c.SendRaw("A004 NOOP")
	require.NoError(t, err)
	require.Equal(t, "A004 OK", strings.TrimSpace(res))

	require.Len(t, stored, 1)
	require.Equal(t, "hi", stored[0].Subject)
	require.NotEmpty(t, stored[0].MessageId, "a mail without Message-ID gets one, as over SMTP")

	msg = "this is not a header\r\n\r\nhello"
	_, err = c.SendRaw(fmt.Sprintf("A005 APPEND Sent {%d}", len(msg)))
	require.NoError(t, err)
	res, err = c.SendRawLines([]string{msg})
	require.NoError(t, err)
	require.Contains(t, res, "A005 BAD")
	require.Len(t, stored, 1, "a mail that can't be read is not stored")

	res, err = c.SendRaw("A006 NOOP")
	require.NoError(t, err)
	require.Equal(t, "A006 OK", strings.TrimSpace(res))
}
