package server

import (
	"mokapi/providers/mail"
	"testing"

	"github.com/stretchr/testify/require"
)

// Default ports of the mail protocols: SMTP 25, IMAP 143, IMAPS 993 and
// SMTPS (implicit TLS) 465 as defined in RFC 8314. Port 587 is the submission
// port, which uses STARTTLS and not implicit TLS.
func TestMailPort_DefaultPortWhenHostHasNoPort(t *testing.T) {
	testcases := []struct {
		protocol string
		port     string
	}{
		{protocol: "smtp", port: "25"},
		{protocol: "smtps", port: "465"},
		{protocol: "imap", port: "143"},
		{protocol: "imaps", port: "993"},
	}

	for _, tc := range testcases {
		t.Run(tc.protocol, func(t *testing.T) {
			require.Equal(t, tc.port, mailPort(&mail.Server{Host: "localhost", Protocol: tc.protocol}))
			require.Equal(t, tc.port, mailPort(&mail.Server{Host: "", Protocol: tc.protocol}))
		})
	}
}

func TestMailPort_PortOfHostWins(t *testing.T) {
	require.Equal(t, "8025", mailPort(&mail.Server{Host: "localhost:8025", Protocol: "smtps"}))
	require.Equal(t, "587", mailPort(&mail.Server{Host: ":587", Protocol: "smtp"}))
}
