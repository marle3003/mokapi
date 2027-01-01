declare interface MqttService extends Service {
  topics?: MqttTopic[];
  servers: MqttServer[];
  clients: MqttClient[];
}

declare interface MqttServer {
  name: string;
  host: string;
  protocol: string
  title: string
  summary: string
  description: string;
  tags: MqttTag[]
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- arbitrary JSON from the dashboard API
  configs: { [key: string]: any }
}

declare interface MqttTag {
  name: string
  description: string
}

declare interface MqttTopic extends BaseChannel<MqttMessage> {
  metrics: {
    messages_total: number
    message_timestamp: number
  }
  operations?: MqttOperation[]
}

declare interface MqttOperation {
  name: string
  action: 'send' | 'receive'
  bindings?: MqttOperationBindings
}

// The fields Mokapi knows, plus bindingVersion and unknown fields as written in the AsyncAPI document.
declare interface MqttOperationBindings {
  qos?: number
  retain?: boolean
  messageExpiryInterval?: number | object
  bindingVersion?: string
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- arbitrary JSON from the dashboard API
  [field: string]: any
}

declare interface MqttMessageBindings {
  contentType?: string
  payloadFormatIndicator?: number
  // a topic name or a schema that describes it
  responseTopic?: string | object
  correlationData?: object
  bindingVersion?: string
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- arbitrary JSON from the dashboard API
  [field: string]: any
}

declare interface MqttMessage extends BaseMessage {
  key: SchemaFormat;
  header: SchemaFormat
  bindings?: MqttMessageBindings
}

// The MQTT 5 properties of a published message, only those that are set.
declare interface MqttMessageProperties {
  contentType?: string
  payloadFormatIndicator?: number
  responseTopic?: string
  correlationData?: string
  // instead of correlationData if the bytes are not valid UTF-8
  correlationDataBase64?: string
  messageExpiryInterval?: number
}

declare interface MqttBroker {
  name: string;
  addr: string;
}

declare type MqttEventData = MqttMessageData | MqttRequestLog

declare type MqttEventInfo = MqttMessageInfo | MqttRequestLog

declare interface MqttMessageInfo {
  topic: string
  message: MqttMessage
}

declare interface MqttMessageData extends ValidationDetails {
  topic: string
  message: MqttMessage;
  retain: boolean
  qos: number
  properties?: MqttMessageProperties
  messageId: string
  clientId: string
  script: string
  actions: Action[]
  // why Mokapi rejected the message, a rejected message was not delivered; unset if accepted
  error?: string
}

declare interface MqttMessage {
  value?: string
  binary?: string
}

declare interface MqttClient {
  clientId: string
  address: string
  brokerAddress: string
  protocolVersion: number
}

declare interface MqttRequestLog {
  type: number
  request:  MqttConnectRequest | MqttSubscribeRequest | MqttDisconnecRequest
  response: MqttConnectResponse | MqttSubscribeResponse | undefined
}

declare interface MqttConnectRequest {
  version: number
  cleanSession: boolean
  keepAlive: number
  message?: MqttPublishMessage
  username?: string
  password?: string
}

declare interface MqttPublishMessage {
  qos: number
  retain: bool
  topic: string
  message: string
}

declare interface MqttConnectResponse {
  sessionPresent: boolean
  reasonCode: { code: number, reason: string }
  // why Mokapi refused the connection, unset if accepted
  error?: string
}

declare interface MqttSubscribeRequest {
  messageId: number
  topics: { name: string, qos: number}[]
}

declare interface MqttSubscribeResponse {
  reasonCodes: number[]
}

declare interface MqttDisconnecRequest {
  reason: number
  // set if Mokapi ended the connection, e.g. a packet above maximumPacketSize
  error?: string
}