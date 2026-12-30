package mail_test

import (
	"mokapi/imap"
	"mokapi/providers/mail"
	"mokapi/smtp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The day is the calendar day as written, also at the end of a month and a year, in a leap
// year and when the clocks change.
func TestImapSearch_SentOn_CalendarEdges(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	minus5 := time.FixedZone("-0500", -5*60*60)

	mailSentAt := func(ts time.Time) *mail.Mail {
		return &mail.Mail{Message: &smtp.Message{Date: ts}}
	}
	mails := func() []*mail.Mail {
		return []*mail.Mail{
			mailSentAt(day(2025, time.July, 31, 23, 59, utc)),
			mailSentAt(day(2025, time.August, 1, 0, 0, utc)),
			mailSentAt(day(2024, time.February, 29, 23, 59, utc)),
			mailSentAt(day(2024, time.December, 31, 23, 59, utc)),
			mailSentAt(day(2025, time.March, 30, 23, 30, berlin)),   // the day the clocks go forward
			mailSentAt(day(2025, time.October, 26, 23, 30, berlin)), // the day the clocks go back
			mailSentAt(day(2025, time.July, 26, 23, 30, minus5)),    // 27 July in UTC
		}
	}
	testcases := []struct {
		criteria string
		expected []uint32
	}{
		{criteria: "SENTON 31-Jul-2025", expected: []uint32{1}},
		{criteria: "SENTON 1-Aug-2025", expected: []uint32{2}},
		{criteria: "SENTON 29-Feb-2024", expected: []uint32{3}},
		{criteria: "SENTON 31-Dec-2024", expected: []uint32{4}},
		{criteria: "SENTON 30-Mar-2025", expected: []uint32{5}},
		{criteria: "SENTON 26-Oct-2025", expected: []uint32{6}},
		{criteria: "SENTON 26-Jul-2025", expected: []uint32{7}},
		{criteria: "SENTON 27-Jul-2025", expected: nil},
		{criteria: "SENTBEFORE 1-Aug-2025 SENTSINCE 31-Jul-2025", expected: []uint32{1}},
	}
	for _, tc := range testcases {
		t.Run(tc.criteria, func(t *testing.T) {
			nums, _ := searchOverImap(t, mails(), "SEARCH "+tc.criteria)
			require.Equal(t, tc.expected, nums)
		})
	}
}

// CHARSET UTF-8 with a string that is not ASCII goes through the parser and the matching.
func TestImapSearch_CharsetUtf8_NonAsciiSubject(t *testing.T) {
	mails := func() []*mail.Mail {
		return []*mail.Mail{
			{Message: &smtp.Message{Subject: "Grüße aus Zürich", Body: "Es ist schön hier"}},
			{Message: &smtp.Message{Subject: "Hello"}},
		}
	}
	testcases := []struct {
		request  string
		expected []uint32
	}{
		{request: `SEARCH CHARSET UTF-8 SUBJECT "grüße"`, expected: []uint32{1}},
		{request: `SEARCH CHARSET UTF-8 SUBJECT "GRÜSSE"`, expected: nil},
		{request: `SEARCH CHARSET UTF-8 SUBJECT "ZÜRICH"`, expected: []uint32{1}},
		{request: `SEARCH CHARSET UTF-8 TEXT "SCHÖN"`, expected: []uint32{1}},
		{request: `UID SEARCH CHARSET UTF-8 SUBJECT "zürich"`, expected: []uint32{1}},
	}
	for _, tc := range testcases {
		t.Run(tc.request, func(t *testing.T) {
			nums, _ := searchOverImap(t, mails(), tc.request)
			require.Equal(t, tc.expected, nums)
		})
	}
}

func TestImapSearch_Text_FindsHeaderNamesAndFields(t *testing.T) {
	mails := func() []*mail.Mail {
		return []*mail.Mail{
			{Message: &smtp.Message{Headers: map[string]string{"X-Tag": "a"}}},
			{Message: &smtp.Message{From: []smtp.Address{{Address: "carol@mokapi.io"}}}},
			{Message: &smtp.Message{}},
		}
	}
	testcases := []struct {
		criteria string
		expected []uint32
	}{
		{criteria: "TEXT x-tag", expected: []uint32{1}},
		{criteria: "TEXT CAROL", expected: []uint32{2}},
		{criteria: "TEXT from", expected: []uint32{2}},
		{criteria: "TEXT carol TEXT mokapi", expected: []uint32{2}},
		{criteria: "TEXT carol TEXT x-tag", expected: nil},
	}
	for _, tc := range testcases {
		t.Run(tc.criteria, func(t *testing.T) {
			nums, _ := searchOverImap(t, mails(), "SEARCH "+tc.criteria)
			require.Equal(t, tc.expected, nums)
		})
	}
}

func TestImapSearch_Keyword_KeepsNameAndSystemFlags(t *testing.T) {
	mails := func() []*mail.Mail {
		return []*mail.Mail{
			{Flags: []imap.Flag{"Foo"}},
			{Flags: []imap.Flag{imap.FlagSeen}},
		}
	}
	testcases := []struct {
		criteria string
		expected []uint32
	}{
		{criteria: "KEYWORD Foo", expected: []uint32{1}},
		{criteria: "KEYWORD foo", expected: nil},
		{criteria: `KEYWORD \seen`, expected: []uint32{2}},
		{criteria: `UNKEYWORD \Seen`, expected: []uint32{1}},
	}
	for _, tc := range testcases {
		t.Run(tc.criteria, func(t *testing.T) {
			nums, _ := searchOverImap(t, mails(), "SEARCH "+tc.criteria)
			require.Equal(t, tc.expected, nums)
		})
	}
}

// STORE keeps the name of a keyword as written, KEYWORD has to find it under this name.
func TestImapSearch_Keyword_SetByStore(t *testing.T) {
	mails := func() []*mail.Mail { return []*mail.Mail{{}, {}} }

	nums, _ := searchOverImap(t, mails(), "STORE 1 +FLAGS (foo)", "SEARCH KEYWORD foo")
	require.Equal(t, []uint32{1}, nums)

	nums, _ = searchOverImap(t, mails(), "STORE 1 +FLAGS (foo)", "SEARCH UNKEYWORD foo")
	require.Equal(t, []uint32{2}, nums)
}

// The offset of the Date header survives the SMTP parser, so the day is the one the sender wrote.
func TestImapHandler_Search_SentDateOfReceivedMail(t *testing.T) {
	deliver := func(t *testing.T, _ *mail.Handler, addr string) {
		sendOverSmtp(t, addr, []string{"From: bob@mokapi.io", "Date: Sun, 27 Jul 2025 00:30:00 +0200"}, "body")
	}
	july27 := day(2025, time.July, 27, 0, 0, utc)

	require.Equal(t, []uint32{1}, searchReceivedMail(t, deliver, &imap.SearchCriteria{SentSince: july27}))
	require.Empty(t, searchReceivedMail(t, deliver, &imap.SearchCriteria{SentBefore: july27}))
}
