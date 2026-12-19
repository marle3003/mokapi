import { load as loadYaml } from 'js-yaml'

const metadataRegex = /^---([\s\S]*?)---/

export function parseMetadata(data: string): DocMeta {
    if (!data) {
        return {} as DocMeta
    }

    const metadataMatch = data.match(metadataRegex)
    if (!metadataMatch) {
        return {} as DocMeta
    }

    return loadYaml(metadataMatch[1]!) as DocMeta
}

export function removeMetadata(markdown: string): string {
    return markdown.replace(metadataRegex, '')
}

export function replaceAppVersion(markdown: string, version: string): string {
    return markdown.replaceAll(/__APP_VERSION__/g, version)
}

// The text the search looks in: the Markdown without front matter, as authored.
export function toSearchText(markdown: string, version: string): string {
    return removeMetadata(replaceAppVersion(markdown, version))
}

// A ">" or "loading=" inside a quoted attribute value (e.g. alt="a > b") is text, not markup,
// so the tag pattern and the `loading` check treat quoted values as one unit.
const quotedValue = /"[^"]*"|'[^']*'/g
const imgTag = /<img(\s(?:"[^"]*"|'[^']*'|[^>"'])*?)(\s*\/?)>/gi
const loadingAttribute = /\sloading\s*=/i

// Images below the fold are not needed for the first paint. An image that sets `loading` itself
// (e.g. "eager" for the first image of a page) is left alone.
export function addLazyLoading(html: string): string {
    return html.replace(imgTag, (tag, attributes: string, ending: string) =>
        loadingAttribute.test(attributes.replace(quotedValue, '""'))
            ? tag
            : `<img${attributes} loading="lazy" decoding="async"${ending}>`)
}
