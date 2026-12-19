import { app, MqttEventMessage, MqttPublishResult, MqttTopicRouter } from "mokapi";

const topic: MqttTopicRouter = app.mqtt().topic("foo");
topic.publish({ data: 123 });
topic.publish({ value: {} });
topic.publish({ value: "foo" });
topic.publish({}, {
    result: (r: MqttPublishResult): void => {
        const s: string = r.api;
    },
});
topic.publish({ data: 123 }, { retry: { initialRetryTime: 1000 } });
topic.message((m: MqttEventMessage) => {
    m.value = "foo";
    // @ts-expect-error
    m.api = "";
});

app.mqtt().message((m: MqttEventMessage) => {
    m.value = "";
});
app.mqtt().publish("topic", {});
app.mqtt().publish("topic", {});
app.mqtt().publish("topic", {}, { retry: { factor: 10 } });
// @ts-expect-error
app.mqtt().publish("topic", {}, { retry: { factor: "" } });
app.mqtt().publishAsync("topic", {}).then(k => k.publish("topic", {}));

app.mqtt().publish("topic", { messageId: "alarm" });
app.mqtt().publish("topic", { messageId: "alarm", data: { level: "critical" }, retain: true });
app.mqtt().topic("topic").publish({ messageId: "alarm" });
// @ts-expect-error
app.mqtt().publish("topic", { messageId: 1 });

app.mqtt().publish("topic", {
    qos: 1,
    messageExpiryInterval: 60,
    contentType: "text/plain",
    responseTopic: "topic/reply",
    correlationData: "request-1",
});
// @ts-expect-error
app.mqtt().publish("topic", { qos: 3 });
// @ts-expect-error
app.mqtt().publish("topic", { messageExpiryInterval: "60" });
// @ts-expect-error
app.mqtt().publish("topic", { correlationData: 1 });

app.mqtt().message((m: MqttEventMessage) => {
    const qos: 0 | 1 | 2 = m.qos;
    const expiry: number | null = m.messageExpiryInterval;
    m.messageExpiryInterval = 30;
    m.messageExpiryInterval = null;
    m.contentType = "text/plain";
    m.responseTopic = "topic/reply";
    m.correlationData = "";
    // @ts-expect-error
    m.qos = 1;
    // @ts-expect-error
    m.correlationData = 1;
});
