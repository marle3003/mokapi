import { app, delay } from "mokapi";

app.http().get("/foo", (req, res) => {});
app.http().get("/foo", () => {}).post("/foo", () => {});
app.http().route("").get(() => {}).post(() => {});
app.api("title").http().get("", (req, res) => {});
app.http().api("title").use((req, res) => {});
app.api("title").http().use((req, res) => {});
app.http().custom("/foo", () => {});
app.http().get("", () => {}, { track: true });
// @ts-expect-error
app.http().get("", () => {}, { track: 123 });
app.http().get("", () => {}, { priority: 123 });
// @ts-expect-error
app.http().get("", () => {}, { priority: true });
app.http().get("", () => {}, { tags: { foo: "bar" } });
// @ts-expect-error
app.http().get("", () => {}, { tags: true });
// @ts-expect-error
app.http().route(123);
// @ts-expect-error
app.http().put(123, () => {});
// @ts-expect-error
app.http().route("").put("", () => {});
app.http().use((req, res) => {
    const operationId = req.operationId;
    // @ts-expect-error
    const id: number = req.operationId;
    res.data = {};
    res.body = "";
    // @ts-expect-error
    res.body = {};
    res.stopPropagation();
    res.context.foo = "bar";
    res.context = {};
});

app.http().post("/chat", async (req, res) => {
    const stream = res.stream();
    stream.send({ event: "chunk", data: { content: "Hello" } });
    await delay(100);
    stream.send({ data: "[DONE]" });
    // @ts-expect-error
    const s: string = res.stream();
    // @ts-expect-error
    stream.send();
    // @ts-expect-error
    stream.close();
});

app.http().post("/users/{userId}/orders", (req, res) => {
    const notified: number = app.http().send("/users/7/events", { event: "order.created", data: "42" });
    const scoped: number = app.api("title").http().send("/users/7/events", "text");
    const routed: number = app.http().route("/users/{userId}/events").send({ event: "ping" });
    // @ts-expect-error
    app.http().send(123, {});
    // @ts-expect-error
    app.http().send("/users/7/events");
    // @ts-expect-error
    const s: string = app.http().send("/users/7/events", {});
    // @ts-expect-error
    app.http().route("/users/{userId}/events").send();
    // @ts-expect-error
    const r: string = app.http().route("/users/{userId}/events").send({});
});

app.http().get("/users/{userId}/events", (req, res) => {
    res.stream({ keepOpen: true }).send({ event: "hello", data: "hi" });
    res.stream({ keepOpen: false });
    res.stream({});
    // @ts-expect-error
    res.stream({ keepOpen: "yes" });
    // @ts-expect-error
    res.stream("keepOpen");
    // @ts-expect-error
    res.stream({ keepOpne: true });
});
