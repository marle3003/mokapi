// Schema.org nodes for the JSON-LD of a page, see useStructuredData in meta.ts. Pure functions,
// so they run on the server and in the browser alike.

export const siteUrl = 'https://mokapi.io'
const organizationId = `${siteUrl}/#organization`
const publisher = { '@id': organizationId }
const sameAs = [
  'https://github.com/marle3003/mokapi',
  'https://hub.docker.com/r/mokapi/mokapi',
  'https://www.npmjs.com/package/go-mokapi',
]
export const author = { '@type': 'Person', name: 'Marcel Lehmann', url: 'https://github.com/marle3003' }

// The image of og:image and of an article, for a page without an image in its front matter.
export const defaultImage = { url: '/og-logo.png', alt: 'Mokapi logo' }

export function absoluteImageUrl(image: { url: string } = defaultImage): string {
  return siteUrl + image.url
}

export type JsonLdNode = { '@type': string, [property: string]: unknown }

type Article = {
  path: string
  title: string
  description: string
  published: string | Date
  modified: string
  image?: { url: string, alt: string }
}

type Crumb = { label: string, path?: string, type?: 'headline' | 'root' }

export function organizationNode(): JsonLdNode {
  return {
    '@type': 'Organization',
    '@id': organizationId,
    name: 'Mokapi',
    url: siteUrl,
    logo: `${siteUrl}/logo.png`,
    sameAs,
  }
}

export function websiteNode(): JsonLdNode {
  return { '@type': 'WebSite', '@id': `${siteUrl}/#website`, name: 'Mokapi', url: siteUrl, publisher }
}

export function softwareApplicationNode(version: string): JsonLdNode {
  return {
    '@type': 'SoftwareApplication',
    name: 'Mokapi',
    url: siteUrl,
    sameAs,
    applicationCategory: 'DeveloperApplication',
    operatingSystem: 'Windows, macOS, Linux',
    description: 'An open-source, local-first multi-protocol mock API tool driven by OpenAPI and AsyncAPI specifications to simulate HTTP, Kafka, WebSocket, MQTT, SMTP, and LDAP.',
    offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
    softwareRequirements: 'Docker, Go runtime, or Node.js/npm',
    downloadUrl: 'https://github.com/marle3003/mokapi/releases',
    softwareVersion: version,
    license: 'https://github.com/marle3003/mokapi/blob/main/LICENSE',
    keywords: 'Mokapi, API simulation engine, Service Virtualization, Apache Kafka mock server, local LDAP mock, AsyncAPI simulation, offline development container, Go software',
    featureList: [
      'Multi-Protocol Service Virtualization',
      'Apache Kafka Event Stream Simulation',
      'Local LDAP and SMTP Testing Server',
      'Contract Testing via OpenAPI and AsyncAPI',
      'JavaScript-driven Mock Behavior Scripting',
    ],
    author,
    publisher,
  }
}

// The type depends on where the page lives, not on its front matter.
export function articleType(path: string): 'BlogPosting' | 'TechArticle' | undefined {
  if (path.startsWith('/resources/blogs/')) {
    return 'BlogPosting'
  }
  if (path.startsWith('/resources/tutorials/')) {
    return 'TechArticle'
  }
  return undefined
}

export function articleNode(article: Article): JsonLdNode | undefined {
  const type = articleType(article.path)
  if (!type) {
    return undefined
  }
  return {
    '@type': type,
    headline: article.title,
    description: article.description,
    datePublished: toDay(article.published),
    dateModified: article.modified,
    image: absoluteImageUrl(article.image),
    author,
    publisher,
    mainEntityOfPage: siteUrl + article.path,
  }
}

// The front matter date is unquoted, so YAML parses it as a Date at UTC midnight.
export function toDay(date: string | Date): string {
  return date instanceof Date ? date.toISOString().substring(0, 10) : date
}

// Search engines need a URL for every crumb. The roots and the groups of docs/config.json
// have no page of their own: the roots link to /docs and /resources, groups are left out.
export function breadcrumbNode(trail: Crumb[]): { '@type': 'BreadcrumbList', itemListElement: { '@type': 'ListItem', position: number, name: string, item: string }[] } {
  const crumbs = trail
    .map((crumb) => ({ name: crumb.label, path: crumb.type === 'root' ? `/${crumb.label.toLowerCase()}` : crumb.path }))
    .filter((crumb): crumb is { name: string, path: string } => !!crumb.path)
  return {
    '@type': 'BreadcrumbList',
    itemListElement: crumbs.map((crumb, i) => ({ '@type': 'ListItem', position: i + 1, name: crumb.name, item: siteUrl + crumb.path })),
  }
}

export function graph(...nodes: JsonLdNode[]) {
  const others = nodes.filter((node) => node['@id'] !== organizationId)
  return { '@context': 'https://schema.org', '@graph': [organizationNode(), ...others] }
}
