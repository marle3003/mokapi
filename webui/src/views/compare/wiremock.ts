import type { CompareTool } from './types'

const wiremock: CompareTool = {
  // Card on /compare
  id: 'wiremock',
  name: 'WireMock',
  tagline: 'HTTP mock server for Java and the JVM, with record and playback',
  url: 'https://wiremock.org',
  theyWin: [
    'Runs as a library inside JUnit tests (JUnit 5, JUnit 4 or plain Java)',
    'Detailed request matching and Handlebars response templating',
    'Records traffic from a real API and plays it back, with fault and latency injection',
    'gRPC and GraphQL support through extensions',
    'Large user base: the docs cite over 5 million downloads per month',
  ],
  weWin: [
    'Kafka, MQTT, WebSocket, LDAP, SMTP and IMAP next to HTTP',
    'Starts from an OpenAPI or AsyncAPI file, so there are no stubs to write by hand',
    'Single Go binary, no JVM required',
    'Scripts in JavaScript or TypeScript instead of Java extensions',
  ],
  chooseThem: "You're in a Java project and want WireMock as a library inside your JUnit tests, or you rely on record and playback for HTTP.",
  chooseMokapi: 'You need to mock more than HTTP, or you want mocks that follow your OpenAPI or AsyncAPI file instead of hand-written stubs.',

  // Page /compare/wiremock
  meta: {
    title: 'WireMock Alternative: Mokapi vs WireMock | Mokapi',
    description: 'Looking for a WireMock alternative? Compare Mokapi and WireMock on protocols, OpenAPI support, scripting and license, with a migrated mapping.',
  },
  lead: 'Looking for a WireMock alternative that also mocks Kafka and LDAP? Here is how the two tools compare.',
  features: {
    protocols: { support: 'partial', note: 'HTTP-based protocols, gRPC and GraphQL through extensions, WebSockets in beta. Kafka, MQTT and LDAP are not listed' },
    specDriven: { support: 'no', note: 'Stubs are JSON mappings or Java code. OpenAPI is listed as a WireMock Cloud capability' },
    runtime: { support: 'partial', note: 'Needs a JVM. Standalone JAR, Docker image or a library in your tests' },
    scripting: { support: 'partial', note: 'Handlebars templates and Java extensions, no scripting language' },
    dashboard: { support: 'partial', note: 'Administration API under /__admin/. The docs mention a recorder page' },
    recordReplay: { support: 'yes', note: 'Proxies to a real API and records the stubs, or snapshots received requests' },
    license: { support: 'yes', note: 'Apache 2.0' },
    telemetry: { support: 'yes', note: 'None mentioned in the docs' },
    hostedOption: { support: 'yes', note: 'WireMock Cloud, a commercial SaaS' },
  },
  migration: {
    theirs: {
      title: 'WireMock mapping (mappings/get-pet.json)',
      language: 'json',
      code: `{
  "request": { "method": "GET", "urlPath": "/pets/1" },
  "response": {
    "status": 200,
    "jsonBody": { "id": 1, "name": "Rex" },
    "headers": { "Content-Type": "application/json" }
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
                    type: string`,
      },
      {
        title: 'Script (pets.js)',
        language: 'javascript',
        code: `import { app } from 'mokapi'

export default function () {
  app.http().get('/pets/{id}', (request, response) => {
    // Pet 1 is fixed, all other IDs get generated data
    if (request.path.id === 1) {
      response.data = { id: 1, name: 'Rex' }
    }
  })
}`,
      },
      {
        title: 'Run it',
        language: 'bash',
        code: `mokapi pets.yml pets.js
curl http://localhost:3000/pets/1`,
      },
    ],
  },
  faq: [
    {
      question: 'Is Mokapi a WireMock alternative?',
      answer: "For HTTP mocking from the command line, yes. You describe the API in an OpenAPI file, and Mokapi answers with generated data or with the responses your JavaScript handlers return. The difference is the scope: Mokapi also mocks Kafka, MQTT, WebSocket, LDAP, SMTP and IMAP. It doesn't run inside a JUnit test the way the WireMock library does, and it has no gRPC or GraphQL support.",
    },
    {
      question: 'Can Mokapi import WireMock mappings?',
      answer: 'No. There is no importer for WireMock JSON mappings. A mapping becomes a path in an OpenAPI file, and a fixed response becomes a small handler that sets response.data, as in the example above. Mappings that only return a static body can often be replaced by an example in the OpenAPI file.',
    },
    {
      question: 'Does Mokapi need a JVM?',
      answer: 'No. Mokapi is a single Go binary. You can also install it with npm or run the Docker image. Because it runs as its own process, your Java tests call it over HTTP instead of starting it in the JVM.',
    },
    {
      question: 'Can Mokapi record and replay traffic like WireMock?',
      answer: 'Not with a built-in recorder. A Mokapi script can forward requests to a real backend with the fetch function and write the request and response pairs to a file, then answer from that file later. You write that script yourself, while WireMock ships a recorder.',
    },
  ],
  docs: [
    { title: 'Mock REST APIs with OpenAPI', path: '/docs/http/overview' },
    { title: 'Scripting HTTP with Mokapi', path: '/docs/http/scripting' },
    { title: 'Installation', path: '/docs/get-started/installation' },
  ],
  lastChecked: '2026-12',
}

export default wiremock
