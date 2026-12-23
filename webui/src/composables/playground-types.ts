// The glob needs literals. Lazy, so the type definitions are only fetched when the editor opens.
// The folder is outside webui/: build contexts (Docker, sparse checkouts) must include it.
export const mokapiTypeFiles = import.meta.glob<string>('../../../npm/go-mokapi/types/*.d.ts', {
  query: '?raw',
  import: 'default'
})

// Where the TypeScript worker finds `import { on } from 'mokapi'` and 'mokapi/kafka' (node resolution).
const typesRoot = 'file:///node_modules/@types/mokapi/'

// Monaco's ModuleResolutionKind.NodeJs. A literal, so this file doesn't depend on Monaco.
const nodeJsModuleResolution = 2

// Mokapi's runtime provides console (js/console), but without the DOM library TypeScript doesn't know it.
const consoleDeclaration = `declare const console: {
  log(...args: unknown[]): void
  warn(...args: unknown[]): void
  error(...args: unknown[]): void
  debug(...args: unknown[]): void
}`

// The subset of Monaco's typescriptDefaults/javascriptDefaults that is needed here.
export interface LanguageDefaults {
  addExtraLib(content: string, filePath?: string): unknown
  setCompilerOptions(options: Record<string, unknown>): void
}

export async function registerMokapiTypes(languages: LanguageDefaults[]): Promise<void> {
  const files = await Promise.all(
    Object.entries(mokapiTypeFiles).map(async ([path, load]) => [path.split('/').pop()!, await load()] as const)
  )
  const packageJson = JSON.stringify({ name: '@types/mokapi', types: 'index.d.ts' })

  for (const defaults of languages) {
    defaults.setCompilerOptions({
      moduleResolution: nodeJsModuleResolution,
      allowNonTsExtensions: true,
      // no DOM: otherwise open() resolves to window.open instead of the Mokapi function
      lib: ['es2020']
    })
    for (const [name, source] of files) {
      defaults.addExtraLib(source, typesRoot + name)
    }
    defaults.addExtraLib(packageJson, typesRoot + 'package.json')
    defaults.addExtraLib(consoleDeclaration, 'file:///mokapi-console.d.ts')
  }
}
