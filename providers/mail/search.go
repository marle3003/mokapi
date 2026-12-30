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

	if !criteria.Before.IsZero() && !m.Received.Before(criteria.Before) {
		return false
	}
	if !criteria.Since.IsZero() && !m.Received.After(criteria.Since) {
		return false
	}
	if !criteria.SentBefore.IsZero() && !m.Message.Date.Before(criteria.SentBefore) {
		return false
	}
	if !criteria.SentSince.IsZero() && !m.Message.Date.Before(criteria.SentSince) {
		return false
	}

	for _, body := range criteria.Body {
		if !strings.Contains(strings.ToLower(m.Body), body) {
			return false
		}
	}

	for _, text := range criteria.Text {
		found := false
		for _, val := range m.Headers {
			val = strings.ToLower(val)
			if strings.Contains(strings.ToLower(m.Body), text) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if criteria.Larger > 0 && int64(m.Size) <= criteria.Larger {
		return false
	}
	if criteria.Smaller > 0 && int64(m.Size) >= criteria.Larger {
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

// headerContains searches the header as it was received and the field of the mail
// that belongs to it. A mail from a script's send() has only the fields, and a
// script may have changed them for a received mail.
func headerContains(m *Mail, name, value string) bool {
	return strings.Contains(strings.ToLower(receivedHeader(m, name)), value) ||
		strings.Contains(strings.ToLower(fieldOfHeader(m, name)), value)
}

func receivedHeader(m *Mail, name string) string {
	for key, value := range m.Headers {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return ""
}

func fieldOfHeader(m *Mail, name string) string {
	switch strings.ToLower(name) {
	case "subject":
		return m.Subject
	case "from":
		return addressListToString(m.From)
	case "sender":
		if m.Sender != nil {
			return addressToString(*m.Sender)
		}
	case "reply-to":
		return addressListToString(m.ReplyTo)
	case "to":
		return addressListToString(m.To)
	case "cc":
		return addressListToString(m.Cc)
	case "bcc":
		return addressListToString(m.Bcc)
	case "message-id":
		return m.MessageId
	case "in-reply-to":
		return m.InReplyTo
	case "content-type":
		return m.ContentType
	case "date":
		if !m.Date.IsZero() {
			return m.Date.Format(time.RFC1123Z)
		}
	}
	return ""
}
