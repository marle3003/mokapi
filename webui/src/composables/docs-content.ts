import type { RouteLocationNormalizedLoaded } from "vue-router"
import { useFileResolver } from "./file-resolver"
import type { RelatedCatalog } from "./related-links"

// The dashboard embedded in the Mokapi binary ships the reference docs only, not the resources
// (blogs, tutorials, examples) of the website. Rollup drops the glob of the other mode. The same
// rule is in vite-plugin-docs-index.ts.
const loaders = import.meta.env.VITE_WEBSITE === 'true'
  ? import.meta.glob('/src/assets/docs/**/*.md', { query: '?raw', import: 'default' })
  : import.meta.glob(['/src/assets/docs/**/*.md', '!/src/assets/docs/resources/**'], { query: '?raw', import: 'default' })

const loaded = new Map<string, string>()
let dates: { [source: string]: string } = {}
let relatedCatalog: RelatedCatalog | undefined

function toKey(source: string): string {
  return `/src/assets/docs/${source}`
}

// The Git dates only feed the structured data of a resource (blog, tutorial). If their chunk can't
// be loaded, the page still renders, just without an article node, and the next navigation tries again.
async function loadDates(source: string): Promise<void> {
  if (!source.startsWith('resources/')) {
    return
  }
  try {
    dates = (await import('virtual:docs-dates')).default
  } catch (error) {
    console.error(`Failed to load the dates of ${source}`, error)
  }
}

// The cards of the "Related" block exist on the website only. The condition lets Rollup drop the
// import from the dashboard build. Without the catalog a page renders without the block, and the
// next navigation tries again.
async function loadRelatedCatalog(): Promise<void> {
  if (import.meta.env.VITE_WEBSITE === 'true' && !relatedCatalog) {
    try {
      relatedCatalog = (await import('virtual:docs-related')).default
    } catch (error) {
      console.error('Failed to load the related links', error)
    }
  }
}

// Each Markdown file is its own chunk, so a page only downloads its own content. A resource also
// loads the Git dates, so its structured data has dateModified on the first render. On the website
// every page loads the catalog of the "Related" block, so it is rendered on the first render too.
// A chunk that can't be loaded (offline, gone after a deploy) counts as no content and is not
// cached, so the next navigation tries again.
export async function loadMarkdown(source: string): Promise<string | undefined> {
  const key = toKey(source)
  const load = loaders[key]
  await loadRelatedCatalog()
  if (!loaded.has(key) && load) {
    await loadDates(source)
    try {
      loaded.set(key, await load() as string)
    } catch (error) {
      console.error(`Failed to load Markdown of ${source}`, error)
      return undefined
    }
  }
  return loaded.get(key)
}

// Lets a page that was loaded before render without waiting, e.g. on a change of the hash only.
export function getLoadedMarkdown(source: string): string | undefined {
  return loaded.get(toKey(source))
}

// Cards of the "Related" block, once a page is loaded. Empty in the dashboard build.
export function getRelatedCatalog(): RelatedCatalog {
  return relatedCatalog ?? {}
}

// ISO UTC date of the last Git commit of a resource, once its Markdown is loaded.
export function getLastModified(source: string): string | undefined {
  return dates[source]
}

// Loads the Markdown of the page of a route before it is rendered: for pre-rendering, and in the
// browser before hydration, which needs the content on the first render.
export async function preloadPageContent(nav: DocConfig, route: RouteLocationNormalizedLoaded): Promise<void> {
  const source = useFileResolver().resolve(nav, route)?.source
  if (source) {
    await loadMarkdown(source)
  }
}
