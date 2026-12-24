import type { Page, Locator } from '@playwright/test'
import { MokapiModel } from './mokapi'
import { HttpModel } from './http'
import { KafkaModel } from './kafka'
import { MailModel } from './mail'

export class DashboardModel extends MokapiModel {
    readonly activityBar: Locator
    readonly sidebar: Locator
    readonly tabBar: Locator

    // a live region that holds the banner only while the connection is lost
    readonly connectionLostBanner: Locator

    readonly http: HttpModel
    readonly kafka: KafkaModel
    readonly mail: MailModel

    constructor(private page: Page) {
        super(page)
        this.activityBar = page.getByRole('navigation', { name: 'Activity bar' })
        this.sidebar = page.getByRole('complementary', { name: 'Sidebar' })
        this.tabBar = page.getByRole('navigation', { name: 'Tabs' })
        this.connectionLostBanner = page.getByRole('status').filter({ hasText: 'Connection lost' })

        this.http = new HttpModel(page.locator('main'))
        this.kafka = new KafkaModel(page.locator('main'))
        this.mail = new MailModel(page.locator('main'))
    }

    async open() {
        const { page } = this

        await page.goto('/dashboard')
    }
}