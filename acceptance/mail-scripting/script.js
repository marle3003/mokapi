// The mail scripting page (docs/mail/scripting.md) shows this script.
import { app, every } from 'mokapi'

export default function() {
    // An HTTP request sends a mail, like the notification of a backend
    app.http().post('/password-reset', (req, res) => {
        app.mail().send({
            from: [{ address: 'support@example.com' }],
            to: [{ address: 'alice@example.com' }],
            subject: 'Reset your password',
            body: 'Use the link to choose a new password.'
        })
        res.statusCode = 204
    })

    // A mail is already in the INBOX when the mock starts
    app.mail().send({
        from: [{ address: 'bob@example.com' }],
        to: [{ address: 'alice@example.com' }],
        subject: 'Welcome',
        body: 'Nice to have you on board.'
    })

    // A job sends a mail every 10 seconds, the first one when the script runs
    every('10s', () => {
        app.mail().send({
            from: [{ address: 'support@example.com' }],
            to: [{ address: 'alice@example.com' }],
            subject: 'Daily digest',
            body: 'Nothing new today.'
        })
    })

    // A handler changes mails to bob before they are stored
    app.mail().mailbox('bob@example.com').message((mail) => {
        mail.subject = `[mock] ${mail.subject}`
    })

    // A handler answers every mail to support. Use sendAsync() in a handler, and
    // send the reply to the sender, not to support, so the handler doesn't answer itself
    app.mail().mailbox('support@example.com').message(async (mail) => {
        await app.mail().sendAsync({
            from: [{ address: 'support@example.com' }],
            to: mail.from,
            subject: `Re: ${mail.subject}`,
            body: 'We received your request.'
        })
    })

    // Test-only, not part of the page: answers 'ready' once the script has run completely
    app.http().get('/sim/ready', (req, res) => {
        res.body = 'ready'
    })
}
