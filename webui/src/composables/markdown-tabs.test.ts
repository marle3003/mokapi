import { describe, expect, it, vi } from 'vitest'
import { useMarkdown } from './markdown'

// the renderer reads the current route and docs images, see docs-links.test.ts
vi.mock('@/router', () => ({
  useRouter: () => ({ currentRoute: { value: { path: '/' } } })
}))
vi.mock('#docs-images', () => ({ images: {} }))

// Bootstrap opens a tab with document.querySelector(data-bs-target), so the target must be a valid
// selector that finds the panel of this tab and nothing else.
function renderTabs(markdown: string) {
  const { content } = useMarkdown(markdown)
  document.body.innerHTML = content!
  return [...document.querySelectorAll<HTMLElement>('[role="tab"]')]
}

// the panels of a ::: tabs container have no aria-labelledby, so this is the part that all tabs share
function findPanelOf(tab: HTMLElement) {
  const panels = document.querySelectorAll(tab.getAttribute('data-bs-target')!)
  expect(panels, tab.textContent!.trim()).toHaveLength(1)
  expect(document.querySelectorAll(`[id="${tab.id}"]`)).toHaveLength(1)
  return panels[0]!
}

function expectEveryTabToFindItsOwnPanel(tabs: HTMLElement[], panelTexts: string[]) {
  expect(tabs).toHaveLength(panelTexts.length)
  tabs.forEach((tab, i) => {
    const panel = findPanelOf(tab)
    expect(panel.textContent).toContain(panelTexts[i])
    expect(panel.getAttribute('aria-labelledby')).toBe(tab.id)
  })
}

const fence = (info: string, text: string) => '```yaml ' + info + '\n' + text + '\n```\n'

describe('code tabs', () => {
  it.each([
    ['a blank', 'Base Config', 'Patch Config'],
    ['a special character', 'C#', 'F#'],
    ['several dots', 'a.b.c', 'x.y.z'],
  ])('target of a tab name with %s finds its own panel', (_, first, second) => {
    const tabs = renderTabs(fence(`tab="${first}"`, 'one') + fence(`tab="${second}"`, 'two'))
    expectEveryTabToFindItsOwnPanel(tabs, ['one', 'two'])
  })

  it('two tabs with the same name in one group find their own panels', () => {
    const tabs = renderTabs(fence('tab=File', 'one') + fence('tab=File', 'two'))
    expectEveryTabToFindItsOwnPanel(tabs, ['one', 'two'])
  })

  it('target of the tab that a language fence gets by itself finds its panel', () => {
    const tabs = renderTabs('```csharp\nvar x = 1;\n```\n')
    expect(tabs.map(t => t.textContent!.trim())).toEqual(['C#'])
    expectEveryTabToFindItsOwnPanel(tabs, ['var x = 1;'])
  })

  it('target of a plain tab name finds its own panel', () => {
    const tabs = renderTabs(fence('tab=CLI', 'one') + fence('tab=Env', 'two'))
    expectEveryTabToFindItsOwnPanel(tabs, ['one', 'two'])
  })

  // the dashboard shows several descriptions on one page, each is rendered by itself
  it('tabs of two rendered texts on one page find their own panels', () => {
    const operation = useMarkdown(fence('tab=cURL', 'one') + fence('tab=Go', 'two')).content!
    const response = useMarkdown(fence('tab=Success', 'three') + fence('tab=Empty', 'four')).content!
    document.body.innerHTML = operation + response
    const tabs = [...document.querySelectorAll<HTMLElement>('[role="tab"]')]
    expectEveryTabToFindItsOwnPanel(tabs, ['one', 'two', 'three', 'four'])
  })

  it('tabs of a ::: tabs container and code tabs on one page keep their ids apart', () => {
    const markdown = [
      '::: tabs', '', '@tab "NPM"', '', 'npm text', '', '@tab "Docker"', '', 'docker text', '', ':::', '',
      fence('tab="Base Config"', 'one') + fence('tab="Patch Config"', 'two'),
      '```bash\necho hi\n```\n',
    ].join('\n')
    const tabs = renderTabs(markdown)
    const texts = ['npm text', 'docker text', 'one', 'two', 'echo hi']
    expect(tabs).toHaveLength(texts.length)
    tabs.forEach((tab, i) => expect(findPanelOf(tab).textContent).toContain(texts[i]))
  })
})

// every tab of the docs, the way the website renders it
const docs = import.meta.glob('../../../docs/**/*.md', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

describe('tabs in the docs', () => {
  it.each(Object.entries(docs))('%s: every tab finds exactly its own panel', (_, markdown) => {
    const tabs = renderTabs(markdown)
    expect(new Set(tabs.map(findPanelOf)).size).toBe(tabs.length)
  })
})
