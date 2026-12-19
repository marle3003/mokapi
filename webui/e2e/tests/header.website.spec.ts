import { test, expect } from './models/fixture-dashboard';

test('header in dashboard', async ({ page }) => {
    await page.goto('/home');

    await test.step("navigation links", async () => {
        const links = page.getByRole('banner').getByRole('navigation').getByRole('link');
        await expect(links.nth(0)).toHaveAccessibleDescription('Mokapi home');
        await expect(links.nth(1)).toHaveText('HTTP');
        await expect(links.nth(2)).toHaveText('Kafka');
        await expect(links.nth(3)).toHaveText('MQTT');
        await expect(links.nth(4)).toHaveText('WebSocket');
        await expect(links.nth(5)).toHaveText('LDAP');
        await expect(links.nth(6)).toHaveText('Email');
        await expect(links.nth(7)).toHaveText('Dashboard');
        await expect(links.nth(8)).toHaveText('Docs');
        await expect(links.nth(9)).toHaveText('Resources');
    })
})

test('header has no Classic view switch', async ({ page }) => {
    await page.goto('/home');

    await expect(page.getByRole('banner').getByRole('link', { name: 'HTTP' })).toBeVisible()
    await expect(page.getByRole('banner').getByRole('button', { name: /Classic view|New view/ })).toHaveCount(0)
})

test('header has a link to star Mokapi on GitHub', async ({ page }) => {
    await page.goto('/home');

    const link = page.getByRole('banner').locator('.star-link:visible')
    await expect(link).toHaveText('Star')
    await expect(link).toHaveAttribute('href', 'https://github.com/marle3003/mokapi')
    await expect(link).toHaveAttribute('target', '_blank')
    await expect(link).toHaveAccessibleName('Star Mokapi on GitHub')
})

test('GitHub link is part of the prerendered header', async ({ request }) => {
    test.skip(!process.env.CI, 'needs the pre-rendered pages of a build, run with CI=true')
    const html = await (await request.get('/home')).text()

    expect(html).toContain('class="star-link')
    expect(html).toContain('aria-label="Star Mokapi on GitHub"')
})
