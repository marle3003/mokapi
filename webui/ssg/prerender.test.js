// @vitest-environment node
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { checkImageSizes, maxImageBytes } from './prerender.js'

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
