// @vitest-environment node
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterAll, describe, expect, it, vi } from 'vitest'
import { withBrokenDemoFile } from './steps.ts'

const paths = vi.hoisted(() => ({ demoDir: '' }))
vi.mock('./paths.ts', () => paths)

describe('withBrokenDemoFile', () => {
  paths.demoDir = mkdtempSync(join(tmpdir(), 'demo-'))
  mkdirSync(join(paths.demoDir, 'demo-configs'))
  const file = join(paths.demoDir, 'demo-configs', 'petstore.yaml')

  afterAll(() => {
    vi.unstubAllGlobals()
    rmSync(paths.demoDir, { recursive: true })
  })

  it.each(['SIGINT', 'SIGTERM'] as const)('puts the file back when the run is stopped with %s', async (signal) => {
    writeFileSync(file, 'title: Petstore')
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify([{ url: 'file:///demo-configs/petstore.yaml', error: {} }])))
    const before = process.listeners(signal)
    let finish = () => {}
    let captured = () => {}
    const capturing = new Promise<void>((resolve) => (captured = resolve))
    const run = withBrokenDemoFile('petstore.yaml', () => 'broken', () => {
      captured()
      return new Promise<void>((resolve) => (finish = resolve))
    })
    await capturing

    // called directly: an emitted signal would also reach the handlers of the test runner
    process.listeners(signal).filter((l) => !before.includes(l)).forEach((l) => l(signal))

    expect(readFileSync(file, 'utf8')).toBe('title: Petstore')
    finish()
    await run
    expect(process.listeners(signal)).toEqual(before)
  })
})
