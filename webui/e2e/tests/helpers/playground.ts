import type { Page } from '@playwright/test'

// The option --api-playground is on: the info of Mokapi says so
export async function enablePlayground(page: Page) {
    await page.route('**/api/info', route => route.fulfill({
        json: { version: '0.11.0', activeServices: ['http', 'kafka', 'ldap', 'mail', 'mqtt', 'websocket'], search: { enabled: true }, playground: { enabled: true } }
    }))
}
