import fs from 'node:fs'

const compareDir = './src/views/compare'

// One page per tool data file, so a new tool can't be missing in the sitemap.
export function comparePages() {
  return fs.readdirSync(compareDir)
    .filter((name) => name.endsWith('.ts') && name !== 'types.ts')
    .sort()
    .map((name) => ({
      file: `${compareDir}/${name}`,
      url: `https://mokapi.io/compare/${name.replace(/\.ts$/, '')}`,
    }))
}
