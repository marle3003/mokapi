import type { CompareTool } from '@/views/compare/types'

const modules = import.meta.glob<CompareTool>(
  ['../views/compare/*.ts', '!../views/compare/types.ts'],
  { eager: true, import: 'default' },
)

// Tools by the name of their data file, e.g. 'wiremock'
export const compareToolsByFile: Record<string, CompareTool> = Object.fromEntries(
  Object.entries(modules).map(([path, tool]) => [path.replace(/^.*\/|\.ts$/g, ''), tool]),
)

// Order of the cards on /compare. Every data file must be listed (checked by the unit test).
const cardOrder = ['wiremock', 'microcks', 'mockserver', 'prism', 'mockoon']

export const compareTools: CompareTool[] = Object.values(compareToolsByFile)
  .sort((a, b) => cardOrder.indexOf(a.id) - cardOrder.indexOf(b.id))

export function findCompareTool(id: string): CompareTool | undefined {
  return compareTools.find((tool) => tool.id === id)
}

const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August',
  'September', 'October', 'November', 'December']

// '2026-12' becomes 'December 2026'. A fixed table instead of toLocaleDateString, so server and
// browser render the same text.
export function formatLastChecked(lastChecked: string): string {
  const [year, month] = lastChecked.split('-')
  return `${months[Number(month) - 1]} ${year}`
}
