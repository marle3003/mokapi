import type { CompareTool } from './types'

const microcks: CompareTool = {
  // Card on /compare
  id: 'microcks',
  name: 'Microcks',
  tagline: 'CNCF project for spec-driven mocking and contract testing',
  url: 'https://microcks.io',
  note: `The main difference for async protocols: <strong>Mokapi is the broker</strong>. It implements Kafka, MQTT and WebSocket itself. <strong>Microcks connects to a broker</strong>. For Kafka, MQTT, AMQP, NATS, Google Pub/Sub and SQS/SNS it needs a broker or cloud service that you run. The Uber distribution of Microcks is the exception, it uses WebSocket for simple one-to-one communication.`,
  theyWin: [
    'CNCF incubating project with open governance',
    'Imports OpenAPI, AsyncAPI, gRPC, GraphQL, Postman collections and SoapUI projects',
    'Contract conformance testing against a real implementation is built in',
    'Async mocks for Kafka, MQTT, AMQP, NATS, Google Pub/Sub and SQS/SNS',
    'Deployment options for Docker Compose, Kubernetes (operator and Helm) and Docker Desktop',
  ],
  weWin: [
    'No broker to run: Kafka, MQTT and WebSocket are implemented in Mokapi itself',
    'Simpler deployment: one binary or one container, no database or identity service',
    'SOAP: operations and a WSDL endpoint can be modeled in an OpenAPI file, so SOAP clients can discover and call the mock without WSDL tooling',
    'LDAP, SMTP and IMAP, which are not in the Microcks docs',
    'JavaScript and TypeScript scripts instead of Groovy dispatchers and template expressions',
  ],
  chooseThem: 'You need gRPC or GraphQL mocks, native SoapUI tooling, contract conformance tests, or you already run Kafka or other brokers that the mocks should publish to.',
  chooseMokapi: 'You want a complete multi-protocol mock from a single container without brokers or a database, or you need LDAP or SMTP.',

  // Page /compare/microcks
  meta: {
    title: 'Microcks Alternative: Mokapi vs Microcks | Mokapi',
    description: 'Looking for a Microcks alternative? Compare Mokapi and Microcks on brokers, deployment, protocols, scripting and license, with a migration example.',
  },
  lead: 'Looking for a Microcks alternative that needs no brokers or database? Here is how the two tools compare.',
  features: {
    protocols: { support: 'yes', note: 'REST, SOAP, gRPC and GraphQL. Async over Kafka, MQTT, AMQP, NATS, Google Pub/Sub and SQS/SNS. LDAP and SMTP are not listed' },
    specDriven: { support: 'yes', note: 'OpenAPI, AsyncAPI, gRPC, GraphQL and Postman collections. Examples in the spec define the responses' },
    runtime: { support: 'partial', note: 'Server application with a MongoDB database, run with Docker Compose or Kubernetes. Async mocks need your brokers' },
    scripting: { support: 'partial', note: 'Groovy dispatcher scripts and {{ }} template expressions' },
    dashboard: { support: 'yes', note: 'Web UI with a dashboard page and test results' },
    recordReplay: { support: 'no', note: 'Mocks come from imported artifacts and examples, not from recorded traffic' },
    license: { support: 'yes', note: 'Apache 2.0, CNCF incubating project' },
    telemetry: { support: 'yes', note: 'No usage tracking mentioned. OpenTelemetry export is off by default' },
    hostedOption: { support: 'no', note: 'Self-hosted, no hosted service mentioned in the docs' },
  },
  migration: {
    theirs: {
      title: 'OpenAPI with examples for Microcks (pets.yml)',
      language: 'yaml',
      code: `openapi: 3.0.0
info:
  title: Pets API
  version: 1.0.0
paths:
  /pets/{id}:
    get:
      operationId: getPet
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: integer
          examples:
            rex:
              value: 1
            luna:
              value: 2
      responses:
        '200':
          description: The pet
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Pet'
              examples:
                rex:
                  value:
                    id: 1
                    name: Rex
                luna:
                  value:
                    id: 2
                    name: Luna
components:
  schemas:
    Pet:
      type: object
      properties:
        id:
          type: integer
        name:
          type: string`,
    },
    mokapi: [
      {
        title: 'Add to pets.yml',
        language: 'yaml',
        code: `servers:
  - url: http://localhost:3000`,
      },
      {
        title: 'Script (pets.js): pick the example by ID',
        language: 'javascript',
        code: `import { app } from 'mokapi'

export default function () {
  const pets = {
    1: { id: 1, name: 'Rex' },
    2: { id: 2, name: 'Luna' }
  }

  app.http().get('/pets/{id}', (request, response) => {
    const pet = pets[request.path.id]
    if (pet) {
      response.data = pet
    }
  })
}`,
      },
      {
        title: 'Run it',
        language: 'bash',
        code: `mokapi pets.yml pets.js
curl http://localhost:3000/pets/2`,
      },
    ],
  },
  faq: [
    {
      question: 'Is Mokapi an alternative to Microcks?',
      answer: 'For mocking OpenAPI and AsyncAPI based APIs, yes. Mokapi also covers LDAP and mail, and it starts as a single binary or container. Microcks is the better fit if you need gRPC or GraphQL mocks, SoapUI projects or its contract conformance tests, none of which Mokapi offers.',
    },
    {
      question: 'Can Mokapi use the examples I wrote for Microcks?',
      answer: 'Yes, the OpenAPI file works as it is. Mokapi returns the response examples of the spec. With several named examples it picks one per request unless a script chooses, as in the example above. Mokapi does not use Microcks extensions such as x-microcks-operation, so dispatcher rules need a JavaScript handler instead.',
    },
    {
      question: 'Does Mokapi need a database or a message broker?',
      answer: 'No. Mokapi runs without a database and without an identity service. For Kafka and MQTT it implements the broker side itself, so your application connects to Mokapi directly and you do not run a Kafka cluster or an MQTT broker for the mock.',
    },
    {
      question: 'Does Mokapi do contract testing like Microcks?',
      answer: 'Not in the same way. Microcks runs conformance tests against a real implementation. Mokapi validates requests and responses against your OpenAPI or AsyncAPI file while it mocks, and it can sit in front of a real backend through a forwarding script, so contract violations show up as errors. It has no test runner or test report.',
    },
  ],
  docs: [
    { title: 'Mock Kafka with AsyncAPI', path: '/docs/kafka/overview' },
    { title: 'Mock MQTT with AsyncAPI', path: '/docs/mqtt/overview' },
    { title: 'Mock REST APIs with OpenAPI', path: '/docs/http/overview' },
    { title: 'Docker and Docker Compose', path: '/docs/configuration/use-cases/docker' },
  ],
  lastChecked: '2026-12',
}

export default microcks
