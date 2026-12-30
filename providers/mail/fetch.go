package mail

import (
	"context"
	"fmt"
	"mokapi/imap"
	"mokapi/media"
	"mokapi/smtp"
	"strings"
)

func (h *Handler) Fetch(req *imap.FetchRequest, res imap.FetchResponse, ctx context.Context) error {
	c := imap.ClientFromContext(ctx)
	mb := c.Session["mailbox"].(*Mailbox)
	selected := c.Session["selected"].(string)
	mb.m.Lock()
	defer mb.m.Unlock()

	f := mb.Select(selected)
	if f == nil {
		return fmt.Errorf("mailbox not found")
	}

	if req.Sequence.IsUid {
		doMessagesByUid(&req.Sequence, f, func(msn uint32, m *Mail) {
			w := res.NewMessage(m.UId)
			writeMessage(m, req.Options, w)
		})
	} else {
		doMessagesByMsn(&req.Sequence, f, func(msn uint32, m *Mail) {
			w := res.NewMessage(msn)
			writeMessage(m, req.Options, w)
		})
	}
	return nil
}

// lastNumbers are the numbers "*" stands for in a sequence set. They are read
// once before a command changes the folder (MOVE, EXPUNGE).
type lastNumbers struct {
	msn uint32
	uid uint32
}

func lastNumbersOf(folder *Folder) lastNumbers {
	last := lastNumbers{msn: uint32(len(folder.Messages))}
	for _, m := range folder.Messages {
		last.uid = max(last.uid, m.UId)
	}
	return last
}

func doMessagesByUid(set *imap.IdSet, folder *Folder, action func(msn uint32, m *Mail)) {
	last := lastNumbersOf(folder)
	for i, msg := range folder.Messages {
		msn := i + 1
		if set.Contains(msg.UId, last.uid) {
			action(uint32(msn), msg)
		}
	}
}

func doMessagesByMsn(set *imap.IdSet, folder *Folder, action func(msn uint32, m *Mail)) {
	last := lastNumbersOf(folder)
	for i, msg := range folder.Messages {
		msn := i + 1
		if set.Contains(uint32(msn), last.msn) {
			action(uint32(msn), msg)
		}
	}
}

func writeMessage(msg *Mail, opt imap.FetchOptions, w imap.MessageWriter) {
	if opt.UID {
		w.WriteUID(msg.UId)
	}
	if opt.InternalDate {
		w.WriteInternalDate(msg.Date)
	}
	if opt.RFC822Size {
		w.WriteRFC822Size(uint32(msg.Size))
	}
	if opt.Flags {
		w.WriteFlags(msg.Flags...)
	}
	if opt.Envelope {
		env := &imap.Envelope{
			Date:      msg.Date,
			Subject:   msg.Subject,
			From:      toEnvelopeAddressList(msg.From),
			ReplyTo:   toEnvelopeAddressList(msg.ReplyTo),
			To:        toEnvelopeAddressList(msg.To),
			Cc:        toEnvelopeAddressList(msg.Cc),
			Bcc:       toEnvelopeAddressList(msg.Bcc),
			InReplyTo: msg.InReplyTo,
			MessageId: msg.MessageId,
		}

		sender := toEnvelopeAddress(msg.Sender)
		if sender != nil {
			env.Sender = []imap.Address{*sender}
		}

		w.WriteEnvelope(env)
	}
	if opt.BodyStructure {
		ct := media.ParseContentType(msg.ContentType)

		bs := &imap.BodyStructure{
			Type:     ct.Type,
			Subtype:  ct.Subtype,
			Params:   ct.Parameters,
			Encoding: msg.ContentTransferEncoding,
			Size:     uint32(msg.Size),
		}

		for _, part := range msg.Attachments {
			partType := media.ParseContentType(part.ContentType)
			p := imap.BodyStructure{
				Type:        partType.Type,
				Subtype:     partType.Subtype,
				Params:      partType.Parameters,
				Encoding:    part.ContentTransferEncoding,
				Size:        uint32(len(part.Data)),
				Disposition: part.Disposition,
			}
			if part.ContentId != "" {
				p.ContentId = &part.ContentId
			}
			if part.Disposition != "" && part.Disposition != "inline" {
				p.Disposition = part.Disposition
			}
			bs.Parts = append(bs.Parts, p)

		}

		w.WriteBodyStructure(bs)
	}

	for _, body := range opt.Body {
		bw := w.WriteBody(body)

		if body.Specifier == "header" {
			if len(body.Fields) == 0 {
				writeMessageHeaders(msg, bw)
			} else {
				for _, field := range body.Fields {
					switch strings.ToLower(field) {
					case "date":
						bw.WriteHeader("date", msg.Date.Format(imap.DateTimeLayout))
					case "subject":
						bw.WriteHeader("subject", msg.Subject)
					case "from":
						bw.WriteHeader("from", addressListToString(msg.From))
					case "to":
						bw.WriteHeader("to", addressListToString(msg.To))
					case "cc":
						if msg.Cc != nil {
							bw.WriteHeader("cc", addressListToString(msg.Cc))
						}
					case "message-id":
						bw.WriteHeader("message-id", msg.MessageId)
					case "content-type":
						bw.WriteHeader("content-type", msg.ContentType)
					default:
						if v, ok := msg.Headers[field]; ok {
							bw.WriteHeader(field, v)
						}
					}
				}
			}
		} else if body.Specifier == "text" {
			if strings.HasPrefix(msg.ContentType, "multipart/") && len(body.Parts) == 0 {
				// https://datatracker.ietf.org/doc/html/rfc3501#section-7.4.2
				continue
			}
			if len(body.Parts) == 0 || len(msg.Attachments) == 0 {
				bw.WriteBody(msg.Body)
			} else {
				for _, part := range body.Parts {
					index := part - 1
					if index < 0 || index >= len(msg.Attachments) {
						continue
					}
					p := msg.Attachments[index]
					bw.WriteBody(string(p.Data))
				}
			}
		} else if body.Specifier == "" {
			if body.Parts == nil {
				writeMessageHeaders(msg, bw)
				bw.WriteBody(msg.Body)
			} else {
				index := body.Parts[0] - 1
				if len(body.Parts) == 1 && index == 0 && len(msg.Attachments) == 0 {
					// part 1 of a mail that is not multipart is its text
					bw.WriteBody(msg.Body)
					bw.Close()
					continue
				}
				if index < 0 || index >= len(msg.Attachments) {
					continue
				}
				att := msg.Attachments[index]
				for k, v := range att.Headers() {
					bw.WriteHeader(k, v)
				}

				bw.WriteBody(string(att.Data))
			}

		}
		bw.Close()
	}
}

// writeMessageHeaders writes the headers of the whole message: the ones
// derived from the mail fields followed by any additional headers.
func writeMessageHeaders(msg *Mail, bw imap.BodyWriter) {
	bw.WriteHeader("date", msg.Date.Format(imap.DateTimeLayout))
	bw.WriteHeader("subject", msg.Subject)
	bw.WriteHeader("from", addressListToString(msg.From))
	bw.WriteHeader("to", addressListToString(msg.To))
	if msg.Cc != nil {
		bw.WriteHeader("cc", addressListToString(msg.Cc))
	}
	bw.WriteHeader("message-id", msg.MessageId)
	bw.WriteHeader("content-type", msg.ContentType)
	for name, value := range msg.Headers {
		// avoid writing duplicates
		if !isStandardHeader(name) {
			bw.WriteHeader(name, value)
		}
	}
}

func isStandardHeader(name string) bool {
	switch strings.ToLower(name) {
	case "date", "subject", "from", "to", "cc", "message-id", "content-type":
		return true
	default:
		return false
	}
}

func toEnvelopeAddressList(list []smtp.Address) []imap.Address {
	if len(list) == 0 {
		return nil
	}

	result := make([]imap.Address, len(list))
	for i, addr := range list {
		result[i] = *toEnvelopeAddress(&addr)
	}
	return result
}

func toEnvelopeAddress(addr *smtp.Address) *imap.Address {
	if addr == nil {
		return nil
	}
	mailbox, host, _ := strings.Cut(addr.Address, "@")
	return &imap.Address{
		Name:    addr.Name,
		Mailbox: mailbox,
		Host:    host,
	}
}
