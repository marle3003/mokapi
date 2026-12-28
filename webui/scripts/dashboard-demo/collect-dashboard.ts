import fs from 'fs/promises'
import { withoutLocalPaths } from './local-paths.ts'

const baseUrl = 'http://localhost:8080';
const output = '../../public/website/demo'

export async function collectDashboard() {
  if (! await directoryExists(output)) {
    fs.mkdir(output)
  }

  const endpoints = {
    info: { path: '/api/info', loader: loadJson },
    services: { path: '/api/services' , loader: loadJson },
    metrics: { path: '/api/metrics?q=app', loader: loadJson },
    'service_Swagger Petstore': { path: '/api/services/http/Swagger%20Petstore', loader: loadJson },
    'service_Swagger Petstore_operations': { path: '/api/services/http/Swagger%20Petstore/operations', loader: loadJson },
    'service_Swagger Petstore_webhook_newUser': { path: '/api/services/http/Swagger%20Petstore/webhooks?name=newUser', loader: loadJson },
    'service_Swagger Petstore_bruno': { path: '/api/services/http/Swagger%20Petstore/bruno.yaml', loader: load },
    
    'service_Kafka Order Service API': { path: '/api/services/kafka/Kafka%20Order%20Service%20API', loader: loadJson },
    'service_Kafka Order Service API_channel_order-topic': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/channels/order-topic', loader: loadJson },
    'service_Kafka Order Service API_topic_order-topic': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/topics/order-topic', loader: loadJson },
    'service_Kafka Order Service API_channel_user-events': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/channels/user-events', loader: loadJson },
    'service_Kafka Order Service API_topic_user-events': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/topics/user-events', loader: loadJson },
    'service_Kafka Order Service API_channel_shipments.{region}.updates': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/channels/shipments.{region}.updates', loader: loadJson },
    'service_Kafka Order Service API_topic_shipments.eu.updates': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/topics/shipments.eu.updates', loader: loadJson },
    'service_Kafka Order Service API_topic_shipments.us.updates': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/topics/shipments.us.updates', loader: loadJson },

    'service_Kafka Order Service API_group_order-status-group-100': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/groups/order-status-group-100', loader: loadJson },
    'service_Kafka Order Service API_client_consumer-1': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/clients/consumer-1', loader: loadJson },
    'service_Kafka Order Service API_client_producer-1': { path: '/api/services/kafka/Kafka%20Order%20Service%20API/clients/producer-1', loader: loadJson },
    
    'service_Mail Server': { path: '/api/services/mail/Mail%20Server', loader: loadJson },
    
    'service_HR Employee Directory': { path: '/api/services/ldap/HR%20Employee%20Directory', loader: loadJson },
    
    'service_Smart Home MQTT API': { path: '/api/services/mqtt/Smart%20Home%20MQTT%20API', loader: loadJson },
    
    'service_WebSocket Chat API': { path: '/api/services/websocket/WebSocket%20Chat%20API', loader: loadJson },
    events: { path: '/api/events?size=1000', loader: fetchEvents },
    'mailbox_alice.johnson@example.com': { path: '/api/services/mail/Mail%20Server/mailboxes/alice.johnson@example.com', loader: loadJson },
    'mailbox_bob.miller@example.com': { path: '/api/services/mail/Mail%20Server/mailboxes/bob.miller@example.com', loader: loadJson },
    jobs: { path: '/api/jobs', loader: loadJson },
    configs: { path: '/api/configs', loader: loadConfigs },
    system_memory: { path: '/api/system/memory', loader: loadJsonWithoutLocalPaths },
    system_config: { path: '/api/system/config', loader: loadJsonWithoutLocalPaths },
  }

  const snapshot: Record<string, unknown> = {}

  for (const [key, obj] of Object.entries(endpoints)) {
    const url = baseUrl + obj.path;
    await obj.loader(url, key, snapshot);
  }

  await fs.writeFile(output + '/dashboard.json', JSON.stringify(snapshot, null, 2));
}

async function load(url: string, key: string, snapshot: Record<string, unknown>) {
  const res = await fetch(url)
  snapshot[key] = await res.text()
}

async function loadJson(url: string, key: string, snapshot: Record<string, unknown>) {
  snapshot[key] = await fetchJson(url)
}

// The demo is public, the two answers of the System view must not name the directories of the recording machine.
async function loadJsonWithoutLocalPaths(url: string, key: string, snapshot: Record<string, unknown>) {
  snapshot[key] = withoutLocalPaths(await fetchJson(url), key)
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- JSON of the dashboard API is stored as is in the snapshot
async function fetchJson(url: string): Promise<any> {
    try {
      const res = await fetch(url);
      if (!res.ok) {
        const text = await res.text()
        throw new Error(res.statusText + ': ' + text)
      }
      return await res.json()
    } catch(e) {
        console.error(`request ${url} failed: ${e}`)
    }
}

async function directoryExists(path: string) {
  try {
    const stats = await fs.stat(path);
    return stats.isDirectory();
  } catch {
    return false
  }
}

async function fetchEvents(url: string, key: string, snapshot: Record<string, unknown>) {
  const page = await fetchJson(url);

  // the list omits stream messages, they are only returned when asked for by the id of their request
  const messages = [];
  for (const event of page.items) {
    if (event.traits.namespace === 'http' && event.data.response?.eventCount > 0) {
      const stream = await fetchJson(`${baseUrl}/api/events?size=1000&traits[streamId]=${event.id}`);
      messages.push(...stream.items)
    }
  }
  page.items.push(...messages)
  snapshot[key] = page.items

  const mails = [];
  for (const event of page.items) {
    const detail = await fetchJson(`${baseUrl}/api/events/${event.id}`);
    snapshot['event_'+event.id] = detail
    
    // a rejected mail is only an event, it has no stored message
    if (event.traits.namespace !== 'mail' || !event.data.messageId) {
      continue;
    }

    const url = `${baseUrl}/api/services/mail/messages/${event.data.messageId}`
    const mail = await fetchJson(url);
    mails.push(mail)

    if (mail.data.attachments) {
      for (const attach of mail.data.attachments) {
        const data = await fetchBinary(`${baseUrl}/api/services/mail/messages/${event.data.messageId}/attachments/${attach.name}`);
        const filename = getFilenameWithRegex(attach.contentType);
        await fs.writeFile(`${output}/${filename}`, data);
      }
    }
  }
  snapshot['mails'] = mails
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- a failed request is logged and yields undefined, callers write the result as is
async function fetchBinary(url: string): Promise<any> {
    try {
      const res = await fetch(url);
      if (!res.ok) {
        const text = await res.text()
        throw new Error(res.statusText + ': ' + text)
      }
      const arrayBuffer = await res.arrayBuffer();
      return Buffer.from(arrayBuffer);
    } catch(e) {
        console.error(`request ${url} failed: ${e}`)
    }
}

function getFilenameWithRegex(contentType: string) {
    const match = contentType.match(/name=([^;]+)/);
    if (match && match[1]) {
        return match[1];
    }
    return null;
}

async function loadConfigs(url: string, key: string, snapshot:  Record<string, unknown>) {
    const configs = await fetchJson(url);
    snapshot[key] = configs;

    for (const config of configs) {
      const data = await fetchBinary(`${baseUrl}/api/configs/${config.id}/data`);
      // by id: two files can have the same name
      await fs.writeFile(`${output}/${config.id}`, data);
    }
}