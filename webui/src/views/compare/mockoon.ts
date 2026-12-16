import type { CompareTool } from './types'

const mockoon: CompareTool = {
  // Card on /compare
  id: 'mockoon',
  name: 'Mockoon',
  tagline: 'Desktop app and CLI for HTTP mock APIs',
  url: 'https://mockoon.com',
  theyWin: [
    'A desktop app to build and edit mock routes without writing a spec',
    'A CLI and a Docker image run the same mock in CI',
    'Response rules, CRUD routes and Handlebars templating with Faker.js',
    'Proxy mode and recording of proxied traffic',
    'OpenAPI import and export',
  ],
  weWin: [
    'Kafka, MQTT, LDAP, SMTP and IMAP next to HTTP and WebSocket',
    'AsyncAPI support, where Mockoon covers OpenAPI',
    'The OpenAPI or AsyncAPI file is the mock definition, not a separate environment format',
    'JavaScript and TypeScript scripts instead of template helpers and rules',
  ],
  chooseThem: 'You want to click together HTTP mocks in a desktop app, or you need a quick mock without a spec.',
  chooseMokapi: 'You work spec-first, need protocols beyond HTTP and WebSocket, or want scripted behavior that lives in version control and runs in CI.',

  // Page /compare/mockoon
  meta: {
    title: 'Mockoon Alternative: Mokapi vs Mockoon | Mokapi',
    description: 'Looking for a Mockoon alternative? Compare Mokapi and Mockoon on protocols, OpenAPI and AsyncAPI, scripting and license, with a migration example.',
  },
  lead: 'Looking for a Mockoon alternative that also mocks Kafka and LDAP? Here is how the two tools compare.',
  features: {
    protocols: { support: 'partial', note: 'HTTP and WebSocket (since 9.0.0). Kafka, MQTT, LDAP and SMTP are not listed' },
    specDriven: { support: 'partial', note: 'Imports and exports OpenAPI (most of v2 and v3) into its own environment format. No AsyncAPI' },
    runtime: { support: 'yes', note: 'Desktop app, CLI through npm, or a Docker image' },
    scripting: { support: 'partial', note: 'Handlebars templates with Faker.js, response rules and callbacks. No scripting language' },
    dashboard: { support: 'yes', note: 'The desktop app logs requests' },
    recordReplay: { support: 'yes', note: 'Proxy mode and recording of proxied traffic' },
    license: { support: 'yes', note: 'MIT. Team features and cloud deployments need a paid Pro plan' },
    telemetry: { support: 'yes', note: 'None since May 2026 (desktop and web app). The CLI and Docker image never had any' },
    hostedOption: { support: 'yes', note: 'Mockoon Pro offers cloud deployments, also available self-hosted' },
  },
  migration: {
    theirs: {
      title: 'Mockoon environment (abridged, pets.json)',
      language: 'json',
      code: `{
  "uuid": "6c3f9e1a-2b7d-4e58-9a1f-0d4c8b7e5a21",
  "lastMigration": 33,
  "name": "Pets",
  "port": 3000,
  "routes": [
    {
      "uuid": "a41d6c0e-7f2b-4b39-8c55-3e9d1f0b6a72",
      "type": "http",
      "method": "get",
      "endpoint": "pets/:id",
      "responses": [
        {
          "uuid": "d8b2e5f4-1c3a-4a76-b9e0-5f7a2c4d8e13",
          "statusCode": 200,
          "headers": [{ "key": "Content-Type", "value": "application/json" }],
          "body": "{ \\"id\\": {{urlParam 'id'}}, \\"name\\": \\"Rex\\" }",
          "default": true
        }
      ]
    }
  ]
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
    response.data = { id: request.path.id, name: 'Rex' }
  })
}`,
      },
      {
        title: 'Run it',
        language: 'bash',
        code: `mokapi pets.yml pets.js
curl http://localhost:3000/pets/7`,
      },
    ],
  },
  faq: [
    {
      question: 'Is Mokapi an alternative to Mockoon?',
      answer: 'If you use Mockoon to mock HTTP APIs, yes, with a different workflow. Mockoon is a desktop app where you build routes in a UI. Mokapi has no mock editor. You describe the mock in an OpenAPI or AsyncAPI file and optionally a JavaScript file, and watch requests in a browser dashboard. Mokapi also mocks Kafka, MQTT, LDAP, SMTP and IMAP.',
    },
    {
      question: 'Can Mokapi import a Mockoon environment?',
      answer: 'Not directly. Mockoon can export an environment as an OpenAPI file, and Mokapi can load that file. Response rules and Handlebars templates have no OpenAPI equivalent, so you rewrite them as a short JavaScript handler, as in the example above.',
    },
    {
      question: 'Does Mokapi have a desktop app?',
      answer: 'No. Mokapi runs as a command line program or a Docker container and serves a dashboard in the browser. The dashboard shows requests, Kafka and MQTT messages, LDAP operations and received mails. Mocks are edited as files in your editor and are reloaded while Mokapi runs.',
    },
    {
      question: 'Does Mokapi support WebSocket like Mockoon?',
      answer: 'Yes. Mokapi turns an AsyncAPI file into a WebSocket mock server and checks messages against the schemas of your channels. Mockoon documents native WebSocket routes since version 9.0.0, with conversational and streaming modes that you configure in its UI. If you have no AsyncAPI file for your WebSocket API yet, Mockoon is the quicker start.',
    },
  ],
  docs: [
    { title: 'Mock REST APIs with OpenAPI', path: '/docs/http/overview' },
    { title: 'Mock WebSocket APIs', path: '/docs/websocket/overview' },
    { title: 'Scripting HTTP with Mokapi', path: '/docs/http/scripting' },
    { title: 'Installation', path: '/docs/get-started/installation' },
  ],
  lastChecked: '2026-12',
}

export default mockoon
