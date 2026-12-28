import { describe, expect, it } from 'vitest'
import { configError } from './config-error'
import { configSources } from './config-provider'

// local times, so the clock of the text is the same in every time zone
const now = new Date(2026, 11, 27, 10, 14, 32).getTime()
const today = new Date(2026, 11, 27, 10, 2, 11).toISOString()
const yesterday = new Date(2026, 11, 26, 23, 59, 1).toISOString()

function errorOf(url: string, error?: ConfigError, provider = 'file') {
    const [source] = configSources([{ id: '1', url, provider, time: today, error }])
    return configError(source.files[0], now)
}

describe('error of a config', () => {
    it('is missing for a file without an error', () => {
        expect(errorOf('file:///m/a.yaml')).toBeUndefined()
    })

    it('says that nothing is active of a file that was never loaded', () => {
        expect(errorOf('file:///m/a.yaml', { message: 'boom' })).toEqual({
            title: 'Not loaded',
            summary: 'boom',
            reason: 'boom',
            text: 'Nothing in this file is active. Fix the file and save it, Mokapi reloads it.',
        })
    })

    it('has the time of the version that is still used', () => {
        expect(errorOf('file:///m/a.json', { message: 'boom', activeSince: today })).toMatchObject({
            title: 'Last change not applied',
            text: 'Mokapi still uses the version of 10:02:11. Fix the file and save it, Mokapi reloads it.',
        })
    })

    it('has the date of a version that is not of today', () => {
        expect(errorOf('file:///m/a.yaml', { message: 'boom', activeSince: yesterday })?.text)
            .toContain('the version of 12-26 23:59:01.')
    })

    it.each([
        'file:///m/a.js', 'file:///m/a.ts', 'file:///m/a.mjs', 'file:///m/a.cjs', 'file:///m/a.lua',
    ])('says that a script failed: %s', url => {
        expect(errorOf(url, { message: 'boom' })).toMatchObject({
            title: 'Script failed',
            text: 'Only what the script registered before the error is active. Fix the file and save it, Mokapi runs it again.',
        })
    })

    it('knows a script of a Git repository and one of an HTTP server with a query', () => {
        expect(errorOf('https://a.com/b.git?file=/s.ts&ref=main', { message: 'boom' }, 'git')?.title).toBe('Script failed')
        expect(errorOf('https://a.com/s.js?v=1.2', { message: 'boom' }, 'http')?.title).toBe('Script failed')
    })

    it('starts with the line if it is known', () => {
        expect(errorOf('file:///m/a.yaml', { message: 'boom', line: 17 })).toMatchObject({
            line: 17, summary: 'Line 17: boom', reason: 'Line 17: boom'
        })
    })

    it('has the first line of the message for the list and all of it as reason', () => {
        expect(errorOf('file:///m/a.yaml', { message: 'first\nsecond', line: 2 })).toMatchObject({
            summary: 'Line 2: first', reason: 'Line 2: first\nsecond'
        })
    })
})
