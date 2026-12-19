import { expect, test } from "../models/fixture-website"

const kafkaBlog = '/resources/blogs/testing-kafka-workflows-playwright'

test.describe('related links', () => {

    test('a Kafka blog links to the Kafka pages and resources with title and description', async ({ page }) => {
        await page.goto(kafkaBlog)

        const related = page.locator('section.related')
        await expect(related.getByRole('heading', { level: 2, name: 'Related' })).toBeVisible()

        for (const link of ['/kafka', '/docs/kafka/overview', '/resources/tutorials/get-started-with-kafka']) {
            await test.step(link, async () => {
                const card = related.locator('.card', { has: page.locator(`a[href="${link}"]`) })
                await expect(card).toHaveCount(1)
                await expect(card.locator('.card-title')).not.toBeEmpty()
                await expect(card.locator('.card-text')).not.toBeEmpty()
            })
        }
    })

    test('the block is not part of the table of contents', async ({ page }) => {
        await page.goto(kafkaBlog)
        await expect(page.locator('section.related')).toBeVisible()
        await expect(page.locator('.content #related-heading')).toHaveCount(0)
    })

    test('a Kafka docs page shows Kafka resources', async ({ page }) => {
        await page.goto('/docs/kafka/quick-start')

        const related = page.locator('section.related')
        await expect(related.locator('a[href="/resources/tutorials/get-started-with-kafka"]')).toHaveCount(1)
        await expect(related.locator('a[href="/resources/blogs/testing-kafka-workflows-playwright"]')).toHaveCount(1)
    })

    test('a get-started page without related entries has no block', async ({ page }) => {
        await page.goto('/docs/get-started/running')

        await expect(page.locator('.content h1')).toBeVisible()
        await expect(page.locator('section.related')).toHaveCount(0)
    })

    test('a click on a card navigates to its page', async ({ page }) => {
        await page.goto(kafkaBlog)

        // the link covers its card (stretched-link), so a user clicks the card
        await page.locator('section.related .card', { has: page.locator('a[href="/docs/kafka/overview"]') }).click()

        await expect(page).toHaveURL('/docs/kafka/overview')
        await expect(page.locator('.content h1')).toBeVisible()
    })
})
