package mail

import (
	"context"
	"fmt"
	"mokapi/imap"
	"strings"
	"time"
)

func (h *Handler) Search(req *imap.SearchRequest, ctx context.Context) (*imap.SearchResponse, error) {
	c := imap.ClientFromContext(ctx)
	mb := c.Session["mailbox"].(*Mailbox)
	selected := c.Session["selected"].(string)
	mb.m.Lock()
	defer mb.m.Unlock()

	f := mb.Select(selected)
	if f == nil {
		return nil, fmt.Errorf("mailbox not found")
	}

	set := &imap.IdSet{}
	last := lastNumbersOf(f)

	for i, m := range f.Messages {
		msn := uint32(i + 1)
		if match(msn, m, req.Criteria, last) {
			if req.IsUid {
				set.AddId(m.UId)
			} else {
				set.AddId(msn)
			}
		}
	}

	return &imap.SearchResponse{All: set}, nil
}

func match(msn uint32, m *Mail, criteria *imap.SearchCriteria, last lastNumbers) bool {
	if criteria == nil {
		return true
	}

	if criteria.Seq != nil && !criteria.Seq.Contains(msn, last.msn) {
		return false
	}

	if criteria.UID != nil && !criteria.UID.Contains(m.UId, last.uid) {
		return false
	}

	for _, flag := range criteria.Flag {
		if !m.HasFlag(flag) {
			return false
		}
	}

	for _, field := range criteria.NotFlag {
		if m.HasFlag(field) {
			return false
		}
	}

	for _, header := range criteria.Headers {
		if !headerContains(m, header.Name, header.Value) {
			return false
		}
	}

	if !isWithinDays(m.Received, criteria.Since, criteria.Before) {
		return false
	}
	if !isWithinDays(m.Message.Date, criteria.SentSince, criteria.SentBefore) {
		return false
	}

	for _, body := range criteria.Body {
		if !strings.Contains(strings.ToLower(m.Body), body) {
			return false
		}
	}

	if len(criteria.Text) > 0 {
		searchable := strings.ToLower(headersAndBody(m))
		for _, text := range criteria.Text {
			if !strings.Contains(searchable, text) {
				return false
			}
		}
	}

	if criteria.Larger > 0 && int64(m.Size) <= criteria.Larger {
		return false
	}
	if criteria.Smaller > 0 && int64(m.Size) >= criteria.Smaller {
		return false
	}

	for _, not := range criteria.Not {
		if match(msn, m, &not, last) {
			return false
		}
	}

	for _, or := range criteria.Or {
		if !match(msn, m, &or[0], last) && !match(msn, m, &or[1], last) {
			return false
		}
	}

	return true
}

// isWithinDays compares calendar days, as RFC 3501 6.4.4 defines the date keys.
// since and before are days (midnight UTC) and zero means no limit.
func isWithinDays(t, since, before time.Time) bool {
	day := calendarDayOf(t)
	return (since.IsZero() || !day.Before(since)) && (before.IsZero() || day.Before(before))
}

// calendarDayOf returns the day of t as written in its own time zone, as midnight UTC like
// the dates of a SEARCH. The offset of a Date header such as "00:30 +0200" does not move the day.
func calendarDayOf(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// headersAndBody is the text of TEXT: the headers with their names as they were received, the
// fields of the mail as HEADER sees them (a mail from a script's send() has only these) and the body.
func headersAndBody(m *Mail) string {
	var sb strings.Builder
	for name, value := range m.Headers {
		sb.WriteString(name + ": " + value + "\n")
	}
	for _, field := range mailFields {
		if value := field.value(m); value != "" {
			sb.WriteString(field.name + ": " + value + "\n")
		}
	}
	sb.WriteString(m.Body)
	return sb.String()
}

// headerContains searches the header as it was received and the field of the mail
// that belongs to it. A mail from a script's send() has only the fields, and a
// script may have changed them for a received mail. An empty value matches every
// mail that has the header.
func headerContains(m *Mail, name, value string) bool {
	received, hasReceived := receivedHeader(m, name)
	field := fieldOfHeader(m, name)
	if value == "" {
		return hasReceived || field != ""
	}
	return strings.Contains(strings.ToLower(received), value) ||
		strings.Contains(strings.ToLower(field), value)
}

func receivedHeader(m *Mail, name string) (string, bool) {
	for key, value := range m.Headers {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return "", false
}

// mailFields are the fields of a mail that have a header of the same name.
var mailFields = []struct {
	name  string
	value func(m *Mail) string
}{
	{"Subject", func(m *Mail) string { return m.Subject }},
	{"From", func(m *Mail) string { return addressListToString(m.From) }},
	{"Sender", func(m *Mail) string {
		if m.Sender == nil {
			return ""
		}
		return addressToString(*m.Sender)
	}},
	{"Reply-To", func(m *Mail) string { return addressListToString(m.ReplyTo) }},
	{"To", func(m *Mail) string { return addressListToString(m.To) }},
	{"Cc", func(m *Mail) string { return addressListToString(m.Cc) }},
	{"Bcc", func(m *Mail) string { return addressListToString(m.Bcc) }},
	{"Message-Id", func(m *Mail) string { return m.MessageId }},
	{"In-Reply-To", func(m *Mail) string { return m.InReplyTo }},
	{"Content-Type", func(m *Mail) string { return m.ContentType }},
	{"Date", func(m *Mail) string {
		if m.Date.IsZero() {
			return ""
		}
		return m.Date.Format(time.RFC1123Z)
	}},
}

func fieldOfHeader(m *Mail, name string) string {
	for _, field := range mailFields {
		if strings.EqualFold(field.name, name) {
			return field.value(m)
		}
	}
	return ""
}
