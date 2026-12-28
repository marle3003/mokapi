<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useDashboard } from '@/composables/dashboard'
import { uniqueScriptName, type ScriptSummary } from '@/composables/playground-drafts'
import { usePlaygroundLinks } from '@/composables/playground-links'
import { disabledReason, templateGroups, useTemplateOptions, type PlaygroundTemplate } from '@/composables/playground-templates'
import { allScriptsShown, cutScripts } from '@/composables/start-scripts'
import ScriptNameDialog from './ScriptNameDialog.vue'
import ScriptStatus from './ScriptStatus.vue'
import TemplateDialog from './TemplateDialog.vue'

const props = defineProps<{ scripts: ScriptSummary[] }>()
const emit = defineEmits<{ create: [name: string, source: string] }>()

const links = usePlaygroundLinks()
const { options, close } = useTemplateOptions(useDashboard().dashboard.value)
onBeforeUnmount(close)

const existing = computed(() => props.scripts.map(s => s.name))
const cut = computed(() => cutScripts(props.scripts, allScriptsShown.value))

// what the open dialog creates: an empty script, or a template
const dialog = ref<{ template?: PlaygroundTemplate }>()

function create(name: string, source: string) {
    dialog.value = undefined
    emit('create', name, source)
}
</script>

<template>
    <div class="playground-start">
        <div class="playground-start-header">
            <h2>Playground</h2>
            <button type="button" class="btn btn-outline-secondary btn-compact" @click="dialog = {}">
                <i class="bi bi-plus-lg" aria-hidden="true"></i> Empty script
            </button>
        </div>
        <p class="playground-start-lead">Write a script that changes your mocks, run it and see what it does. Nothing is written to your project, download a script to keep it.</p>

        <template v-if="scripts.length > 0">
            <h3>Your scripts</h3>
            <ul class="playground-scripts" aria-label="Your scripts">
                <li v-for="script in cut.shown" :key="script.name">
                    <i class="bi bi-file-earmark-code" aria-hidden="true"></i>
                    <div class="playground-script-name">
                        <router-link :to="links.script(script.name)">{{ script.name }}</router-link>
                        <div v-if="script.reason" class="script-reason">{{ script.reason }}</div>
                    </div>
                    <span v-if="script.changed" class="script-changed">changed</span>
                    <script-status :status="script.status" />
                </li>
            </ul>
            <button v-if="cut.expandable" type="button" class="playground-scripts-more" :aria-expanded="allScriptsShown" @click="allScriptsShown = !allScriptsShown">
                {{ allScriptsShown ? 'Show less' : `Show all ${scripts.length} scripts` }}
            </button>
        </template>

        <h3 class="playground-templates-title">Start from a template</h3>
        <div class="playground-templates">
            <div v-for="group in templateGroups" :key="group.name" class="playground-template-group">
                <h4>{{ group.name }}</h4>
                <button v-for="t in group.templates" :key="t.id" type="button" class="playground-template"
                    :disabled="disabledReason(t, options) !== undefined" @click="dialog = { template: t }">
                    {{ t.title }}
                    <small>{{ disabledReason(t, options) ?? t.description }}</small>
                </button>
            </div>
        </div>

        <template-dialog v-if="dialog?.template" :template="dialog.template" :options="options" :existing="existing"
            @create="create" @close="dialog = undefined" />
        <script-name-dialog v-else-if="dialog" title="Empty script" action="Create" :initial="uniqueScriptName('script.ts', existing)"
            :existing="existing" @submit="name => create(name, '')" @close="dialog = undefined" />
    </div>
</template>
