const app_start = new Date()
app_start.setHours(new Date().getHours() - 2)

import { app } from 'mokapi'

export default function () {
    app.http()
        .operation('metrics', (req, res) => {
            const names = req.query['names']
            res.data = !names ? metrics : metrics.filter(x => names.includes(x.name))
        })
        .operation('metricsType', (req, res) => {
            const type = req.path['type']
            res.data = metrics.filter(x => x.name.startsWith(type + '_'))
        })
}

export const metrics = [
    {
        name: 'app_start_timestamp',
        value:  1652025690 //app_start.getTime() / 1000,// 1652025690,
    },
    {
        name: 'app_memory_usage_bytes',
        value: 52450600
    },
    {
        name: 'app_job_run_total',
        value:  14 // the runs in the job log, see jobs.ts
    },
    {
        name: 'http_requests_total{service="Swagger Petstore",endpoint="/pet",method="POST"}',
        value: 2
    },
    {
        name: 'http_requests_errors_total{service="Swagger Petstore",endpoint="/pet",method="POST"}',
        value: 1
    },
    {
        name: 'http_requests_total{service="Swagger Petstore",endpoint="/pet/findByStatus",method="GET"}',
        value: 2
    },
    {
        name: 'http_requests_errors_total{service="Swagger Petstore",endpoint="/pet/findByStatus",method="POST"}',
        value: 0
    },
    {
        name: 'http_request_timestamp{service="Swagger Petstore",endpoint="/pet",method="POST"}',
        value: 1652235690
    },
    {
        name: 'http_request_timestamp{service="Swagger Petstore",endpoint="/pet/findByStatus",method="POST"}',
        value: 1652237690
    },
    // Kafka
    {
        name: 'kafka_messages_total{service="Kafka World",topic="mokapi.shop.products"}',
        value: 10
    },
    {
        name: 'kafka_message_timestamp{service="Kafka World",topic="mokapi.shop.products"}',
        value: 1652135690
    },
    {
        name: 'kafka_consumer_group_lag{service="Kafka World",group="foo",topic="mokapi.shop.products",partition="0"}',
        value: 10
    },
    // a second group, so that the lag tile has to sum over groups (the Kafka mocks only read group "foo")
    {
        name: 'kafka_consumer_group_lag{service="Kafka World",group="bar",topic="mokapi.shop.products",partition="0"}',
        value: 5
    },
    {
        name: 'kafka_consumer_group_commit{service="Kafka World",group="foo",topic="mokapi.shop.products",partition="0"}',
        value: 1
    },
    {
        name: 'kafka_rebalance_timestamp{service="Kafka World",group="foo"}',
        value: 1652135690
    },
    {
        name: 'kafka_messages_total{service="Kafka World",topic="bar"}',
        value: 1
    },
    {
        name: 'kafka_message_timestamp{service="Kafka World",topic="bar"}',
        value: 0
    },
    {
        name: 'kafka_messages_total{service="Kafka World",topic="mokapi.shop.userSignedUp"}',
        value: 0
    },
    {
        name: 'kafka_message_timestamp{service="Kafka World",topic="mokapi.shop.userSignedUp"}',
        value: 0
    },
    {
        name: 'kafka_messages_total{service="Kafka World",topic="mokapi.shop.avro"}',
        value: 0
    },
    {
        name: 'kafka_message_timestamp{service="Kafka World",topic="mokapi.shop.avro"}',
        value: 1652035690
    },
    {
        name: 'kafka_messages_total{service="Kafka World",topic="orders.{region}.{eventType}",instance="orders.us.created"}',
        value: 1
    },
    {
        name: 'kafka_message_timestamp{service="Kafka World",topic="orders.{region}.{eventType}",instance="orders.us.created"}',
        value: 1676278165
    },
    // Mails
    {
        name: 'mail_mails_total{service="Mail Testserver"}',
        value: 8
    },
    {
        name: 'mail_mail_timestamp{service="Mail Testserver"}',
        value: 1652635690
    },
    {
        name: 'mail_mails_total{service="Mail Second Server"}',
        value: 4
    },
    {
        name: 'mail_mail_timestamp{service="Mail Second Server"}',
        value: 1652635690
    },
    {
        name: 'ldap_requests_total{service="LDAP Testserver"}',
        value: 12
    },
    {
        name: 'ldap_request_timestamp{service="LDAP Testserver"}',
        value: 1652635690
    },
    {
        name: 'ldap_requests_total{service="LDAP Second Server"}',
        value: 3
    },
    {
        name: 'ldap_request_timestamp{service="LDAP Second Server"}',
        value: 1652635690
    },
    // mqtt
    {
        name: 'mqtt_messages_total{service="MQTT Temperature Sensor API",topic="home/livingroom/temperature"}',
        value: 1
    },
    {
        name: 'mqtt_message_timestamp{service="MQTT Temperature Sensor API",topic="home/livingroom/temperature"}',
        value: 1672182690
    },
    {
        name: 'mqtt_messages_total{service="MQTT Temperature Sensor API",topic="sensors/{sensorId}/data",instance="sensors/123/data"}',
        value: 1
    },
    {
        name: 'mqtt_message_timestamp{service="MQTT Temperature Sensor API",topic="sensors/{sensorId}/data",instance="sensors/123/data"}',
        value: 1771058965
    },
    // websocket
    {
        name: 'websocket_messages_total{service="WebSocket Chat API",channel="/chat"}',
        value: 5
    },
    {
        name: 'websocket_message_timestamp{service="WebSocket Chat API",channel="/chat"}',
        value: 1770972720
    },
    {
        name: 'websocket_messages_total{service="WebSocket Chat API",channel="/chats/{chatId}",instance="/chats/1234"}',
        value: 4
    },
    {
        name: 'websocket_message_timestamp{service="WebSocket Chat API",channel="/chats/{chatId}",instance="/chats/1234"}',
        value: 1770972730
    },
    {
        name: 'websocket_messages_total{service="WebSocket Chat API",channel="/chats/{chatId}",instance="/chats/5678"}',
        value: 3
    },
    {
        name: 'websocket_message_timestamp{service="WebSocket Chat API",channel="/chats/{chatId}",instance="/chats/5678"}',
        value: 1770972710
    },
    {
        name: 'websocket_messages_error_total{service="WebSocket Chat API",channel="/chat"}',
        value: 2
    },
    {
        name: 'websocket_messages_error_total{service="WebSocket Chat API",channel="/chats/{chatId}",instance="/chats/1234"}',
        value: 1
    },
    // ldap
    {
        name: 'ldap_search_errors_total{service="LDAP Testserver"}',
        value: 2
    },
    {
        name: 'ldap_search_errors_total{service="LDAP Second Server"}',
        value: 4
    },
]

export function sum(name: string, ...labels: Label[]){
    if (!metrics){
        return 0
    }

    let sum = 0
    for (const metric of metrics) {
        if (!metric.name.startsWith(name)) {
            continue
        }
        
        if (labels.length == 0 || matchLabels(metric, labels)){
            sum += Number(metric.value)
        }
    }  
    return sum
}

export function max(name: string, ...labels: Label[]) {
    if (!metrics){
        return 0
    }

    let max = 0
    for (const metric of metrics) {
        if (!metric.name.startsWith(name)) {
            continue
        }
        
        if (labels.length == 0 || matchLabels(metric, labels)){
            const n = Number(metric.value)
            if (n > max) {
                max = n
            }
        }
    }  
    return max
}

export function filter(name: string, ...labels: Label[]) {
    const result = [];
    if (!metrics){
        return [];
    }

    for (const metric of metrics) {
        if (!metric.name.startsWith(name)) {
            continue
        }
        
        if (labels.length == 0 || matchLabels(metric, labels)){
            result.push(metric)
        }
    }  
    return result;
}

export function parseLabels(metric: { name: string }) {
    const match = metric.name.match(/\{(.+)}/);
    if (!match || match.length < 2 || !match[1]) {
        return {};
    }

    return Object.fromEntries(
        Array.from(
            match[1].matchAll(/(\w+)="([^"]*)"/g),
            m => [m[1], m[2]]
        )
    );
}

function matchLabels(metric: { name: string }, labels: Label[]){
    for (const label of labels){
        const s = `${label.name}="${label.value}"`
        if (!metric.name.includes(s)){
            return false
        }
    }
    return true
}
