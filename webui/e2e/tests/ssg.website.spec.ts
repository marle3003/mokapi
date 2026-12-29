import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

// The website is pre-rendered: every page is served as static HTML with its content and head
// (see ssg/prerender.js), the app then hydrates it. The checks need the files of a build, so they
// run on the preview build only (CI set). `vite dev` renders in the browser.
test.skip(!process.env.CI, 'needs the pre-rendered pages of a build, run with CI=true')

// `/` is the shell of the app, the pre-rendered home page is served as /home
const pages = [
    {
        path: '/home',
        h1: 'The Open-Source Mock API Tool Across Protocols',
        title: 'Mokapi: Open-Source Mock API Tool & API Simulation',
        description: 'Simulate HTTP, Kafka, MQTT, WebSocket, LDAP and mail APIs locally. Open-source mock API tool driven by OpenAPI and AsyncAPI specs.',
        canonical: 'https://mokapi.io',
    },
    {
        path: '/http',
        h1: 'OpenAPI Mock Server & HTTP API Simulation',
        title: 'OpenAPI Mock Server & HTTP REST API Mocking | Mokapi',
        description: 'Spin up an open-source HTTP mock server instantly from your OpenAPI specifications. Validate REST requests, simulate edge cases, and automate your testing.',
        canonical: 'https://mokapi.io/http',
    },
    {
        path: '/docs/http/overview',
        h1: 'Mocking HTTP APIs',
        title: 'How to mock HTTP APIs with Mokapi',
        description: 'Mock any HTTP API from an OpenAPI specification with Mokapi. Get realistic responses, request validation and scripting for your own logic in minutes.',
        canonical: 'https://mokapi.io/docs/http/overview',
    },
    {
        path: '/ldap',
        h1: 'Mock LDAP Server for Testing',
        title: 'Mock LDAP Server for Testing | Mokapi',
        description: 'Spin up a lightweight LDAP mock server instantly. Test authentication flows, directory queries, and user roles locally or in CI without Active Directory.',
        canonical: 'https://mokapi.io/ldap',
    },
    {
        path: '/mail',
        h1: 'Fake SMTP Server for Testing',
        title: 'Fake SMTP Server for Testing, with IMAP | Mokapi',
        description: 'Fake SMTP server for testing: capture the mails your app sends, read them over IMAP or in the dashboard, and reject mails with rules. Runs locally or in CI.',
        canonical: 'https://mokapi.io/mail',
    },
    {
        path: '/compare/wiremock',
        h1: 'Mokapi vs WireMock',
        title: 'WireMock Alternative: Mokapi vs WireMock | Mokapi',
        description: 'Looking for a WireMock alternative? Compare Mokapi and WireMock on protocols, OpenAPI support, scripting and license, with a migrated mapping.',
        canonical: 'https://mokapi.io/compare/wiremock',
    },
    {
        path: '/compare/prism',
        h1: 'Mokapi vs Prism',
        title: 'Prism Alternative: Mokapi vs Prism | Mokapi',
        description: 'Looking for a Prism alternative? Compare Mokapi and Stoplight Prism on AsyncAPI, protocols, scripting and license, with a migration example.',
        canonical: 'https://mokapi.io/compare/prism',
    },
    {
        path: '/compare/microcks',
        h1: 'Mokapi vs Microcks',
        title: 'Microcks Alternative: Mokapi vs Microcks | Mokapi',
        description: 'Looking for a Microcks alternative? Compare Mokapi and Microcks on brokers, deployment, protocols, scripting and license, with a migration example.',
        canonical: 'https://mokapi.io/compare/microcks',
    },
    {
        path: '/compare/mockserver',
        h1: 'Mokapi vs MockServer',
        title: 'MockServer Alternative: Mokapi vs MockServer | Mokapi',
        description: 'Looking for a MockServer alternative? Compare Mokapi and MockServer on protocols, OpenAPI support, scripting and license, with a migration example.',
        canonical: 'https://mokapi.io/compare/mockserver',
    },
    {
        path: '/compare/mockoon',
        h1: 'Mokapi vs Mockoon',
        title: 'Mockoon Alternative: Mokapi vs Mockoon | Mokapi',
        description: 'Looking for a Mockoon alternative? Compare Mokapi and Mockoon on protocols, OpenAPI and AsyncAPI, scripting and license, with a migration example.',
        canonical: 'https://mokapi.io/compare/mockoon',
    },
]

function decodeEntities(text: string): string {
    return text
        .replace(/&lt;/g, '<')
        .replace(/&gt;/g, '>')
        .replace(/&quot;/g, '"')
        .replace(/&#39;/g, "'")
        .replace(/&amp;/g, '&')
}

function attributeOf(tag: string | undefined, attribute: string): string | undefined {
    const value = tag?.match(new RegExp(`\\s${attribute}="([^"]*)"`))?.[1]
    return value === undefined ? undefined : decodeEntities(value)
}

function metaContent(html: string, key: 'name' | 'property', name: string): string | undefined {
    const tag = html.match(new RegExp(`<meta\\s[^>]*${key}="${name}"[^>]*>`))?.[0]
    return attributeOf(tag, 'content')
}

function canonicalOf(html: string): string | undefined {
    return attributeOf(html.match(/<link\s[^>]*rel="canonical"[^>]*>/)?.[0], 'href')
}

function titleOf(html: string): string | undefined {
    const title = html.match(/<title>([^<]*)<\/title>/)?.[1]
    return title === undefined ? undefined : decodeEntities(title)
}

function h1Of(html: string): string | undefined {
    const h1 = html.match(/<h1[^>]*>([\s\S]*?)<\/h1>/)?.[1]
    return h1 === undefined ? undefined : decodeEntities(h1.replace(/<[^>]*>/g, '').trim())
}

const isoDateTime = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}/

function structuredDataOf(html: string) {
    const scripts = [...html.matchAll(/<script type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/g)]
    expect(scripts, 'exactly one JSON-LD script').toHaveLength(1)
    return JSON.parse(scripts[0]![1]!)
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function graphNode(structuredData: any, type: string) {
    return structuredData['@graph'].find((node: { '@type': string }) => node['@type'] === type)
}

function breadcrumbNames(structuredData: object): string[] {
    return graphNode(structuredData, 'BreadcrumbList').itemListElement.map((item: { name: string }) => item.name)
}

test.describe('pre-rendered HTML', () => {

    for (const page of pages) {
        test(`${page.path} contains its content and head without running JavaScript`, async ({ request }) => {
            const response = await request.get(page.path)
            expect(response.status()).toBe(200)
            const html = await response.text()

            expect(h1Of(html)).toBe(page.h1)
            expect(titleOf(html)).toContain(page.title)
            expect(metaContent(html, 'name', 'description')).toBe(page.description)
            expect(canonicalOf(html)).toBe(page.canonical)
            expect(metaContent(html, 'property', 'og:title')).toContain(page.title)
            expect(metaContent(html, 'property', 'og:description')).toBe(page.description)
            expect(metaContent(html, 'property', 'og:url')).toBe(page.canonical)
            expect(metaContent(html, 'property', 'og:image')).toBe('https://mokapi.io/og-logo.png')
            expect(metaContent(html, 'property', 'og:type')).toBe('website')
        })
    }

    for (const { path, questions, tutorial } of [
        {
            path: '/ldap',
            questions: ['What is a mock LDAP server?', 'How do I start a mock LDAP server with Mokapi?', 'Which LDAP operations does the mock support?', 'Can I test failed logins or read-only directories?'],
            tutorial: '/resources/tutorials/mock-ldap-authentication-in-node',
        },
        {
            path: '/mail',
            questions: ['What is a fake SMTP server for testing?', 'How do I set up a fake SMTP server with Mokapi?', 'How can my tests read the mails the app sent?', 'Can the fake server reject mails or use TLS?'],
            tutorial: '/resources/tutorials/mock-smtp-server-send-mail-using-node',
        },
    ]) {
        test(`${path} contains its FAQ and a link to its tutorial without running JavaScript`, async ({ request }) => {
            const html = await (await request.get(path)).text()

            expect(html).toContain('Frequently asked questions')
            for (const question of questions) {
                expect(html).toMatch(new RegExp(`<h3[^>]*>${question.replace('?', '\\?')}</h3>`))
            }
            expect(html).toContain(`href="${tutorial}"`)
        })
    }

    // not in sitemap.xml, the prerender finds them through the links of other pages
    for (const page of [
        { path: '/resources', h1: 'Mokapi Resources', title: 'Explore Mokapi Resources' },
        { path: '/docs', h1: 'Mocking APIs with Mokapi', title: 'Mokapi Documentation' },
    ]) {
        test(`${page.path} is pre-rendered although it is not in the sitemap`, async ({ request }) => {
            const html = await (await request.get(page.path)).text()

            const app = html.match(/<div id="app">([\s\S]*)<\/div>/)?.[1] ?? ''
            expect(h1Of(app)).toBe(page.h1)
            expect(titleOf(html)).toContain(page.title)
        })
    }

    test('/home contains the graph of organization, website and software', async ({ request }) => {
        const html = await (await request.get('/home')).text()

        const structuredData = structuredDataOf(html)
        expect(structuredData['@context']).toBe('https://schema.org')
        expect(structuredData['@graph'].map((node: { '@type': string }) => node['@type'])).toEqual(['Organization', 'WebSite', 'SoftwareApplication'])
        expect(graphNode(structuredData, 'Organization')).toMatchObject({ '@id': 'https://mokapi.io/#organization', name: 'Mokapi', url: 'https://mokapi.io' })
        expect(graphNode(structuredData, 'WebSite')).toMatchObject({ '@id': 'https://mokapi.io/#website', publisher: { '@id': 'https://mokapi.io/#organization' } })
        expect(graphNode(structuredData, 'SoftwareApplication')).toMatchObject({ name: 'Mokapi', url: 'https://mokapi.io', publisher: { '@id': 'https://mokapi.io/#organization' } })
    })

    test('a blog post contains a BlogPosting, its dates and og:type article', async ({ request }) => {
        const html = await (await request.get('/resources/blogs/acceptance-testing')).text()

        const structuredData = structuredDataOf(html)
        expect(graphNode(structuredData, 'Organization')).toBeDefined()
        const article = graphNode(structuredData, 'BlogPosting')
        expect(article).toMatchObject({
            headline: 'Acceptance Testing with Mokapi: Focus on What Matters',
            datePublished: '2025-06-25',
            image: 'https://mokapi.io/acceptance-testing.png',
            author: { '@type': 'Person', name: 'Marcel Lehmann', url: 'https://github.com/marle3003' },
            publisher: { '@id': 'https://mokapi.io/#organization' },
            mainEntityOfPage: 'https://mokapi.io/resources/blogs/acceptance-testing',
        })
        expect(article.dateModified).toMatch(isoDateTime)
        expect(article.description).toBe(metaContent(html, 'name', 'description'))
        expect(breadcrumbNames(structuredData)[0]).toBe('Resources')

        expect(metaContent(html, 'property', 'og:type')).toBe('article')
        expect(metaContent(html, 'property', 'article:published_time')).toBe('2025-06-25')
        expect(metaContent(html, 'property', 'article:modified_time')).toBe(article.dateModified)
        expect(metaContent(html, 'property', 'article:author')).toBe('Marcel Lehmann')
    })

    test('a tutorial contains a TechArticle with the image of the site as fallback', async ({ request }) => {
        const html = await (await request.get('/resources/tutorials/get-started-with-rest-api')).text()

        const article = graphNode(structuredDataOf(html), 'TechArticle')
        expect(article).toMatchObject({
            headline: 'Get started with REST API',
            datePublished: '2023-03-01',
            mainEntityOfPage: 'https://mokapi.io/resources/tutorials/get-started-with-rest-api',
        })
        expect(article.image).toMatch(/^https:\/\/mokapi\.io\/.+\.(png|jpg|jpeg|webp|svg)$/)
        expect(metaContent(html, 'property', 'og:type')).toBe('article')
    })

    test('a docs page contains a breadcrumb without the groups that have no page', async ({ request }) => {
        const html = await (await request.get('/docs/javascript-api/mokapi-http/get')).text()

        const structuredData = structuredDataOf(html)
        const breadcrumb = graphNode(structuredData, 'BreadcrumbList')
        expect(breadcrumb.itemListElement.map((item: { position: number }) => item.position)).toEqual([1, 2, 3])
        expect(breadcrumb.itemListElement[0]).toMatchObject({ name: 'Docs', item: 'https://mokapi.io/docs' })
        expect(breadcrumbNames(structuredData)).toEqual(['Docs', 'JavaScript API', 'get'])
        expect(breadcrumb.itemListElement[2].item).toBe('https://mokapi.io/docs/javascript-api/mokapi-http/get')
        expect(structuredData['@graph'].some((node: { '@type': string }) => node['@type'] === 'BlogPosting' || node['@type'] === 'TechArticle')).toBe(false)
        expect(metaContent(html, 'property', 'og:type')).toBe('website')
        expect(metaContent(html, 'property', 'article:published_time')).toBeUndefined()
    })

    test('a Kafka blog contains its Related section and the links without running JavaScript', async ({ request }) => {
        const html = await (await request.get('/resources/blogs/testing-kafka-workflows-playwright')).text()

        expect(html).toMatch(/<section[^>]*class="related"/)
        expect(html).toContain('id="related-heading"')
        for (const link of ['/kafka', '/docs/kafka/overview', '/resources/tutorials/get-started-with-kafka']) {
            expect(html, link).toContain(`href="${link}"`)
        }
    })

    test('/http contains highlighted code in the landing page code block', async ({ request }) => {
        const html = await (await request.get('/http')).text()

        expect(html).toMatch(/<pre[^>]*>\s*<code[^>]*>(?:(?!<\/code>)[\s\S])*<span class="hljs-/)
    })
})

test.describe('pre-rendered docs sidebar', () => {

    function tagWithId(html: string, id: string): string | undefined {
        return html.match(new RegExp(`<[a-z]+\\s[^>]*\\sid="${id}"[^>]*>`))?.[0]
    }

    function classesOf(tag: string | undefined): string[] {
        return (attributeOf(tag, 'class') ?? '').split(/\s+/)
    }

    // the HTTP group links to its overview page: its link and section are labelled by the same id
    const httpLink = 'section-nav-docs-http-overview'
    const httpSection = 'nav-docs-http-overview'

    test('the HTTP overview marks the group link as active and the group as expanded', async ({ request }) => {
        const html = await (await request.get('/docs/http/overview')).text()

        expect(classesOf(tagWithId(html, httpLink))).toContain('active')
        expect(classesOf(tagWithId(html, httpSection))).toContain('show')
    })

    test('a page of the group expands it without marking the group link as active', async ({ request }) => {
        const html = await (await request.get('/docs/http/quick-start')).text()

        expect(classesOf(tagWithId(html, httpLink))).not.toContain('active')
        expect(classesOf(tagWithId(html, httpSection))).toContain('show')
    })
})

test.describe('pre-rendered table of contents of a docs page', () => {
    const path = '/docs/http/overview'

    test('the HTML has the "On this page" list with links to the heading ids', async ({ request }) => {
        const html = await (await request.get(path)).text()

        expect(html).toContain('aria-label="On this page"')
        expect(html).toMatch(/<a [^>]*href="\/docs\/http\/overview#basic-usage"[^>]*>Basic Usage<\/a>/)
        expect(html).toMatch(/<h2 id="basic-usage">Basic Usage<\/h2>/)
        expect(html).not.toContain('aria-current="location"')
    })

    test.describe('at 1400px', () => {
        test.use({ viewport: { width: 1400, height: 900 } })

        test('the list keeps the pre-rendered DOM instead of rendering it again', async ({ page }) => {
            const releaseScripts = await holdScripts(page)

            try {
                await page.goto(path, { waitUntil: 'commit' })
                const toc = page.getByRole('navigation', { name: 'On this page' })
                await expect(toc).toBeVisible()
                expect(await isAppMounted(page)).toBe(false)
                const prerendered = await toc.elementHandle()

                releaseScripts()
                await expectAppMounted(page)

                expect(await prerendered!.evaluate((node) => node === document.querySelector('nav[aria-label="On this page"]'))).toBe(true)
                await expect(toc.locator('a[aria-current="location"]')).toHaveCount(1)
            } finally {
                releaseScripts()
            }
        })
    })
})

test.describe('without JavaScript', () => {
    test.use({ javaScriptEnabled: false })

    test('a docs page shows its heading', async ({ page }) => {
        await page.goto('/docs/http/overview')

        await expect(page.getByRole('heading', { name: 'Mocking HTTP APIs', level: 1 })).toBeVisible()
    })
})

test.describe('hydration', () => {

    // Vue 3 production builds don't warn about mismatches. When the client doesn't adopt the
    // pre-rendered DOM it renders it again and the nodes are replaced, which this test catches.
    // The Markdown of a docs page is rendered by RenderedHtml, which keeps the nodes of the HTML
    // (v-html would set it again), so for docs pages the first node of the content is checked.
    for (const { path, selector } of [
        { path: '/http', selector: 'h1' },
        { path: '/docs/http/overview', selector: 'main .content > :first-child' },
    ]) {
        test(`${path} keeps the pre-rendered DOM instead of rendering it again`, async ({ page }) => {
            const releaseScripts = await holdScripts(page)

            try {
                await page.goto(path, { waitUntil: 'commit' })
                const element = page.locator(selector)
                await expect(element).toBeVisible()
                expect(await isAppMounted(page)).toBe(false)
                const prerendered = await element.elementHandle()

                releaseScripts()
                await expectAppMounted(page)

                expect(await prerendered!.evaluate((node, selector) => node === document.querySelector(selector), selector)).toBe(true)
            } finally {
                releaseScripts()
            }
        })
    }

    test.describe('head tags of the client over the pre-rendered ones', () => {

        async function expectOneHead(page: Page, expected: { title: string, description?: string, canonical: string }) {
            await expect(page.locator('meta[name="description"]')).toHaveCount(1)
            await expect(page.locator('link[rel="canonical"]')).toHaveCount(1)
            await expect(page.locator('meta[property="og:title"]')).toHaveCount(1)
            expect(await page.locator('script[type="application/ld+json"]').count()).toBeLessThanOrEqual(1)

            await expect(page).toHaveTitle(new RegExp('^' + expected.title.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
            await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', expected.canonical)
            await expect(page.locator('meta[property="og:title"]')).toHaveAttribute('content', await page.title())
            if (expected.description) {
                await expect(page.locator('meta[name="description"]')).toHaveAttribute('content', expected.description)
            }
        }

        test('after hydration', async ({ page }) => {
            const http = pages[1]!
            await page.goto(http.path)
            await expectAppMounted(page)

            await expectOneHead(page, http)
        })

        test('after a navigation to another page', async ({ page }) => {
            await page.goto('/docs/http/overview')
            await expectAppMounted(page)

            await page.locator('.sidebar a[href$="/docs/http/quick-start"]').click()
            await expect(page.getByRole('heading', { name: 'Mocking the Petstore REST API', level: 1 })).toBeVisible()

            await expectOneHead(page, { title: 'HTTP API Mocking: Mock the Swagger Petstore', canonical: 'https://mokapi.io/docs/http/quick-start' })
        })

        test('on the home page after the GitHub release is known', async ({ page }) => {
            await page.route('https://api.github.com/**', (route) =>
                route.fulfill({
                    json: route.request().url().endsWith('/releases/latest') ? { tag_name: 'v9.9.9' } : { stargazers_count: 4242 },
                }))
            const home = pages[0]!
            await page.goto(home.path)
            await expect(page.locator('.stars')).toContainText('4242')

            await expectOneHead(page, home)
            await expect(page.locator('script[type="application/ld+json"]')).toHaveCount(1)
            expect(graphNode(JSON.parse((await page.locator('script[type="application/ld+json"]').textContent())!), 'SoftwareApplication').softwareVersion).toBe('9.9.9')
        })
    })

    test('the structured data of the home page is gone after a navigation to another page', async ({ page }) => {
        await page.goto(pages[0]!.path)
        await expectAppMounted(page)
        await expect(page.locator('script[type="application/ld+json"]')).toHaveCount(1)

        await page.getByRole('link', { name: 'HTTP', exact: true }).first().click()
        await expect(page.getByRole('heading', { name: pages[1]!.h1, level: 1 })).toBeVisible()

        await expect(page.locator('script[type="application/ld+json"]')).toHaveCount(0)
    })

    test('client navigation from a blog to docs to a landing page leaves no structured data of the previous page', async ({ page }) => {
        await page.goto('/resources/blogs/acceptance-testing')
        await expectAppMounted(page)
        await expect(page.locator('script[type="application/ld+json"]')).toHaveCount(1)
        await expect(page.locator('meta[property="og:type"]')).toHaveAttribute('content', 'article')
        await expect(page.locator('meta[property="article:published_time"]')).toHaveAttribute('content', '2025-06-25')

        await page.getByRole('link', { name: 'Docs', exact: true }).first().click()
        await expect(page).toHaveURL(/\/docs\//)
        await expect(page.locator('meta[property="og:type"]')).toHaveAttribute('content', 'website')
        await expect(page.locator('meta[property="article:published_time"]')).toHaveCount(0)
        await expect(page.locator('meta[property="article:modified_time"]')).toHaveCount(0)
        await expect(page.locator('meta[property="article:author"]')).toHaveCount(0)
        await expect(page.locator('script[type="application/ld+json"]')).toHaveCount(1)
        const types = JSON.parse((await page.locator('script[type="application/ld+json"]').textContent())!)['@graph'].map((node: { '@type': string }) => node['@type'])
        expect(types).toEqual(['Organization', 'BreadcrumbList'])

        await page.getByRole('link', { name: 'HTTP', exact: true }).first().click()
        await expect(page.getByRole('heading', { name: pages[1]!.h1, level: 1 })).toBeVisible()
        await expect(page.locator('script[type="application/ld+json"]')).toHaveCount(0)
    })

    test('the page works after hydration: theme switch', async ({ page }) => {
        await page.goto('/docs/http/overview')
        await expectAppMounted(page)
        await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')

        await visibleThemeIcon(page, 'dark').click()

        await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
        await expect(visibleThemeIcon(page, 'light')).toBeVisible()
    })

    test('the theme switches without a reload and keeps the scroll position', async ({ page }) => {
        await page.goto('/docs/http/overview')
        await expectAppMounted(page)
        await page.evaluate(() => {
            window.scrollTo({ top: 300, behavior: 'instant' })
            ;(window as unknown as { marker: string }).marker = 'same page'
        })
        await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0)
        const scrollY = await page.evaluate(() => window.scrollY)
        const navigations: string[] = []
        page.on('framenavigated', frame => navigations.push(frame.url()))
        page.on('load', () => navigations.push('load'))

        await visibleThemeIcon(page, 'dark').click()

        await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
        expect(await page.evaluate(() => (window as unknown as { marker: string }).marker)).toBe('same page')
        expect(await page.evaluate(() => window.scrollY)).toBe(scrollY)
        expect(navigations).toEqual([])
    })

    // Blocked site data makes localStorage.getItem throw a SecurityError, the inline script of the
    // page then uses the OS preference.
    test('the page falls back to the OS preference when reading the theme throws', async ({ page }) => {
        const errors: Error[] = []
        page.on('pageerror', error => errors.push(error))
        await page.addInitScript(() => {
            const getItem = Storage.prototype.getItem
            Storage.prototype.getItem = function (key: string) {
                if (key === 'theme') {
                    throw new DOMException('blocked', 'SecurityError')
                }
                return getItem.call(this, key)
            }
        })
        await page.emulateMedia({ colorScheme: 'light' })

        await page.goto('/docs/http/overview')
        await expectAppMounted(page)

        const html = page.locator('html')
        await expect(html).toHaveAttribute('data-theme', 'light')
        await expect(html).toHaveAttribute('data-bs-theme', 'light')
        await expect(html).toHaveAttribute('style', /color-scheme:\s*light/)
        expect(errors).toEqual([])
    })

    // The project stores the dark theme in localStorage. The page is pre-rendered once for all
    // visitors, so the icon must follow the theme the inline script of the page sets.
    test('the header shows the icon of the stored theme before and after hydration', async ({ page }) => {
        const releaseScripts = await holdScripts(page)

        try {
            await page.goto('/docs/http/overview', { waitUntil: 'commit' })
            await expect(visibleThemeIcon(page, 'dark')).toBeVisible()
            await expect(visibleThemeIcon(page, 'light')).toHaveCount(0)
            expect(await isAppMounted(page)).toBe(false)

            releaseScripts()
            await expectAppMounted(page)

            await expect(visibleThemeIcon(page, 'dark')).toBeVisible()
            await expect(visibleThemeIcon(page, 'light')).toHaveCount(0)
        } finally {
            releaseScripts()
        }
    })
})

// 404.html is what the web server answers for every unknown URL (ErrorDocument in
// public/website/.htaccess). The preview server doesn't, so the tests serve it the same way.
test.describe('404 page', () => {

    async function notFoundHtml(request: APIRequestContext): Promise<string> {
        const response = await request.get('/404.html')
        expect(response.status()).toBe(200)
        return response.text()
    }

    async function serveNotFound(page: Page, request: APIRequestContext, path: string) {
        const body = await notFoundHtml(request)
        await page.route(`**${path}`, (route) =>
            route.request().resourceType() === 'document'
                ? route.fulfill({ status: 404, contentType: 'text/html', body })
                : route.fallback())
    }

    test('404.html contains the not found page and its head without running JavaScript', async ({ request }) => {
        const html = await notFoundHtml(request)

        expect(titleOf(html)).toBe('Page not found | Mokapi')
        expect(metaContent(html, 'name', 'robots')).toBe('noindex')
        expect(canonicalOf(html)).toBeUndefined()
        expect(html).not.toMatch(/property="og:/)
        expect(html).not.toContain('application/ld+json')
        expect(html).toMatch(/<header/)
        expect(html).toContain('Page not found')
        expect(html).toContain('Back to Home')
        expect(h1Of(html)).toBeUndefined()
    })

    for (const path of ['/does-not-exist', '/docs/foo', '/resources/foo']) {
        test(`${path} served as 404.html keeps its DOM after hydration and has no docs layout`, async ({ page, request }) => {
            await serveNotFound(page, request, path)
            const releaseScripts = await holdScripts(page)

            try {
                await page.goto(path, { waitUntil: 'commit' })
                const message = page.locator('main .message')
                await expect(message).toHaveText('Page not found')
                await expect(page.locator('main.has-sidebar')).toHaveCount(0)
                expect(await isAppMounted(page)).toBe(false)
                const prerendered = await message.elementHandle()

                releaseScripts()
                await expectAppMounted(page)

                expect(await prerendered!.evaluate((node) => node === document.querySelector('main .message'))).toBe(true)
                await expect(page.locator('main.has-sidebar')).toHaveCount(0)
                await expect(page.locator('main .message')).toHaveText('Page not found')
                await expect(page.locator('header')).toBeVisible()
                expect(new URL(page.url()).pathname).toBe(path)
                await expect(page).toHaveTitle('Page not found | Mokapi')
                await expect(page.locator('meta[name="robots"]')).toHaveCount(1)
                await expect(page.locator('meta[name="robots"]')).toHaveAttribute('content', 'noindex')
                await expect(page.locator('link[rel="canonical"]')).toHaveCount(0)
                await expect(page.locator('meta[property^="og:"]')).toHaveCount(0)
            } finally {
                releaseScripts()
            }
        })
    }
})

// Vue marks the container of a mounted app, also when it hydrates (data-v-app is only set when the app
// renders on its own)
async function isAppMounted(page: Page): Promise<boolean> {
    return page.evaluate(() => '__vue_app__' in document.getElementById('app')!)
}

async function expectAppMounted(page: Page) {
    await page.waitForFunction(() => '__vue_app__' in document.getElementById('app')!)
}

// Keeps the JavaScript of the app back, so the page can be looked at as the server rendered it
async function holdScripts(page: Page): Promise<() => void> {
    let release!: () => void
    const released = new Promise<void>((resolve) => { release = resolve })
    await page.route(/\/assets\/[^/]+\.js$/, async (route) => {
        await released
        await route.continue().catch(() => { /* test finished */ })
    })
    return release
}

// The header has the tools twice (desktop and collapsed navbar), only one is visible. The icon is
// found by the theme it is shown in; the pre-rendered button has no tooltip for the theme yet.
function visibleThemeIcon(page: Page, theme: 'light' | 'dark') {
    return page.locator(`header .icon-in-${theme}-theme:visible`)
}

test('the demo dashboard still renders in the browser', async ({ page }) => {
    await page.goto('/dashboard-demo')

    await expect(page.getByRole('navigation', { name: 'Tabs' }).locator('a[aria-current="page"]')).toHaveText('Overview')
    await expect(page.getByRole('link', { name: /HTTP requests/ })).toBeVisible()
})
