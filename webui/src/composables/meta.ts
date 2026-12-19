import { absoluteImageUrl, defaultImage } from '@/composables/structured-data'

const defaultDescription = `Speed up testing process by creating stable development or test environments, reducing external dependencies, and simulating APIs that don't even exist yet.`

// A tag of the document head, identified by a CSS selector. The browser applies it to `document`
// (updating the tag of the pre-rendered page if there is one), on the server it is collected per
// page, see ssg/prerender.js.
export type HeadTag = {
    selector: string
    tagName: 'meta' | 'link' | 'script'
    attributes: Record<string, string>
    text?: string
}

let collectedTitle: string | undefined
const collectedTags = new Map<string, HeadTag>()

export function resetCollectedHead() {
    collectedTitle = undefined
    collectedTags.clear()
}

export function collectedHead(): { title: string | undefined, tags: HeadTag[] } {
    return { title: collectedTitle, tags: [...collectedTags.values()] }
}

export function setTitle(title: string) {
    if (import.meta.env.SSR) {
        collectedTitle = title
    } else {
        document.title = title
    }
}

export function setHeadTag(tag: HeadTag) {
    if (import.meta.env.SSR) {
        collectedTags.set(tag.selector, tag)
        return
    }

    let element = document.head.querySelector(tag.selector)
    if (!element) {
        element = document.createElement(tag.tagName)
        document.head.appendChild(element)
    }
    for (const [name, value] of Object.entries(tag.attributes)) {
        element.setAttribute(name, value)
    }
    if (tag.text !== undefined) {
        element.textContent = tag.text
    }
}

export function removeHeadTag(selector: string) {
    if (import.meta.env.SSR) {
        collectedTags.delete(selector)
    } else {
        document.head.querySelector(selector)?.remove()
    }
}

function metaTag(key: 'name' | 'property', name: string, content: string): HeadTag {
    return { selector: `meta[${key}="${name}"]`, tagName: 'meta', attributes: { [key]: name, content } }
}

export function useMeta(title: string, description: string, canonicalUrl: string, image?: { url: string, alt: string}) {
    if (!description) {
        description = defaultDescription
    }
    canonicalUrl = canonicalUrl.replace('http://', 'https://')

    setTitle(title)
    setHeadTag(metaTag('name', 'description', description))
    if (canonicalUrl) {
        setHeadTag({ selector: 'link[rel="canonical"]', tagName: 'link', attributes: { rel: 'canonical', href: canonicalUrl } })
    }

    if (!image) {
        image = defaultImage
    }

    setHeadTag(metaTag('property', 'og:url', canonicalUrl))
    setHeadTag(metaTag('property', 'og:title', title))
    setHeadTag(metaTag('property', 'og:description', description))
    setHeadTag(metaTag('property', 'og:image', absoluteImageUrl(image)))
    setHeadTag(metaTag('property', 'og:image:alt', image.alt))
    setHeadTag(metaTag('property', 'og:type', 'website'))
}

const structuredDataSelector = 'script[type="application/ld+json"]'

// A page has exactly one JSON-LD script, so setting it again replaces the one of the previous page.
export function useStructuredData(structuredData: object) {
    setHeadTag({
        selector: structuredDataSelector,
        tagName: 'script',
        attributes: { type: 'application/ld+json' },
        text: JSON.stringify(structuredData),
    })
}

export function removeStructuredData() {
    removeHeadTag(structuredDataSelector)
}

const articleTagNames = ['article:published_time', 'article:modified_time', 'article:author']

// Call after useMeta, which sets og:type to website.
export function useArticleMeta(article: { published: string, modified: string, author: string }) {
    setHeadTag(metaTag('property', 'og:type', 'article'))
    setHeadTag(metaTag('property', 'article:published_time', article.published))
    setHeadTag(metaTag('property', 'article:modified_time', article.modified))
    setHeadTag(metaTag('property', 'article:author', article.author))
}

// og:type stays: the next useMeta sets it to website again.
export function removeArticleMeta() {
    articleTagNames.forEach((name) => removeHeadTag(`meta[property="${name}"]`))
}
