import type { Locator, Page } from '@playwright/test'
import { EventLogModel } from './log'

export class KafkaModel {
    readonly serviceList: Locator

    constructor(element: Locator){
        this.serviceList = element.getByTestId('kafka-service-list')
    }
}

// The message log of the Kafka dashboard: region "Recent Messages" ("Messages" in the view of a client),
// panel "Message details".
export class KafkaMessageLogModel extends EventLogModel<'Cluster' | 'Topic' | 'Partition' | 'Client'> {
    constructor(page: Page) {
        super(page, { log: /^(Recent )?Messages$/, panel: 'Message details' })
    }

    // The row of a message, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/messages/${id}"]`) })
    }
}

// The request log of the Kafka client view: region "Requests", panel "Request details".
export class KafkaRequestLogModel extends EventLogModel<never> {
    constructor(page: Page) {
        super(page, { log: 'Requests', panel: 'Request details' })
    }

    // The row of a request, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/requests/${id}"]`) })
    }
}
