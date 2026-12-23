import { afterEach, describe, expect, it, vi } from 'vitest'
import { downloadFile } from './download-file'

afterEach(() => vi.restoreAllMocks())

describe('downloadFile', () => {
  it('clicks a temporary link with the file name and the encoded content', () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})

    downloadFile('orders.ts', 'application/typescript', 'a b&c')

    const link = click.mock.contexts[0] as HTMLAnchorElement
    expect(link.getAttribute('download')).toBe('orders.ts')
    expect(link.getAttribute('href')).toBe('data:application/typescript;charset=utf-8,a%20b%26c')
    expect(document.body.contains(link)).toBe(false)
  })
})
