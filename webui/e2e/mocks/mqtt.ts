import { sum, max, metrics } from './metrics';
import { on } from 'mokapi';
import { describeConfig } from './helpers';
import { serviceFiles } from './service-files';

const Measurement = {
  type: 'object',
  properties: {
    sensorId: { type: 'string' },
    temperature: { type: 'number', format: 'float' },
    unit: { type: 'string', enum: ['celsius', 'fahrenheit'] },
    timestamp: { type: 'string', format: 'date-time' },
  },
};

// the text of the event and of its failure, one line
const invalidMeasurement = "2 validation errors: /temp: invalid type, expected number but got string (type); /timestamp: string 'yesterday' does not match format 'date-time' (format)"

const sensorsTag = { name: 'sensors', description: 'Measurements of the temperature sensors' }
const homeTag = { name: 'home', description: 'Rooms of the house' }

export const clusters = [
  {
    name: 'MQTT Temperature Sensor API',
    description:
      'API for an MQTT-based temperature sensor. The sensor publishes measurement data and receives configuration commands.',
    version: '1.0.0',
    contact: {
      name: 'mokapi',
      url: 'https://www.mokapi.io',
      email: 'info@mokapi.io',
    },
    servers: [
      {
        name: 'Broker',
        host: 'localhost:1883',
        tags: [
          {
            name: 'env:test',
            description: 'This environment is for running internal tests',
          },
        ],
        description: 'Development server',
        configs: {
          clientId: 'temperature-dashboard',
          cleanSession: true,
          keepAlive: 60,
          sessionExpiryInterval: 3600,
          maximumPacketSize: 1200,
          lastWill: { topic: 'sensors/status', qos: 1, message: 'offline', retain: true },
          bindingVersion: '0.2.0',
        },
      },
    ],
    topics: [
      {
        name: 'sensors/{sensorId}/data',
        tags: [sensorsTag],
        messages: {
          TemperaturePayload: {
            name: 'TemperaturePayload',
            title: 'Temperature Payload',
            payload: { 
              schema: {
                type: 'object',
                properties: {
                  temp: {
                    type: 'number'
                  },
                  timestamp: {
                    type: 'string',
                    format: 'date-time'
                  }
                }
              }
            },
            contentType: 'application/json',
          },
        },
        parameters: ['sensorId'],
        instances: [
          {
            name: 'sensors/123/data',
            parameters: {
              sensorId: '123'
            },
          },
          {
            name: 'sensors/456/data',
            parameters: {
              sensorId: '456'
            },
          }
        ]
      },
      {
        name: 'home/livingroom/temperature',
        tags: [sensorsTag, homeTag],
        summary: 'Channel for messages FROM the sensor (Publish)',
        messages: {
          TemperatureMeasurement: {
            name: 'TemperatureMeasurement',
            title: 'Temperature Measurement',
            payload: { schema: Measurement },
            contentType: 'application/json',
            bindings: {
              contentType: 'application/json',
              payloadFormatIndicator: 1,
              responseTopic: 'home/livingroom/temperature/ack',
              correlationData: { type: 'string', format: 'uuid' },
              bindingVersion: '0.2.0',
            },
          },
        },
        // not sorted, the dashboard sorts them
        operations: [
          {
            name: 'receiveMeasurement',
            action: 'receive',
          },
          {
            name: 'publishMeasurement',
            action: 'send',
            bindings: { qos: 1, retain: true, messageExpiryInterval: 60 },
          },
        ],
        bindings: {
          qos: 1,
          retain: false,
        },
      },
    ],
    metrics: metrics.filter((x) => x.name.includes('mqtt')),
    clients: [
      { clientId: 'mqtt-client-2', address: '127.0.0.1:83374', brokerAddress: 'localhost:1883', protocolVersion: 5 },
      { clientId: 'mqtt-client-1', address: '127.0.0.1:83374', brokerAddress: 'localhost:1883', protocolVersion: 4 }
    ]
  },
];

export default async function () {
  on('http', function (request, response) {
    switch (request.operationId) {
      case 'serviceMqtt':
        response.data = {
          name: clusters[0].name,
          description: clusters[0].description,
          version: clusters[0].version,
          contact: clusters[0].contact,
          servers: clusters[0].servers,
          topics: clusters[0].topics.map(x => {
              return {
                  name: x.name,
                  ...('title' in x  ? { title: x.title } : {}),
                  ...('summary' in x ? { summary: x.summary } : {}),
                  ...('description' in x ? { description: x.description } : {}),
                  ...('tags' in x ? { tags: x.tags } : {}),
                  messages: x.messages,
                  ...('operations' in x ? { operations: x.operations } : {}),
                  ...('parameters' in x ? { parameters: x.parameters} : {}),
                  ...('instances' in x ? { instances: x.instances?.map((i) => (
                    {
                      ...i,
                      metrics: {
                        messages_total: sum('mqtt_messages_total', { name: 'service', value: clusters[0].name }, { name: 'topic', value: x.name }, { name: 'instance', value: i.name }),
                        message_timestamp: max('mqtt_message_timestamp', { name: 'service', value: clusters[0].name }, { name: 'topic', value: x.name }, { name: 'instance', value: i.name })
                      },
                    }
                  )) } : {}),
                  metrics: {
                    messages_total: sum('mqtt_messages_total', { name: 'service', value: clusters[0].name }, { name: 'topic', value: x.name }),
                    message_timestamp: max('mqtt_message_timestamp', { name: 'service', value: clusters[0].name }, { name: 'topic', value: x.name })
                  },
              }
          }),
          clients: clusters[0].clients,
          configs: [describeConfig(serviceFiles.mqtt)]
        }
    }
  });
}

// event data differs per type (message, request), handlers read the fields of the type they filter for
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export const events: { id: string, traits: Record<string, string>, time: string, causedBy?: string, failure?: EventFailure, data: any }[] = [
  {
    id: '9f8bd24d-1480-4d2d-a1b4-f022aeddeaf8',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'message',
      topic: 'home/livingroom/temperature',
      clientId: 'mqtt-client-1',
    },
    time: '2026-02-13T09:49:25.482366+01:00',
    data: {
      topic: 'home/livingroom/temperature',
      messageId: 'TemperatureMeasurement',
      message: {
        value: JSON.stringify({
          sensorId: '12345',
          temperature: 30.0,
          unit: 'celsius',
          timestamp: '2026-02-13T09:49:25.482366+01:00'
        }),
      },
      clientId: 'mqtt-client-1',
      qos: 0,
      retain: false,
    },
  },
  {
    id: '0d39cc83-2eda-4b36-9645-107186ae401d',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'message',
      topic: 'sensors/{sensorId}/data',
      instance: 'sensors/123/data',
      sensorId: '123',
      clientId: 'mqtt-client-2',
    },
    time: '2026-02-14T09:49:25.482366+01:00',
    data: {
      topic: 'sensors/123/data',
      messageId: 'TemperaturePayload',
      message: {
        value: JSON.stringify({
          temp: 33,
          timestamp: '2026-02-14T09:49:25.482366+01:00'
        }),
      },
      clientId: 'mqtt-client-2',
    },
  },
  {
    id: '93834ead-6c61-47eb-8068-c269fb3f606b',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'request',
      clientId: 'mqtt-client-2',
    },
    time: '2026-02-14T09:49:25.482366+01:00',
    data: {
      type: 1,
      request: {
        version: 5,
        cleanSession: true,
        keepAlive: 60,
        message: {
          qos: 1,
          retain: true,
          topic: 'sensors/123/data',
          message: '{"temp":33,"timestamp":"2026-02-14T09:49:25.482366+01:00}"}'
        }
      },
      response: {
        sessionPresent: false,
        reasonCode: { reason: 'Success', code: 0 }
      }
    },
  },
  {
    id: '8897df7c-c3bb-4e57-8bbe-ef5a1f71d978',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'request',
      clientId: 'mqtt-client-2',
    },
    time: '2026-02-14T09:49:25.482366+01:00',
    data: {
      type: 8,
      request: {
        messageId: 1234,
        topics: [ { name: 'sensors/123/data', qos: 1 } ]
      },
      response: {
        reasonCodes: [ 1 ]
      }
    },
  },
  {
    id: '469a585e-9254-4c05-bbb6-3369fde147a9',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'request',
      clientId: 'mqtt-client-2',
    },
    time: '2026-02-14T09:49:25.482366+01:00',
    data: {
      type: 14,
      request: {
        reason: 0
      }
    },
  },
  // Requests Mokapi refused or ended because of a binding, as the REST API lists them (error next to
  // the reason code, a DISCONNECT of the server with reason 149 and an error). Of mqtt-client-1,
  // whose request log has no other entry.
  {
    id: '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b11',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'request',
      clientId: 'mqtt-client-1',
    },
    time: '2026-02-16T09:00:00.000000+01:00',
    failure: { status: 'Rejected', reason: "will topic 'home/other' does not match lastWill topic 'sensors/status' of server Broker" },
    data: {
      type: 1,
      request: {
        version: 5,
        cleanSession: true,
        keepAlive: 60,
        message: {
          qos: 1,
          retain: true,
          topic: 'home/other',
          message: 'offline'
        }
      },
      response: {
        sessionPresent: false,
        reasonCode: { reason: 'topic name invalid', code: 144 },
        error: "will topic 'home/other' does not match lastWill topic 'sensors/status' of server Broker"
      }
    },
  },
  {
    id: '5d2c8f0e-7a41-4c36-b1d4-2e9a6f3c0b12',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'request',
      clientId: 'mqtt-client-1',
    },
    time: '2026-02-16T09:05:00.000000+01:00',
    failure: { status: 'Rejected', reason: 'packet size 2048 exceeds maximumPacketSize 1200 of server Broker' },
    data: {
      type: 14,
      request: {
        reason: 149,
        error: 'packet size 2048 exceeds maximumPacketSize 1200 of server Broker'
      }
    },
  },
  ...mqttMessageEvents([
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a01', time: '2026-02-15T08:00:00.000000+01:00', topic: 'home/livingroom/temperature', clientId: 'mqtt-client-2', retain: true, temperature: 21.5 },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a02', time: '2026-02-15T08:01:00.000000+01:00', topic: 'sensors/{sensorId}/data', instance: 'sensors/456/data', clientId: 'mqtt-client-1', temp: 18 },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a03', time: '2026-02-15T08:02:00.000000+01:00', topic: 'sensors/{sensorId}/data', instance: 'sensors/123/data', clientId: 'mqtt-client-1', temp: 34 },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a04', time: '2026-02-15T08:03:00.000000+01:00', topic: 'home/livingroom/temperature', clientId: 'mqtt-client-1', temperature: 22.0, withActions: true },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a05', time: '2026-02-15T08:04:00.000000+01:00', causedBy: '00000000-0000-4000-8000-00000000dead', topic: 'sensors/{sensorId}/data', instance: 'sensors/456/data', clientId: 'mqtt-client-2', temp: 19 },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a06', time: '2025-05-01T09:00:00.001000+00:00', causedBy: '7001', topic: 'home/livingroom/temperature', clientId: 'mokapi-script', temperature: 23.5, script: 'examples/mqtt-sensor.js' },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a07', time: '2025-05-01T09:00:00.002000+00:00', causedBy: '7001', topic: 'sensors/{sensorId}/data', instance: 'sensors/123/data', clientId: 'mqtt-client-2', temp: 35 },
    {
      id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a08', time: '2026-02-15T08:07:00.000000+01:00', topic: 'home/livingroom/temperature', clientId: 'mqtt-client-1', temperature: 24.0, qos: 1,
      properties: {
        contentType: 'application/json',
        payloadFormatIndicator: 1,
        responseTopic: 'home/livingroom/temperature/ack',
        correlationData: 'req-7',
        messageExpiryInterval: 60,
      },
    },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a09', time: '2023-02-14T10:11:00.014000+01:00', causedBy: 'cff487df-1fe0-4e1b-b0f6-e599bc61283c', topic: 'sensors/{sensorId}/data', instance: 'sensors/456/data', clientId: 'mqtt-client-1', temp: 20 },
    { id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a0a', time: '2023-02-14T10:11:02.000000+01:00', causedBy: 'dd000011-0000-4000-8000-000000000011', topic: 'home/livingroom/temperature', clientId: 'mqtt-client-2', temperature: 24.5 },
  ]),
  // A message rejected by its schema: it matches no message, so it has no messageId
  {
    id: '3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a0b',
    traits: {
      namespace: 'mqtt',
      name: 'MQTT Temperature Sensor API',
      type: 'message',
      topic: 'sensors/{sensorId}/data',
      instance: 'sensors/456/data',
      clientId: 'mqtt-client-1',
    },
    time: '2023-02-12T08:57:00.000000+01:00',
    failure: { status: 'Rejected', reason: invalidMeasurement },
    data: {
      topic: 'sensors/456/data',
      messageId: '',
      message: { value: '{"temp":"warm","timestamp":"yesterday"}' },
      clientId: 'mqtt-client-1',
      qos: 0,
      retain: false,
      error: invalidMeasurement,
      validationErrors: [
        { path: '/temp', keyword: 'type', message: 'invalid type, expected number but got string' },
        { path: '/timestamp', keyword: 'format', message: "string 'yesterday' does not match format 'date-time'" },
      ],
    },
  },
];

// the MQTT 5 properties as the REST API lists them, correlationDataBase64 instead of
// correlationData if the bytes aren't valid UTF-8
interface MqttMessageProperties {
  contentType?: string
  payloadFormatIndicator?: number
  responseTopic?: string
  correlationData?: string
  correlationDataBase64?: string
  messageExpiryInterval?: number
}

interface MqttMessageSeed {
  id: string
  time: string
  topic: string
  // the concrete topic name of a template topic
  instance?: string
  clientId: string
  temp?: number
  temperature?: number
  retain?: boolean
  qos?: number
  properties?: MqttMessageProperties
  withActions?: boolean
  script?: string
  // id of the event that caused the message, see the Timeline
  causedBy?: string
}

// Message events of the Temperature Sensor API with fixed ids and times, appended after the
// first events so that their order doesn't change.
function mqttMessageEvents(seeds: MqttMessageSeed[]) {
  return seeds.map((seed) => {
    const isTemplate = seed.instance !== undefined
    return {
      id: seed.id,
      ...(seed.causedBy ? { causedBy: seed.causedBy } : {}),
      traits: {
        namespace: 'mqtt',
        name: 'MQTT Temperature Sensor API',
        type: 'message',
        topic: seed.topic,
        ...(isTemplate ? { instance: seed.instance } : {}),
        clientId: seed.clientId,
      },
      time: seed.time,
      data: {
        topic: seed.instance ?? seed.topic,
        messageId: isTemplate ? 'TemperaturePayload' : 'TemperatureMeasurement',
        message: {
          value: JSON.stringify(isTemplate
            ? { temp: seed.temp, timestamp: seed.time }
            : { sensorId: '12345', temperature: seed.temperature, unit: 'celsius', timestamp: seed.time }),
        },
        clientId: seed.clientId,
        qos: seed.qos ?? 0,
        retain: seed.retain ?? false,
        ...(seed.properties ? { properties: seed.properties } : {}),
        ...(seed.script ? { script: seed.script } : {}),
        ...(seed.withActions ? {
          actions: [
            {
              duration: 20,
              tags: {
                name: 'mqtt sensor',
                file: 'examples/mqtt-sensor.js',
                fileKey: 'f4f1d0a3-6a3b-4f6e-8a55-1b6b8c2d9e11',
                event: 'mqtt',
              },
              logs: [{ level: 'info', message: 'mqtt handler called' }],
            },
          ],
        } : {}),
      },
    }
  })
}
