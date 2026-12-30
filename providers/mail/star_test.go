package mail_test

import (
	"context"
	"mokapi/engine/enginetest"
	"mokapi/imap"
	"mokapi/imap/imaptest"
	"mokapi/providers/mail"
	"mokapi/runtime/events/eventstest"
	"mokapi/smtp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// starTestInbox selects the INBOX of alice with one mail per UID (message numbers 1, 2, ...)
// and an empty folder "dest".
func starTestInbox(t *testing.T, uids ...uint32) (h *mail.Handler, ctx context.Context, inbox, dest *mail.Folder) {
	t.Helper()
	cfg := &mail.Config{
		Mailboxes: map[string]*mail.MailboxConfig{"alice@mokapi.io": {Username: "alice", Password: "foo"}},
	}
	s := mail.NewStore(cfg)
	h = mail.NewHandler(cfg, s, enginetest.NewEngine(), &eventstest.Handler{})
	ctx = imap.NewClientContext(context.Background(), "127.0.0.1:84793")
	_ = h.Login("alice", "foo", ctx)
	_, err := h.Select("Inbox", false, ctx)
	require.NoError(t, err)

	mb, _ := s.Mailbox("alice@mokapi.io")
	inbox = mb.Folders["INBOX"]
	for _, uid := range uids {
		inbox.Messages = append(inbox.Messages, &mail.Mail{UId: uid, Message: &smtp.Message{}})
	}
	dest = &mail.Folder{Name: "dest"}
	mb.AddFolder(dest)
	return
}

func rangeTo(start, end imap.SeqNum) *imap.IdSet {
	return &imap.IdSet{Ids: []imap.Set{&imap.Range{Start: start, End: end}}}
}

var (
	star = imap.SeqNum{Star: true}
	one  = imap.SeqNum{Value: 1}
)

func uidsOf(f *mail.Folder) []uint32 {
	var uids []uint32
	for _, m := range f.Messages {
		uids = append(uids, m.UId)
	}
	return uids
}

func TestImapHandler_Star_Store(t *testing.T) {
	h, ctx, inbox, _ := starTestInbox(t, 10, 20, 30)

	set := rangeTo(star, star)
	err := h.Store(&imap.StoreRequest{Sequence: *set, Action: "add", Flags: []imap.Flag{imap.FlagSeen}, Silent: true}, &imaptest.FetchRecorder{}, ctx)
	require.NoError(t, err)
	require.False(t, inbox.Messages[1].HasFlag(imap.FlagSeen))
	require.True(t, inbox.Messages[2].HasFlag(imap.FlagSeen))

	set = rangeTo(star, star)
	set.IsUid = true
	r := &imaptest.FetchRecorder{}
	err = h.Store(&imap.StoreRequest{Sequence: *set, Action: "add", Flags: []imap.Flag{imap.FlagFlagged}}, r, ctx)
	require.NoError(t, err)
	require.Len(t, r.Messages, 1)
	require.Equal(t, uint32(30), r.Messages[0].Uid)
}

func TestImapHandler_Star_Copy(t *testing.T) {
	testcases := []struct {
		name     string
		set      *imap.IdSet
		isUid    bool
		expected []uint32
	}{
		{name: "*", set: rangeTo(star, star), expected: []uint32{3}},
		{name: "1:*", set: rangeTo(one, star), expected: []uint32{1, 2, 3}},
		{name: "UID *", set: rangeTo(star, star), isUid: true, expected: []uint32{30}},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h, ctx, inbox, dest := starTestInbox(t, 10, 20, 30)
			tc.set.IsUid = tc.isUid

			r := &imaptest.CopyRecorder{}
			require.NoError(t, h.Copy(tc.set, "dest", r, ctx))

			require.Len(t, dest.Messages, len(tc.expected))
			require.Len(t, inbox.Messages, 3)
			nums, ok := r.Copy.DestUIDs.Nums()
			require.True(t, ok)
			require.Equal(t, tc.expected, nums)
		})
	}
}

// MOVE changes the folder while it runs, "*" must still be the last mail of the beginning.
func TestImapHandler_Star_Move(t *testing.T) {
	testcases := []struct {
		name          string
		set           *imap.IdSet
		isUid         bool
		remainingUids []uint32
		expunged      []uint32 // message numbers, shifted by the mails moved before
	}{
		{name: "*", set: rangeTo(star, star), remainingUids: []uint32{10, 20}, expunged: []uint32{3}},
		{name: "1:*", set: rangeTo(one, star), remainingUids: nil, expunged: []uint32{1, 1, 1}},
		{name: "UID *", set: rangeTo(star, star), isUid: true, remainingUids: []uint32{10, 20}, expunged: []uint32{3}},
		{name: "UID 1:*", set: rangeTo(one, star), isUid: true, remainingUids: nil, expunged: []uint32{1, 1, 1}},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h, ctx, inbox, dest := starTestInbox(t, 10, 20, 30)
			tc.set.IsUid = tc.isUid

			r := &imaptest.MoveRecorder{}
			require.NoError(t, h.Move(tc.set, "dest", r, ctx))

			require.Equal(t, tc.remainingUids, uidsOf(inbox))
			require.Len(t, dest.Messages, len(tc.expunged))
			require.Equal(t, tc.expunged, r.Ids)
		})
	}
}

func TestImapHandler_Star_UidExpunge(t *testing.T) {
	h, ctx, inbox, _ := starTestInbox(t, 10, 20, 30)
	for _, m := range inbox.Messages {
		m.Flags = append(m.Flags, imap.FlagDeleted)
	}

	set := rangeTo(star, star)
	set.IsUid = true
	r := &imaptest.ExpungeRecorder{}
	require.NoError(t, h.Expunge(set, r, ctx))

	require.Equal(t, []uint32{3}, r.Ids)
	require.Equal(t, []uint32{10, 20}, uidsOf(inbox))
}

// RFC 3501 7.4.1: every EXPUNGE response shifts the numbers of the mails after it
func TestImapHandler_Expunge_NumbersShift(t *testing.T) {
	h, ctx, inbox, _ := starTestInbox(t, 10, 20, 30)
	inbox.Messages[1].Flags = []imap.Flag{imap.FlagDeleted}
	inbox.Messages[2].Flags = []imap.Flag{imap.FlagDeleted}

	r := &imaptest.ExpungeRecorder{}
	require.NoError(t, h.Expunge(nil, r, ctx))

	require.Equal(t, []uint32{2, 2}, r.Ids)
}

func TestImapHandler_Star_EmptyFolder(t *testing.T) {
	h, ctx, _, _ := starTestInbox(t)

	r := &imaptest.FetchRecorder{}
	require.NoError(t, h.Fetch(&imap.FetchRequest{Sequence: *rangeTo(star, star), Options: imap.FetchOptions{UID: true}}, r, ctx))
	require.Empty(t, r.Messages)

	res, err := h.Search(&imap.SearchRequest{Criteria: &imap.SearchCriteria{Seq: rangeTo(star, star)}}, ctx)
	require.NoError(t, err)
	nums, _ := res.All.Nums()
	require.Empty(t, nums)
}

func TestImapHandler_Star_Search(t *testing.T) {
	h, ctx, _, _ := starTestInbox(t, 10, 20, 30)

	res, err := h.Search(&imap.SearchRequest{Criteria: &imap.SearchCriteria{Seq: rangeTo(star, star)}}, ctx)
	require.NoError(t, err)
	nums, _ := res.All.Nums()
	require.Equal(t, []uint32{3}, nums)

	res, err = h.Search(&imap.SearchRequest{Criteria: &imap.SearchCriteria{UID: rangeTo(star, imap.SeqNum{Value: 20})}}, ctx)
	require.NoError(t, err)
	nums, _ = res.All.Nums()
	require.Equal(t, []uint32{2, 3}, nums)
}

// The highest UID is not necessarily the last mail.
func TestImapHandler_Star_HighestUidIsNotLastMail(t *testing.T) {
	h, ctx, _, _ := starTestInbox(t, 30, 10, 20)

	r := &imaptest.FetchRecorder{}
	set := rangeTo(star, star)
	set.IsUid = true
	require.NoError(t, h.Fetch(&imap.FetchRequest{Sequence: *set, Options: imap.FetchOptions{UID: true}}, r, ctx))
	require.Len(t, r.Messages, 1)
	require.Equal(t, uint32(30), r.Messages[0].Uid)
}

// A client may send a part number or an address the mail doesn't have.
func TestImapHandler_Fetch_IncompleteMail(t *testing.T) {
	h, ctx, inbox, _ := starTestInbox(t)
	inbox.Messages = append(inbox.Messages, &mail.Mail{UId: 1, Message: &smtp.Message{
		From: []smtp.Address{{Address: "no-at-sign"}},
		To:   []smtp.Address{{Address: "alice@mokapi.io"}},
		Body: "body text",
	}})
	set := rangeTo(one, one)

	r := &imaptest.FetchRecorder{}
	err := h.Fetch(&imap.FetchRequest{Sequence: *set, Options: imap.FetchOptions{
		Body: []imap.FetchBodySection{{Parts: []int{1}}, {Specifier: "text", Parts: []int{1}}},
	}}, r, ctx)
	require.NoError(t, err)
	// part 1 of a mail that is not multipart is its text
	require.Len(t, r.Messages[0].Body, 2)
	require.Equal(t, "body text", r.Messages[0].Body[0].Body)
	require.Equal(t, "body text", r.Messages[0].Body[1].Body)

	r = &imaptest.FetchRecorder{}
	err = h.Fetch(&imap.FetchRequest{Sequence: *set, Options: imap.FetchOptions{Envelope: true}}, r, ctx)
	require.NoError(t, err)
	require.Equal(t, "no-at-sign", r.Messages[0].Envelope.From[0].Mailbox)
	require.Equal(t, "", r.Messages[0].Envelope.From[0].Host)
}

func TestImapHandler_Search_HeaderValue(t *testing.T) {
	testcases := []struct {
		name     string
		message  *smtp.Message
		header   imap.HeaderCriteria
		expected []uint32
	}{
		{
			name:     "empty value matches a mail with the header",
			message:  &smtp.Message{Subject: "Hello"},
			header:   imap.HeaderCriteria{Name: "Subject", Value: ""},
			expected: []uint32{1},
		},
		{
			name:     "empty value does not match a mail without the header",
			message:  &smtp.Message{},
			header:   imap.HeaderCriteria{Name: "Subject", Value: ""},
			expected: nil,
		},
		{
			name:     "empty value matches an empty received header",
			message:  &smtp.Message{Headers: map[string]string{"x-empty": ""}},
			header:   imap.HeaderCriteria{Name: "X-Empty", Value: ""},
			expected: []uint32{1},
		},
		{
			name:     "empty field falls back to Headers",
			message:  &smtp.Message{Headers: map[string]string{"SUBJECT": "From Header"}},
			header:   imap.HeaderCriteria{Name: "Subject", Value: "from header"},
			expected: []uint32{1},
		},
		{
			name:     "field that a script changed",
			message:  &smtp.Message{Subject: "Changed", Headers: map[string]string{"Subject": "Received"}},
			header:   imap.HeaderCriteria{Name: "Subject", Value: "changed"},
			expected: []uint32{1},
		},
		{
			name:     "address as received",
			message:  &smtp.Message{To: []smtp.Address{{Address: "alice@mokapi.io"}}, Headers: map[string]string{"To": "<alice@mokapi.io>"}},
			header:   imap.HeaderCriteria{Name: "To", Value: "<alice"},
			expected: []uint32{1},
		},
		{
			// the field has the type of the text part
			name:     "CONTENT-TYPE of a multipart mail",
			message:  &smtp.Message{ContentType: "text/plain", Headers: map[string]string{"Content-Type": "multipart/mixed; boundary=x"}},
			header:   imap.HeaderCriteria{Name: "Content-Type", Value: "multipart"},
			expected: []uint32{1},
		},
		{
			name:     "CC with name",
			message:  &smtp.Message{Cc: []smtp.Address{{Name: "Carol", Address: "carol@mokapi.io"}}},
			header:   imap.HeaderCriteria{Name: "Cc", Value: "carol <carol@"},
			expected: []uint32{1},
		},
		{
			name:     "DATE as in a mail",
			message:  &smtp.Message{Date: time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC)},
			header:   imap.HeaderCriteria{Name: "Date", Value: "mon, 02 jan 2006 15:04"},
			expected: []uint32{1},
		},
		{
			name:     "DATE as received",
			message:  &smtp.Message{Date: time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC), Headers: map[string]string{"Date": "2 Jan 2006 15:04 GMT"}},
			header:   imap.HeaderCriteria{Name: "Date", Value: "2 jan 2006 15:04 gmt"},
			expected: []uint32{1},
		},
		{
			name:     "IN-REPLY-TO",
			message:  &smtp.Message{InReplyTo: "<abc@mokapi.io>"},
			header:   imap.HeaderCriteria{Name: "In-Reply-To", Value: "abc"},
			expected: []uint32{1},
		},
		{
			name:     "REPLY-TO",
			message:  &smtp.Message{ReplyTo: []smtp.Address{{Address: "carol@mokapi.io"}}},
			header:   imap.HeaderCriteria{Name: "Reply-To", Value: "carol"},
			expected: []uint32{1},
		},
		{
			name:     "SENDER",
			message:  &smtp.Message{Sender: &smtp.Address{Address: "carol@mokapi.io"}},
			header:   imap.HeaderCriteria{Name: "Sender", Value: "carol"},
			expected: []uint32{1},
		},
		{
			name:     "CONTENT-TYPE",
			message:  &smtp.Message{ContentType: "text/html"},
			header:   imap.HeaderCriteria{Name: "Content-Type", Value: "html"},
			expected: []uint32{1},
		},
		{
			name:     "MESSAGE-ID",
			message:  &smtp.Message{MessageId: "<abc@mokapi.io>"},
			header:   imap.HeaderCriteria{Name: "message-id", Value: "abc"},
			expected: []uint32{1},
		},
		{
			name:     "unknown header",
			message:  &smtp.Message{},
			header:   imap.HeaderCriteria{Name: "X-Foo", Value: "bar"},
			expected: nil,
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			h, ctx, inbox, _ := starTestInbox(t)
			inbox.Messages = append(inbox.Messages, &mail.Mail{UId: 1, Message: tc.message})

			res, err := h.Search(&imap.SearchRequest{Criteria: &imap.SearchCriteria{Headers: []imap.HeaderCriteria{tc.header}}}, ctx)
			require.NoError(t, err)
			nums, _ := res.All.Nums()
			require.Equal(t, tc.expected, nums)
		})
	}
}
