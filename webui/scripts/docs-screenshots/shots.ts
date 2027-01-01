import type { Locator, Page } from '@playwright/test'
import {
  fillFilter,
  filterWithChip,
  logOf,
  openFilter,
  openFirstClientRequest,
  openRow,
  openTab,
  selectJson,
  withBrokenDemoFile,
  type LogNames,
} from './steps.ts'

export type Shot = {
  /** what `--only` matches (substring of name or file) */
  name: string
  /** target below docs/, e.g. http/dashboard-request-log.png */
  file: string
  url: string
  /** brings the page into the state to capture and waits until its data is visible */
  steps?: (page: Page) => Promise<void>
  clip?: (page: Page) => Promise<{ x: number; y: number; width: number; height: number }>
  viewport?: { width: number; height: number }
  /** 2 by default; 1 for images shown at their pixel size */
  deviceScaleFactor?: number
  /** used by the website, not by a docs page: `file` points out of docs/ and `--check` doesn't expect a reference */
  website?: boolean
}

// the detail panel is docked beside the view: below 860 px for list and panel it covers the view, so
// a log with a panel needs more width than the default 1400 px
const wide = { width: 1600, height: 900 }

const dashboard = '/dashboard'
// target of the website shots, relative to docs/
const website = '../webui/public/website'

// ---- get-started/dashboard.md and running.md ----

async function overviewLoaded(page: Page) {
  await page.getByRole('table', { name: 'Problems' }).locator('tbody tr').first().waitFor()
  await page.getByRole('navigation', { name: 'Protocols' }).getByRole('link').first().waitFor()
}

const petstore = 'Swagger%20Petstore'
const petstoreUrl = `${dashboard}/http/services/${petstore}`

const httpLog: LogNames = { log: 'Recent Requests', panel: 'Request details' }
// the login without a password: the row and the panel show why Mokapi rejected it
const rejectedRequest = (rows: Locator) => rows.filter({ hasText: 'parameter is required' })
const streamLog: LogNames = { log: 'Recent Streams', panel: 'Request details' }
const jobLog: LogNames = { log: 'Recent Jobs', panel: 'Job details' }

// The list of a service (paths, webhooks) on the left and the overview of the service on the right
async function serviceListLoaded(page: Page, noun: string) {
  await page.getByRole('region', { name: noun, exact: true }).getByRole('link').first().waitFor()
  await page.getByTestId('service-version').waitFor()
}

// A job of the Jobs page on the right side, with its facts and its runs. A job with fewer than two runs has no bars.
async function openJob(page: Page, name: string) {
  await page.getByRole('list', { name: 'Jobs' }).getByRole('link', { name: new RegExp(`^${name}`) }).click()
  await page.getByRole('heading', { name: 'Runs', exact: true }).waitFor()
  await page.getByRole('table', { name: jobLog.log }).locator('tbody tr').first().waitFor()
  await page.waitForLoadState('networkidle')
}

const getStarted: Shot[] = [
  {
    name: 'overview',
    file: 'get-started/dashboard-overview-mock-api.png',
    url: dashboard,
    steps: overviewLoaded,
  },
  {
    name: 'search',
    file: 'get-started/dashboard-search.png',
    url: dashboard,
    viewport: { width: 1400, height: 900 },
    steps: async (page) => {
      // the failed requests, among them the login without a password that Mokapi rejected: its row says why
      await overviewLoaded(page)
      await page.getByRole('navigation', { name: 'Activity bar' }).getByRole('button', { name: 'Search' }).click()
      const input = page.getByRole('textbox', { name: 'Search' })
      await input.fill('+statusCode:>=400 +type:event')
      await input.press('Enter')
      const recorded = page.getByRole('region', { name: 'Recorded' })
      await recorded.getByRole('link').filter({ hasText: 'parameter is required' }).first().click()
      await page.getByRole('region', { name: 'Request details' }).waitFor()
      await page.waitForLoadState('networkidle') // the panel loads the details of the selected request
    },
  },
  {
    name: 'http-endpoints-by-tag',
    file: 'get-started/dashboard-http-endpoints-by-tag.png',
    url: petstoreUrl,
    viewport: { width: 1400, height: 860 },
    steps: async (page) => {
      await openTab(page, 'Paths')
      await page.getByRole('button', { name: 'By tag' }).click()
      await page.getByRole('region', { name: 'Paths', exact: true }).getByRole('heading', { level: 3 }).first().waitFor()
      await page.getByTestId('service-version').waitFor()
    },
  },
  {
    name: 'dashboard-timeline',
    file: 'get-started/dashboard-timeline.png',
    url: `${dashboard}/timeline`,
    viewport: wide,
    steps: async (page) => {
      // the chains with effects, the order chain open: the order request of the Petstore script with its two Kafka messages
      await page.getByRole('region', { name: 'Timeline', exact: true }).getByRole('button', { name: 'With effects' }).click()
      const entry = page
        .getByRole('table', { name: 'Chains' })
        .locator('tbody tr')
        .filter({ hasText: '/store/order' })
        .filter({ hasText: 'Kafka' })
        .first()
      await entry.getByRole('cell').first().click()
      const chain = page.getByRole('region', { name: 'Chain', exact: true })
      await chain.getByRole('list', { name: 'Events of the chain' }).getByRole('listitem').nth(2).waitFor()
      await page.waitForLoadState('networkidle') // the details of the selected event load
    },
  },
  {
    name: 'jobs-log-panel',
    file: 'get-started/dashboard-jobs-log-panel.png',
    url: `${dashboard}/jobs`,
    steps: async (page) => {
      // the stock sync, whose third run logged an error: its run on the right, the runs of the job on the left
      await openJob(page, 'stock sync')
      const run = page.getByRole('table', { name: jobLog.log }).locator('tbody tr').filter({ hasText: 'warehouse API did not answer' })
      await run.first().getByRole('cell').first().click()
      await page.getByRole('region', { name: jobLog.panel }).getByRole('heading', { name: 'Logs' }).waitFor()
      await page.waitForLoadState('networkidle') // the panel loads the details of the selected run
    },
  },
  {
    name: 'job-details',
    file: 'get-started/dashboard-job-details.png',
    url: `${dashboard}/jobs`,
    steps: async (page) => {
      // the stock sync has used all its runs: its facts, the bars with the failed run and the runs of the job
      await openJob(page, 'stock sync')
    },
  },
  {
    name: 'system',
    file: 'get-started/dashboard-system.png',
    url: `${dashboard}/system/stores/http/${petstore}`,
    viewport: { width: 1400, height: 1000 },
    steps: async (page) => {
      // An API of the Memory tab: its size, the new size with the snippet and its paths. The overview names the directory of the search
      // index and the Startup tab the config file, which are paths of this machine and don't belong into a public image.
      await page.getByRole('heading', { name: 'Swagger Petstore', level: 2 }).waitFor()
      await page.getByRole('region', { name: 'Change size' }).waitFor()
      await page.getByRole('table').locator('tbody tr').first().waitFor()
    },
  },
  {
    name: 'endpoint-example-validate',
    file: 'get-started/dashboard-endpoint-example-validate.png',
    url: `${petstoreUrl}/paths/pet/post`,
    viewport: { width: 1400, height: 1150 },
    steps: async (page) => {
      await selectJson(page)
    },
  },
  {
    name: 'validate-error',
    file: 'get-started/dashboard-validate-error.png',
    url: `${petstoreUrl}/paths/pet/post`,
    steps: async (page) => {
      await selectJson(page)
      await page.getByRole('button', { name: 'Example & Validate' }).first().click()
      const dialog = page.getByRole('dialog', { name: 'Data Validator' })
      await dialog.getByRole('button', { name: 'Example', exact: true }).click()
      // a pet whose name is a number does not match the specification
      await dialog.locator('.ace_text-input').focus()
      await page.keyboard.press('ControlOrMeta+a')
      await page.keyboard.type('{"name": 42, "photoUrls": []')
      await dialog.getByRole('button', { name: 'Validate', exact: true }).click()
      await dialog.getByRole('alert').first().waitFor()
      await page.waitForTimeout(800) // the dialog fades in
    },
  },
  {
    name: 'petstore-endpoints',
    file: 'get-started/petstore-endpoints.png',
    url: petstoreUrl,
    viewport: { width: 1400, height: 780 },
    steps: async (page) => {
      await openTab(page, 'Paths')
      await serviceListLoaded(page, 'Paths')
    },
  },
]

// ---- http/dashboard.md ----

const http: Shot[] = [
  {
    name: 'http-path-view',
    file: 'http/dashboard-path-view.png',
    url: `${petstoreUrl}/paths/pet/post`,
    viewport: { width: 1400, height: 1340 },
    steps: async (page) => {
      await selectJson(page)
      await page.getByRole('heading', { name: 'Parameters' }).waitFor()
    },
  },
  {
    name: 'http-mock-rest-api',
    file: 'http/dashboard-mock-rest-api.png',
    url: petstoreUrl,
    viewport: { width: 1400, height: 780 },
    steps: async (page) => {
      await serviceListLoaded(page, 'Paths')
    },
  },
  {
    name: 'http-streaming',
    file: 'http/dashboard-streaming.png',
    url: petstoreUrl,
    steps: async (page) => {
      await openTab(page, 'Streaming')
      // the stream on the left, its request with the events on the right
      await openRow(page, streamLog, (rows) => rows.filter({ hasText: '/store/order/2/events' }), 0)
    },
  },
  {
    name: 'http-request-log',
    file: 'http/dashboard-request-log.png',
    url: petstoreUrl,
    viewport: { width: 1400, height: 1050 },
    steps: async (page) => {
      // the log on the left, the failed request on the right
      await openTab(page, 'Requests')
      await openRow(page, httpLog, rejectedRequest, 0)
    },
  },
  {
    name: 'http-request-log-panel',
    file: 'http/dashboard-request-log-panel.png',
    url: `${dashboard}/http/log/${petstore}`,
    viewport: { width: 1800, height: 1000 },
    steps: async (page) => {
      await openRow(page, httpLog, rejectedRequest, 3)
    },
  },
  {
    name: 'http-request-trace',
    file: 'http/dashboard-request-trace.png',
    url: `${dashboard}/http/log/${petstore}`,
    viewport: { width: 1800, height: 1000 },
    steps: async (page) => {
      // the Petstore script of the demo answers this request and writes logs
      const { panel } = await openRow(page, httpLog, (rows) => rows.filter({ hasText: '/user/bmiller' }), 3)
      await panel.getByRole('tab', { name: 'Trace', exact: true }).click()
      await panel.getByRole('list', { name: 'Trace' }).waitFor()
    },
  },
  {
    name: 'http-stream-events',
    file: 'http/dashboard-stream-events.png',
    url: `${dashboard}/http/log/${petstore}`,
    viewport: { width: 1800, height: 1300 },
    steps: async (page) => {
      const { panel } = await openRow(page, httpLog, (rows) => rows.filter({ hasText: '/store/order/2/events' }), 3)
      const events = panel.getByRole('table', { name: 'Events' })
      // newest first: the first message sent, which has the retry value, is the last row
      await events.getByRole('row').nth(4).click()
      await events.getByText('Retry').waitFor()
    },
  },
  {
    // README.md and npm/go-mokapi/README.md
    name: 'readme-request-log',
    file: '../webui.png',
    url: `${dashboard}/http/log/${petstore}`,
    viewport: { width: 1800, height: 850 },
    website: true,
    steps: async (page) => {
      await openRow(page, httpLog, rejectedRequest, 3)
    },
  },
  {
    name: 'http-request-log-filter',
    file: 'http/dashboard-request-log-filter.png',
    url: `${dashboard}/http/log/${petstore}`,
    steps: async (page) => {
      await filterWithChip(page, httpLog, { field: 'URL', text: '/pet' }, 'Status Code')
    },
  },
  {
    name: 'http-webhooks',
    file: 'http/dashboard-webhooks.png',
    url: petstoreUrl,
    viewport: { width: 1400, height: 560 },
    steps: async (page) => {
      await openTab(page, 'Webhooks')
      await page.getByRole('region', { name: 'Webhooks', exact: true }).getByRole('link').first().waitFor()
      await page.getByRole('table', { name: 'Recent Webhook Calls' }).locator('tbody tr').first().waitFor()
    },
  },
  {
    name: 'http-endpoint-pinned',
    file: 'http/dashboard-endpoint-pinned.png',
    url: `${petstoreUrl}/paths/pet/%7BpetId%7D/get`,
    steps: async (page) => {
      await page.getByTestId('http-path').getByRole('button', { name: /^Pin/ }).click()
    },
  },
]

// ---- kafka, mqtt, websocket, mail and ldap: the same four views per protocol ----

const messageLog: LogNames = { log: 'Recent Messages', panel: 'Message details' }
const clientRequestLog: LogNames = { log: 'Requests', panel: 'Request details' }

const kafkaService = 'Kafka%20Order%20Service%20API'
const kafka: Shot[] = [
  {
    name: 'kafka-message-log',
    file: 'kafka/dashboard-message-log.png',
    url: `${dashboard}/kafka/service/${kafkaService}`,
    viewport: { width: 1400, height: 960 },
    steps: async (page) => {
      await openTab(page, 'Messages')
      await openRow(page, messageLog, (rows) => rows, 0)
    },
  },
  {
    name: 'kafka-message-log-panel',
    file: 'kafka/dashboard-message-log-panel.png',
    url: `${dashboard}/kafka/log/${kafkaService}`,
    viewport: wide,
    steps: async (page) => {
      const { panel } = await openRow(page, messageLog, (rows) => rows, 0)
      await panel.getByRole('tab', { name: 'Value', exact: true }).click()
    },
  },
  {
    name: 'kafka-message-log-filter',
    file: 'kafka/dashboard-message-log-filter.png',
    url: `${dashboard}/kafka/log`,
    steps: async (page) => {
      await filterWithChip(page, messageLog, { field: 'Cluster' }, 'Partition')
    },
  },
  {
    name: 'kafka-client-requests',
    file: 'kafka/dashboard-client-requests.png',
    url: `${dashboard}/kafka/service/${kafkaService}`,
    viewport: wide,
    steps: async (page) => {
      await openFirstClientRequest(page, clientRequestLog, 'Request')
    },
  },
]

const mqttService = 'Smart%20Home%20MQTT%20API'
const mqttRequestLog: LogNames = { log: 'Connection and subscription requests', panel: 'Request details' }
const mqtt: Shot[] = [
  {
    name: 'mqtt-message-log',
    file: 'mqtt/dashboard-message-log.png',
    url: `${dashboard}/mqtt/service/${mqttService}`,
    steps: async (page) => {
      await openTab(page, 'Messages')
      await openRow(page, messageLog, (rows) => rows, 0)
    },
  },
  {
    name: 'mqtt-message-log-panel',
    file: 'mqtt/dashboard-message-log-panel.png',
    url: `${dashboard}/mqtt/log/${mqttService}`,
    viewport: wide,
    steps: async (page) => {
      const { panel } = await openRow(page, messageLog, (rows) => rows, 0)
      await panel.getByRole('tab', { name: 'Value', exact: true }).click()
    },
  },
  {
    name: 'mqtt-message-log-filter',
    file: 'mqtt/dashboard-message-log-filter.png',
    url: `${dashboard}/mqtt/log`,
    steps: async (page) => {
      await filterWithChip(page, messageLog, { field: 'Cluster' }, 'Topic')
    },
  },
  {
    name: 'mqtt-client-requests',
    file: 'mqtt/dashboard-client-requests.png',
    url: `${dashboard}/mqtt/service/${mqttService}`,
    viewport: wide,
    steps: async (page) => {
      await openFirstClientRequest(page, mqttRequestLog, 'Request')
    },
  },
]

const websocketService = 'WebSocket%20Chat%20API'
const websocketRequestLog: LogNames = { log: 'Connection events', panel: 'Request details' }
const websocket: Shot[] = [
  {
    name: 'websocket-message-log',
    file: 'websocket/dashboard-message-log.png',
    url: `${dashboard}/websocket/service/${websocketService}`,
    steps: async (page) => {
      await openTab(page, 'Messages')
      await openRow(page, messageLog, (rows) => rows.filter({ hasText: 'Hello there!' }), 0)
    },
  },
  {
    name: 'websocket-message-log-panel',
    file: 'websocket/dashboard-message-log-panel.png',
    url: `${dashboard}/websocket/log/${websocketService}`,
    viewport: wide,
    steps: async (page) => {
      const { panel } = await openRow(page, messageLog, (rows) => rows.filter({ hasText: 'Hello there!' }), 0)
      await panel.getByRole('tab', { name: 'Value', exact: true }).click()
    },
  },
  {
    name: 'websocket-message-validation',
    file: 'websocket/dashboard-message-validation.png',
    url: `${dashboard}/websocket/log/${websocketService}`,
    viewport: { width: 1600, height: 1000 },
    steps: async (page) => {
      const { panel } = await openRow(page, messageLog, (rows) => rows.filter({ hasText: 'Invalid message:' }), 0)
      // the tab opens first for an invalid message, every message id has its table
      await panel.getByRole('tabpanel').getByRole('table', { name: /^Validation errors/ }).first().waitFor()
    },
  },
  {
    name: 'websocket-message-log-filter',
    file: 'websocket/dashboard-message-log-filter.png',
    url: `${dashboard}/websocket/log`,
    steps: async (page) => {
      await filterWithChip(page, messageLog, { field: 'Service' }, 'Path')
    },
  },
  {
    name: 'websocket-client-requests',
    file: 'websocket/dashboard-client-requests.png',
    url: `${dashboard}/websocket/service/${websocketService}`,
    viewport: wide,
    steps: async (page) => {
      await openFirstClientRequest(page, websocketRequestLog, '')
    },
    // the event handlers below show the path of the script on this machine
    clip: async () => ({ x: 0, y: 0, width: 1600, height: 808 }),
  },
]

const mailService = 'Mail%20Server'
const mailLog: LogNames = { log: 'Recent Mails', panel: 'Mail details' }
const mail: Shot[] = [
  {
    name: 'mail-log',
    file: 'mail/dashboard-mail-log.png',
    url: `${dashboard}/mail/service/${mailService}`,
    steps: async (page) => {
      await openTab(page, 'Mails')
      // a short mail: the large body of the new arrivals would run out of the image
      await openRow(page, mailLog, (rows) => rows.filter({ hasText: 'Reset Your Password' }), 0)
    },
  },
  {
    name: 'mail-log-panel',
    file: 'mail/dashboard-mail-log-panel.png',
    url: `${dashboard}/mail/log/${mailService}`,
    viewport: { width: 2100, height: 1000 },
    steps: async (page) => {
      const { panel } = await openRow(page, mailLog, (rows) => rows.filter({ hasText: 'Check Out Our New Arrivals!' }), 0)
      await panel.getByRole('tab', { name: 'Body', exact: true }).click()
    },
  },
  {
    name: 'mail-rejected',
    file: 'mail/dashboard-mail-rejected.png',
    url: `${dashboard}/mail/log/${mailService}`,
    viewport: wide,
    steps: async (page) => {
      const rejected = (rows: Locator) => rows.filter({ hasText: 'Sender domain spam.example is blocked' })
      const { panel } = await openRow(page, mailLog, rejected, 0)
      await panel.getByRole('tab', { name: 'Details', exact: true }).click()
    },
  },
  {
    name: 'mail-log-filter',
    file: 'mail/dashboard-mail-log-filter.png',
    url: `${dashboard}/mail/log`,
    steps: async (page) => {
      await logOf(page, mailLog).rows.first().waitFor()
      await openFilter(page, mailLog, 'Service')
      await fillFilter(page, 'Service', '')
      await page.getByRole('list', { name: 'Active filters' }).getByRole('button').first().click()
    },
  },
]

const ldapService = 'HR%20Employee%20Directory'
const ldapLog: LogNames = { log: 'Recent Requests', panel: 'Request details' }
const ldap: Shot[] = [
  {
    name: 'ldap-request-log',
    file: 'ldap/dashboard-request-log.png',
    url: `${dashboard}/ldap/service/${ldapService}`,
    viewport: { width: 1600, height: 1100 },
    steps: async (page) => {
      await openTab(page, 'Requests')
      const search = (rows: Locator) => rows.filter({ hasText: 'Search' })
      await openRow(page, ldapLog, search, 0)
    },
  },
  {
    name: 'ldap-request-log-panel',
    file: 'ldap/dashboard-request-log-panel.png',
    url: `${dashboard}/ldap/log/${ldapService}`,
    viewport: wide,
    steps: async (page) => {
      const bind = (rows: Locator) => rows.filter({ has: page.getByText('Bind', { exact: true }) })
      const { panel } = await openRow(page, ldapLog, bind, 0)
      await panel.getByRole('tab', { name: 'Request', exact: true }).click()
    },
  },
  {
    name: 'ldap-search-response',
    file: 'ldap/dashboard-search-response.png',
    url: `${dashboard}/ldap/log/${ldapService}`,
    viewport: { width: 2000, height: 900 },
    steps: async (page) => {
      const { panel } = await openRow(page, ldapLog, (rows) => rows.filter({ hasText: 'Search' }), 0)
      await panel.getByRole('tab', { name: 'Response', exact: true }).click()
      await panel.getByRole('table').getByRole('row').nth(1).getByText('9', { exact: true }).click()
      await page.getByRole('dialog').waitFor()
      await page.waitForTimeout(800) // the dialog fades in
    },
  },
  {
    name: 'ldap-request-log-filter',
    file: 'ldap/dashboard-request-log-filter.png',
    url: `${dashboard}/ldap/log`,
    viewport: wide,
    steps: async (page) => {
      await filterWithChip(page, ldapLog, { field: 'Service' }, 'Operation')
    },
  },
]

// ---- faker explorer: get-started/dashboard.md, test-data.md and the home page ----

// customerEmail resolves to the email node (customerEmailAddress does too), sku to the custom node
// of demo-configs/faker.ts
const orderLineSchema = (...properties: string[]) =>
  JSON.stringify({ type: 'object', required: properties, properties: Object.fromEntries(properties.map((name) => [name, { type: 'string' }])) })

async function generateOrderLine(page: Page, schema: string) {
  const playground = page.getByRole('region', { name: 'Try it' })
  await playground.getByLabel('Schema').fill(schema)
  await playground.getByRole('button', { name: 'Generate' }).click()
  await playground.getByRole('table', { name: 'Matches' }).locator('tbody tr').first().waitFor()
}

const faker: Shot[] = [
  {
    name: 'faker-explorer',
    file: 'get-started/dashboard-faker-explorer.png',
    url: `${dashboard}/faker?node=/sku`,
    viewport: { width: 1600, height: 1000 },
    steps: async (page) => {
      await page.getByRole('region', { name: 'Node details' }).getByText('/sku', { exact: true }).waitFor()
      await generateOrderLine(page, orderLineSchema('customerEmail', 'firstName', 'city', 'sku'))
    },
  },
  {
    name: 'faker-home',
    file: `${website}/mock-realistic-test-data.png`,
    url: `${dashboard}/faker?node=/sku`,
    // the list scrolls to the selected node at its bottom, which has to lie inside the clip
    viewport: { width: 1600, height: 720 },
    clip: async () => ({ x: 350, y: 115, width: 1200, height: 583 }),
    deviceScaleFactor: 1,
    website: true,
    steps: async (page) => {
      await page.getByRole('region', { name: 'Node details' }).getByText('/sku', { exact: true }).waitFor()
      await generateOrderLine(page, orderLineSchema('customerEmail', 'firstName', 'sku'))
    },
  },
]

// ---- protocol landing pages of the website (src/views/{Http,Kafka,Ldap,Mail,Mqtt,Websocket}.vue) ----
// landing-pages.test.ts fails for a dashboard image on these pages without a shot

const landingViewport = { width: 1600, height: 800 }

const landing: Shot[] = [
  {
    // shown at half width: without the service sidebar and below 1800 px the Time column wraps
    name: 'landing-http',
    file: `${website}/http.png`,
    url: `${dashboard}/http/log/${petstore}`,
    viewport: { width: 1800, height: 800 },
    deviceScaleFactor: 1,
    website: true,
    steps: async (page) => {
      await page.getByRole('navigation', { name: 'Activity bar' }).getByRole('button', { name: 'Services' }).click()
      await openRow(page, httpLog, rejectedRequest, 3)
    },
  },
  {
    name: 'landing-kafka',
    file: `${website}/kafka-dashboard.png`,
    url: `${dashboard}/kafka/log/${kafkaService}`,
    viewport: landingViewport,
    deviceScaleFactor: 1,
    website: true,
    steps: async (page) => {
      await openRow(page, messageLog, (rows) => rows, 0)
    },
  },
  {
    name: 'landing-ldap',
    file: `${website}/dashboard-ldap-mock.png`,
    url: `${dashboard}/ldap/log/${ldapService}`,
    viewport: landingViewport,
    deviceScaleFactor: 1,
    website: true,
    steps: async (page) => {
      await openRow(page, ldapLog, (rows) => rows.filter({ hasText: 'Search' }), 0)
    },
  },
  {
    name: 'landing-mail',
    file: `${website}/dashboard-smtp.png`,
    url: `${dashboard}/mail/log/${mailService}`,
    viewport: { width: 1600, height: 700 }, // the mail body is a large image
    deviceScaleFactor: 1,
    website: true,
    steps: async (page) => {
      await openRow(page, mailLog, (rows) => rows.filter({ hasText: 'Check Out Our New Arrivals!' }), 0)
    },
  },
  {
    name: 'landing-mqtt',
    file: `${website}/mqtt-dashboard.png`,
    url: `${dashboard}/mqtt/log/${mqttService}`,
    viewport: landingViewport,
    deviceScaleFactor: 1,
    website: true,
    steps: async (page) => {
      await openRow(page, messageLog, (rows) => rows, 0)
    },
  },
  {
    name: 'landing-websocket',
    file: `${website}/websocket-dashboard.png`,
    url: `${dashboard}/websocket/log/${websocketService}`,
    viewport: landingViewport,
    deviceScaleFactor: 1,
    website: true,
    steps: async (page) => {
      await openRow(page, messageLog, (rows) => rows.filter({ hasText: 'Hello there!' }), 0)
    },
  },
]

// The override and the middleware of the playground change what the demo answers and logs (404 after
// the override, an extra request), and the Configs shot changes a demo file for a moment. They come last, so that
// no other image shows their traces.
const changingTheDemo: Shot[] = [
  {
    name: 'http-operation-override',
    file: 'http/dashboard-operation-override.png',
    url: `${petstoreUrl}/paths/pet/%7BpetId%7D/get`,
    viewport: { width: 1400, height: 1500 },
    steps: async (page) => {
      const card = page.getByTestId('override-card')
      // the card is one line until an override is active
      await card.getByRole('button', { name: 'Override', exact: true }).click()
      await card.getByLabel('Status', { exact: true }).selectOption('404')
      await card.getByLabel('Delay').fill('1500')
      await card.getByRole('button', { name: 'Apply' }).click()
      await card.getByTestId('override-active').waitFor()
      // the clicks scrolled the view: back to its title
      await card.evaluate((element) => {
        for (let parent = element.parentElement; parent; parent = parent.parentElement) parent.scrollTop = 0
      })
    },
  },
  {
    name: 'configs',
    file: 'get-started/dashboard-configs.png',
    url: `${dashboard}/configs`,
    steps: async (page) => {
      // a missing colon: the Petstore keeps running as it was loaded
      const typo = (content: string) => content.replace('  title: Swagger Petstore', '  title Swagger Petstore')
      await withBrokenDemoFile('petstore.yaml', typo, async () => {
        // the clock of the page started before the change, the ages would be in the future
        await page.clock.setSystemTime(Date.now())
        await page.reload()
        await page.getByRole('list', { name: 'Failed' }).getByRole('link', { name: /petstore\.yaml/ }).click()
        await page.getByRole('region', { name: 'Config', exact: true }).getByRole('alert').waitFor()
        await page.locator('.ace_gutter-cell.error-line').waitFor()
      })
    },
  },
  {
    name: 'playground',
    file: 'get-started/dashboard-playground.png',
    url: `${dashboard}/playground`,
    steps: async (page) => {
      const playground = page.getByRole('region', { name: 'Playground' })
      await playground.getByRole('button', { name: /Middleware with use\(\)/ }).click()
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('HTTP API').selectOption('Swagger Petstore')
      await dialog.getByRole('button', { name: 'Create' }).click()
      await playground.getByLabel('Script editor').locator('.view-lines').waitFor()

      await playground.getByRole('button', { name: 'Run', exact: true }).click()
      await playground.getByRole('button', { name: 'Stop', exact: true }).waitFor()
      const output = playground.getByRole('region', { name: 'Output', exact: true })
      const request = (path: string, init?: RequestInit) =>
        fetch(`http://localhost/v2${path}`, { ...init, headers: { Accept: 'application/json', 'Content-Type': 'application/json', api_key: 'demo' } })
      // the script registers its handlers a moment before it is loaded
      await output.getByText('Script loaded').waitFor()
      await request('/pet/10')
      await request('/pet/findByStatus?status=available,pending')
      await request('/pet', { method: 'POST', body: JSON.stringify({ name: 'Bella', photoUrls: ['https://petstore.demo/bella.png'] }) })
      // the titles arrive with the events, a moment after the lines
      await output.getByRole('link', { name: 'POST /v2/pet' }).waitFor()
      await output.getByRole('link', { name: 'GET /v2/pet/10' }).waitFor()
    },
  },
]

export const shots: Shot[] = [...getStarted, ...faker, ...http, ...kafka, ...mqtt, ...websocket, ...mail, ...ldap, ...landing, ...changingTheDemo]
