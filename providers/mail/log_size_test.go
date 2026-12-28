package mail_test

import (
	"mokapi/engine/common"
	"mokapi/providers/mail"
	"mokapi/runtime/events"
	"mokapi/runtime/events/eventstest"
	"mokapi/smtp"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLog_Size(t *testing.T) {
	newLog := func() *mail.Log {
		ctx := &smtp.ClientContext{From: "alice@foo.bar", To: []string{"bob@foo.bar", "carol@foo.bar"}}
		return mail.NewLogEvent(events.Begin(""), &smtp.Message{MessageId: "id-1", Subject: "Hello"}, ctx, &eventstest.Handler{}, events.NewTraits())
	}

	t.Run("sender, recipients, id and subject", func(t *testing.T) {
		require.Equal(t, 13+11+13+4+5, newLog().Size())
	})

	t.Run("handler logs", func(t *testing.T) {
		l := newLog()
		l.SetActions([]*common.Action{{Logs: []common.Log{{Level: "info", Message: "sent"}}}})
		require.Equal(t, 13+11+13+4+5+8, l.Size())
	})

	t.Run("is safe while a handler changes the subject", func(t *testing.T) {
		l := newLog()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				l.UpdateContent(&smtp.Message{MessageId: "id-1", Subject: "Changed"})
				l.SetActions([]*common.Action{{Parameters: []string{"x"}}})
			}
		}()
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				_ = l.Size()
			}
		}()
		wg.Wait()
		require.Equal(t, 13+11+13+4+7+1, l.Size())
	})
}
