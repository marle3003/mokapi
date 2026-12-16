// Data shape of the comparison pages (/compare/<tool>) and of the tool cards on /compare.
// One file per tool lives next to this one; see wiremock.ts for a complete example.

export const featureRows = [
  'protocols',
  'specDriven',
  'runtime',
  'scripting',
  'dashboard',
  'recordReplay',
  'license',
  'telemetry',
  'hostedOption',
] as const

export type FeatureRow = typeof featureRows[number]

// The first column of the feature table
export const featureLabels: Record<FeatureRow, string> = {
  protocols: 'Protocols',
  specDriven: 'Spec-driven (OpenAPI, AsyncAPI)',
  runtime: 'Runtime and install',
  scripting: 'Scripting',
  dashboard: 'Dashboard',
  recordReplay: 'Record and replay',
  license: 'License',
  telemetry: 'Telemetry',
  hostedOption: 'Hosted option',
}

export type FeatureCell = {
  support: 'yes' | 'no' | 'partial'
  note?: string
}

// Languages registered in @/plugins/highlight
export type SnippetLanguage = 'json' | 'yaml' | 'javascript' | 'bash'

export type Snippet = {
  title: string
  language: SnippetLanguage
  code: string
}

// What a tool card on /compare shows
export type ToolCard = {
  // Same as the file name, also the URL: /compare/<id>
  id: string
  name: string
  tagline: string
  url: string
  // HTML, shown in a box above the lists
  note?: string
  theyWin: string[]
  weWin: string[]
  chooseThem: string
  chooseMokapi: string
}

export type CompareTool = ToolCard & {
  // Page /compare/<id>: title contains "alternative" or "Mokapi vs", description 70-160 characters
  meta: { title: string, description: string }
  lead: string
  // The column of the other tool, the Mokapi column is mokapiFeatures
  features: Record<FeatureRow, FeatureCell>
  migration: { theirs: Snippet, mokapi: Snippet[] }
  // 3-5 questions
  faq: { question: string, answer: string }[]
  // Links to the matching Mokapi docs, path starts with /docs
  docs: { title: string, path: string }[]
  // Month the claims were checked against the tool's documentation, 'YYYY-MM'
  lastChecked: string
}

// The Mokapi column is the same on every comparison page.
export const mokapiFeatures: Record<FeatureRow, FeatureCell> = {
  protocols: { support: 'yes', note: 'HTTP, Kafka, MQTT, WebSocket, LDAP, SMTP and IMAP. No gRPC or GraphQL' },
  specDriven: { support: 'yes', note: 'Mocks start from an OpenAPI or AsyncAPI file' },
  runtime: { support: 'yes', note: 'Single Go binary, npm, Docker. No JVM' },
  scripting: { support: 'yes', note: 'JavaScript and TypeScript' },
  dashboard: { support: 'yes', note: 'Requests, messages and mails in the browser' },
  recordReplay: { support: 'partial', note: 'No built-in recorder. A script can forward requests to a backend and record them' },
  license: { support: 'yes', note: 'MIT' },
  telemetry: { support: 'yes', note: 'None, works offline' },
  hostedOption: { support: 'no', note: 'Runs locally or in your own CI' },
}
