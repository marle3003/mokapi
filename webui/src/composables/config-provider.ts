// The sources of the Configs view (folder, Git repository, HTTP host, NPM package, playground, CLI) from the URLs
// that the dashboard API returns.

export interface ConfigEntry {
    config: Config
    // the root of the source: folder, repository, host, package name, "Playground" or "CLI"
    location: string
    // the folders below the location and the name of the file
    segments: string[]
    // the segments as one path, such as "orders/asyncapi.yaml"
    path: string
    name: string
}

export interface ConfigSource {
    // tells the source apart from the others
    key: string
    provider: string
    location: string
    // of a Git repository
    branch?: string
    // by path, numbers in order
    files: ConfigEntry[]
}

interface Address {
    location: string
    segments: string[]
}

const providers = [
    { id: 'file', name: 'File' },
    { id: 'git', name: 'Git' },
    { id: 'http', name: 'HTTP' },
    { id: 'npm', name: 'NPM' },
    { id: 'playground', name: 'Playground' },
    { id: 'cli', name: 'CLI' },
]

export function providerName(provider: string): string {
    return providers.find(p => p.id === provider)?.name ?? provider
}

export function configBranch(config: Config): string | undefined {
    return config.provider === 'git' ? config.tags?.[0] : undefined
}

export function compareNames(a: string, b: string): number {
    return a.localeCompare(b, 'en', { numeric: true })
}

// The sources of the files, in the order of the providers and by location
export function configSources(configs: readonly Config[]): ConfigSource[] {
    const local = configs.filter(c => c.provider === 'file')
    const localAddresses = fileAddresses(local)
    const addresses = [
        ...local.map((config, i) => ({ config, ...localAddresses[i] })),
        ...configs.filter(c => c.provider !== 'file').map(config => ({ config, ...remoteAddress(config) })),
    ]

    const sources = new Map<string, ConfigSource>()
    for (const { config, location, segments } of addresses) {
        const branch = configBranch(config)
        const key = `${config.provider}:${location}${branch ? `@${branch}` : ''}`
        let source = sources.get(key)
        if (!source) {
            source = { key, provider: config.provider, location, branch, files: [] }
            sources.set(key, source)
        }
        source.files.push({ config, location, segments, path: segments.join('/'), name: segments[segments.length - 1] })
    }

    const order = (source: ConfigSource) => providers.findIndex(p => p.id === source.provider)
    const result = [...sources.values()].sort((a, b) => order(a) - order(b) || compareNames(a.key, b.key))
    for (const source of result) {
        source.files.sort((a, b) => compareNames(a.path, b.path))
    }
    return result
}

// The files of the file provider share one source: the longest common folder of all of them
function fileAddresses(configs: readonly Config[]): Address[] {
    // a Windows path comes without the scheme
    const paths = configs.map(c => c.url.replace(/^file:(\/\/)?/, '').replace(/\\/g, '/'))
    const files = paths.map(split)
    let common = files[0]?.slice(0, -1) ?? []
    for (const segments of files) {
        const folders = segments.slice(0, -1)
        const differs = common.findIndex((name, i) => folders[i] !== name)
        if (differs >= 0) {
            common = common.slice(0, differs)
        }
    }
    const root = paths[0]?.startsWith('/') ? '/' : ''
    const location = common.length > 0 ? root + common.join('/') : '/'
    return files.map(segments => ({ location, segments: segments.slice(common.length) }))
}

function remoteAddress({ provider, url }: Config): Address {
    switch (provider) {
        case 'git':
            return gitAddress(url)
        case 'npm':
            return npmAddress(url)
        case 'playground':
        case 'cli':
            return { location: providerName(provider), segments: split(url).slice(-1) }
        default:
            return httpAddress(url)
    }
}

// https://github.com/acme/api-specs.git?file=/sensors/mqtt.yaml&ref=main
function gitAddress(url: string): Address {
    const [repository, query] = cut(url, '?')
    const location = withoutScheme(repository).replace(/\/$/, '').replace(/\.git$/, '')
    const file = /[?&]file=(.*?)(?=&ref=|$)/.exec(query)?.[1] ?? ''
    return { location, segments: split(file) }
}

// The file watcher writes npm://acme/mail-mocks/dist/mail.yaml?scope=@acme, a $ref
// npm://mail-mocks/dist/mail.yaml?scope=@acme, both are the package @acme/mail-mocks
function npmAddress(url: string): Address {
    const [address, query] = cut(url, '?')
    const scope = /[?&]scope=([^&]+)/.exec(query)?.[1]
    const segments = split(withoutScheme(address))
    if (scope && segments[0] === scope.slice(1)) {
        segments.shift()
    }
    const name = segments.shift() ?? ''
    return { location: scope ? `${scope}/${name}` : name, segments }
}

// the query belongs to the name of the file, also if it has a slash
function httpAddress(url: string): Address {
    const [address, query] = cut(url, '?')
    const [location = '', ...segments] = split(withoutScheme(address))
    if (segments.length === 0) {
        segments.push(location)
    }
    segments[segments.length - 1] += query
    return { location, segments }
}

// the text before the separator, and the rest with it
function cut(text: string, separator: string): [string, string] {
    const index = text.indexOf(separator)
    return index < 0 ? [text, ''] : [text.slice(0, index), text.slice(index)]
}

function split(path: string): string[] {
    return path.split('/').filter(segment => segment !== '')
}

function withoutScheme(url: string): string {
    return url.replace(/^[a-z][a-z+.-]*:\/\//i, '')
}
