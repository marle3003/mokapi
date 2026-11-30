package acceptance

import (
	"bytes"
	"fmt"
	"mokapi/config/static"
	"mokapi/smtp/smtptest"
	"mokapi/try"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/stretchr/testify/require"
)

// MailScriptingSuite runs the files of the mail scripting page (docs/mail/scripting.md)
// unchanged and checks them with a real SMTP and IMAP client, as a mock developer would.
// All tests share one Mokapi and its mailboxes, so every test looks for the subject of its own mail.
type MailScriptingSuite struct {
	BaseSuite
	httpPort, smtpPort, imapPort int
}

func (suite *MailScriptingSuite) SetupSuite() {
	t := suite.T()
	suite.httpPort, suite.smtpPort, suite.imapPort = try.GetFreePort(), try.GetFreePort(), try.GetFreePort()
	ports := map[string]int{"HTTP": suite.httpPort, "SMTP": suite.smtpPort, "IMAP": suite.imapPort}

	// The directory provider runs the script several times at startup, one run per file it
	// reads (with the CLI it runs once). Startup mails therefore exist more than once, which
	// is why the schedule test counts the digests at its start.
	// The ports are only known at runtime.
	dir := t.TempDir()
	for _, file := range []string{"mail.yml", "openapi.yml", "script.js"} {
		content, err := os.ReadFile(filepath.Join("mail-scripting", file))
		require.NoError(t, err)
		for name, port := range ports {
			content = bytes.ReplaceAll(content, []byte("__"+name+"__"), []byte(fmt.Sprint(port)))
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), content, 0o600))
	}

	cfg := static.NewConfig()
	cfg.Api.Port = try.GetFreePort()
	cfg.Providers.File.Directories = []static.FileConfig{{Path: dir}}
	suite.initCmd(cfg)

	waitForScript(t, fmt.Sprintf("http://127.0.0.1:%d", suite.httpPort))
	try.WaitFor(t, func() bool { return isListening(suite.smtpPort) })
	try.WaitFor(t, func() bool { return isListening(suite.imapPort) })
}

// sendMail sends a mail over SMTP as the owner of the from address. The mailboxes of the
// page have a username, so the sender has to authenticate.
func (suite *MailScriptingSuite) sendMail(from, to, subject string) {
	username, _, _ := strings.Cut(from, "@")
	err := smtptest.SendMail(from, to, smtpUrl(suite.smtpPort),
		smtptest.WithPlainAuth(username, "secret"),
		smtptest.WithSubject(subject),
		smtptest.WithBody("body of "+subject))
	suite.Require().NoError(err)
}

// inbox returns the From and Subject headers of every mail in the INBOX of the mailbox owner,
// one entry per mail, e.g. "from: <support@example.com>\r\nsubject: Welcome\r\n\r\n".
func (suite *MailScriptingSuite) inbox(username string) []string {
	suite.T().Helper()
	// Mokapi's IMAP server returns header names and values in lowercase, so compare in lowercase
	headers := fetchInboxHeaders(suite.T(), suite.imapPort, username, "secret", "from subject")
	for i, header := range headers {
		headers[i] = strings.ToLower(header)
	}
	return headers
}

// mailsWithSubject returns the mails of an INBOX whose Subject header is exactly subject.
func (suite *MailScriptingSuite) mailsWithSubject(username, subject string) []string {
	var found []string
	for _, header := range suite.inbox(username) {
		if strings.Contains(header, "subject: "+strings.ToLower(subject)+"\r\n") {
			found = append(found, header)
		}
	}
	return found
}

// waitForMails waits until the INBOX has at least count mails with the subject and returns them.
func (suite *MailScriptingSuite) waitForMails(username, subject string, count int) []string {
	var found []string
	try.WaitFor(suite.T(), func() bool {
		found = suite.mailsWithSubject(username, subject)
		return len(found) >= count
	})
	return found
}

// TestHttpRequestSendsMail verifies that POST /password-reset delivers the notification mail
// of the backend into alice's INBOX.
func (suite *MailScriptingSuite) TestHttpRequestSendsMail() {
	try.Request(suite.T(), http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/password-reset", suite.httpPort),
		nil, nil, try.HasStatusCode(http.StatusNoContent))

	mails := suite.waitForMails("alice", "Reset your password", 1)

	require.Contains(suite.T(), mails[0], "support@example.com")
}

// TestMailboxesFilledAtStartup verifies that alice's INBOX has the welcome mail without
// any request, because the script sends it when it runs.
func (suite *MailScriptingSuite) TestMailboxesFilledAtStartup() {
	mails := suite.mailsWithSubject("alice", "Welcome")

	require.NotEmpty(suite.T(), mails)
	require.Contains(suite.T(), mails[0], "bob@example.com")
}

// TestMailsArriveOnSchedule verifies that every() delivers another mail while the test runs.
// The digests that are already there come from the run at load (and from script reloads
// while the files are read), so only a new one proves that the job fired.
func (suite *MailScriptingSuite) TestMailsArriveOnSchedule() {
	before := len(suite.mailsWithSubject("alice", "Daily digest"))
	suite.Require().NotZero(before, "the job runs once when the script loads")

	mails := suite.waitForMails("alice", "Daily digest", before+1)

	require.Contains(suite.T(), mails[0], "support@example.com")
}

// TestHandlerChangesIncomingMail verifies that bob's INBOX stores the mail with the changed
// subject and that mails to other mailboxes stay as they were sent.
func (suite *MailScriptingSuite) TestHandlerChangesIncomingMail() {
	suite.sendMail("alice@example.com", "bob@example.com", "Hello Bob")

	suite.waitForMails("bob", "[mock] Hello Bob", 1)
	require.Empty(suite.T(), suite.mailsWithSubject("bob", "Hello Bob"))
	for _, header := range suite.inbox("alice") {
		require.NotContains(suite.T(), header, "subject: [mock]")
	}
}

// TestAutoReplyAnswersSender verifies that the sender gets exactly one reply per mail and that
// the reply doesn't trigger another one in the mailbox of support. A second mail afterwards
// proves that no late reply to the first one follows, without waiting for a fixed time.
func (suite *MailScriptingSuite) TestAutoReplyAnswersSender() {
	suite.sendMail("alice@example.com", "support@example.com", "Help")
	replies := suite.waitForMails("alice", "Re: Help", 1)
	require.Contains(suite.T(), replies[0], "support@example.com")

	suite.sendMail("alice@example.com", "support@example.com", "Help 2")
	suite.waitForMails("alice", "Re: Help 2", 1)

	require.Len(suite.T(), suite.mailsWithSubject("alice", "Re: Help"), 1)
	require.Len(suite.T(), suite.mailsWithSubject("alice", "Re: Help 2"), 1)
	require.Len(suite.T(), suite.mailsWithSubject("support", "Help"), 1)
	require.Empty(suite.T(), suite.mailsWithSubject("support", "Re: Help"))
}
