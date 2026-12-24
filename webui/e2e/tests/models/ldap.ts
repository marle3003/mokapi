import type { Locator, Page } from '@playwright/test'
import { EventLogModel } from './log'

// The request log of the LDAP dashboard: region "Recent Requests", panel "Request details".
export class LdapRequestLogModel extends EventLogModel<'Service' | 'Operation'> {
    constructor(page: Page) {
        super(page, { log: 'Recent Requests', panel: 'Request details' })
    }

    // The row of a request, found by the link to its full view.
    row(id: string): Locator {
        return this.rows.filter({ has: this.page.locator(`a[href$="/ldap/requests/${id}"]`) })
    }
}
