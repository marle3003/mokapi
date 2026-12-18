// @vitest-environment node
import { existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { shots } from './shots.ts'
import { docsDir, webuiDir } from './paths.ts'

// Protocol landing pages of the website. Their dashboard images must come from a `website: true`
// shot, otherwise they show an outdated dashboard that no one regenerates.
const LANDING_VIEWS = ['Http', 'Kafka', 'Ldap', 'Mail', 'Mqtt', 'Websocket']
// images on these pages that are no dashboard screenshots
const NOT_DASHBOARD = ['/logo.png', '/bruno-petstore-collection.png']

const publicDir = join(webuiDir, 'public', 'website')
const websiteShotFiles = shots.filter((shot) => shot.website).map((shot) => resolve(docsDir, shot.file))

// also finds images in HTML comments: a commented-out dashboard image is still a missing one
function dashboardImages(view: string): string[] {
  const vue = readFileSync(join(webuiDir, 'src', 'views', `${view}.vue`), 'utf8')
  return [...vue.matchAll(/<img\b[^>]*?\bsrc="(\/[^"]+)"/g)]
    .map((match) => match[1])
    .filter((src) => !NOT_DASHBOARD.includes(src))
}

describe.each(LANDING_VIEWS)('landing page %s', (view) => {
  it('has a dashboard image', () => {
    expect(dashboardImages(view).length).toBeGreaterThan(0)
  })

  it.each(dashboardImages(view))('dashboard image %s comes from a website shot', (src) => {
    const file = resolve(publicDir, src.slice(1))

    expect(websiteShotFiles).toContain(file)
    expect(existsSync(file)).toBe(true)
  })
})
