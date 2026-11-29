package imap_test

import (
	"fmt"
	"mokapi/imap"
	"mokapi/imap/imaptest"
	"mokapi/try"
	"testing"

	"github.com/stretchr/testify/require"
)

// A FETCH over several messages has to return each message with its own data. The client
// reused one message value for the whole response, so a message also carried the body and
// flags of the messages before it. A mail INBOX with two mails then looked like three mails.
func TestClient_Fetch_EveryMessageHasOnlyItsOwnData(t *testing.T) {
	subjects := []string{"Help", "Help 2", "Help 3"}
	flags := []imap.Flag{`\Seen`, `\Answered`, `\Flagged`}

	p := try.GetFreePort()
	s := &imap.Server{
		Addr: fmt.Sprintf(":%v", p),
		Handler: &imaptest.Handler{
			FetchFunc: func(request *imap.FetchRequest, response imap.FetchResponse, session map[string]interface{}) error {
				for i, subject := range subjects {
					msg := response.NewMessage(uint32(i + 1))
					msg.WriteFlags(flags[i])
					w := msg.WriteBody(request.Options.Body[0])
					w.WriteHeader("subject", subject)
					w.Close()
				}
				return nil
			},
		},
	}
	defer s.Close()
	go func() {
		err := s.ListenAndServe()
		require.ErrorIs(t, err, imap.ErrServerClosed)
	}()

	c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
	_, err := c.Dial()
	require.NoError(t, err)
	require.NoError(t, c.PlainAuth("", "bob", "password"))

	fetchers := map[string]func() (*imap.FetchCommand, error){
		"Fetch": func() (*imap.FetchCommand, error) {
			set := imap.IdSet{}
			set.AddRange(imap.SeqNum{Value: 1}, imap.SeqNum{Star: true})
			return c.Fetch(set, imap.FetchOptions{
				Flags: true,
				Body:  []imap.FetchBodySection{{Specifier: "header", Fields: []string{"subject"}, Peek: true}},
			})
		},
		"FetchRaw": func() (*imap.FetchCommand, error) {
			return c.FetchRaw("FETCH 1:* (FLAGS BODY.PEEK[HEADER.FIELDS (subject)])")
		},
	}

	for name, fetch := range fetchers {
		t.Run(name, func(t *testing.T) {
			cmd, err := fetch()

			require.NoError(t, err)
			require.Len(t, cmd.Messages, len(subjects))
			for i, subject := range subjects {
				msg := cmd.Messages[i]
				require.Equal(t, uint32(i+1), msg.SeqNumber)
				require.Len(t, msg.Body, 1, "message %d must not repeat the bodies of earlier messages", i+1)
				require.Equal(t, "subject: "+subject+"\r\n\r\n", msg.Body[0].Data)
				require.Equal(t, []imap.Flag{flags[i]}, msg.Flags, "message %d must not repeat the flags of earlier messages", i+1)
			}
		})
	}
}
