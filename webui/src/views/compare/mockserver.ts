import type { CompareTool } from './types'

const mockserver: CompareTool = {
  // Card on /compare
  id: 'mockserver',
  name: 'MockServer',
  tagline: 'Java-based mock, proxy and recording server for HTTP and gRPC',
  url: 'https://www.mock-server.com',
  theyWin: [
    'Mock, proxy and record in one tool, with verification of the requests it received',
    'Client libraries for Java, JavaScript, Python, Ruby, Go, .NET, Rust and PHP',
    'HTTP/2, experimental HTTP/3 and gRPC',
    'Expectations can be created from an OpenAPI file, with flexible request matching',
  ],
  weWin: [
    'Kafka, MQTT, WebSocket, LDAP, SMTP and IMAP next to HTTP',
    'AsyncAPI support for event-driven APIs',
    'Handlers in plain JavaScript or TypeScript. MockServer runs JavaScript templates on GraalVM',
    'A single Go binary that starts with one command',
  ],
  chooseThem: 'You need a mock, proxy and recorder for HTTP or gRPC in one tool, or you want to set expectations from test code in Java, Python or another client language.',
  chooseMokapi: 'You need Kafka, MQTT, LDAP or SMTP, you work from AsyncAPI, or you want one spec-driven mock with JavaScript handlers.',

  // Page /compare/mockserver
  meta: {
    title: 'MockServer Alternative: Mokapi vs MockServer | Mokapi',
    description: 'Looking for a MockServer alternative? Compare Mokapi and MockServer on protocols, OpenAPI support, scripting and license, with a migration example.',
  },
  lead: 'Looking for a MockServer alternative that is driven by your OpenAPI file and also mocks Kafka and LDAP? Here is how the two tools compare.',
  features: {
    protocols: { support: 'partial', note: 'HTTP/1.1, HTTP/2, HTTP/3 (experimental), HTTPS and gRPC. Kafka, MQTT, LDAP and SMTP are not listed' },
    specDriven: { support: 'partial', note: 'Expectations from an OpenAPI or Swagger file, responses generated from the schema. No AsyncAPI' },
    runtime: { support: 'partial', note: 'Java 17 or later (JAR, Maven), a Docker image that bundles a JVM, Homebrew, or a JVM-less binary bundle' },
    scripting: { support: 'partial', note: 'Response templates in Mustache, Velocity or JavaScript (GraalVM), plus callbacks' },
    dashboard: { support: 'yes', note: 'Built-in web dashboard with live logs, active expectations and recorded traffic' },
    recordReplay: { support: 'yes', note: 'Proxies and records requests and responses, then replays them' },
    license: { support: 'yes', note: 'Apache 2.0' },
    telemetry: { support: 'partial', note: 'Optional anonymous dashboard analytics in the official distributions, with an opt-out' },
    hostedOption: { support: 'no', note: 'Self-hosted, no SaaS account needed' },
  },
  migration: {
    theirs: {
      title: 'MockServer expectation',
      language: 'json',
      code: `{
  "httpRequest": { "method": "GET", "path": "/pets/1" },
  "httpResponse": {
    "statusCode": 200,
    "headers": { "Content-Type": ["application/json"] },
    "body": "{ \\"id\\": 1, \\"name\\": \\"Rex\\" }"
  }
}`,
    },
    mokapi: [
      {
        title: 'OpenAPI (pets.yml)',
        language: 'yaml',
        code: `openapi: 3.0.0
info:
  title: Pets
  version: 1.0.0
servers:
  - url: http://localhost:3000
paths:
  /pets/{id}:
    get:
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: integer
      responses:
        '200':
          description: The pet
          content:
            application/json:
              schema:
                type: object
                properties:
                  id:
                    type: integer
                  name:
                    type: string
        '404':
          description: Pet not found`,
      },
      {
        title: 'Script (pets.js)',
        language: 'javascript',
        code: `import { app } from 'mokapi'

export default function () {
  app.http().get('/pets/{id}', (request, response) => {
    if (request.path.id === 1) {
      response.data = { id: 1, name: 'Rex' }
    } else {
      // MockServer answers 404 when no expectation matches
      response.statusCode = 404
    }
  })
}`,
      },
      {
        title: 'Run it',
        language: 'bash',
        code: `mokapi pets.yml pets.js
curl -i http://localhost:3000/pets/1`,
      },
    ],
  },
  faq: [
    {
      question: 'Is Mokapi a MockServer alternative?',
      answer: 'For HTTP mocking, yes. Both tools can start from an OpenAPI file, and both can run handlers or templates for dynamic responses. Mokapi adds Kafka, MQTT, WebSocket, LDAP, SMTP and IMAP and reads AsyncAPI. MockServer has gRPC, HTTP/3 and client libraries in several languages, which Mokapi does not.',
    },
    {
      question: 'Does Mokapi record and replay like MockServer?',
      answer: 'There is no built-in proxy recorder. A Mokapi script can forward a request to a real backend with the fetch function and write the request and response to a file, and a second script can answer from that file. The Mokapi blog has a worked example. MockServer does this without extra code.',
    },
    {
      question: 'Do I need Java to run Mokapi?',
      answer: 'No. Mokapi is a single Go binary, also available through npm and as a Docker image. MockServer needs Java 17 or later, unless you use its Docker image or a binary bundle.',
    },
    {
      question: 'Can I set up mocks from test code like with a MockServer client?',
      answer: 'Mokapi has no client library that creates expectations at runtime. You describe the mock in an OpenAPI or AsyncAPI file and a script, start Mokapi once, and your tests call it. A script can keep state, so a test can change what a later request returns.',
    },
  ],
  docs: [
    { title: 'Mock REST APIs with OpenAPI', path: '/docs/http/overview' },
    { title: 'Scripting HTTP with Mokapi', path: '/docs/http/scripting' },
    { title: 'Mock Kafka with AsyncAPI', path: '/docs/kafka/overview' },
    { title: 'Installation', path: '/docs/get-started/installation' },
  ],
  lastChecked: '2026-12',
}

export default mockserver
