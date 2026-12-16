import type { CompareTool } from './types'

const prism: CompareTool = {
  // Card on /compare
  id: 'prism',
  name: 'Prism',
  tagline: "Stoplight's OpenAPI mock server and validation proxy",
  url: 'https://github.com/stoplightio/prism',
  theyWin: [
    'Starts an HTTP mock from an OpenAPI document with one command and no configuration',
    'A validation proxy (prism proxy) that checks real traffic against the spec',
    'Reads OpenAPI 2.0, 3.0 and 3.1 as well as Postman Collections',
    'Picks a response per request with the Prefer header or query parameters',
  ],
  weWin: [
    'AsyncAPI support, which Prism does not list',
    'Kafka, MQTT, WebSocket, LDAP, SMTP and IMAP, where Prism mocks HTTP APIs',
    'SOAP: operations and a WSDL endpoint can be modeled in an OpenAPI file and served by Mokapi',
    'JavaScript scripting for behavior that static examples and generated values cannot express',
    'A dashboard that lists requests, messages and mails',
  ],
  chooseThem: 'You want a quick HTTP mock or a validation proxy from an OpenAPI file and nothing else to set up.',
  chooseMokapi: 'You need AsyncAPI, protocols beyond HTTP, SOAP, or scripted behavior.',

  // Page /compare/prism
  meta: {
    title: 'Prism Alternative: Mokapi vs Prism | Mokapi',
    description: 'Looking for a Prism alternative? Compare Mokapi and Stoplight Prism on AsyncAPI, protocols, scripting and license, with a migration example.',
  },
  lead: 'Looking for a Prism alternative that also handles AsyncAPI and scripting? Stoplight Prism and Mokapi both start from your spec. Here is how they differ.',
  features: {
    protocols: { support: 'partial', note: 'HTTP only, as mock server and as validation proxy' },
    specDriven: { support: 'partial', note: 'OpenAPI 2.0, 3.0, 3.1 and Postman Collections. AsyncAPI is not listed' },
    runtime: { support: 'yes', note: 'npm (Node.js 18.20.1 or later), Docker image or a standalone binary' },
    scripting: { support: 'no', note: 'No scripts. Responses come from the spec, the Prefer header and the -d flag' },
    dashboard: { support: 'no', note: 'Command line only, verbose logging with -v' },
    recordReplay: { support: 'no', note: 'prism proxy forwards and validates but does not record. Recording is a roadmap item in the README' },
    license: { support: 'yes', note: 'Apache 2.0' },
    telemetry: { support: 'yes', note: 'None mentioned in the docs' },
    hostedOption: { support: 'no', note: 'Prism is a CLI that you run yourself' },
  },
  migration: {
    theirs: {
      title: 'OpenAPI file for Prism (pets.yml)',
      language: 'yaml',
      code: `# Run with: prism mock pets.yml
openapi: 3.0.0
info:
  title: Pets
  version: 1.0.0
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
              example:
                id: 1
                name: Rex`,
    },
    mokapi: [
      {
        title: 'Add to pets.yml (Prism listens on 4010 by default)',
        language: 'yaml',
        code: `servers:
  - url: http://localhost:4010`,
      },
      {
        title: 'Run it',
        language: 'bash',
        code: `mokapi pets.yml
curl http://localhost:4010/pets/1`,
      },
      {
        title: 'Optional script (pets.js): return the requested ID',
        language: 'javascript',
        code: `import { app } from 'mokapi'

export default function () {
  app.http().get('/pets/{id}', (request, response) => {
    response.data = { id: request.path.id, name: 'Rex' }
  })
}`,
      },
    ],
  },
  faq: [
    {
      question: 'Is Mokapi an alternative to Prism?',
      answer: "If you use Prism to mock an HTTP API from an OpenAPI file, yes. Mokapi reads the same file. It also mocks AsyncAPI-based APIs (Kafka, MQTT, WebSocket), LDAP and mail, and it runs JavaScript handlers. Mokapi has no prism proxy command, but a script can forward requests to a backend while Mokapi validates the responses against your spec.",
    },
    {
      question: 'Can I reuse my Prism OpenAPI file in Mokapi?',
      answer: 'Yes. The file stays as it is, apart from a servers entry if you want to keep port 4010. Mokapi uses the example or examples of a response when there is one. The docs list OpenAPI 3.0 and Swagger 2.0, while Prism also reads OpenAPI 3.1 and Postman Collections.',
    },
    {
      question: 'Does Mokapi have a dynamic mode like prism mock -d?',
      answer: 'Mokapi generates data from the schema on every request when a response has no example, so the values change with each call. If you want fixed values for some requests, add an example to the spec or set response.data in a JavaScript handler. Mokapi checks a response set by a handler against the schema.',
    },
    {
      question: 'Does Mokapi validate requests like Prism?',
      answer: 'Yes. Mokapi checks path and query parameters and the request body against the OpenAPI file and rejects a request that does not match, for example a string for an integer path parameter, with 400 Bad Request.',
    },
  ],
  docs: [
    { title: 'Mock REST APIs with OpenAPI', path: '/docs/http/overview' },
    { title: 'Generate Realistic Test Data', path: '/docs/get-started/test-data' },
    { title: 'Mock Kafka with AsyncAPI', path: '/docs/kafka/overview' },
    { title: 'Installation', path: '/docs/get-started/installation' },
  ],
  lastChecked: '2026-12',
}

export default prism
