import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'

// Monaco needs a browser (and workers). The fake keeps what the editor does with it: models, markers, the tracked line, the action.
const monaco = vi.hoisted(() => {
    const state = {
        content: '',
        markers: [] as unknown[][],
        trackedLine: undefined as number | undefined,
        contentListener: undefined as (() => void) | undefined,
        action: undefined as { id: string, keybindings: number[], run: () => void } | undefined,
        position: undefined as { lineNumber: number, column: number } | undefined,
        revealed: undefined as number | undefined,
    }
    const model = {
        getValue: () => state.content,
        setValue: vi.fn((value: string) => { state.content = value }),
        pushEditOperations: vi.fn((_: unknown, edits: { text: string }[]) => { state.content = edits[0]!.text; state.contentListener?.() }),
        getFullModelRange: () => 'all',
        getLineMaxColumn: () => 40,
    }
    const editor = {
        onDidChangeModelContent: vi.fn((listener: () => void) => { state.contentListener = listener }),
        addAction: vi.fn((action: NonNullable<typeof state.action>) => { state.action = action }),
        createDecorationsCollection: vi.fn(() => ({
            set: vi.fn((items: { range: { startLineNumber: number } }[]) => { state.trackedLine = items[0]?.range.startLineNumber }),
            getRange: () => (state.trackedLine === undefined ? null : { startLineNumber: state.trackedLine }),
        })),
        layout: vi.fn(),
        setPosition: vi.fn((position: { lineNumber: number, column: number }) => { state.position = position }),
        revealLineInCenter: vi.fn((line: number) => { state.revealed = line }),
        focus: vi.fn(),
        dispose: vi.fn(),
    }
    const lib = {
        KeyMod: { CtrlCmd: 2048 },
        KeyCode: { Enter: 3 },
        MarkerSeverity: { Error: 8 },
        Range: class { constructor(public startLineNumber: number, public startColumn: number, public endLineNumber: number, public endColumn: number) {} },
        editor: {
            create: vi.fn(() => editor),
            setTheme: vi.fn(),
            TrackedRangeStickiness: { NeverGrowsWhenTypingAtEdges: 1 },
            setModelMarkers: vi.fn((_: unknown, __: string, markers: unknown[]) => { state.markers.push(markers) }),
        },
    }
    return { state, model, editor, lib }
})

vi.mock('@/composables/playground-monaco', () => ({
    loadMonaco: async () => monaco.lib,
    openModel: vi.fn((_: string, source: string) => { monaco.state.content = source; return monaco.model }),
    rememberView: vi.fn(),
    restoreView: vi.fn(),
}))

let ScriptEditor: typeof import('./ScriptEditor.vue').default
let playgroundMonaco: typeof import('@/composables/playground-monaco')
const mounted: VueWrapper[] = []

async function mountEditor(props: { modelValue?: string, markers?: { line: number, column?: number, message: string }[] } = {}) {
    const wrapper = mount(ScriptEditor, { props: { modelValue: 'const a = 1\n', fileName: 'orders.ts', ...props } })
    mounted.push(wrapper)
    await flushPromises()
    return wrapper
}

describe('ScriptEditor', () => {
    beforeEach(async () => {
        vi.clearAllMocks()
        Object.assign(monaco.state, { content: '', markers: [], trackedLine: undefined, contentListener: undefined, action: undefined, position: undefined, revealed: undefined })
        ScriptEditor = (await import('./ScriptEditor.vue')).default
        playgroundMonaco = await import('@/composables/playground-monaco')
    })

    afterEach(() => {
        mounted.splice(0).forEach(w => w.unmount())
    })

    describe('the shortcut', () => {
        it('is an action of the editor on Ctrl/Cmd+Enter, which Monaco otherwise uses to insert a line', async () => {
            await mountEditor()

            expect(monaco.state.action).toMatchObject({ id: 'mokapi.run-script', keybindings: [monaco.lib.KeyMod.CtrlCmd | monaco.lib.KeyCode.Enter] })
        })

        it('asks the owner to run the script', async () => {
            const view = await mountEditor()

            monaco.state.action!.run()

            expect(view.emitted('run')).toHaveLength(1)
        })
    })

    describe('the content', () => {
        it('shows the source of the script in the model of its name', async () => {
            await mountEditor({ modelValue: 'const a = 1\n' })

            expect(playgroundMonaco.openModel).toHaveBeenCalledWith('orders.ts', 'const a = 1\n')
            expect(monaco.state.content).toBe('const a = 1\n')
        })

        it('tells the owner what the user types', async () => {
            const view = await mountEditor()

            monaco.state.content = 'const a = 2\n'
            monaco.state.contentListener!()

            expect(view.emitted('update:modelValue')).toEqual([['const a = 2\n']])
        })

        it('takes a change of the source as an edit of the editor, so that it can be undone', async () => {
            const view = await mountEditor()

            await view.setProps({ modelValue: 'const a = 1\n// original' })

            expect(monaco.model.pushEditOperations).toHaveBeenCalledWith([], [{ range: 'all', text: 'const a = 1\n// original' }], expect.any(Function))
            expect(monaco.model.setValue).not.toHaveBeenCalled()
        })

        it('does not write back what it has', async () => {
            const view = await mountEditor()

            await view.setProps({ modelValue: 'const a = 1\n' })

            expect(monaco.model.pushEditOperations).not.toHaveBeenCalled()
        })
    })

    describe('what stays when the script is left and opened again', () => {
        it('keeps cursor and scroll position under the name of the script', async () => {
            const view = await mountEditor()
            expect(playgroundMonaco.restoreView).toHaveBeenCalledWith('orders.ts', monaco.editor)

            view.unmount()

            expect(playgroundMonaco.rememberView).toHaveBeenCalledWith('orders.ts', monaco.editor)
            expect(monaco.editor.dispose).toHaveBeenCalled()
        })
    })

    describe('the marker of a load error', () => {
        const error = { line: 2, column: 7, message: 'unexpected "="' }

        it('marks the line with the message', async () => {
            await mountEditor({ markers: [error] })

            expect(monaco.state.markers[monaco.state.markers.length - 1]).toEqual([{
                severity: 8, message: 'unexpected "="', startLineNumber: 2, startColumn: 7, endLineNumber: 2, endColumn: 8,
            }])
        })

        it('is set again only when the error changes, not with every poll that brings the same one', async () => {
            const view = await mountEditor({ markers: [error] })
            const set = monaco.state.markers.length

            await view.setProps({ markers: [{ ...error }] })
            await view.setProps({ markers: [{ ...error }] })
            expect(monaco.state.markers).toHaveLength(set)

            await view.setProps({ markers: [{ ...error, line: 3 }] })
            expect(monaco.state.markers).toHaveLength(set + 1)
        })

        it('is taken away when the error is gone', async () => {
            const view = await mountEditor({ markers: [error] })

            await view.setProps({ markers: [] })

            expect(monaco.state.markers[monaco.state.markers.length - 1]).toEqual([])
        })
    })

    describe('Go to line', () => {
        it('puts the cursor on the marked line, shows it and takes the focus', async () => {
            const view = await mountEditor({ markers: [{ line: 2, message: 'unexpected "="' }] })

            ;(view.vm as unknown as { goToError: () => void }).goToError()

            expect(monaco.editor.layout).toHaveBeenCalled()
            expect(monaco.state.position).toEqual({ lineNumber: 2, column: 1 })
            expect(monaco.state.revealed).toBe(2)
            expect(monaco.editor.focus).toHaveBeenCalled()
        })

        it('follows the line when text above it was added', async () => {
            const view = await mountEditor({ markers: [{ line: 2, message: 'unexpected "="' }] })
            // Monaco moves the tracked line with the edit
            monaco.state.trackedLine = 5

            ;(view.vm as unknown as { goToError: () => void }).goToError()

            expect(monaco.state.position).toEqual({ lineNumber: 5, column: 1 })
        })

        it('waits for Monaco when it is asked before the editor is there', async () => {
            const wrapper = mount(ScriptEditor, { props: { modelValue: 'const a = 1\n', fileName: 'orders.ts', markers: [{ line: 2, message: 'unexpected "="' }] } })
            mounted.push(wrapper)

            ;(wrapper.vm as unknown as { goToError: () => void }).goToError()
            expect(monaco.editor.setPosition).not.toHaveBeenCalled()
            await flushPromises()

            expect(monaco.state.position).toEqual({ lineNumber: 2, column: 1 })
        })

        it('does nothing without a marked line', async () => {
            const view = await mountEditor()

            ;(view.vm as unknown as { goToError: () => void }).goToError()

            expect(monaco.editor.setPosition).not.toHaveBeenCalled()
        })
    })
})
