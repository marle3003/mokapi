package imap_test

import (
	"fmt"
	"io"
	"mokapi/imap"
	"mokapi/imap/imaptest"
	"mokapi/try"
	"testing"

	"github.com/stretchr/testify/require"
)

// RFC 3501 6.1.3: untagged BYE, tagged OK, then the server closes the connection.
func TestServer_Logout(t *testing.T) {
	p := try.GetFreePort()
	s := &imap.Server{
		Addr:    fmt.Sprintf(":%v", p),
		Handler: &imaptest.Handler{},
	}
	defer s.Close()
	go func() {
		_ = s.ListenAndServe()
	}()

	c := imap.NewClient(fmt.Sprintf("localhost:%v", p))
	defer func() { _ = c.Close() }()
	_, err := c.Dial()
	require.NoError(t, err)

	line, err := c.SendRaw("A1 LOGOUT")
	require.NoError(t, err)
	require.Equal(t, "* BYE Mokapi logging out", line)

	line, err = c.ReadLine()
	require.NoError(t, err)
	require.Equal(t, "A1 OK LOGOUT completed", line)

	_, err = c.ReadLine()
	require.ErrorIs(t, err, io.EOF, "server closes the connection after LOGOUT")
}
