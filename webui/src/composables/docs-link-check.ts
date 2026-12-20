import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { useFileResolver } from './file-resolver'

// Everything the check needs to know about the site. The tests fill it from the real docs folder
// or from in-memory fixtures.
export interface DocsSite {
  config: DocConfig
  // Markdown of the pages by DocEntry.source
  sources: Record<string, string>
  // paths relative to docs/ and to public/website/
  docsFiles: ReadonlySet<string>
  publicFiles: ReadonlySet<string>
  // a route of the app other than a docs page, e.g. /dashboard-demo
  isRoute(path: string): boolean
  // renders like the website does for a page at pagePath (links are resolved against it)
  render(markdown: string, pagePath: string): string
}

const siteOrigin = 'http://site'
const ownHosts = ['mokapi.io', 'www.mokapi.io']
const docsPrefixes = ['/docs/', '/resources/']

const { resolve } = useFileResolver()

// Checks the links and images of the HTML a docs page is rendered to, that is, the URLs a reader
// follows on the website.
export function createLinkChecker(site: DocsSite) {
  const renderedPages = new Map<string, HTMLElement>()
  let checkedLinks = 0

  function renderedPage(entry: DocEntry): HTMLElement | undefined {
    const source = site.sources[entry.source ?? '']
    if (source === undefined) {
      return undefined
    }
    let root = renderedPages.get(entry.source!)
    if (!root) {
      root = document.createElement('div')
      root.innerHTML = site.render(source, entry.path ?? '')
      renderedPages.set(entry.source!, root)
    }
    return root
  }

  function brokenLinks(entry: DocEntry): string[] {
    const page = renderedPage(entry)
    if (!page || page.innerHTML === '') {
      return ['page renders no HTML']
    }
    const problems: string[] = []
    for (const element of page.querySelectorAll('a[href], img[src]')) {
      checkedLinks++
      const isImage = element instanceof HTMLImageElement
      const target = internalTarget(element.getAttribute(isImage ? 'src' : 'href')!, entry.path ?? '')
      if (!target) {
        continue
      }
      const path = decodeURIComponent(target.pathname)
      const problem = isImage ? imageProblem(path) : linkProblem(path, decodeURIComponent(target.hash.slice(1)))
      if (problem) {
        const text = isImage ? element.getAttribute('alt') : element.textContent
        problems.push(`${target.pathname}${target.search}${target.hash} ("${text?.trim()}"): ${problem}`)
      }
    }
    return problems
  }

  function linkProblem(path: string, anchor: string): string | undefined {
    if (docsPrefixes.some((prefix) => path.startsWith(prefix))) {
      const target = resolve(site.config, { path } as RouteLocationNormalizedLoaded)
      return target ? anchorProblem(target, anchor) : 'page not registered in docs/config.json'
    }
    if (!site.isRoute(path)) {
      return 'no page or route'
    }
    return anchor ? 'anchor on a route without Markdown' : undefined
  }

  function anchorProblem(target: DocEntry, anchor: string): string | undefined {
    if (!anchor) {
      return undefined
    }
    const page = renderedPage(target)
    if (!page) {
      return 'anchor on a page without Markdown'
    }
    const found = [...page.querySelectorAll('[id]')].some((element) => element.id === anchor)
    return found ? undefined : `no element with id "${anchor}"`
  }

  // docs images live next to their Markdown, all other images in the public folder of the website
  function imageProblem(path: string): string | undefined {
    const docsPrefix = '/docs/'
    const exists = path.startsWith(docsPrefix)
      ? site.docsFiles.has(path.slice(docsPrefix.length))
      : site.publicFiles.has(path.slice(1))
    return exists ? undefined : 'image file not found'
  }

  // lets a test see that it checked something at all
  return { brokenLinks, get checkedLinks() { return checkedLinks } }
}

// The URL of a link on this site, or undefined for external links and mailto:. A link without
// leading slash resolves against <base href="/"> of index.html, a bare #anchor against the page.
function internalTarget(href: string, pagePath: string): URL | undefined {
  const url = new URL(href, siteOrigin + (href.startsWith('#') ? pagePath : '/'))
  const isOwnWebsite = ['http:', 'https:'].includes(url.protocol) && ownHosts.includes(url.hostname)
  return url.origin === siteOrigin || isOwnWebsite ? url : undefined
}
