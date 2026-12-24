import type { Locator, Page } from '@playwright/test'
import { Metric } from './metric'
import { ServiceInfoModel } from './service-info'
import { LogModel } from './log'

export class HttpModel {
    readonly metricHttpRequests: Metric
    readonly serviceList: Locator
    readonly serviceInfo: ServiceInfoModel
    readonly servers: Locator
    readonly endpoints: Locator
    readonly requests: Locator

    constructor(private element: Locator){
        this.metricHttpRequests = new Metric(element.getByTestId('metric-http-requests'))
        this.serviceList = element.getByTestId('http-service-list')
        this.serviceInfo = new ServiceInfoModel(element.getByTestId('service-info'))
        this.servers = element.getByTestId('servers')
        this.endpoints = element.getByTestId('endpoints')
        this.requests = element.getByTestId('requests')
    }

    async clickService(name: string) {
        await this.serviceList.getByText(name).click()
    }

    async clickPath(name: string) {
        await this.endpoints.getByText(name, {exact: true}).click()
    }

    getPathModel(): HttpPathModel {
        return new HttpPathModel(this.element.getByTestId('http-path'))
    }

    getOperationModel(): HttpOperationModel {
        return new HttpOperationModel(this.element.getByTestId('http-operation'))
    }
}

export class HttpPathModel {
    readonly path: Locator
    readonly service: Locator
    readonly type: Locator
    readonly methods: Locator
    readonly requests: Locator

    constructor(readonly element: Locator) {
        this.path = element.getByTestId('path')
        this.service = element.getByTestId('service')
        this.type = element.getByTestId('type')
        this.methods = element.getByTestId('methods')
        this.requests = element.getByTestId('requests')
    }

    async clickOperation(operation: string) {
        await this.methods.getByText(operation, {exact: true}).click()
    }
}

export class HttpOperationModel {
    readonly operation: Locator
    readonly path: Locator
    readonly operationId: Locator
    readonly service: Locator
    readonly type: Locator
    readonly summary: Locator
    readonly description: Locator

    readonly request: HttpOperationRequestModel
    readonly response: HttpOperationResponseModel

    constructor(readonly element: Locator) {
        this.operation = element.getByTestId('operation')
        this.path = element.getByTestId('path')
        this.operationId = element.getByLabel('Operation ID')
        this.service = element.getByLabel('Service', { exact: true }).getByRole('link')
        this.type = element.getByTestId('type')
        this.summary = element.getByLabel('Summary')
        this.description = element.getByTestId('description')
        this.request = new HttpOperationRequestModel(element.getByLabel('Request'))
        this.response = new HttpOperationResponseModel(element.getByLabel('Response'))
    }
}

export class HttpOperationRequestModel {
    readonly tabs: Locator
    readonly body: Locator
    readonly expand: ExpandModel
    readonly example: ExampleModel

    constructor(readonly element: Locator) {
        this.tabs = element.getByTestId('tabs')
        this.body = element.getByRole('region', { name: 'Content' })
        this.expand = new ExpandModel(element.getByTestId('expand'))
        this.example = new ExampleModel(element)
    }
}

export class HttpOperationResponseModel {
    readonly description: Locator

    constructor(readonly element: Locator) {
        this.description = element.getByTestId('response-description')
    }
}

export class ExpandModel {
    readonly button: Locator
    readonly code: Locator

    constructor(element: Locator) {
        this.button = element.getByRole('button', { name: 'Expand' })
        this.code = element.getByRole('region', { name: 'Content' })
    }
}

export class ExampleModel {
    readonly button: Locator
    readonly code: Locator
    readonly example: Locator

    constructor(element: Locator) {
        this.button = element.getByRole('button', { name: 'Example & Validate' })
        this.code = element.getByRole('dialog', { name: 'Data Validator' }).getByRole('region', { name: 'Source' }).getByRole('region', { name: 'Content' })
        this.example = element.getByRole('dialog', { name: 'Data Validator' }).getByRole('button', { name: 'Example' })
    }
}

// The cells of a row by their class: API is only in the log of all APIs, and columns that are hidden
// for lack of room would shift positions.
const requestColumns = {
    Time: 'request-time',
    Request: 'request-target',
    API: 'request-api',
    Status: 'request-status',
    Duration: 'request-duration',
}

// The request log of the HTTP dashboard: toolbar above region "Recent Requests", panel "Request details".
export class HttpRequestLogModel extends LogModel<'API Name' | 'Method' | 'URL' | 'Request Header' | 'Status Code' | 'Response Header' | 'Client IP'> {
    readonly onlyFailed: Locator

    constructor(page: Page) {
        const toolbar = (p: Page) => p.locator('.request-log .log-toolbar')
        super(page, { log: 'Recent Requests', panel: 'Request details', toolbar })
        this.onlyFailed = toolbar(page).getByRole('button', { name: /^Only failed/ })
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

// The streams log of an API (Streaming tab and its own dashboard tab): region "Recent Streams",
// panel "Request details".
export class HttpStreamLogModel extends LogModel<'Method' | 'URL' | 'Request Header' | 'Status Code' | 'Response Header' | 'Client IP'> {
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
// region "Recent Webhook Calls", panel "Request details".
export class HttpWebhookCallsModel extends LogModel {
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
