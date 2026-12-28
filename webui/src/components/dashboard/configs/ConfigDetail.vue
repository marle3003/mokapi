<script setup lang="ts">
import { computed, onUnmounted, ref, useTemplateRef } from 'vue'
import { useRoute } from 'vue-router'
import { useConfigLinks } from '@/composables/config-links'
import { configError } from '@/composables/config-error'
import { configBranch, providerName, type ConfigEntry } from '@/composables/config-provider'
import { usedBy, usesOf } from '@/composables/config-tree'
import { useDashboard } from '@/composables/dashboard'
import { formatScriptName } from '@/composables/playground-script'
import { loadStateOf } from '@/composables/service'
import { activeTabId, type ServiceTab } from '@/composables/service-tabs'
import { sitePath } from '@/composables/site-base'
import { useNow } from '@/composables/use-now'
import { formatClock, usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'
import ScriptName from '../ScriptName.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import ServiceTabs from '../ServiceTabs.vue'
import SourceView from '../SourceView.vue'
import StateMessage from '../StateMessage.vue'
import ConfigFiles from './ConfigFiles.vue'
import ConfigName from './ConfigName.vue'

// One file: its name, URL, error and facts, and as tabs its source and the files it is connected with. It depends on
// its props only, not on the address or the frame around it. The id is read once, another file is mounted again.
const props = defineProps<{
    id: string
    // all files
    entries: ConfigEntry[]
}>()
const fileId = props.id

const route = useRoute()
const links = useConfigLinks()
const { dashboard } = useDashboard()
const { data: content, error, retry, close } = dashboard.value.getConfigData(fileId)
onUnmounted(close)

const entry = computed(() => props.entries.find(e => e.config.id === fileId))
// the time of the version in use has its date from the next day on
const now = useNow(60_000)
const failure = computed(() => entry.value && configError(entry.value, now.value))

const uses = computed(() => usesOf(props.entries, fileId))
const users = computed(() => usedBy(props.entries, fileId))
const tabs = computed<ServiceTab[]>(() => [
    { id: 'source', label: 'Source' },
    { id: 'uses', label: 'Uses', count: uses.value.length },
    { id: 'usedby', label: 'Used by', count: users.value.length },
])
// a line in the address (`#L17`) shows the source, the first tab
const showsSource = computed(() => activeTabId(route.hash, tabs.value) === 'source')

const url = computed(() => formatScriptName(entry.value!.config.url))
// the providers with a page of their own in the documentation
const documented = ['file', 'git', 'http', 'npm']
// sources that are not a folder or an address, as they read in a sentence
const namedSources: Record<string, string> = { playground: 'the playground', cli: 'the CLI' }

const { fromNow } = usePrettyDates()
const updated = computed(() => {
    const time = entry.value!.config.time
    return { clock: formatClock(time, now.value), age: fromNow(Date.parse(time) / 1000) }
})

const { getContentType } = usePrettyLanguage()
const source = computed(() => ({
    preview: {
        content: content.value!,
        // the query of an HTTP URL belongs to the name, not to the type
        contentType: getContentType(entry.value!.name.split('?')[0]) ?? 'plain/text',
    },
}))
// The editor draws every line of its height, thousands of them block the page. A long file scrolls in the editor.
const maxSourceHeight = computed(() => content.value!.split('\n').length > 2000 ? 700 : undefined)
const sourceState = computed(() => loadStateOf({ error: error.value }, content.value !== null))
const sourceView = useTemplateRef<InstanceType<typeof SourceView>>('sourceView')

const copied = ref(false)
function copyUrl() {
    void navigator.clipboard.writeText(url.value)
    copied.value = true
    setTimeout(() => { copied.value = false }, 1500)
}
</script>

<template>
    <state-message v-if="!entry" title="Config not found">
        <p>Mokapi no longer has this file. It was deleted or renamed, or Mokapi was restarted with other folders.</p>
        <router-link class="btn btn-outline-secondary btn-compact" :to="links.list()">Show all configs</router-link>
    </state-message>

    <div v-else class="config-detail">
        <h2 class="config-title"><config-name :name="entry.name" /></h2>
        <div class="config-url">
            <span><script-name :name="entry.config.url" /></span>
            <button type="button" class="config-copy" title="Copy URL" aria-label="Copy URL" @click="copyUrl">
                <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
            </button>
            <span class="visually-hidden" role="status">{{ copied ? 'URL copied' : '' }}</span>
        </div>

        <div v-if="failure" class="config-error" role="alert">
            <h3>{{ failure.title }}</h3>
            <p class="config-reason">{{ failure.reason }}</p>
            <p class="config-error-text">{{ failure.text }}</p>
            <button v-if="failure.line && showsSource && content !== null" type="button"
                class="btn btn-outline-secondary btn-compact" @click="sourceView?.goToErrorLine()">Go to line {{ failure.line }}</button>
        </div>

        <dl class="config-facts">
            <div>
                <dt>Provider</dt>
                <dd>
                    <a v-if="documented.includes(entry.config.provider)" :href="sitePath('/docs/configuration/dynamic/' + entry.config.provider)">{{ providerName(entry.config.provider) }}</a>
                    <template v-else>{{ providerName(entry.config.provider) }}</template>
                </dd>
            </div>
            <div v-if="configBranch(entry.config)">
                <dt>Branch</dt>
                <dd>{{ configBranch(entry.config) }}</dd>
            </div>
            <div>
                <dt>Last update</dt>
                <dd>{{ updated.clock }} <span class="config-meta">{{ updated.age }}</span></dd>
            </div>
        </dl>

        <service-tabs :tabs="tabs" selection-key="request" label="Config Data">
            <template #source>
                <service-load-notice :state="sourceState" subject="source" :has-service="content !== null" @retry="retry" />
                <source-view v-if="content !== null" ref="sourceView" :source="source" :url="dashboard.getConfigDataUrl(fileId)"
                    :filename="entry.name" :error-line="failure?.line" :max-height="maxSourceHeight" />
            </template>
            <template #uses>
                <config-files v-if="uses.length" label="Uses" :entries="uses" />
                <state-message v-else title="Uses no other file">
                    <p>It has no $ref, import or open() to another file.</p>
                </state-message>
            </template>
            <template #usedby>
                <config-files v-if="users.length" label="Used by" :entries="users" />
                <state-message v-else title="Not used by another file">
                    <p>Mokapi loaded it directly from {{ namedSources[entry.config.provider] ?? entry.location }}.</p>
                </state-message>
            </template>
        </service-tabs>
    </div>
</template>
