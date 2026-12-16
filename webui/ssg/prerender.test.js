// @vitest-environment node
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { checkImageSizes, checkStructuredData, maxImageBytes } from './prerender.js'

let dist

function write(name, bytes) {
  const file = path.join(dist, name)
  fs.mkdirSync(path.dirname(file), { recursive: true })
  fs.writeFileSync(file, Buffer.alloc(bytes))
}

beforeEach(() => {
  dist = fs.mkdtempSync(path.join(os.tmpdir(), 'prerender-'))
})

afterEach(() => {
  fs.rmSync(dist, { recursive: true, force: true })
})

describe('checkImageSizes', () => {
  it('fails for an image over the limit and names file and size', () => {
    write('assets/big.png', maxImageBytes + 1)

    expect(checkImageSizes(dist, [])).toEqual([
      `assets/big.png is ${Math.ceil((maxImageBytes + 1) / 1024)} KB, larger than the limit of 300 KB`,
    ])
  })

  it('finds images in subfolders of dist', () => {
    write('website/deep/er/big.jpg', maxImageBytes + 1)

    expect(checkImageSizes(dist, [])).toHaveLength(1)
  })

  it('passes an image at the limit', () => {
    write('small.png', maxImageBytes)

    expect(checkImageSizes(dist, [])).toEqual([])
  })

  it('ignores videos and other files', () => {
    write('demo.mp4', maxImageBytes * 10)
    write('demo.webm', maxImageBytes * 10)
    write('page.html', maxImageBytes * 10)

    expect(checkImageSizes(dist, [])).toEqual([])
  })

  it('passes an allowlisted image', () => {
    write('assets/big.png', maxImageBytes + 1)
    write('other.gif', maxImageBytes + 1)

    expect(checkImageSizes(dist, [{ file: 'assets/big.png', reason: 'test' }])).toEqual([
      `other.gif is ${Math.ceil((maxImageBytes + 1) / 1024)} KB, larger than the limit of 300 KB`,
    ])
  })
})

describe('checkStructuredData', () => {
  function page(name, ...nodes) {
    const json = JSON.stringify({ '@context': 'https://schema.org', '@graph': nodes.map((type) => ({ '@type': type })) })
    writeHtml(name, `<script type="application/ld+json">${json}</script>`)
  }

  function writeHtml(name, head) {
    const file = path.join(dist, name + '.html')
    fs.mkdirSync(path.dirname(file), { recursive: true })
    fs.writeFileSync(file, `<html><head>${head}</head><body><h1>x</h1></body></html>`)
  }

  it('passes a page of each type with its structured data', () => {
    page('home', 'Organization', 'WebSite', 'SoftwareApplication')
    page('resources/blogs/post', 'Organization', 'BlogPosting', 'BreadcrumbList')
    page('resources/tutorials/guide', 'Organization', 'TechArticle', 'BreadcrumbList')
    page('docs/http/overview', 'Organization', 'BreadcrumbList')
    page('http', 'Organization')

    expect(checkStructuredData(dist, ['/', '/resources/blogs/post', '/resources/tutorials/guide', '/docs/http/overview', '/http'])).toEqual([])
  })

  it('fails for JSON-LD that does not parse and names the page', () => {
    writeHtml('http', '<script type="application/ld+json">{ "@graph": </script>')

    expect(checkStructuredData(dist, ['/http'])).toEqual(['/http has JSON-LD that is not valid JSON'])
  })

  it('fails for a blog without a BlogPosting', () => {
    page('resources/blogs/post', 'Organization', 'TechArticle', 'BreadcrumbList')

    expect(checkStructuredData(dist, ['/resources/blogs/post'])).toEqual(['/resources/blogs/post has no BlogPosting in its JSON-LD'])
  })

  it('fails for a tutorial without any JSON-LD', () => {
    writeHtml('resources/tutorials/guide', '')

    expect(checkStructuredData(dist, ['/resources/tutorials/guide'])).toEqual(['/resources/tutorials/guide has no TechArticle in its JSON-LD'])
  })

  it('fails for a docs page without a BreadcrumbList', () => {
    page('docs/http/overview', 'Organization')

    expect(checkStructuredData(dist, ['/docs/http/overview'])).toEqual(['/docs/http/overview has no BreadcrumbList in its JSON-LD'])
  })

  it('fails for the home page without a WebSite', () => {
    page('home', 'Organization', 'SoftwareApplication')

    expect(checkStructuredData(dist, ['/'])).toEqual(['/ has no WebSite in its JSON-LD'])
  })

  it('fails for a page with more than one JSON-LD script', () => {
    const script = '<script type="application/ld+json">{ "@graph": [] }</script>'
    writeHtml('http', script + script)

    expect(checkStructuredData(dist, ['/http'])).toEqual(['/http has 2 JSON-LD scripts, expected at most one'])
  })

  it('skips a page without a file, which checkSitemapHasFiles reports', () => {
    expect(checkStructuredData(dist, ['/resources/blogs/missing'])).toEqual([])
  })
})
