import { describe, expect, it } from 'vitest'
import { treeKeyAction } from './faker-tree'
import { configSources } from './config-provider'
import {
    ambiguousSources, changedLast, configEntries, configRows, configTree, filterConfigSources, openFolders, revealConfig, usedBy, usesOf,
    type ConfigNode
} from './config-tree'

function local(path: string, rest: Partial<Config> = {}): Config {
    return { id: path, url: `file:///mocks/${path}`, provider: 'file', time: '2026-12-27T10:00:00Z', ...rest }
}
const failed = { error: { message: 'boom' } }
const many = (folder: string, n: number) => Array.from({ length: n }, (_, i) => local(`${folder}/f${i + 1}.yaml`))
const tree = (...configs: Config[]) => configTree(configSources(configs))
const ref = ({ id, url, provider, time }: Config) => ({ id, url, provider, time })

// one line per row, indented like the tree
function lines(roots: ConfigNode[], open = openFolders(new Map(), roots), allOpen = false) {
    return configRows(roots, open, allOpen).map(r => '  '.repeat(r.depth) + r.node.name + (r.hasChildren && !r.expanded ? ' >' : ''))
}

describe('config tree', () => {
    it('has a root per source and shows folders before files, numbers in order', () => {
        expect(lines(tree(local('b.yaml'), local('v10.yaml'), local('v9.yaml'), local('z/a.yaml'), local('a/a.yaml')))).toEqual([
            '/mocks',
            '  a',
            '    a.yaml',
            '  z',
            '    a.yaml',
            '  b.yaml',
            '  v9.yaml',
            '  v10.yaml',
        ])
    })

    it('shows a chain of folders with one child each as one folder', () => {
        expect(lines(tree(local('a.yaml'), local('v2/crm/x/b.yaml'), local('v2/crm/y/c.yaml')))).toEqual([
            '/mocks',
            '  v2/crm',
            '    x',
            '      b.yaml',
            '    y',
            '      c.yaml',
            '  a.yaml',
        ])
    })

    it('has the same name in two folders', () => {
        const rows = configRows(tree(local('a/x.yaml'), local('b/x.yaml')), new Map(), true)

        expect(rows.filter(r => r.node.name === 'x.yaml').map(r => r.node.path)).toEqual(['a/x.yaml', 'b/x.yaml'])
    })

    it('counts files and errors of each folder', () => {
        const [root] = tree(local('a/b/x.yaml', failed), local('a/y.yaml'), local('z.yaml', failed))

        expect(root).toMatchObject({ files: 3, errors: 2, provider: 'file' })
        expect(root.children[0]).toMatchObject({ name: 'a', files: 2, errors: 1 })
    })

    it('has the branch at the root of a Git source', () => {
        const git = { ...local('x'), url: 'https://github.com/acme/a.git?file=/a.yaml', provider: 'git', tags: ['main'] }

        expect(tree(git)[0]).toMatchObject({ name: 'github.com/acme/a', provider: 'git', branch: 'main' })
    })

    it('closes a folder with 12 files or more, not the root of a source', () => {
        expect(lines(tree(...many('big', 12), ...many('small', 11)))).toEqual([
            '/mocks',
            '  big >',
            '  small',
            ...many('small', 11).map((_, i) => `    f${i + 1}.yaml`),
        ])
    })

    it('has the position of a row among its siblings', () => {
        const rows = configRows(tree(local('a.yaml'), local('b.yaml')), new Map(), true)

        expect(rows.map(r => [r.position, r.siblings])).toEqual([[1, 1], [1, 2], [2, 2]])
    })

    it('works with the keys of a tree: left on a file goes to its folder', () => {
        const roots = tree(local('a/x.yaml'), local('b.yaml'))
        const rows = configRows(roots, openFolders(new Map(), roots), false)
        const folder = rows[1].node.path

        expect(treeKeyAction(rows, 'a/x.yaml', 'ArrowLeft', true)).toEqual({ type: 'select', path: folder })
        expect(treeKeyAction(rows, folder, 'ArrowLeft', true)).toEqual({ type: 'collapse', path: folder })
    })
})

describe('open folders of the config tree', () => {
    it('keeps what was opened or closed, also if a folder gets more files', () => {
        const before = tree(local('a/x.yaml'), ...many('big', 12))
        const [a, big] = before[0].children
        const open = openFolders(new Map(), before).set(big.path, true)

        const after = tree(...many('a', 12), ...many('big', 13))

        expect(openFolders(open, after).get(big.path)).toBe(true)
        expect(openFolders(open, after).get(a.path)).toBe(true)
    })

    // a new file outside the common folder turns the root of the source into a folder
    it('keeps a folder closed when the common folder changes', () => {
        const before = tree(local('a.yaml'), local('sub/b.yaml'))
        const sub = before[0].children[0]
        const open = openFolders(new Map(), before).set(sub.path, false)

        const after = tree(local('a.yaml'), local('sub/b.yaml'), { ...local('o'), url: 'file:///other/c.yaml' })

        expect(lines(after, openFolders(open, after))).toEqual(
            ['/', '  mocks', '    sub >', '    a.yaml', '  other', '    c.yaml'])
    })

    it('opens the folders of a file that is shown', () => {
        const roots = tree(...many('big/inner', 12), local('big/x.yaml'), local('top.yaml'))
        const open = revealConfig(openFolders(new Map(), roots), roots, 'big/inner/f3.yaml')

        expect(lines(roots, open)).toContain('      f3.yaml')
    })

    it('stays as it is for an unknown file', () => {
        const roots = tree(...many('big', 12))
        const open = openFolders(new Map(), roots)

        expect(revealConfig(open, roots, 'gone')).toEqual(open)
    })
})

describe('config tree filter', () => {
    const sources = configSources([local('orders/asyncapi.yaml'), local('orders/schemas/order.yaml'), local('petstore.yaml'),
        { ...local('p'), url: 'playground:///sensors.js', provider: 'playground' }])
    const filtered = (text: string) => configTree(filterConfigSources(sources, text))

    it('keeps the files whose URL has the text, below the same root', () => {
        const roots = filtered(' ORDERS/ ')

        expect(lines(roots, new Map(), true)).toEqual(['/mocks', '  orders', '    schemas', '      order.yaml', '    asyncapi.yaml'])
        expect(roots[0].files).toBe(2)
    })

    it('shows the folders that only lead to matches as one chain', () => {
        expect(lines(filtered('order.yaml'), new Map(), true)).toEqual(['/mocks', '  orders/schemas', '    order.yaml'])
    })

    it('finds a playground script by the URL that is shown', () => {
        expect(filtered('playground:/sensors').map(r => r.name)).toEqual(['Playground'])
    })

    // the URL of an NPM file is written differently than its source is shown
    it('finds the name of a source as it is shown', () => {
        const npm = configSources([{ ...local('m'), provider: 'npm', url: 'npm://acme/mail-mocks/dist/mail.yaml?scope=@acme' }])

        expect(filterConfigSources(npm, '@acme/mail-mocks')).toHaveLength(1)
        expect(filterConfigSources(npm, 'mail-mocks/dist/mail')).toHaveLength(1)
    })

    it('has no sources without a match', () => {
        expect(filterConfigSources(sources, 'nothing')).toEqual([])
    })

    it('has all sources without a text', () => {
        expect(filterConfigSources(sources, '  ')).toBe(sources)
    })
})

describe('config files', () => {
    const money = local('money.yaml', { time: '2026-12-27T09:00:00Z' })
    const order = local('order.yaml', { refs: [ref(money)], time: '2026-12-27T12:00:00Z' })
    const invoice = local('invoice.yaml', { refs: [ref(money)], time: '2026-12-27T11:00:00Z' })
    const entries = configEntries(configSources([order, money, invoice]))
    const paths = (list: { path: string }[]) => list.map(e => e.path)

    it('are all files of all sources', () => {
        expect(paths(entries)).toEqual(['invoice.yaml', 'money.yaml', 'order.yaml'])
    })

    it('has the files that a file uses', () => {
        expect(paths(usesOf(entries, 'order.yaml'))).toEqual(['money.yaml'])
        expect(usesOf(entries, 'money.yaml')).toEqual([])
        expect(usesOf(entries, 'gone')).toEqual([])
    })

    it('has the files that use a file', () => {
        expect(paths(usedBy(entries, 'money.yaml'))).toEqual(['invoice.yaml', 'order.yaml'])
        expect(usedBy(entries, 'order.yaml')).toEqual([])
    })

    it('has the files changed last first, at most five', () => {
        const files = Array.from({ length: 7 }, (_, i) => local(`f${i}`, { time: `2026-12-27T10:0${i}:00+01:00` }))

        expect(paths(changedLast(configEntries(configSources(files))))).toEqual(['f6', 'f5', 'f4', 'f3', 'f2'])
    })

    it('names the source of files that have the same path in another one', () => {
        const git = (branch: string): Config => ({
            ...local(''), id: branch, url: `https://github.com/acme/specs.git?file=/a.yaml&ref=${branch}`, provider: 'git', tags: [branch],
        })
        const entries = configEntries(configSources([local('a.yaml'), local('b.yaml'), git('main'), git('dev')]))

        expect(ambiguousSources(entries)).toEqual(new Map([
            ['a.yaml', '/mocks'],
            ['main', 'github.com/acme/specs branch main'],
            ['dev', 'github.com/acme/specs branch dev'],
        ]))
        expect(ambiguousSources(entries.filter(e => e.config.id !== 'main' && e.config.id !== 'dev'))).toEqual(new Map())
    })
})
