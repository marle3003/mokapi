import { describe, expect, it } from 'vitest'
import type { ScriptSummary } from './playground-drafts'
import { cutScripts } from './start-scripts'

const script = (n: number, over: Partial<ScriptSummary> = {}): ScriptSummary => ({ name: `s${n}.js`, status: 'stopped', changed: false, ...over })
const scripts = (count: number, failed: number[] = []) =>
    Array.from({ length: count }, (_, i) => script(i + 1, failed.includes(i + 1) ? { status: 'error' } : {}))
const names = (list: ScriptSummary[]) => list.map(s => s.name)

describe('scripts of the start page', () => {
    it('has the newest script first', () => {
        expect(names(cutScripts(scripts(3), false).shown)).toEqual(['s3.js', 's2.js', 's1.js'])
    })

    it('has failed scripts before all others', () => {
        expect(names(cutScripts(scripts(4, [1, 2]), false).shown)).toEqual(['s2.js', 's1.js', 's4.js', 's3.js'])
    })

    it('shows up to 6 scripts in full', () => {
        const cut = cutScripts(scripts(6), false)

        expect(cut.shown).toHaveLength(6)
        expect(cut.expandable).toBe(false)
    })

    it('shows 5 of 7 scripts, a failed one is among them', () => {
        const cut = cutScripts(scripts(7, [1]), false)

        expect(names(cut.shown)).toEqual(['s1.js', 's7.js', 's6.js', 's5.js', 's4.js'])
        expect(cut.expandable).toBe(true)
    })

    it('shows all when opened, in the same order', () => {
        const cut = cutScripts(scripts(7, [1]), true)

        expect(names(cut.shown)).toEqual(['s1.js', 's7.js', 's6.js', 's5.js', 's4.js', 's3.js', 's2.js'])
        expect(cut.expandable).toBe(true)
    })
})
