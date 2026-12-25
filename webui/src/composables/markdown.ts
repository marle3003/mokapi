import MarkdownIt from 'markdown-it';
import { MarkdownItTabs } from '@/composables/markdown-tabs';
import { MarkdownItBox } from '@/composables/markdown-box';
import { MarkdownItLinks } from '@/composables/markdown-links';
import { MarkdownItCard } from '@/composables/markdown-card';
import { MarkdownItCarousel } from './markdown-carousel';
import { MarkdownItBlockquote } from './markdown-blockquote';
import { MarkdownItTabContent } from './markdown-tab-content';
import { MarkdownItTitle } from './markdown-title';
import { MarkdownItTable } from './markdown-table';
import { imageCaption } from './markdown-image';
import { MarkdownItCtaLinks } from './markdown-cta-links';
import { MarkdownItHeadings, type DocHeading, type HeadingEnv } from './markdown-headings';
import hljs from '@/plugins/highlight'
import { images } from '#docs-images'
import { sitePath } from './site-base'
import { addLazyLoading, parseMetadata, removeMetadata, replaceAppVersion } from './markdown-text'

// headingIds: ids for h2 to h6 and the list of h2/h3 (docs pages). Other callers render many
// fragments on one page, which would produce duplicate ids.
export function useMarkdown(content: string | undefined, linkify = false, options: { headingIds?: boolean } = {}): {content: string | undefined, metadata?: DocMeta, headings: DocHeading[]} {
    if (!content) {
        return { content, headings: [] }
    }
    try {
        const metadata = parseMetadata(content)

        content = removeMetadata(replaceAppVersion(content, APP_VERSION))
        const env: HeadingEnv = {}

        if (content) {
            const md = new MarkdownIt({
                    linkify: linkify,
                    highlight: (str, lang): string => {
                        if (lang === 'typescript') {
                            lang = 'javascript'
                        }
                        if (lang && hljs.getLanguage(lang)) {
                            return `<pre class="hljs"><code>${hljs.highlight(str, { language: lang }).value}</code></pre>`
                        }
                        return `<pre class="hljs"><code>${md.utils.escapeHtml(str)}</code></pre>`
                    }
                })
                .use(MarkdownItTitle(metadata))
                .use(MarkdownItBlockquote)
                .use(MarkdownItTabs)
                .use(MarkdownItTabContent)
                .use(MarkdownItBox)
                .use(MarkdownItLinks)
                .use(MarkdownItTable)
                .use(MarkdownItCarousel(metadata))
                .use(MarkdownItCard(metadata))
                .use(MarkdownItCtaLinks(metadata))
                .use(imageCaption)
                .set({html: true})
            if (options.headingIds) {
                md.use(MarkdownItHeadings)
            }
            content = md.render(content, env)
        }

        content = replaceImageUrls(content) 

        return { content, metadata, headings: env.headings ?? [] }
    } catch (e) {
        console.error('invalid markdown: '+e)
        return { content: '', headings: [] }
    }
}

// What the Markdown says as text on one line, for a tooltip. The HTML is parsed by DOMParser, which doesn't run
// anything in it.
export function markdownText(content: string | undefined): string {
    const html = useMarkdown(content).content
    const text = html ? new DOMParser().parseFromString(html, 'text/html').body.textContent : ''
    return (text ?? '').replace(/\s+/g, ' ').trim()
}

function replaceImageUrls(data: string) {
    const regex = /<img([^>]*)src="(?:[^"\/]*)([^"]+)"/gi
    let m
    do {
        m = regex.exec(data)
        if (m) {
            const path = `/src/assets${m[2]}`
            let imageUrl = images[path]
            if (imageUrl) {
                data = data.replace(m[0], `<img${m[1]} src="${imageUrl}"`)
            } else {
                imageUrl = sitePath(m[2]!)
                data = data.replace(m[0], `<img${m[1]} src="${imageUrl}"`)
            }
        }
    } while(m)
    return addLazyLoading(data)
}
