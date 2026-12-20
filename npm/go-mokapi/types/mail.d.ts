/**
 * Sends an email message to an SMTP server for delivery. Throws an error if the
 * delivery fails or runs into the timeout.
 * @param server Host to which the message is to be sent.
 * @param message a Message object containing email details
 * @param auth Optional credentials for the SMTP server.
 * @param options Optional settings of this call.
 * @example
 * send('smtp://localhost:25', message)
 * @example
 * // With credentials and a timeout of 10 seconds
 * send('smtp://localhost:25', message, { plain: { username: 'alice', password: 'secret' } }, { timeout: '10s' })
 */
export function send(server: string, message: Message, auth?: Auth, options?: SendOptions): void;

/**
 * Credentials for the SMTP server. Set either `plain` or `login`.
 */
export interface Auth {
    /** Authenticate with the PLAIN mechanism */
    plain?: {
        identity?: string;
        username: string;
        password: string;
    };

    /** Authenticate with the LOGIN mechanism */
    login?: {
        username: string;
        password: string;
    };
}

/**
 * Settings of a `send()` call.
 */
export interface SendOptions {
    /**
     * Maximum time to wait for the delivery to complete, including connecting
     * and the whole SMTP conversation. Default timeout is 60 seconds ("60s").
     * The type can also be a number, in which case Mokapi interprets it as
     * milliseconds. A value of 0 or less turns the limit off.
     * @default "60s"
     * @example
     * send(server, message, undefined, { timeout: '5m' })
     * @example
     * // Timeout as milliseconds
     * send(server, message, undefined, { timeout: 3000 })
     */
    timeout?: number | string;
}

/**
 * Represents an email message.
 */
export interface Message {
    /** SMTP server hostname */
    server: string;

    /** The envelope sender address */
    sender?: Address;

    /** The `From` header addresses */
    from: Address[];

    /** The primary recipients */
    to: Address[];

    /** The `Reply-To` header addresses */
    replyTo?: Address[];

    /** Carbon copy recipients */
    cc?: Address[];

    /** Blind carbon copy recipients */
    bcc?: Address[];

    /** Unique message ID */
    messageId: string;

    /** Message ID of the email being replied to */
    inReplyTo?: string;

    /** The date and time the message was created */
    time?: Date;

    /** The subject line of the email */
    subject: string;

    /** MIME type of the message body (e.g., `text/plain` or `text/html`) */
    contentType: string;

    /** Content encoding (e.g., `utf-8`, `base64`) */
    encoding: string;

    /** Main body text of the message */
    body: string;

    /** List of file attachments */
    attachments: Attachment[];
}

/**
 * Represents an email address with an optional display name.
 */
export interface Address {
    /** Optional display name (e.g., "John Doe") */
    name?: string;

    /** Email address (e.g., "john@example.com") */
    address: string;
}

/**
 * Represents an email attachment.
 */
export interface Attachment {
    /** File name of the attachment */
    name: string;

    /** MIME type of the attachment (e.g., `application/pdf`) */
    contentType: string;

    /** File data as binary content */
    data: Uint8Array;
}
