import { describe, expect, it } from 'vitest'
import { configBranch, configSources, providerName } from './config-provider'

let count = 0
function config(provider: string, url: string, rest: Partial<Config> = {}): Config {
    return { id: `${++count}`, url, provider, time: '2026-12-27T10:00:00Z', ...rest }
}
const file = (path: string) => config('file', `file://${path}`)

// what the tree shows: the source and the paths of its files
function sources(...configs: Config[]) {
    return configSources(configs).map(s => [s.location, s.files.map(f => f.path)])
}

describe('config sources', () => {
    it('has the longest common folder of the files as the location of the file provider', () => {
        expect(sources(file('/Users/anna/mocks/orders/asyncapi.yaml'), file('/Users/anna/mocks/petstore.yaml'))).toEqual([
            ['/Users/anna/mocks', ['orders/asyncapi.yaml', 'petstore.yaml']]
        ])
    })

    it('has the folder of a single file as its location', () => {
        expect(sources(file('/Users/anna/mocks/petstore.yaml'))).toEqual([['/Users/anna/mocks', ['petstore.yaml']]])
    })

    it('has the root folder for folders without a common one', () => {
        expect(sources(file('/opt/specs/a.yaml'), file('/Users/anna/b.yaml'))).toEqual([
            ['/', ['opt/specs/a.yaml', 'Users/anna/b.yaml']]
        ])
    })

    // Mokapi returns a Windows path without a scheme
    it('takes a path with a drive letter', () => {
        expect(sources(config('file', 'C:/mocks/a.yaml'), config('file', 'C:/mocks/schemas/b.yaml'))).toEqual([
            ['C:/mocks', ['a.yaml', 'schemas/b.yaml']]
        ])
    })

    it('has no drive in the location for files of two drives', () => {
        expect(sources(config('file', 'C:/a.yaml'), config('file', 'D:/b.yaml'))).toEqual([['/', ['C:/a.yaml', 'D:/b.yaml']]])
    })

    it('has host and repository of a Git file, its path and its branch', () => {
        const git = config('git', 'https://github.com/acme/api-specs.git?file=/sensors/mqtt.yaml&ref=main', { tags: ['main'] })

        expect(configSources([git])).toMatchObject([
            { provider: 'git', location: 'github.com/acme/api-specs', branch: 'main', files: [{ path: 'sensors/mqtt.yaml', name: 'mqtt.yaml' }] }
        ])
    })

    it('takes a Git URL with a prefix, without a ref and with a file without a leading slash', () => {
        expect(sources(config('git', 'git+https://example.com/specs.git?file=foo.json'))).toEqual([['example.com/specs', ['foo.json']]])
    })

    it('has one source per branch of a repository', () => {
        const on = (branch: string) => config('git', `https://github.com/acme/a.git?file=/a.yaml&ref=${branch}`, { tags: [branch] })

        expect(configSources([on('main'), on('dev')]).map(s => s.branch)).toEqual(['dev', 'main'])
    })

    it('has the host of an HTTP file and its path with the query', () => {
        expect(sources(config('http', 'https://specs.example.com:8443/v2/crm/openapi.json?from=a/b'))).toEqual([
            ['specs.example.com:8443', ['v2/crm/openapi.json?from=a/b']]
        ])
    })

    it.each(['https://example.com', 'https://example.com/'])('has the host as the name of the HTTP file %s', url => {
        expect(configSources([config('http', url)])[0].files[0].name).toBe('example.com')
    })

    // the file watcher and a $ref of another file write the URL differently
    it('has the package of both forms of an NPM URL with a scope', () => {
        expect(sources(
            config('npm', 'npm://acme/mail-mocks/dist/mail.yaml?scope=@acme'),
            config('npm', 'npm://mail-mocks/dist/rules.js?scope=@acme'),
        )).toEqual([['@acme/mail-mocks', ['dist/mail.yaml', 'dist/rules.js']]])
    })

    it('has the package of an NPM URL without a scope', () => {
        expect(sources(config('npm', 'npm://petstore-mocks/openapi.yaml'))).toEqual([['petstore-mocks', ['openapi.yaml']]])
    })

    it('has Playground and CLI as locations, and the name of the file as its path', () => {
        expect(sources(config('cli', 'cli://configs/0.json'), config('playground', 'playground:///orders.ts'))).toEqual([
            ['Playground', ['orders.ts']],
            ['CLI', ['0.json']],
        ])
    })

    it('orders the sources by provider and the files by path with numbers in order', () => {
        expect(sources(
            config('npm', 'npm://pkg/a.yaml'),
            config('http', 'http://b.example.com/a.yaml'),
            config('http', 'http://a.example.com/a.yaml'),
            config('git', 'https://github.com/acme/a.git?file=/a.yaml'),
            file('/m/v10.yaml'),
            file('/m/v9.yaml'),
        ).map(([location, paths]) => [location, paths])).toEqual([
            ['/m', ['v9.yaml', 'v10.yaml']],
            ['github.com/acme/a', ['a.yaml']],
            ['a.example.com', ['a.yaml']],
            ['b.example.com', ['a.yaml']],
            ['pkg', ['a.yaml']],
        ])
    })

    it('tells each file the location of its source', () => {
        expect(configSources([file('/m/a.yaml')])[0].files[0].location).toBe('/m')
    })
})

describe('provider of a config', () => {
    it.each([['file', 'File'], ['git', 'Git'], ['http', 'HTTP'], ['npm', 'NPM'], ['playground', 'Playground'], ['cli', 'CLI'], ['other', 'other']])(
        'names %s %s', (provider, name) => {
            expect(providerName(provider)).toBe(name)
        })

    it('has a branch for a Git file only', () => {
        expect(configBranch(config('git', 'https://a.com/b.git?file=c', { tags: ['main'] }))).toBe('main')
        expect(configBranch(config('git', 'https://a.com/b.git?file=c'))).toBeUndefined()
        expect(configBranch(config('file', 'file:///a', { tags: ['main'] }))).toBeUndefined()
    })
})
