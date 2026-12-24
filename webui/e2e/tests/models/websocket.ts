import type { Locator, Page } from '@playwright/test'
import { EventLogModel } from './log'

// The message log of the WebSocket dashboard: region "Recent Messages" ("Messages" in the view of a client),
// panel "Message details".
export class WebsocketMessageLogModel extends EventLogModel<'Service' | 'Path' | 'Client'> {
    constructor(page: Page) {
        super(page, { log: /^(Recent )?Messages$/, panel: 'Message details' })
    }

    // The row of a message, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/messages/${id}"]`) })
    }
}

// The log of the WebSocket client view: region "Connection events", panel "Request details".
export class WebsocketRequestLogModel extends EventLogModel<never> {
    constructor(page: Page) {
        super(page, { log: 'Connection events', panel: 'Request details' })
    }

    // The row of a connection event, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/events/${id}"]`) })
    }
}
