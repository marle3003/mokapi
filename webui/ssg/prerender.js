// Pre-renders the website after `vite build --mode website` and the server build
// (`vite build --mode website --ssr src/entry-server.ts --outDir dist-ssr`):
// `node ssg/prerender.js [distDir]` (distDir defaults to ../dist, the server bundle is expected in
// the folder `dist-ssr` next to it).
//
// The built index.html is the template. The app is rendered with its content and head into
// <div id="app"> and written to `<path>.html` (`/` as home.html) for
//   - `/` and every URL of sitemap.xml,
//   - every internal link target in a generated page that is a route of the app (e.g. /resources,
//     which is not in the sitemap), until no new target appears. Not /dashboard-demo (rendered in the
//     browser) and not redirects of .htaccess.
// The web server serves it for `/path` (public/website/.htaccess), the browser hydrates it.
// Fails (exit code 1) when
//   - a route is "page not found",
//   - a URL of sitemap.xml has no generated file,
//   - a generated page has no <h1> (the page not found view has none either),
//   - there is no valid 404.html or .htaccess has no `ErrorDocument 404 /404.html`,
//   - public/website/.htaccess still switches on HTTP_USER_AGENT (every visitor gets the same files),
//   - the JSON-LD of a page doesn't parse, or `/` has no WebSite, a blog or tutorial no article node, a docs page no BreadcrumbList,
//   - an image in the built site is larger than 300 KB (videos are not checked).
// Internal links without a target are only printed.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { articleType } from '../src/composables/structured-data.ts'

const webuiDir = path.join(path.dirname(fileURLToPath(import.meta.url)), '..')
const htaccessFile = path.join(webuiDir, 'public/website/.htaccess')
const siteOrigin = 'https://mokapi.io'

// rendered in the browser, from the demo recording
const demoDashboardRoute = '/dashboard-demo'

export function sitemapPaths(distDir) {
  const sitemap = fs.readFileSync(path.join(distDir, 'sitemap.xml'), 'utf8')
  return [...sitemap.matchAll(/<loc>(.*?)<\/loc>/g)].map(([, url]) => new URL(url).pathname)
}

// `/` is the shell of the app (index.html), the home page is generated as home.html
export function generatedFileOf(distDir, urlPath) {
  const name = urlPath === '/' ? 'home' : decodeURIComponent(urlPath).replace(/^\/|\/$/g, '')
  return path.join(distDir, name + '.html')
}

export function checkSitemapHasFiles(distDir, paths) {
  return paths
    .filter((p) => !fs.existsSync(generatedFileOf(distDir, p)))
    .map((p) => `no file for ${p}: expected ${path.relative(distDir, generatedFileOf(distDir, p))}`)
}

export function checkPageHasContent(distDir, paths) {
  const errors = []
  for (const p of paths) {
    const file = generatedFileOf(distDir, p)
    if (!fs.existsSync(file)) {
      continue // reported by checkSitemapHasFiles
    }
    if (!/<h1[\s>]/.test(fs.readFileSync(file, 'utf8'))) {
      errors.push(`${p} has no <h1> (the page not found view has none either)`)
    }
  }
  return errors
}

function structuredDataScriptsOf(html) {
  return [...html.matchAll(/<script type="application\/ld\+json"[^>]*>([\s\S]*?)<\/script>/g)].map(([, json]) => json)
}

// The node type a page must have in its JSON-LD graph, see DocsView.vue and Home.vue
function requiredNodeType(urlPath) {
  if (urlPath === '/') {
    return 'WebSite'
  }
  if (urlPath.startsWith('/docs/')) {
    return 'BreadcrumbList'
  }
  return articleType(urlPath)
}

// Search engines read the JSON-LD of the pre-rendered HTML, so a page that lost its nodes (or has
// a script that no longer parses) must fail the build instead of silently dropping out of rich results.
export function checkStructuredData(distDir, paths) {
  const errors = []
  for (const p of paths) {
    const file = generatedFileOf(distDir, p)
    if (!fs.existsSync(file)) {
      continue // reported by checkSitemapHasFiles
    }
    const scripts = structuredDataScriptsOf(fs.readFileSync(file, 'utf8'))
    if (scripts.length > 1) {
      errors.push(`${p} has ${scripts.length} JSON-LD scripts, expected at most one`)
      continue
    }
    let types = []
    try {
      types = scripts.flatMap((json) => JSON.parse(json)['@graph'] ?? []).map((node) => node['@type'])
    } catch {
      errors.push(`${p} has JSON-LD that is not valid JSON`)
      continue
    }
    const required = requiredNodeType(p)
    if (required && !types.includes(required)) {
      errors.push(`${p} has no ${required} in its JSON-LD`)
    }
  }
  return errors
}

export const maxImageBytes = 300 * 1024

// Images that may exceed maxImageBytes: { file: 'assets/name.png' (relative to dist), reason: '...' }
export const imageSizeAllowlist = []

const imageExtensions = new Set(['.png', '.jpg', '.jpeg', '.gif', '.webp', '.avif', '.svg'])

function filesOf(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const file = path.join(dir, entry.name)
    return entry.isDirectory() ? filesOf(file) : [file]
  })
}

// Large images slow down the first load (and the Core Web Vitals that search engines rank by).
export function checkImageSizes(distDir, allowlist = imageSizeAllowlist) {
  const allowed = new Set(allowlist.map(({ file }) => file))
  return filesOf(distDir)
    .filter((file) => imageExtensions.has(path.extname(file).toLowerCase()))
    .map((file) => ({ name: path.relative(distDir, file).split(path.sep).join('/'), bytes: fs.statSync(file).size }))
    .filter(({ name, bytes }) => bytes > maxImageBytes && !allowed.has(name))
    .map(({ name, bytes }) => `${name} is ${Math.ceil(bytes / 1024)} KB, larger than the limit of ${maxImageBytes / 1024} KB`)
}

export function checkHtaccessIsNotUserAgentBased(file = htaccessFile) {
  return fs.readFileSync(file, 'utf8').includes('HTTP_USER_AGENT')
    ? [`${path.relative(webuiDir, file)} still depends on HTTP_USER_AGENT`]
    : []
}

export function checkHtaccessHasErrorDocument(file = htaccessFile) {
  return /^\s*ErrorDocument\s+404\s+\/404\.html\s*$/m.test(fs.readFileSync(file, 'utf8'))
    ? []
    : [`${path.relative(webuiDir, file)} has no "ErrorDocument 404 /404.html"`]
}

// the content of all robots meta tags, joined (the template has one with INDEX, FOLLOW)
function robotsOf(html) {
  return [...html.matchAll(/<meta\s[^>]*name="robots"[^>]*>/gi)]
    .map(([tag]) => tag.match(/content="([^"]*)"/i)?.[1])
    .join(',')
}

// 404.html is what the web server sends for every unknown URL, with the status 404. It is the generic
// not found page: noindex, nothing that describes a real page (canonical, Open Graph, JSON-LD), and
// the marker that tells the client to keep this page even where the router would match another route.
export function checkNotFoundPage(distDir) {
  const file = path.join(distDir, '404.html')
  if (!fs.existsSync(file)) {
    return ['no file for the not found page: expected 404.html']
  }
  const html = fs.readFileSync(file, 'utf8')
  const checks = [
    [/<title>Page not found \| Mokapi<\/title>/.test(html), 'must have the title "Page not found | Mokapi"'],
    [robotsOf(html) === 'noindex', 'must have <meta name="robots" content="noindex"> and no other robots tag'],
    [!/rel="canonical"/.test(html), 'must have no canonical link'],
    [!/property="og:/.test(html), 'must have no og: tags'],
    [!/application\/ld\+json/.test(html), 'must have no JSON-LD'],
    [!/<meta\s[^>]*name="description"/.test(html), 'must have no meta description'],
    [/<div id="app"[^>]*>[\s\S]*Page not found/.test(html), 'must show "Page not found"'],
    [!/<h1[\s>]/.test(html), 'must have no <h1>'],
    [/<div id="app" data-not-found>/.test(html), 'must mark #app with data-not-found'],
  ]
  return checks.filter(([ok]) => !ok).map(([, message]) => `404.html ${message}`)
}

// Source patterns of the unconditional redirects in .htaccess, e.g. ^docs/guides/http/?$
// (rules after a RewriteCond, like www to non-www, don't say which pages are redirected)
export function redirectPatterns(file = htaccessFile) {
  const patterns = []
  let conditioned = false
  for (const line of fs.readFileSync(file, 'utf8').split('\n')) {
    if (/^\s*RewriteCond\s/.test(line)) {
      conditioned = true
    } else if (/^\s*RewriteRule\s/.test(line)) {
      const pattern = line.match(/^\s*RewriteRule\s+(\S+)\s+\S+\s+\[[^\]]*R=30\d/)?.[1]
      if (pattern && !conditioned) {
        patterns.push(new RegExp(pattern))
      }
      conditioned = false
    }
  }
  return patterns
}

function internalLinksOf(html) {
  return [...html.matchAll(/<a\s[^>]*href="([^"]*)"/g)]
    .map(([, href]) => {
      try {
        return new URL(href.replace(/&amp;/g, '&'), siteOrigin + '/')
      } catch {
        return undefined
      }
    })
    .filter((url) => url !== undefined && url.origin === siteOrigin)
    .map((url) => decodeURIComponent(url.pathname))
}

function isFile(file) {
  return fs.existsSync(file) && fs.statSync(file).isFile()
}

function isDemoDashboard(link) {
  return link === demoDashboardRoute || link.startsWith(demoDashboardRoute + '/')
}

function isRedirect(link, redirects) {
  return redirects.some((pattern) => pattern.test(link.replace(/^\//, '')))
}

export function findLinksWithoutTarget(distDir, paths) {
  const redirects = redirectPatterns()
  const hasTarget = (link) =>
    link === '/' ||
    fs.existsSync(generatedFileOf(distDir, link)) ||
    isFile(path.join(distDir, link)) ||
    isDemoDashboard(link) ||
    isRedirect(link, redirects)

  const warnings = []
  for (const p of new Set(['/', ...paths])) {
    const file = generatedFileOf(distDir, p)
    if (!fs.existsSync(file)) {
      continue
    }
    for (const link of new Set(internalLinksOf(fs.readFileSync(file, 'utf8')))) {
      if (!hasTarget(link)) {
        warnings.push(`${p} links to ${link}`)
      }
    }
  }
  return warnings
}

function escapeHtml(text) {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

// A head tag of the page replaces the tag of the template with the same selector, e.g.
// meta[name="description"] or script[type="application/ld+json"] (see HeadTag in meta.ts).
function withoutTag(html, { selector }) {
  const [, tagName, attribute, value] = selector.match(/^(\w+)\[([\w:-]+)="([^"]*)"\]$/)
  const attributeValue = value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  const opening = `<${tagName}\\s[^>]*\\b${attribute}="${attributeValue}"[^>]*>`
  const element = tagName === 'script' ? `${opening}[\\s\\S]*?</script>` : opening
  return html.replace(new RegExp(`[ \\t]*${element}\\n?`, 'i'), '')
}

function renderTag({ tagName, attributes, text }) {
  const attributeList = Object.entries(attributes).map(([name, value]) => ` ${name}="${escapeHtml(value)}"`).join('')
  // JSON must not be escaped, but must not end the script element either
  return tagName === 'script'
    ? `<script${attributeList}>${text.replace(/</g, '\\u003c')}</script>`
    : `<${tagName}${attributeList}>`
}

export function renderPage(template, { html, head }) {
  let page = template
  if (head.title !== undefined) {
    page = page.replace(/<title>[^<]*<\/title>/, () => `<title>${escapeHtml(head.title)}</title>`)
  }
  for (const tag of head.tags) {
    page = withoutTag(page, tag)
  }
  const tags = head.tags.map((tag) => `    ${renderTag(tag)}\n`).join('')
  return page
    .replace('</head>', () => `${tags}  </head>`)
    .replace('<div id="app"></div>', () => `<div id="app">${html}</div>`)
}

// The template describes the home page (description, Open Graph), which the not found page must not.
const notFoundUrl = '/page-not-found'
const templateDefaultSelectors = [
  'meta[name="description"]',
  ...['og:url', 'og:title', 'og:description', 'og:image', 'og:image:alt', 'og:type'].map((name) => `meta[property="${name}"]`),
]

// `data-not-found` tells the client to keep this page where the router would match another route
// (/docs/foo is DocsView), see src/router/index.ts.
export function renderNotFoundPage(template, page) {
  const withoutDefaults = templateDefaultSelectors.reduce((html, selector) => withoutTag(html, { selector }), template)
  return renderPage(withoutDefaults, page).replace('<div id="app">', '<div id="app" data-not-found>')
}

export async function loadServerBundle(distDir) {
  return import(pathToFileURL(path.join(distDir, '..', 'dist-ssr', 'entry-server.js')).href)
}

// Returns the rendered paths, the ones found through links (not in sitemap.xml) and the errors.
export async function prerender(distDir, { render, isRouteOfApp }) {
  const template = fs.readFileSync(path.join(distDir, 'index.html'), 'utf8')
  const redirects = redirectPatterns()
  const errors = []
  const rendered = []
  const linked = []
  const queued = new Set(['/', ...sitemapPaths(distDir)])
  const isNewPageOfApp = (link) =>
    !queued.has(link) && !isDemoDashboard(link) && !isRedirect(link, redirects) && isRouteOfApp(link)

  // one after the other: router and Markdown cache of the app are singletons
  for (const urlPath of queued) {
    const page = await render(urlPath)
    if (page.routeName === 'not-found') {
      errors.push(`${urlPath} is not a route of the app (not-found)`)
      continue
    }
    const file = generatedFileOf(distDir, urlPath)
    const content = renderPage(template, page)
    fs.mkdirSync(path.dirname(file), { recursive: true })
    fs.writeFileSync(file, content)
    rendered.push(urlPath)

    for (const link of internalLinksOf(content)) {
      if (isNewPageOfApp(link)) {
        queued.add(link) // a Set visits what is added while looping
        linked.push(link)
      }
    }
  }

  const notFound = await render(notFoundUrl)
  if (notFound.routeName === 'not-found') {
    fs.writeFileSync(path.join(distDir, '404.html'), renderNotFoundPage(template, notFound))
  } else {
    errors.push(`${notFoundUrl} is a route of the app, 404.html needs an unknown URL`)
  }
  return { rendered, linked, errors }
}

// `paths` are the pages that were rendered
export function runChecks(distDir, paths = ['/', ...sitemapPaths(distDir)]) {
  const errors = [
    ...checkSitemapHasFiles(distDir, sitemapPaths(distDir)),
    ...checkPageHasContent(distDir, paths),
    ...checkStructuredData(distDir, paths),
    ...checkHtaccessIsNotUserAgentBased(),
    ...checkHtaccessHasErrorDocument(),
    ...checkNotFoundPage(distDir),
    ...checkImageSizes(distDir),
  ]
  const warnings = findLinksWithoutTarget(distDir, paths)
  return { errors, warnings }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const distDir = path.resolve(process.argv[2] ?? path.join(webuiDir, 'dist'))
  const serverBundle = await loadServerBundle(distDir)
  const { rendered, linked, errors: renderErrors } = await prerender(distDir, serverBundle)
  const { errors, warnings } = runChecks(distDir, rendered)
  errors.unshift(...renderErrors)
  console.log(`prerender: ${rendered.length} pages rendered, ${linked.length} of them found through links`)
  for (const link of linked) {
    console.log(`  rendered from links: ${link}`)
  }
  for (const warning of warnings) {
    console.warn(`warning: ${warning}`)
  }
  for (const error of errors) {
    console.error(`error: ${error}`)
  }
  if (errors.length > 0) {
    console.error(`prerender: ${errors.length} check(s) failed`)
    process.exit(1)
  }
  console.log(`prerender: all checks passed (${warnings.length} warning(s))`)
}
