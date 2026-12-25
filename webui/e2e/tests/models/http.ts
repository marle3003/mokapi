import type { Locator, Page } from '@playwright/test'
import { ServiceInfoModel } from './service-info'
import { EventLogModel } from './log'

export class HttpModel {
    readonly serviceList: Locator
    readonly serviceInfo: ServiceInfoModel
    readonly servers: Locator
    readonly endpoints: Locator
    readonly requests: Locator

    constructor(element: Locator){
        this.serviceList = element.getByTestId('http-service-list')
        this.serviceInfo = new ServiceInfoModel(element.getByTestId('service-info'))
        this.servers = element.getByTestId('servers')
        this.endpoints = element.getByTestId('endpoints')
        this.requests = element.getByTestId('requests')
    }

    async clickService(name: string) {
        await this.serviceList.getByText(name).click()
    }
}

export class HttpPathModel {
    readonly path: Locator
    // one button per method, the shown one has aria-pressed
    readonly methods: Locator

    constructor(element: Locator) {
        this.path = element.getByTestId('path')
        this.methods = element.getByRole('group', { name: 'Method' }).getByRole('button')
    }

    async clickMethod(method: string) {
        await this.methods.filter({ hasText: new RegExp(`^${method}`) }).click()
    }
}

export class HttpOperationModel {
    readonly operation: Locator
    readonly operationId: Locator
    readonly summary: Locator
    readonly description: Locator
    readonly parameters: Locator
    readonly request: Locator
    readonly response: Locator

    constructor(element: Locator) {
        this.operation = element.getByTestId('operation')
        this.operationId = element.getByTestId('operation-id')
        this.summary = element.getByTestId('summary')
        this.description = element.getByTestId('description')
        this.parameters = element.getByRole('region', { name: 'Parameters' })
        this.request = element.getByRole('region', { name: 'Request body' })
        this.response = element.getByRole('region', { name: 'Response', exact: true })
    }
}

// The cells of a row by their class: API is only in the log of all APIs, and columns that are hidden
// for lack of room would shift positions.
const requestColumns = {
    Time: 'log-time',
    Request: 'request-target',
    API: 'request-api',
    Status: 'request-status',
    Duration: 'log-duration',
}

// The request log of the HTTP dashboard: toolbar above region "Recent Requests", panel "Request details".
export class HttpRequestLogModel extends EventLogModel<'API Name' | 'Method' | 'URL' | 'Request Header' | 'Status Code' | 'Response Header' | 'Client IP'> {
    // `log` is the name of the log: the one of the method view is "Requests for <METHOD>".
    constructor(page: Page, log = 'Recent Requests') {
        super(page, { log, panel: 'Request details' })
    }

    // The row of a request, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/requests/${id}"]`) })
    }

    cell(row: Locator, column: keyof typeof requestColumns): Locator {
        return row.locator(`td.${requestColumns[column]}`)
    }
}

type StreamColumn = 'Method' | 'URL' | 'Format' | 'Events' | 'Size' | 'Time' | 'Duration'
const streamColumns: StreamColumn[] = ['Method', 'URL', 'Format', 'Events', 'Size', 'Time', 'Duration']

// The streams log of an API (Streaming tab and its own dashboard tab): toolbar above region "Recent Streams",
// panel "Request details".
export class HttpStreamLogModel extends EventLogModel<'Method' | 'URL' | 'Request Header' | 'Status Code' | 'Response Header' | 'Client IP'> {
    readonly tab: Locator

    constructor(page: Page) {
        super(page, { log: 'Recent Streams', panel: 'Request details' })
        this.tab = page.getByRole('tab', { name: 'Streaming', exact: true })
    }

    // The row of a stream, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/requests/${id}"]`) })
    }

    cell(row: Locator, column: StreamColumn): Locator {
        return row.getByRole('cell').nth(streamColumns.indexOf(column))
    }
}

type WebhookCallColumn = 'Webhook' | 'Method' | 'URL' | 'Status Code' | 'Time' | 'Duration'

// The webhook calls of an API (with a Webhook column) or of one webhook operation (without it):
// toolbar above region "Recent Webhook Calls", panel "Request details".
export class HttpWebhookCallsModel extends EventLogModel {
    private columns: WebhookCallColumn[]

    constructor(page: Page, options: { webhookColumn: boolean }) {
        super(page, { log: 'Recent Webhook Calls', panel: 'Request details' })
        this.columns = options.webhookColumn
            ? ['Webhook', 'Method', 'URL', 'Status Code', 'Time', 'Duration']
            : ['Method', 'URL', 'Status Code', 'Time', 'Duration']
    }

    // The row of a call, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/requests/${id}"]`) })
    }

    cell(row: Locator, column: WebhookCallColumn): Locator {
        return row.getByRole('cell').nth(this.columns.indexOf(column))
    }
}

// The Webhooks tab of an API: the table of its webhooks and the latest calls below it.
export class HttpWebhooksModel {
    readonly tab: Locator
    readonly table: Locator
    readonly rows: Locator
    readonly calls: HttpWebhookCallsModel

    constructor(page: Page) {
        this.tab = page.getByRole('tab', { name: 'Webhooks', exact: true })
        this.table = page.getByRole('table', { name: 'Webhooks', exact: true })
        this.rows = this.table.locator('tbody tr')
        this.calls = new HttpWebhookCallsModel(page, { webhookColumn: true })
    }

    // The cell of a webhook row: its method badges, name link or summary.
    cell(row: Locator, column: 'Operations' | 'Webhook' | 'Summary'): Locator {
        return row.getByRole('cell').nth(['Operations', 'Webhook', 'Summary'].indexOf(column))
    }
}
