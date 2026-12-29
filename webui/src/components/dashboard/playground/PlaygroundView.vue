<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'
import { useConnection } from '@/composables/connection'
import { useDashboard } from '@/composables/dashboard'
import { downloadFile } from '@/composables/download-file'
import { listScripts, runScript, stopScript } from '@/composables/playground-api'
import { downloadOf, usePlaygroundDrafts } from '@/composables/playground-drafts'
import { usePlaygroundLinks } from '@/composables/playground-links'
import { markersOf, usePlaygroundOutput } from '@/composables/playground-output'
import { usePinned } from '@/composables/pinned'
import { noticesOf } from '@/composables/playground-notices'
import { isRunShortcut } from '@/composables/playground-shortcut'
import { isSideBySide, useSidesRoom } from '@/composables/sides-room'
import StateMessage from '../StateMessage.vue'
import OutputPanel from './OutputPanel.vue'
import PlaygroundStart from './PlaygroundStart.vue'
import ScriptEditor from './ScriptEditor.vue'
import ScriptHeader from './ScriptHeader.vue'
import ScriptNameDialog from './ScriptNameDialog.vue'
import ScriptNotices from './ScriptNotices.vue'
import SplitPane from './SplitPane.vue'
import UndoToast from './UndoToast.vue'

const props = defineProps<{
    // the option --api-playground
    enabled: boolean
}>()

// the recorded demo has no Mokapi that runs scripts
const isDemo = useDashboard().getMode() === 'demo'
const { isConnected } = useConnection()
const mode = computed(() => (isDemo ? 'demo' : props.enabled ? 'ready' : 'off'))
const canRun = computed(() => props.enabled && !isDemo && isConnected.value)

// Script and output are side by side from 760 px of room, below it the user switches between them
const frame = useTemplateRef<HTMLElement>('frame')
const { room } = useSidesRoom(frame)
const single = computed(() => room.value !== undefined && !isSideBySide(room.value))
const pane = ref<'script' | 'output'>('script')

const route = useRoute()
const router = useRouter()
const links = usePlaygroundLinks()
const pinned = usePinned()

const store = usePlaygroundDrafts({ list: listScripts, run: runScript, stop: stopScript })
// the address names the script: /playground is the start page, /playground/<name> a script
const requestedName = computed(() => route.params.name?.toString())
const current = computed(() => requestedName.value ? store.find(requestedName.value) : undefined)
const name = computed(() => current.value?.name)
// an unknown name is only "not found" once the first list is there, the script may run in Mokapi
const loadingScripts = computed(() => props.enabled && !store.listed.value)

const output = usePlaygroundOutput({
    enabled: () => props.enabled,
    selected: () => name.value,
    loadScripts: store.load,
    scriptNames: () => store.scripts.value.map(s => s.name),
})

const status = computed(() => (name.value ? store.statusOf(name.value) : 'stopped'))
const isChanged = computed(() => !!name.value && store.isChanged(name.value))
const markers = computed(() => markersOf(name.value ? store.errorOf(name.value) : undefined))

const source = computed({
    get: () => current.value?.source ?? '',
    set: (value: string) => name.value && store.update(name.value, value),
})

const notices = computed(() => name.value
    ? noticesOf({
        mode: mode.value,
        error: store.errorOf(name.value),
        changed: isChanged.value,
        loaded: store.loadedOf(name.value),
        rejection: store.rejectionOf(name.value),
    })
    : [])

const busy = ref(false)

// What the user asked for with the script of this view. Every action ends the reason of the last one, a rejection is the next.
async function act(action: () => Promise<void>) {
    const script = name.value!
    busy.value = true
    store.dismiss(script)
    try {
        await action()
        await output.refresh()
    } catch (err) {
        store.reject(script, err instanceof Error ? err.message : String(err))
    } finally {
        busy.value = false
    }
}

const run = () => act(() => store.run(name.value!))
const stop = () => act(() => store.stop(name.value!))

// The editor handles Ctrl/Cmd+Enter itself and tells the browser, so this listener on the view only sees the key where the editor isn't.
// Both ask for a run only if the Run button could be pressed now.
function runFromShortcut() {
    if (name.value && canRun.value && !busy.value) {
        run()
    }
}

function onKeydown(e: KeyboardEvent) {
    if (isRunShortcut(e) && !e.defaultPrevented) {
        e.preventDefault()
        runFromShortcut()
    }
}

// Below 760 px the editor is hidden while the output is shown: it comes first
const editor = useTemplateRef<{ goToError: () => void }>('editor')
async function goToError() {
    pane.value = 'script'
    await nextTick()
    editor.value?.goToError()
}
const remove = () => act(async () => {
    await store.remove(name.value!)
    await router.push(links.start())
})

function download() {
    const { filename, contentType, content } = downloadOf(current.value!)
    downloadFile(filename, contentType, content)
}

async function createScript(newName: string, newSource: string) {
    store.create(newName, newSource)
    await router.push(links.script(newName))
}

async function undoDelete() {
    const restored = store.undo()
    if (restored) {
        await router.push(links.script(restored))
    }
}

const renaming = ref(false)

const rename = (newName: string) => act(async () => {
    const oldName = name.value!
    await store.rename(oldName, newName)
    // the same page under another address: the history entry, the tab and a pin follow
    pinned.replace(router.resolve(links.script(oldName)).fullPath, router.resolve(links.script(newName)).fullPath)
    await router.replace(links.script(newName))
})
</script>

<template>
    <section ref="frame" class="playground" aria-label="Playground" @keydown="onKeydown">
        <playground-start v-if="!requestedName" :scripts="store.summaries.value" @create="createScript" />
        <p v-else-if="!current && loadingScripts" class="text-body-secondary" role="status">Loading scripts...</p>
        <state-message v-else-if="!current" title="Script not found">
            <p>Scripts are saved in the browser they were written in. This one is not in this browser.</p>
            <router-link :to="links.start()">All scripts and templates</router-link>
        </state-message>
        <div v-else class="playground-script" :class="{ 'is-single': single }">
            <div class="playground-script-bar">
                <script-header :name="current.name" :status="status" :scripts="store.summaries.value" :can-run="canRun" :busy="busy"
                    @run="run" @stop="stop" @download="download" @rename="renaming = true" @delete="remove" />
            </div>
            <script-notices :notices="notices" @go-to-line="goToError" @discard="store.discard(name!)" @dismiss="store.dismiss(name!)" />
            <split-pane v-model:pane="pane" :single="single" :output-count="output.entries.value.length" :output-errors="output.errors.value">
                <template #script>
                    <ScriptEditor ref="editor" :key="current.name" v-model="source" :file-name="current.name" :markers="markers" @run="runFromShortcut" />
                </template>
                <template #output>
                    <OutputPanel :key="current.name" v-model:place="output.place.value" :entries="output.entries.value" :errors="output.errors.value" :mode="mode" :status="status"
                        :error="store.errorOf(current.name)" @clear="output.clear" @toggle="output.toggle" />
                </template>
            </split-pane>
            <script-name-dialog v-if="renaming" title="Rename script" action="Rename" :initial="current.name"
                :existing="store.scripts.value.map(s => s.name).filter(n => n !== current!.name)"
                :notice="status === 'stopped' ? undefined : 'The script runs under its old name. Renaming stops it, run it again afterwards.'"
                @submit="newName => { renaming = false; rename(newName) }" @close="renaming = false" />
        </div>
        <undo-toast :name="store.undoable.value" @undo="undoDelete" />
    </section>
</template>
