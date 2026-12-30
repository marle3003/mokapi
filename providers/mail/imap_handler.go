package mail

import (
	"context"
	"fmt"
	log "github.com/sirupsen/logrus"
	"mokapi/imap"
	"mokapi/smtp"
	"slices"
	"strings"
)

func (h *Handler) Login(username, password string, ctx context.Context) error {
	c := imap.ClientFromContext(ctx)
	for _, mb := range h.store.Mailboxes() {
		if u, p := mb.Credentials(); u == username && p == password {
			c.Session["mailbox"] = mb
			return nil
		}
	}
	return fmt.Errorf("invalid credentials")
}

func (h *Handler) Select(mailbox string, readonly bool, ctx context.Context) (*imap.Selected, error) {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	f := mb.Select(mailbox)
	if f == nil {
		return nil, fmt.Errorf("mailbox not found")
	}

	c := imap.ClientFromContext(ctx)
	c.Session["selected"] = mailbox
	c.Session["readonly"] = readonly
	unseen := f.FirstUnseen()

	return &imap.Selected{
		Flags:       []imap.Flag{imap.FlagAnswered, imap.FlagFlagged, imap.FlagDeleted, imap.FlagSeen, imap.FlagDraft},
		NumMessages: uint32(len(f.Messages)),
		NumRecent:   uint32(f.NumRecent()),
		FirstUnseen: uint32(unseen),
		UIDValidity: f.uidValidity,
		UIDNext:     f.uidNext,
	}, nil
}

func (h *Handler) Unselect(ctx context.Context) error {
	c := imap.ClientFromContext(ctx)
	c.Session["selected"] = ""
	return nil
}

func (h *Handler) List(ref, pattern string, flags []imap.MailboxFlags, ctx context.Context) ([]imap.ListEntry, error) {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	folders := mb.List(ref)

	var list []imap.ListEntry
	for _, folder := range folders {
		for _, f := range folder.List(pattern, flags) {
			list = append(list, imap.ListEntry{
				Delimiter: "/",
				Flags:     f.Flags,
				Name:      strings.TrimPrefix(join(ref, f.Name), "/"),
			})
		}
	}

	slices.SortFunc(list, func(x, y imap.ListEntry) int {
		// Some clients expect INBOX to appear first, even if sorting alphabetically.
		if strings.ToUpper(x.Name) == "INBOX" {
			return -1
		}
		if strings.ToUpper(y.Name) == "INBOX" {
			return 1
		}
		return strings.Compare(x.Name, y.Name)
	})
	return list, nil
}

func (h *Handler) Store(req *imap.StoreRequest, res imap.FetchResponse, ctx context.Context) error {
	mb, folder := getContext(ctx)
	if folder == nil {
		return fmt.Errorf("folder not found")
	}
	mb.m.Lock()
	defer mb.m.Unlock()

	do := func(msn uint32, m *Mail, action string, flags []imap.Flag) {
		switch action {
		case "add":
			for _, f := range flags {
				if m.HasFlag(f) {
					continue
				}
				m.Flags = append(m.Flags, f)
			}
		case "remove":
			for _, flag := range flags {
				m.RemoveFlag(flag)
			}
		case "replace":
			m.Flags = flags
		}
		for _, w := range folder.writers {
			if err := w.WriteMessageFlags(msn, m.Flags); err != nil {
				log.Errorf("mailbox \"%s\" write error: %v", folder.Name, err)
			}
		}
	}

	if req.Sequence.IsUid {
		doMessagesByUid(&req.Sequence, folder, func(msn uint32, m *Mail) {
			do(msn, m, req.Action, req.Flags)
			if !req.Silent {
				w := res.NewMessage(m.UId)
				w.WriteFlags(m.Flags...)
				w.WriteUID(m.UId)
			}
		})
	} else {
		doMessagesByMsn(&req.Sequence, folder, func(msn uint32, m *Mail) {
			do(msn, m, req.Action, req.Flags)
			if !req.Silent {
				w := res.NewMessage(uint32(msn))
				w.WriteFlags(m.Flags...)
			}
		})
	}
	return nil
}

func (h *Handler) Expunge(id *imap.IdSet, w imap.ExpungeWriter, ctx context.Context) error {
	mb, folder := getContext(ctx)
	if folder == nil {
		return fmt.Errorf("folder not found")
	}
	mb.m.Lock()
	defer mb.m.Unlock()

	last := lastNumbersOf(folder)
	var slice []*Mail
	for i, m := range folder.Messages {
		if !m.HasFlag(imap.FlagDeleted) {
			slice = append(slice, m)
			continue
		}

		msn := uint32(i + 1)
		if id == nil || (id.IsUid && id.Contains(m.UId, last.uid)) || (!id.IsUid && id.Contains(msn, last.msn)) {
			// The answer has the message number, also for UID EXPUNGE. The numbers shift after each EXPUNGE.
			shifted := uint32(len(slice) + 1)
			if err := w.Write(shifted); err != nil {
				return err
			}
			for _, idle := range folder.writers {
				if err := idle.WriteExpunge(shifted); err != nil {
					log.Errorf("mailbox \"%s\" write error: %v", folder.Name, err)
				}
			}
		} else {
			slice = append(slice, m)
		}

	}
	folder.Messages = slice
	return nil
}

func (h *Handler) Create(name string, opt *imap.CreateOptions, ctx context.Context) error {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	var current *Folder
	for _, part := range strings.Split(name, "/") {
		if strings.ToUpper(part) == "INBOX" {
			current = mb.Folders["INBOX"]
			continue
		}
		folder := &Folder{Name: part, maxMails: DefaultMaxInboxMails}
		if current != nil {
			current.AddFolder(folder)
			current = folder
		} else {
			mb.Folders[part] = folder
			current = folder
		}
	}
	current.Flags = opt.Flags

	return nil
}

func (h *Handler) Delete(mailbox string, ctx context.Context) error {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	return mb.DeleteFolder(mailbox)
}

func (h *Handler) Rename(existingName, newName string, ctx context.Context) error {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	return mb.RenameFolder(existingName, newName)
}

func (h *Handler) Copy(set *imap.IdSet, dest string, w imap.CopyWriter, ctx context.Context) error {
	mb, source := getContext(ctx)
	if source == nil {
		return fmt.Errorf("folder not found")
	}
	mb.m.Lock()
	defer mb.m.Unlock()

	d := mb.Select(dest)
	if d == nil {
		return fmt.Errorf("folder not found")
	}

	c := &imap.Copy{UIDValidity: d.UidValidity(), SourceUIDs: *set}
	if set.IsUid {
		c.DestUIDs.IsUid = true
		doMessagesByUid(set, source, func(msn uint32, m *Mail) {
			d.Copy(m)
			c.DestUIDs.Append(imap.IdNum(m.UId))
		})
	} else {
		doMessagesByMsn(set, source, func(msn uint32, m *Mail) {
			d.Copy(m)
			c.DestUIDs.Append(imap.IdNum(msn))
		})
	}

	if err := w.WriteCopy(c); err != nil {
		return err
	}

	return nil
}

func (h *Handler) Move(set *imap.IdSet, dest string, w imap.MoveWriter, ctx context.Context) error {
	mb, source := getContext(ctx)
	if source == nil {
		return fmt.Errorf("folder not found")
	}
	mb.m.Lock()
	defer mb.m.Unlock()

	d := mb.Select(dest)
	if d == nil {
		return fmt.Errorf("folder not found")
	}

	c := &imap.Copy{UIDValidity: d.UidValidity(), SourceUIDs: *set}
	// The answer has the message numbers, also for UID MOVE. They shift after each EXPUNGE.
	var moved uint32
	writeExpunge := func(msn uint32) {
		_ = w.WriteExpunge(msn - moved)
		moved++
	}
	if set.IsUid {
		c.DestUIDs.IsUid = true
		doMessagesByUid(set, source, func(msn uint32, m *Mail) {
			source.Remove(m)
			m = d.Copy(m)
			c.DestUIDs.Append(imap.IdNum(m.UId))
			writeExpunge(msn)
		})
	} else {
		doMessagesByMsn(set, source, func(msn uint32, m *Mail) {
			source.Remove(m)
			m = d.Copy(m)
			c.DestUIDs.Append(imap.IdNum(msn))
			writeExpunge(msn)
		})
	}

	if err := w.WriteCopy(c); err != nil {
		return err
	}

	return nil
}

func (h *Handler) Status(req *imap.StatusRequest, ctx context.Context) (imap.StatusResult, error) {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	folder := mb.Select(req.Mailbox)
	if folder == nil {
		return imap.StatusResult{}, fmt.Errorf("folder not found")
	}
	return folder.Status(), nil
}

func (h *Handler) Subscribe(mailbox string, ctx context.Context) error {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	f := mb.Select(mailbox)
	if f == nil {
		return fmt.Errorf("folder not found")
	}
	f.AddFlag(imap.Subscribed)
	return nil
}

func (h *Handler) Unsubscribe(mailbox string, ctx context.Context) error {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	f := mb.Select(mailbox)
	if f == nil {
		return fmt.Errorf("folder not found")
	}

	f.RemoveFlag(imap.Subscribed)
	return nil
}

func (h *Handler) Append(mailbox string, message *smtp.Message, opt imap.AppendOptions, ctx context.Context) error {
	mb, _ := getContext(ctx)
	mb.m.Lock()
	defer mb.m.Unlock()

	f := mb.Select(mailbox)
	if f == nil {
		return fmt.Errorf("mailbox not found")
	}
	m := f.Append(message)

	if opt.Flags != nil {
		m.Flags = opt.Flags
	}
	if !opt.Date.IsZero() {
		m.Date = opt.Date
	}

	return nil
}

func (h *Handler) Idle(w imap.UpdateWriter, done chan struct{}, ctx context.Context) error {
	mb, f := getContext(ctx)

	mb.m.Lock()
	f.addWriter(w)
	mb.m.Unlock()

	go func() {
		<-done
		mb.m.Lock()
		defer mb.m.Unlock()
		f.removeWriter(w)
	}()

	return nil
}

func addressListToString(list []smtp.Address) string {
	var sb strings.Builder
	for _, addr := range list {
		if sb.Len() > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(addressToString(addr))
	}
	return sb.String()
}

func addressToString(addr smtp.Address) string {
	if addr.Name == "" {
		return addr.Address
	}
	return fmt.Sprintf("%s <%s>", addr.Name, addr.Address)
}

// getContext returns the selected folder, which must only be used while holding mb.m.
func getContext(ctx context.Context) (*Mailbox, *Folder) {
	c := imap.ClientFromContext(ctx)
	mb := c.Session["mailbox"].(*Mailbox)
	mb.EnsureInbox()
	selected, ok := c.Session["selected"]
	if !ok {
		return mb, nil
	}
	mb.m.Lock()
	defer mb.m.Unlock()
	return mb, mb.Select(selected.(string))
}
