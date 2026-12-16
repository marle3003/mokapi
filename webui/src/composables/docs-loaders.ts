// The dashboard embedded in the Mokapi binary ships the reference docs only, not the resources
// (blogs, tutorials, examples) of the website. Rollup drops the glob of the other mode. The same
// rule is in vite-plugin-docs-index.ts.
// The globs read the copy in src/assets/docs (npm run copy-docs). It's in its own module so unit
// tests can replace it, because the copy doesn't exist in the CI unit test job.
export const loaders = import.meta.env.VITE_WEBSITE === 'true'
  ? import.meta.glob('/src/assets/docs/**/*.md', { query: '?raw', import: 'default' })
  : import.meta.glob(['/src/assets/docs/**/*.md', '!/src/assets/docs/resources/**'], { query: '?raw', import: 'default' })
