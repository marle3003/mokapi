/// <reference types="vite/client" />

declare const APP_VERSION: string;

declare module 'virtual:docs-search-index' {
  const documents: { name: string, description: string, path: string, content: string }[]
  export default documents
}

declare module 'virtual:docs-meta' {
  const meta: { [source: string]: Pick<DocMeta, 'title' | 'description' | 'icon' | 'tech' | 'tags'> }
  export default meta
}

declare module 'virtual:docs-dates' {
  // docs source (e.g. resources/blogs/x.md) to the ISO UTC date of its last Git commit
  const dates: { [source: string]: string }
  export default dates
}

declare module 'virtual:docs-related' {
  // docs path to the data of its card; resources also have date (YYYY-MM-DD) and tech
  const catalog: import('./src/composables/related-links').RelatedCatalog
  export default catalog
}
