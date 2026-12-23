import { describe, expect, it, vi } from 'vitest'
import { mokapiTypeFiles, registerMokapiTypes } from './playground-types'

function fakeDefaults() {
  return { addExtraLib: vi.fn(), setCompilerOptions: vi.fn() }
}

describe('mokapiTypeFiles', () => {
  // import.meta.glob matches nothing without an error when the folder is missing (e.g. a partial
  // checkout or Docker context), the editor would then lose all completions silently.
  it('contains the type definitions of the JavaScript API', () => {
    const names = Object.keys(mokapiTypeFiles).map((path) => path.split('/').pop())

    expect(names).toContain('index.d.ts')
    expect(names).toContain('kafka.d.ts')
  })
})

describe('registerMokapiTypes', () => {
  it('registers every file as @types/mokapi and the package.json that points to index.d.ts', async () => {
    const defaults = fakeDefaults()

    await registerMokapiTypes([defaults])

    const paths = defaults.addExtraLib.mock.calls.map(([, path]) => path)
    expect(paths).toContain('file:///node_modules/@types/mokapi/index.d.ts')
    expect(paths).toContain('file:///node_modules/@types/mokapi/kafka.d.ts')
    const manifest = defaults.addExtraLib.mock.calls.find(([, path]) => path.endsWith('package.json'))
    expect(JSON.parse(manifest![0])).toEqual({ name: '@types/mokapi', types: 'index.d.ts' })
    const index = defaults.addExtraLib.mock.calls.find(([, path]) => path.endsWith('/index.d.ts'))
    expect(index![0]).toContain('export function on')
  })

  it('resolves modules like node and uses no DOM library, so open() is not window.open', async () => {
    const defaults = fakeDefaults()

    await registerMokapiTypes([defaults])

    expect(defaults.setCompilerOptions).toHaveBeenCalledWith(
      expect.objectContaining({ moduleResolution: 2, allowNonTsExtensions: true, lib: ['es2020'] })
    )
  })

  it('declares the console of the Mokapi runtime without the DOM library', async () => {
    const defaults = fakeDefaults()

    await registerMokapiTypes([defaults])

    const consoleLib = defaults.addExtraLib.mock.calls.find(([, path]) => path === 'file:///mokapi-console.d.ts')
    expect(consoleLib![0]).toContain('declare const console')
    for (const method of ['log', 'warn', 'error', 'debug']) {
      expect(consoleLib![0]).toContain(`${method}(`)
    }
  })

  it('configures every given language', async () => {
    const typescript = fakeDefaults()
    const javascript = fakeDefaults()

    await registerMokapiTypes([typescript, javascript])

    expect(typescript.addExtraLib).toHaveBeenCalled()
    expect(javascript.addExtraLib).toHaveBeenCalled()
  })
})
