<script setup lang="ts">
import { computed, ref } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { downloadFile } from '@/composables/download-file'
import { runScript, stopScript } from '@/composables/playground-api'
import { downloadOf, usePlaygroundDrafts } from '@/composables/playground-drafts'
import { markersOf, usePlaygroundOutput } from '@/composables/playground-output'
import OutputPanel from './OutputPanel.vue'
import ScriptEditor from './ScriptEditor.vue'
import ScriptList from './ScriptList.vue'
import TemplateDialog from './TemplateDialog.vue'

const props = defineProps<{
    // the option --api-playground
    enabled: boolean
}>()

// the recorded demo has no Mokapi that runs scripts
const isDemo = useDashboard().getMode() === 'demo'
const runHint = isDemo ? 'Running scripts is not available in the demo' : 'Start Mokapi with --api-playground to run scripts'
const canRun = computed(() => props.enabled && !isDemo)

const store = usePlaygroundDrafts(stopScript)
const selectedName = ref<string>()
// the first script until the user picks one
const current = computed(() => store.drafts.value.find(d => d.name === selectedName.value) ?? store.drafts.value[0])
const name = computed(() => current.value?.name)

const output = usePlaygroundOutput({ enabled: () => props.enabled, selected: () => name.value, onScripts: store.sync })

const scripts = computed(() => store.drafts.value.map(d => ({ name: d.name, status: store.statusOf(d.name) })))
const status = computed(() => (name.value ? store.statusOf(name.value) : 'stopped'))
const isModified = computed(() => !!name.value && store.isModified(name.value))
const markers = computed(() => markersOf(name.value ? store.errorOf(name.value) : undefined))

const source = computed({
    get: () => current.value?.source ?? '',
    set: (value: string) => name.value && store.update(name.value, value),
})

const busy = ref(false)
const failure = ref('')

async function act(action: () => Promise<void>) {
    busy.value = true
    failure.value = ''
    try {
        await action()
        await output.refresh()
    } catch (err) {
        failure.value = err instanceof Error ? err.message : String(err)
    } finally {
        busy.value = false
    }
}

const run = () => act(() => runScript(name.value!, source.value))
const stop = () => act(() => stopScript(name.value!))
const remove = () => act(() => store.remove(name.value!))

function download() {
    const { filename, contentType, content } = downloadOf(current.value!)
    downloadFile(filename, contentType, content)
}

const newOpen = ref(false)
const templateOpen = ref(false)

function openTemplates() {
    newOpen.value = false
    templateOpen.value = true
}

function createFromTemplate(name: string, source: string) {
    store.create(name, source)
    selectedName.value = name
}

// The menu closes when the focus leaves it.
function onMenuFocusOut(e: FocusEvent) {
    if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) {
        newOpen.value = false
    }
}

// The name form serves New and Rename
const naming = ref<{ renaming: boolean, text: string, error?: string }>()

function startNaming(renaming: boolean) {
    newOpen.value = false
    naming.value = { renaming, text: renaming ? name.value! : '' }
}

async function applyName() {
    const form = naming.value!
    const error = form.renaming ? await store.rename(name.value!, form.text) : store.create(form.text)
    if (error) {
        form.error = error
        return
    }
    selectedName.value = form.text
    naming.value = undefined
}
</script>

<template>
    <section aria-label="Playground">
        <div class="d-flex justify-content-between align-items-center mb-2">
            <h2 class="h4 mb-0">Playground</h2>
            <div class="dropdown" @focusout="onMenuFocusOut">
                <button type="button" class="btn btn-sm btn-primary dropdown-toggle" aria-haspopup="true" :aria-expanded="newOpen" @click="newOpen = !newOpen">New</button>
                <div class="dropdown-menu dropdown-menu-end" data-bs-popper="static" :class="{ show: newOpen }" role="menu" aria-label="New">
                    <button type="button" class="dropdown-item" role="menuitem" @click="startNaming(false)">Empty</button>
                    <button type="button" class="dropdown-item" role="menuitem" @click="openTemplates">Template...</button>
                </div>
            </div>
        </div>
        <form v-if="naming" class="d-flex gap-2 align-items-start mb-2" aria-label="Script name" novalidate @submit.prevent="applyName">
            <div>
                <input type="text" class="form-control form-control-sm" :class="{ 'is-invalid': naming.error }" aria-label="Name"
                    placeholder="orders.ts" autocomplete="off" spellcheck="false" v-model="naming.text">
                <div class="invalid-feedback" v-if="naming.error">{{ naming.error }}</div>
            </div>
            <button type="submit" class="btn btn-sm btn-primary">{{ naming.renaming ? 'Rename' : 'Create' }}</button>
            <button type="button" class="btn btn-sm btn-outline-secondary" @click="naming = undefined">Cancel</button>
        </form>
        <div class="row">
            <div class="col-md-3 mb-2">
                <ScriptList :scripts="scripts" :selected="name" @select="selectedName = $event" />
            </div>
            <div v-if="current" class="col-md-9">
                <div class="d-flex flex-wrap justify-content-between align-items-center mb-2 gap-2">
                    <div class="d-flex align-items-center gap-2">
                        <h3 class="h5 mb-0">{{ current.name }}</h3>
                        <span class="badge text-bg-secondary" aria-label="Status">{{ status }}</span>
                        <span v-if="isModified" class="text-body-secondary small">modified</span>
                    </div>
                    <div class="d-flex gap-2">
                        <button type="button" class="btn btn-sm btn-primary" :disabled="!canRun || busy" @click="run">Run</button>
                        <button type="button" class="btn btn-sm btn-outline-secondary" :disabled="!canRun || busy || status === 'stopped'" @click="stop">Stop</button>
                        <button type="button" class="btn btn-sm btn-outline-secondary" @click="download">Download</button>
                        <button type="button" class="btn btn-sm btn-outline-secondary" :disabled="busy" @click="startNaming(true)">Rename</button>
                        <button type="button" class="btn btn-sm btn-outline-danger" :disabled="busy" @click="remove">Delete</button>
                    </div>
                </div>
                <p v-if="!canRun" class="text-body-secondary small" data-testid="playground-hint">{{ runHint }}</p>
                <div v-if="failure" class="alert alert-danger py-2 px-3 small" role="alert">{{ failure }}</div>
                <div class="mb-2" style="height: 400px;">
                    <ScriptEditor :key="current.name" v-model="source" :file-name="current.name" :markers="markers" />
                </div>
                <OutputPanel :lines="output.lines.value" :event-of="output.eventOf" @clear="output.clear" />
            </div>
            <p v-else class="col-md-9 text-body-secondary">No script yet. Create one with New.</p>
        </div>
        <TemplateDialog v-if="templateOpen" :existing="store.drafts.value.map(d => d.name)" @create="createFromTemplate" @close="templateOpen = false" />
    </section>
</template>
