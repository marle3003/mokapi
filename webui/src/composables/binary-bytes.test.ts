import { describe, expect, it } from 'vitest'
import { formatBinaryBytes } from './binary-bytes'

const KB = 1024
const MB = KB * KB
const GB = MB * KB

describe('formatBinaryBytes', () => {
  it.each([
    [0, '0 B'],
    [1, '1 B'],
    [999, '999 B'],
    [1023, '1023 B'],
    [KB, '1 KB'],
    [1536, '2 KB'],
    [420 * KB, '420 KB'],
    [1000 * KB, '1.0 MB'],
    [1.5 * MB, '1.5 MB'],
    [9.94 * MB, '9.9 MB'],
    [10 * MB, '10 MB'],
    [512 * MB, '512 MB'],
    [1000 * MB, '1000 MB'],
    [1023 * MB, '1023 MB'],
    [1024 * MB, '1.0 GB'],
    [1.4 * GB, '1.4 GB'],
    [12.34 * GB, '12.3 GB'],
  ])('writes %d bytes as %s', (bytes, text) => {
    expect(formatBinaryBytes(bytes)).toBe(text)
  })

  // a limit of 512Mi in Kubernetes is 536870912 bytes
  it('reads a limit of 512Mi as 512 MB, which is how the container is meant', () => {
    expect(formatBinaryBytes(536870912)).toBe('512 MB')
  })

  it('never writes a unit above 1023 of the one below, also where rounding would', () => {
    expect(formatBinaryBytes(1023.6)).toBe('1 KB')
    expect(formatBinaryBytes(1023.9 * KB)).toBe('1.0 MB')
    expect(formatBinaryBytes(1023.8 * MB)).toBe('1.0 GB')
  })

  it('writes a fraction of a byte as the nearest byte', () => {
    expect(formatBinaryBytes(0.4)).toBe('0 B')
  })
})
