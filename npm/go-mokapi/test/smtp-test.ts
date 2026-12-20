import { send, Auth, Message } from "mokapi/mail";

const message: Message = {
  server: "",
  from: [{ address: "alice@mokapi.io" }],
  to: [{ address: "bob@mokapi.io" }],
  messageId: "",
  subject: "A test mail",
  contentType: "text/plain",
  encoding: "utf-8",
  body: "Hello Bob",
  attachments: [],
};
const auth: Auth = { plain: { username: "alice", password: "secret" } };

// @ts-expect-error
send();
// @ts-expect-error
send("smtp://foo.bar");
send("smtp://foo.bar", message);
send("smtp://foo.bar", message, auth);
send("smtp://foo.bar", message, { login: { username: "alice", password: "secret" } });
send("smtp://foo.bar", message, undefined, {});
send("smtp://foo.bar", message, undefined, { timeout: 3000 });
send("smtp://foo.bar", message, auth, { timeout: "3s" });
// @ts-expect-error
send("smtp://foo.bar", message, undefined, { timeout: true });
// @ts-expect-error
send("smtp://foo.bar", message, 123);
