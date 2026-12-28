import dayjs from 'dayjs'
import { describe, expect, it } from 'vitest'
import { noticesOf, type NoticeInput } from './playground-notices'

const loaded = '2024-12-01T10:42:07Z'
const loadedAt = dayjs(loaded).format('HH:mm:ss')

// a script that runs as it is: no notice
const quiet: NoticeInput = { mode: 'ready', changed: false }

describe('notices of a script', () => {
  it('has none for a script that runs as it is', () => {
    expect(noticesOf(quiet)).toEqual([])
  })

  describe('script failed to load', () => {
    it('shows the reason with its line and offers to go there', () => {
      expect(noticesOf({ ...quiet, error: { message: 'unexpected "="', line: 2, column: 7 } })).toEqual([
        { kind: 'failed', role: 'alert', title: 'Script failed', text: 'Line 2: unexpected "="', line: 2 },
      ])
    })

    it('has neither prefix nor button without a known line', () => {
      const [notice] = noticesOf({ ...quiet, error: { message: "playground scripts can only import Mokapi modules: 'axios' is not supported" } })

      expect(notice).toEqual({
        kind: 'failed', role: 'alert', title: 'Script failed', text: "playground scripts can only import Mokapi modules: 'axios' is not supported",
      })
      expect(notice).not.toHaveProperty('line')
    })

    it('has no button for the line 0 that the server sends for an error without one', () => {
      const [notice] = noticesOf({ ...quiet, error: { message: 'no default export', line: 0 } })

      expect(notice).toMatchObject({ text: 'no default export' })
      expect(notice).not.toHaveProperty('line')
    })

    it('takes the place of the notice about changes', () => {
      const notices = noticesOf({ ...quiet, changed: true, loaded, error: { message: 'boom', line: 1 } })

      expect(notices.map(n => n.kind)).toEqual(['failed'])
    })
  })

  describe('changed after the run', () => {
    it('says which version runs, with the time it was loaded', () => {
      expect(noticesOf({ ...quiet, changed: true, loaded })).toEqual([
        { kind: 'changed', role: 'status', text: `You changed the script. Mokapi still runs the version of ${loadedAt}.` },
      ])
    })

    it('says "before your changes" while the time is unknown', () => {
      expect(noticesOf({ ...quiet, changed: true })).toEqual([
        { kind: 'changed', role: 'status', text: 'You changed the script. Mokapi still runs the version before your changes.' },
      ])
    })

    it('is not there for a script that is as it runs', () => {
      expect(noticesOf({ ...quiet, loaded })).toEqual([])
    })
  })

  describe('run rejected or failed', () => {
    it('shows the reason', () => {
      expect(noticesOf({ ...quiet, rejection: 'forbidden' })).toEqual([{ kind: 'rejected', role: 'alert', text: 'forbidden' }])
    })
  })

  describe('option is off', () => {
    it('says how to turn it on', () => {
      expect(noticesOf({ ...quiet, mode: 'off' })).toEqual([{
        kind: 'off', role: 'note', text: 'Running scripts is turned off. Restart Mokapi with', command: 'mokapi --api-playground',
      }])
    })
  })

  describe('demo', () => {
    it('says that scripts can not run, but can be edited and downloaded', () => {
      expect(noticesOf({ ...quiet, mode: 'demo' })).toEqual([
        { kind: 'demo', role: 'note', text: "Scripts can't run in the demo. You can edit and download them." },
      ])
    })
  })

  it('shows several at once in the order of the spec', () => {
    const notices = noticesOf({ mode: 'off', changed: false, error: { message: 'boom', line: 3 }, rejection: 'forbidden' })

    expect(notices.map(n => n.kind)).toEqual(['failed', 'rejected', 'off'])
  })

  it('puts the notice about changes before the reason of a rejected run', () => {
    const notices = noticesOf({ mode: 'demo', changed: true, rejection: 'too large' })

    expect(notices.map(n => n.kind)).toEqual(['changed', 'rejected', 'demo'])
  })
})
