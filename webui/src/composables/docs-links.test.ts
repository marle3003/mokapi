import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { useMarkdown } from './markdown'
import { createLinkChecker } from './docs-link-check'
import { useFileResolver } from './file-resolver'
import docsConfig from '../../../docs/config.json'

// the renderer reads the current route at render time, see docs-link-check.ts
const route = vi.hoisted(() => ({ path: '/' }))
vi.mock('@/router', () => ({
  useRouter: () => ({ currentRoute: { value: route } })
}))
// images keep their /docs/... URL, like in CI where src/assets/docs doesn't exist
vi.mock('#docs-images', () => ({ images: {} }))

const config = docsConfig as unknown as DocConfig
const docsDir = '../../../docs/'
const publicDir = '../../public/website/'

// the files are read through Vite, not node:fs, so the test type-checks with the DOM types
const markdownFiles = import.meta.glob('../../../docs/**/*.md', { query: '?raw', import: 'default', eager: true }) as Record<string, string>
const sources = Object.fromEntries(Object.entries(markdownFiles).map(([file, markdown]) => [file.slice(docsDir.length), markdown]))
const docsFiles = new Set(Object.keys(import.meta.glob('../../../docs/**/*')).map((file) => file.slice(docsDir.length)))
const publicFiles = new Set(Object.keys(import.meta.glob('../../public/website/**/*')).map((file) => file.slice(publicDir.length)))

const { getEntryBySource } = useFileResolver()

describe('docs links', () => {
  let checker: ReturnType<typeof createLinkChecker>

  beforeAll(async () => {
    // like mokapi.io: no live /dashboard route, so a link to it is an error
    vi.stubEnv('VITE_DASHBOARD', 'false')
    const { default: router } = await vi.importActual<typeof import('@/router')>('@/router')
    checker = createLinkChecker({
      config,
      sources,
      docsFiles,
      publicFiles,
      isRoute: (path) => router.resolve(path).name !== 'not-found',
      render: (markdown, pagePath) => {
        route.path = pagePath
        return useMarkdown(markdown, false, { headingIds: true }).content ?? ''
      }
    })
  })

  afterAll(() => vi.unstubAllEnvs())

  it.each(Object.keys(sources))('%s', (source) => {
    const entry = getEntryBySource(config, source)
    const problems = entry ? checker.brokenLinks(entry) : ['page not registered in docs/config.json']

    expect(problems).toEqual([])
  })

  // last test of the file: an empty glob or an empty render would pass all tests above
  it('has checked the docs', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(150)
    expect(checker.checkedLinks).toBeGreaterThan(900)
  })
})
