// The tree of the Configs view: one root per source, below it folders and files. The rows work with `treeKeyAction`
// and `tabbablePath` of the generator tree.
import { compareNames, configBranch, type ConfigEntry, type ConfigSource } from '@/composables/config-provider'
import { flattenForest, type TreeRow } from '@/composables/faker-tree'
import { formatScriptName } from '@/composables/playground-script'

export interface ConfigNode {
    // of a source or folder its absolute location, of a file the id of its config
    path: string
    // of a source its location, of a folder also a chain such as "v2/crm"
    name: string
    // of a file only
    config?: Config
    children: ConfigNode[]
    // the number of files and of files with an error, of a file itself 1 and 0 or 1
    files: number
    errors: number
    // of the root of a source only
    provider?: string
    branch?: string
}

export type ConfigRow = TreeRow<ConfigNode>

// a folder with this many files is closed at first
const closedFrom = 12

export function configTree(sources: readonly ConfigSource[]): ConfigNode[] {
    return sources.map(source => ({
        ...folderNode(source.key, source.location, childNodes(source.files, 0, source.key)),
        provider: source.provider,
        branch: source.branch,
    }))
}

// Folders first, a chain of folders with only one child each is one node
function childNodes(entries: readonly ConfigEntry[], depth: number, parent: string): ConfigNode[] {
    const folders = new Map<string, ConfigEntry[]>()
    const files: ConfigNode[] = []
    for (const entry of entries) {
        if (entry.segments.length > depth + 1) {
            const name = entry.segments[depth]
            folders.set(name, [...folders.get(name) ?? [], entry])
        } else {
            const { config, name } = entry
            files.push({ path: config.id, name, config, children: [], files: 1, errors: config.error ? 1 : 0 })
        }
    }

    return [
        ...[...folders].sort(([a], [b]) => compareNames(a, b)).map(([name, content]) => {
            const path = `${parent.replace(/\/$/, '')}/${name}`
            const children = childNodes(content, depth + 1, path)
            const only = children.length === 1 && !children[0].config ? children[0] : undefined
            return only ? { ...only, name: `${name}/${only.name}` } : folderNode(path, name, children)
        }),
        ...files.sort((a, b) => compareNames(a.name, b.name)),
    ]
}

function folderNode(path: string, name: string, children: ConfigNode[]): ConfigNode {
    return {
        path,
        name,
        children,
        files: children.reduce((sum, child) => sum + child.files, 0),
        errors: children.reduce((sum, child) => sum + child.errors, 0),
    }
}

// The sources with the files whose URL has the text, or whose location as the tree shows it (the package
// `@acme/mail-mocks` is written differently in its URL) together with the path. The locations stay, so the tree of a filter has the same roots.
export function filterConfigSources(sources: ConfigSource[], text: string): ConfigSource[] {
    const search = text.trim().toLowerCase()
    if (search === '') {
        return sources
    }
    return sources.flatMap(source => {
        const files = source.files.filter(f => [formatScriptName(f.config.url), `${source.location}/${f.path}`]
            .some(name => name.toLowerCase().includes(search)))
        return files.length > 0 ? [{ ...source, files }] : []
    })
}

// Which folders are open, by their path. Folders that are not known yet get their state at first: sources are open,
// folders with many files closed. The known ones stay as they are, also when a live update changes their files.
export function openFolders(known: ReadonlyMap<string, boolean>, roots: readonly ConfigNode[]): Map<string, boolean> {
    const open = new Map(known)
    const add = (node: ConfigNode, isRoot: boolean) => {
        if (node.config) {
            return
        }
        if (!open.has(node.path)) {
            open.set(node.path, isRoot || node.files < closedFrom)
        }
        node.children.forEach(child => add(child, false))
    }
    roots.forEach(root => add(root, true))
    return open
}

// Opens the folders that lead to the file
export function revealConfig(open: ReadonlyMap<string, boolean>, roots: readonly ConfigNode[], id: string): Map<string, boolean> {
    const result = new Map(open)
    for (const path of foldersTo(roots, id) ?? []) {
        result.set(path, true)
    }
    return result
}

// the paths of the folders from the root down to the file
export function foldersTo(nodes: readonly ConfigNode[], id: string): string[] | undefined {
    for (const node of nodes) {
        if (node.path === id) {
            return []
        }
        const below = foldersTo(node.children, id)
        if (below) {
            return [node.path, ...below]
        }
    }
    return undefined
}

// The visible rows. `allOpen` for a filtered tree, which shows every match.
export function configRows(roots: readonly ConfigNode[], open: ReadonlyMap<string, boolean>, allOpen: boolean): ConfigRow[] {
    return flattenForest(roots, node => allOpen || open.get(node.path) === true)
}

// All files of all sources, for the lists beside the tree
export function configEntries(sources: readonly ConfigSource[]): ConfigEntry[] {
    return sources.flatMap(source => source.files)
}

// The files that the file references directly
export function usesOf(entries: readonly ConfigEntry[], id: string): ConfigEntry[] {
    const refs = entries.find(e => e.config.id === id)?.config.refs ?? []
    return entries.filter(e => refs.some(ref => ref.id === e.config.id))
}

// The files that reference the file directly
export function usedBy(entries: readonly ConfigEntry[], id: string): ConfigEntry[] {
    return entries.filter(e => e.config.refs?.some(ref => ref.id === id))
}

// Where each file comes from whose path another of the files has too, by the id of the file
export function ambiguousSources(entries: readonly ConfigEntry[]): Map<string, string> {
    const count = new Map<string, number>()
    for (const { path } of entries) {
        count.set(path, (count.get(path) ?? 0) + 1)
    }
    return new Map(entries.filter(e => count.get(e.path)! > 1).map(({ config, location }) => {
        const branch = configBranch(config)
        return [config.id, branch ? `${location} branch ${branch}` : location]
    }))
}

export function changedLast(entries: readonly ConfigEntry[], size = 5): ConfigEntry[] {
    return [...entries].sort((a, b) => Date.parse(b.config.time) - Date.parse(a.config.time)).slice(0, size)
}
