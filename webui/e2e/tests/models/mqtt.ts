import type { Locator, Page } from '@playwright/test'
import { EventLogModel } from './log'

// The message log of the MQTT dashboard: region "Recent Messages" ("Messages" in the view of a client),
// panel "Message details".
export class MqttMessageLogModel extends EventLogModel<'Cluster' | 'Topic' | 'Client'> {
    constructor(page: Page) {
        super(page, { log: /^(Recent )?Messages$/, panel: 'Message details' })
    }

    // The row of a message, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/messages/${id}"]`) })
    }
}

// The request log of the MQTT client view: region "Connection and subscription requests", panel
// "Request details".
export class MqttRequestLogModel extends EventLogModel<never> {
    constructor(page: Page) {
        super(page, { log: 'Connection and subscription requests', panel: 'Request details' })
    }

    // The row of a request, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/requests/${id}"]`) })
    }
}

// The Config tab of an MQTT topic: its operations and the schema tabs of the selected message.
export class MqttTopicConfigModel {
    readonly configTab: Locator
    readonly operations: Locator
    readonly messageTabs: Locator
    readonly bindingsTab: Locator
    readonly bindings: Locator

    constructor(page: Page) {
        this.configTab = page.getByRole('tab', { name: 'Config', exact: true })
        this.operations = page.getByRole('table', { name: 'Operations' })
        this.messageTabs = page.getByRole('tabpanel', { name: 'Config' }).locator('.nav-pills').getByRole('tab')
        this.bindingsTab = page.getByRole('tab', { name: /Bindings$/ })
        this.bindings = page.getByRole('table', { name: 'Message Bindings' })
    }
}
