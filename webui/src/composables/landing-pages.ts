// The protocol landing pages (/http, /kafka, ...) have no Markdown. Their description is shared by
// the page (meta description) and the card of the "Related" block.
export const landingPages = {
  http: {
    path: '/http',
    cardTitle: 'HTTP mock server',
    description: `Spin up an open-source HTTP mock server instantly from your OpenAPI specifications. Validate REST requests, simulate edge cases, and automate your testing.`,
  },
  kafka: {
    path: '/kafka',
    cardTitle: 'Kafka mock',
    description: `Mock Kafka topics from AsyncAPI specs. Test event-driven systems with realistic messages without waiting for real producers.`,
  },
  ldap: {
    path: '/ldap',
    cardTitle: 'LDAP mock server',
    description: `Spin up a lightweight LDAP mock server instantly. Test authentication flows, directory queries, and user roles locally or in CI without Active Directory.`,
  },
  mail: {
    path: '/mail',
    cardTitle: 'SMTP mock server',
    description: `Fake SMTP server for testing: capture the mails your app sends, read them over IMAP or in the dashboard, and reject mails with rules. Runs locally or in CI.`,
  },
  mqtt: {
    path: '/mqtt',
    cardTitle: 'MQTT mock broker',
    description: `Mock MQTT brokers and topics from AsyncAPI specs. Test IoT and pub/sub systems with realistic messages without running a real broker.`,
  },
  websocket: {
    path: '/websocket',
    cardTitle: 'WebSocket mock server',
    description: `Mock WebSocket servers from AsyncAPI specs. Test real-time apps with validated messages, rooms, and scripted replies, without a real backend.`,
  },
}
