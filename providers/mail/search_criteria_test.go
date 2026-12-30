package mail_test

import (
	"fmt"
	"mokapi/engine/enginetest"
	"mokapi/imap"
	"mokapi/providers/mail"
	"mokapi/runtime/events/eventstest"
	"mokapi/smtp"
	"mokapi/try"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// searchOverImap puts the mails into the INBOX of alice and sends the lines over a socket to an
// imap.Server with the mail.Handler, so the criteria go through the real parser and the real matching.
// It returns the numbers of the untagged "* SEARCH" line (nil without such a line) and all lines of the
// answer to the last request.
func searchOverImap(t *testing.T, mails []*mail.Mail, requests ...string) ([]uint32, []string) {
	t.Helper()
	cfg := &mail.Config{
		Mailboxes: map[string]*mail.MailboxConfig{"alice@mokapi.io": {Username: "alice", Password: "foo"}},
	}
	s := mail.NewStore(cfg)
	h := mail.NewHandler(cfg, s, enginetest.NewEngine(), &eventstest.Handler{})
	mb, _ := s.Mailbox("alice@mokapi.io")
	mb.EnsureInbox()
	inbox := mb.Folders["INBOX"]
	for i, m := range mails {
		if m.Message == nil {
			m.Message = &smtp.Message{}
		}
		m.UId = uint32(i + 1)
		inbox.Messages = append(inbox.Messages, m)
	}

	p := try.GetFreePort()
	srv := &imap.Server{Addr: fmt.Sprintf("127.0.0.1:%d", p), Handler: h}
	go func() { _ = srv.ListenAndServe() }()
	defer srv.Close()

	c := imap.NewClient(fmt.Sprintf("127.0.0.1:%d", p))
	defer func() { _ = c.Close() }()
	_, err := c.Dial()
	require.NoError(t, err)
	require.NoError(t, c.PlainAuth("", "alice", "foo"))
	_, err = c.Send("SELECT INBOX")
	require.NoError(t, err)

	var lines []string
	for _, request := range requests {
		lines, err = c.Send(request)
		require.NoError(t, err)
		require.Contains(t, lines[len(lines)-1], "OK", "lines: %v", lines)
	}

	var nums []uint32
	for _, line := range lines {
		if rest, ok := strings.CutPrefix(line, "* SEARCH"); ok {
			for _, f := range strings.Fields(rest) {
				n, err := strconv.ParseUint(f, 10, 32)
				require.NoError(t, err)
				nums = append(nums, uint32(n))
			}
		}
	}
	return nums, lines
}

var (
	utc   = time.UTC
	plus2 = time.FixedZone("+0200", 2*60*60)
)

func day(y int, m time.Month, d, h, min int, loc *time.Location) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, loc)
}

// dateMails are five mails around 27 July 2025. The mails 2 and 5 are the edge cases of the RFC:
// 2 is at midnight, 5 is written as 00:30 +0200, which is the 27th for the sender but still the 26th in UTC.
// Received and sent date are the same, the other date is far away, so BEFORE and SENTBEFORE are not mixed up.
func dateMails(sent bool) []*mail.Mail {
	times := []time.Time{
		day(2025, time.July, 26, 23, 30, utc),
		day(2025, time.July, 27, 0, 0, utc),
		day(2025, time.July, 27, 12, 0, utc),
		day(2025, time.July, 28, 0, 30, utc),
		day(2025, time.July, 27, 0, 30, plus2),
	}
	var mails []*mail.Mail
	for _, ts := range times {
		m := &mail.Mail{Received: day(2020, time.January, 1, 12, 0, utc), Message: &smtp.Message{Date: day(2020, time.January, 1, 12, 0, utc)}}
		if sent {
			m.Message.Date = ts
		} else {
			m.Received = ts
		}
		mails = append(mails, m)
	}
	return mails
}

// RFC 3501 6.4.4: the dates are compared "disregarding time and timezone", for the sent date the
// calendar day of the Date header as written. The received date is checked with the same table.
func TestImapSearch_Dates(t *testing.T) {
	testcases := []struct {
		name     string // the key without the prefix SENT
		criteria string
		expected []uint32
	}{
		{name: "BEFORE", criteria: "BEFORE 27-Jul-2025", expected: []uint32{1}},
		{name: "BEFORE a day without mails", criteria: "BEFORE 1-Jan-2000", expected: nil},
		{name: "ON", criteria: "ON 27-Jul-2025", expected: []uint32{2, 3, 5}},
		{name: "SINCE", criteria: "SINCE 27-Jul-2025", expected: []uint32{2, 3, 4, 5}},
		{name: "SINCE after all", criteria: "SINCE 1-Jan-2030", expected: nil},
		{name: "SINCE and BEFORE", criteria: "SINCE 27-Jul-2025 BEFORE 28-Jul-2025", expected: []uint32{2, 3, 5}},
		{name: "ON and BEFORE", criteria: "ON 27-Jul-2025 BEFORE 28-Jul-2025", expected: []uint32{2, 3, 5}},
		{name: "ON and flag", criteria: "ON 27-Jul-2025 UNSEEN", expected: []uint32{2, 3, 5}},
	}

	for _, sent := range []bool{false, true} {
		prefix, label := "", "received"
		if sent {
			prefix, label = "SENT", "sent"
		}
		for _, tc := range testcases {
			t.Run(label+": "+tc.name, func(t *testing.T) {
				request := "SEARCH " + prefixKeys(prefix, tc.criteria)
				nums, _ := searchOverImap(t, dateMails(sent), request)
				require.Equal(t, tc.expected, nums, request)
			})
		}
	}
}

// prefixKeys turns "SINCE x BEFORE y" into "SENTSINCE x SENTBEFORE y", only the date keys get the prefix.
func prefixKeys(prefix, criteria string) string {
	words := strings.Fields(criteria)
	for i, w := range words {
		switch w {
		case "BEFORE", "ON", "SINCE":
			words[i] = prefix + w
		}
	}
	return strings.Join(words, " ")
}

func TestImapSearch_Size(t *testing.T) {
	sizes := func() []*mail.Mail {
		return []*mail.Mail{
			{Message: &smtp.Message{Size: 50}, Received: day(2025, time.July, 27, 12, 0, utc)},
			{Message: &smtp.Message{Size: 100}, Received: day(2025, time.July, 27, 12, 0, utc)},
			{Message: &smtp.Message{Size: 150}, Received: day(2025, time.July, 27, 12, 0, utc)},
		}
	}
	testcases := []struct {
		criteria string
		expected []uint32
	}{
		{criteria: "LARGER 100", expected: []uint32{3}},
		{criteria: "LARGER 50 LARGER 100", expected: []uint32{3}},
		{criteria: "SMALLER 100", expected: []uint32{1}},
		{criteria: "SMALLER 100 SMALLER 200", expected: []uint32{1}},
		{criteria: "LARGER 50 SMALLER 150", expected: []uint32{2}},
		{criteria: "SMALLER 150 LARGER 50", expected: []uint32{2}},
		{criteria: "SMALLER 100 SINCE 1-Jan-2025", expected: []uint32{1}},
		{criteria: "SMALLER 100 LARGER 10", expected: []uint32{1}},
		{criteria: "NOT SMALLER 100", expected: []uint32{2, 3}},
	}
	for _, tc := range testcases {
		t.Run(tc.criteria, func(t *testing.T) {
			nums, _ := searchOverImap(t, sizes(), "SEARCH "+tc.criteria)
			require.Equal(t, tc.expected, nums)
		})
	}
}

func TestImapSearch_Text(t *testing.T) {
	mails := func() []*mail.Mail {
		return []*mail.Mail{
			// received over SMTP: raw headers
			{Message: &smtp.Message{Headers: map[string]string{"X-Tag": "Alpha"}, Subject: "Hello", Body: "Beta"}},
			// send() of a script: only the fields
			{Message: &smtp.Message{Subject: "Gamma", Body: "Delta"}},
		}
	}
	testcases := []struct {
		criteria string
		expected []uint32
	}{
		{criteria: "TEXT beta", expected: []uint32{1}},
		{criteria: "TEXT nothing", expected: nil},
		{criteria: "TEXT BETA", expected: []uint32{1}},
		{criteria: "TEXT alpha", expected: []uint32{1}},
		{criteria: "TEXT delta", expected: []uint32{2}},
		{criteria: "TEXT gamma", expected: []uint32{2}},
	}
	for _, tc := range testcases {
		t.Run(tc.criteria, func(t *testing.T) {
			nums, _ := searchOverImap(t, mails(), "SEARCH "+tc.criteria)
			require.Equal(t, tc.expected, nums)
		})
	}
}

func TestImapSearch_Keyword(t *testing.T) {
	mails := func() []*mail.Mail {
		return []*mail.Mail{
			{Flags: []imap.Flag{"foo"}},
			{Flags: []imap.Flag{imap.FlagSeen, "foo"}},
			{Flags: []imap.Flag{"bar"}},
			{Flags: []imap.Flag{imap.FlagSeen}},
		}
	}
	testcases := []struct {
		criteria string
		expected []uint32
	}{
		{criteria: "SEEN", expected: []uint32{2, 4}},
		{criteria: "UNSEEN", expected: []uint32{1, 3}},
		{criteria: "KEYWORD foo", expected: []uint32{1, 2}},
		{criteria: "KEYWORD foo UNSEEN", expected: []uint32{1}},
		{criteria: "UNKEYWORD foo", expected: []uint32{3, 4}},
		{criteria: "UNSEEN UNKEYWORD foo", expected: []uint32{3}},
		{criteria: "UNKEYWORD foo UNSEEN", expected: []uint32{3}},
		{criteria: "SEEN UNKEYWORD foo", expected: []uint32{4}},
		{criteria: "NOT KEYWORD foo", expected: []uint32{3, 4}},
		{criteria: "OR KEYWORD foo KEYWORD bar", expected: []uint32{1, 2, 3}},
	}
	for _, tc := range testcases {
		t.Run(tc.criteria, func(t *testing.T) {
			nums, _ := searchOverImap(t, mails(), "SEARCH "+tc.criteria)
			require.Equal(t, tc.expected, nums)
		})
	}
}

// HEADER with an empty value finds the mails that have the header, not every mail.
func TestImapSearch_Header(t *testing.T) {
	mails := func() []*mail.Mail {
		return []*mail.Mail{
			{Message: &smtp.Message{Headers: map[string]string{"X-Other": "a"}}},
			{Message: &smtp.Message{Headers: map[string]string{"X-None": "x"}}},
			{Message: &smtp.Message{Headers: map[string]string{"x-none": ""}}},
		}
	}
	testcases := []struct {
		criteria string
		expected []uint32
	}{
		{criteria: `HEADER X-None x`, expected: []uint32{2}},
		{criteria: `HEADER X-Unknown x`, expected: nil},
		{criteria: `HEADER X-Other ""`, expected: []uint32{1}},
		{criteria: `HEADER X-None ""`, expected: []uint32{2, 3}},
		{criteria: `HEADER X-Unknown ""`, expected: nil},
	}
	for _, tc := range testcases {
		t.Run(tc.criteria, func(t *testing.T) {
			nums, _ := searchOverImap(t, mails(), "SEARCH "+tc.criteria)
			require.Equal(t, tc.expected, nums)
		})
	}
}

// RFC 3501 7.2.5: the server answers every SEARCH with an untagged SEARCH, also without a hit.
func TestImapSearch_EmptyResultHasSearchLine(t *testing.T) {
	mails := func() []*mail.Mail { return []*mail.Mail{{Message: &smtp.Message{Subject: "Hello"}}} }

	_, lines := searchOverImap(t, mails(), "SEARCH SUBJECT hello")
	require.Equal(t, []string{"* SEARCH 1", "A0003 OK SEARCH completed"}, lines)

	_, lines = searchOverImap(t, mails(), "SEARCH SUBJECT nothing")
	require.Equal(t, []string{"* SEARCH", "A0003 OK SEARCH completed"}, lines)

	_, lines = searchOverImap(t, mails(), "UID SEARCH SUBJECT nothing")
	require.Equal(t, []string{"* SEARCH", "A0003 OK SEARCH completed"}, lines)
}
