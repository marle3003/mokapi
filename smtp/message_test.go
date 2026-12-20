package smtp_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mokapi/smtp"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDecodeHeaderValue(t *testing.T) {
	testcases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty",
			in:   "",
			want: "",
		},
		{
			name: "utf-8",
			in:   "=?UTF-8?Q?=C2=A1Buenos_d=C3=ADas!?=",
			want: "¡Buenos días!",
		},
		{
			name: "base64",
			in:   "=?UTF-8?B?bW9rYXBp?=",
			want: "mokapi",
		},
	}

	t.Parallel()
	for _, tc := range testcases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			act, err := smtp.DecodeHeaderValue(tc.in)
			require.NoError(t, err)
			require.Equal(t, tc.want, act)
		})
	}
}

func TestMessage_UpdateSize(t *testing.T) {
	msg := &smtp.Message{
		MessageId: "id@mokapi.io",
		Date:      time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
		Subject:   "hi",
		From:      []smtp.Address{{Address: "a@foo.bar"}},
		To:        []smtp.Address{{Name: "Bob", Address: "b@foo.bar"}},
		Body:      "hello",
	}

	msg.UpdateSize()
	withoutAttachment := msg.Size
	require.Greater(t, withoutAttachment, len("hello"))

	msg.Attachments = []smtp.Attachment{{Data: []byte("12345678")}}
	msg.UpdateSize()
	require.Equal(t, withoutAttachment+8, msg.Size)
}

func TestEnvelopeSender(t *testing.T) {
	testcases := []struct {
		name   string
		sender string
		from   []string
		want   string
		err    string
	}{
		{name: "sender wins", sender: "s@foo.bar", from: []string{"a@foo.bar", "b@foo.bar"}, want: "s@foo.bar"},
		{name: "single from", from: []string{"a@foo.bar"}, want: "a@foo.bar"},
		{name: "nothing", err: "a sender or from address must be specified"},
		{name: "several from", from: []string{"a@foo.bar", "b@foo.bar"}, err: "sender required if using multiple from addresses"},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := smtp.EnvelopeSender(tc.sender, tc.from)
			if tc.err != "" {
				require.EqualError(t, err, tc.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestMessage_EnvelopeSender(t *testing.T) {
	msg := &smtp.Message{From: []smtp.Address{{Address: "a@foo.bar"}, {Address: "b@foo.bar"}}}
	_, err := msg.EnvelopeSender()
	require.EqualError(t, err, "sender required if using multiple from addresses")

	msg.Sender = &smtp.Address{Address: "b@foo.bar"}
	got, err := msg.EnvelopeSender()
	require.NoError(t, err)
	require.Equal(t, "b@foo.bar", got)
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func TestMessage_WriteTo(t *testing.T) {
	msg := &smtp.Message{
		Sender:  &smtp.Address{Address: "alice@foo.bar"},
		From:    []smtp.Address{{Name: "Alice", Address: "alice@foo.bar"}},
		To:      []smtp.Address{{Address: "bob@foo.bar"}},
		Cc:      []smtp.Address{{Address: "carol@foo.bar"}},
		Bcc:     []smtp.Address{{Address: "dave@foo.bar"}},
		ReplyTo: []smtp.Address{{Address: "reply@foo.bar"}},
		Subject: "Hello",
		Body:    "Hello Bob",
	}

	var buf bytes.Buffer
	require.NoError(t, msg.WriteTo(nopWriteCloser{&buf}))

	written, err := mail.ReadMessage(&buf)
	require.NoError(t, err)

	// each address list must be written under its own header, once
	require.Equal(t, []string{"Alice <alice@foo.bar>"}, written.Header["From"])
	require.Equal(t, []string{"<bob@foo.bar>"}, written.Header["To"])
	require.Equal(t, []string{"<carol@foo.bar>"}, written.Header["Cc"])
	require.Equal(t, []string{"<dave@foo.bar>"}, written.Header["Bcc"])
	require.Equal(t, []string{"<reply@foo.bar>"}, written.Header["Reply-To"])
	require.Equal(t, []string{"Hello"}, written.Header["Subject"])
}

func TestMessage_WriteTo_WithoutSenderAndEmptyLists(t *testing.T) {
	msg := &smtp.Message{
		From:    []smtp.Address{{Address: "alice@foo.bar"}},
		To:      []smtp.Address{{Address: "bob@foo.bar"}},
		Subject: "Hello",
	}

	var buf bytes.Buffer
	require.NoError(t, msg.WriteTo(nopWriteCloser{&buf}))

	written, err := mail.ReadMessage(&buf)
	require.NoError(t, err)

	require.Equal(t, []string{"<alice@foo.bar>"}, written.Header["From"])
	require.Equal(t, []string{"<bob@foo.bar>"}, written.Header["To"])
	for _, name := range []string{"Sender", "Cc", "Bcc", "Reply-To"} {
		require.NotContains(t, written.Header, name)
	}
}

func TestMessage_WriteTo_Date(t *testing.T) {
	date := time.Date(2020, 1, 2, 3, 4, 5, 0, time.FixedZone("", 2*3600))
	msg := &smtp.Message{
		From:    []smtp.Address{{Address: "alice@foo.bar"}},
		To:      []smtp.Address{{Address: "bob@foo.bar"}},
		Date:    date,
		Subject: "Hello",
	}

	var buf bytes.Buffer
	require.NoError(t, msg.WriteTo(nopWriteCloser{&buf}))

	written, err := mail.ReadMessage(&buf)
	require.NoError(t, err)

	// RFC 5322 3.6.1: a message has an origination date, written in the date's own offset
	require.Equal(t, "Thu, 02 Jan 2020 03:04:05 +0200", written.Header.Get("Date"))
}

func TestMessage_WriteTo_DateDefaultsToNow(t *testing.T) {
	msg := &smtp.Message{
		From:    []smtp.Address{{Address: "alice@foo.bar"}},
		To:      []smtp.Address{{Address: "bob@foo.bar"}},
		Subject: "Hello",
	}

	var buf bytes.Buffer
	require.NoError(t, msg.WriteTo(nopWriteCloser{&buf}))

	written, err := mail.ReadMessage(&buf)
	require.NoError(t, err)

	got, err := written.Header.Date()
	require.NoError(t, err)
	require.WithinDuration(t, time.Now(), got, time.Minute)
}

func TestMessage_WriteTo_Attachments(t *testing.T) {
	attachments := []smtp.Attachment{
		{Name: "a.txt", ContentType: "text/plain", Data: []byte("first attachment")},
		{Name: "b.txt", ContentType: "text/plain", Data: []byte("second attachment")},
	}

	for _, count := range []int{1, 2} {
		count := count
		t.Run(fmt.Sprintf("%d attachment(s)", count), func(t *testing.T) {
			msg := &smtp.Message{
				From:        []smtp.Address{{Address: "alice@foo.bar"}},
				To:          []smtp.Address{{Address: "bob@foo.bar"}},
				Subject:     "Hello",
				Body:        "Hello Bob",
				Attachments: attachments[:count],
			}

			var buf bytes.Buffer
			require.NoError(t, msg.WriteTo(nopWriteCloser{&buf}))

			// like the server, read the message with normalized line endings: the body part is
			// written with bare LF, which mime/multipart rejects after a CRLF boundary line
			normalized := strings.ReplaceAll(buf.String(), "\r\n", "\n")
			written, err := mail.ReadMessage(strings.NewReader(normalized))
			require.NoError(t, err)

			// a message is a single multipart document with one Content-Type
			require.Len(t, written.Header["Content-Type"], 1)
			mediaType, params, err := mime.ParseMediaType(written.Header.Get("Content-Type"))
			require.NoError(t, err)
			require.Equal(t, "multipart/mixed", mediaType)

			r := multipart.NewReader(written.Body, params["boundary"])

			part, err := r.NextPart()
			require.NoError(t, err)
			body, err := io.ReadAll(part)
			require.NoError(t, err)
			require.Equal(t, "Hello Bob", strings.TrimSpace(string(body)))

			for _, a := range attachments[:count] {
				part, err = r.NextPart()
				require.NoError(t, err)
				require.Equal(t, "attachment", part.Header.Get("Content-Disposition"))
				data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, part))
				require.NoError(t, err)
				require.Equal(t, a.Data, data)
			}

			_, err = r.NextPart()
			require.Equal(t, io.EOF, err)

			// a parser stops at the closing boundary, so check separately that nothing
			// (e.g. a second multipart document) follows it
			require.Equal(t, 1, strings.Count(normalized, "Content-Type: multipart/mixed"))
			require.Equal(t, 1, strings.Count(normalized, "--"+params["boundary"]+"--"))
		})
	}
}
