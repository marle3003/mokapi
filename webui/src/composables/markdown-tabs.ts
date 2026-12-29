import type { Env, MarkdownIt, Token, MarkdownItOptions, Renderer } from "markdown-it"


export function MarkdownItTabs(md: MarkdownIt) {
    const defaultRender = md.renderer.rules.fence!,
        unescapeAll = md.utils.unescapeAll,
        simple = /tab=([^\s]*)/,
        quote = /tab="([^"]*)/,
        style = /style=([^\s]*)/
    let counter = 0

    function getInfo(token: Token) {
        return token.info ? unescapeAll(token.info).trim() : ''
    }

    function getTabName(token: Token) {
        const info = getInfo(token)
        const r = quote.exec(info)
        if (r && r.length > 1) {
            return r.slice(1).toString()
        }

        return simple.exec(info)?.slice(1).toString() ?? ''
    }

    function getLanguage(token: Token): string {
        const info = getInfo(token)
        const lang = info.split(/\s+/)[0] || 'text'
        switch (lang) {
            case 'javascript': return 'JavaScript';
            case 'typescript': return 'TypeScript';
            case 'bash': return 'Bash';
            case 'json': return 'JSON';
            case 'yaml': return 'YAML'
            case 'csharp': return 'C#'
            default: return capitalizeFirstLetter(lang);
        }
    }

    function capitalizeFirstLetter(val: string) {
        return val.charAt(0).toUpperCase() + val.slice(1);
    }

    function hasTab(token: Token): boolean {
        return !!getTabName(token)
    }

    function getStyle(token: Token) {
        const info = getInfo(token) 

        const r = style.exec(info)
        if (r && r.length > 1) {
            return r.slice(1)[0]
        }
        return 'default'
    }

    // Bootstrap uses the id of the panel as a CSS selector, so special characters of the name are replaced. The position
    // keeps equal names in a group apart, the name keeps most texts apart that are rendered one by one and shown
    // on one page (the dashboard). Two of them with the same name at the same position still share an id.
    function getIds(position: number, tabName: string) {
        const id = `${counter}-${position}-${tabName.replace(/[^\w-]/g, '-')}`
        return { tabId: `tab-${id}`, tabPanelId: `tabPanel-${id}` }
    }

    function fenceGroup(tokens: Token[], idx: number, options: Required<MarkdownItOptions>, env: Env | undefined, slf: Renderer): string {
        const token = tokens[idx]
        if (!token || token.hidden) return ''

        const explicitTab = hasTab(token)

        if (!explicitTab) {
            counter++

            const lang = getLanguage(token)
            const tabName = lang || 'code'
            const { tabId, tabPanelId } = getIds(0, tabName)

            const style = getStyle(token)

            if (style === 'default') {
                return `
                <div class="code">
                    <div class="nav code-tabs" role="tablist">
                        <button class="active"
                                id="${tabId}"
                                data-bs-toggle="tab"
                                data-bs-target="#${tabPanelId}"
                                type="button"
                                role="tab"
                                aria-selected="true">
                            ${tabName}
                        </button>
                        <button type="button" class="btn btn-link control" title="Copy content" aria-label="Copy content" data-copy>
                            <span class="bi bi-copy"></span>
                        </button>
                        <div class="tabs-border"></div>
                    </div>
                    <div class="tab-content code">
                        <div class="tab-pane fade show active"
                            id="${tabPanelId}"
                            role="tabpanel"
                            aria-labelledby="${tabId}">
                            ${defaultRender(tokens, idx, options, env, slf)}
                        </div>
                    </div>
                </div>`
            }

            if (style === 'simple') {
                return `
                    <pre class="simple" data-label="${lang}"><code class="hljs">${token.content}</code></pre>
                `
            }
        }


        counter++

        let tabs = ''
        let contents = ''

        for (let i = idx; i < tokens.length; i++) {
            const t = tokens[i]
            if (!t) {
                continue
            }
            const tabName = getTabName(t)

            if (!tabName) break

            t.info = t.info.replace(quote, '').replace(simple, '')
            t.hidden = true

            const { tabId, tabPanelId } = getIds(i - idx, tabName)
            const active = i === idx

            tabs += `
                <button class="${active ? 'active' : ''}"
                        id="${tabId}"
                        data-bs-toggle="tab"
                        data-bs-target="#${tabPanelId}"
                        type="button"
                        role="tab"
                        aria-selected="${active}">
                    ${tabName}
                </button>`

            contents += `
                <div class="tab-pane fade ${active ? 'show active' : ''}"
                    id="${tabPanelId}"
                    role="tabpanel"
                    aria-labelledby="${tabId}">
                    ${defaultRender(tokens, i, options, env, slf)}
                </div>`
        }

        return `
            <div class="code">
                <div class="nav code-tabs" role="tablist">
                    ${tabs}
                    <button type="button" class="btn btn-link control" title="Copy content" aria-label="Copy content" data-copy>
                        <span class="bi bi-copy"></span>
                    </button>
                    <div class="tabs-border"></div>
                </div>
                <div class="tab-content code">
                    ${contents}
                </div>
            </div>`
    }

    md.renderer.rules.fence = fenceGroup
}