<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useRouter } from '@/router'
import { useConfigLinks } from '@/composables/config-links'
import { rememberConfigNames } from '@/composables/config-names'
import { configTree, openFolders, revealConfig } from '@/composables/config-tree'
import { sitePath } from '@/composables/site-base'
import { useConfigFiles } from '@/composables/use-config-files'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import StateMessage from '../StateMessage.vue'
import TwoSides from '../TwoSides.vue'
import DetailSide from '../service/DetailSide.vue'
import ConfigDetail from './ConfigDetail.vue'
import ConfigStart from './ConfigStart.vue'
import ConfigTree from './ConfigTree.vue'

// The Configs view: the files in their folders on the left, the start of the view or the selected file on the right,
// in the frame of the services (see `TwoSides`). It stays mounted while the user moves between files, so the list
// keeps its filter, folders, scroll position and focus.
const route = useRoute()
const router = useRouter()
const links = useConfigLinks()

const { sources, entries, loaded, loadState, retry } = useConfigFiles()
const hasConfigs = computed(() => entries.value.length > 0)
const noConfigs = computed(() => loaded.value && !hasConfigs.value)

const id = computed(() => route.params.id?.toString() || undefined)

watch(entries, list => {
    if (loaded.value) {
        rememberConfigNames(list)
    }
}, { immediate: true })

// Folders that are new get their state, a selected file opens the folders that lead to it.
const tree = computed(() => configTree(sources.value))
const open = ref(new Map<string, boolean>())
watch(tree, roots => { open.value = openFolders(open.value, roots) }, { immediate: true })
watch([id, loaded], () => {
    if (id.value) {
        open.value = revealConfig(open.value, tree.value, id.value)
    }
}, { immediate: true })

function toggle(path: string) {
    open.value = new Map(open.value).set(path, !open.value.get(path))
}

// the list is mounted again when the left side comes back, so it keeps its state here
const list = reactive<{ text: string, scrollTop?: number, focused?: string }>({ text: '' })

async function closeFile() {
    await router.push(links.list())
}

const fileTree = useTemplateRef<InstanceType<typeof ConfigTree>>('fileTree')

// Escape on the right side closes what had the focus, so it goes on at the file in the list
async function leaveFile(file: string, fromList: boolean) {
    await closeFile()
    if (!fromList) {
        // in little room the list is mounted again
        await nextTick()
        fileTree.value?.focusFile(file)
    }
}

function onKeydown(event: KeyboardEvent) {
    // Escape in a field or a dialog belongs to it
    const target = event.target as Element
    if (event.key === 'Escape' && !event.defaultPrevented && id.value && !target.closest?.('input, select, .modal, .ace_search')) {
        void leaveFile(id.value, target.closest?.('.sides-left') != null)
    }
}
onMounted(() => window.addEventListener('keydown', onKeydown))
onUnmounted(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
    <two-sides :split="hasConfigs" :detail-wanted="id !== undefined" list-label="Configs">
        <template v-if="loadState.status !== 'ready' || noConfigs" #notice>
            <service-load-notice :state="loadState" subject="configs" :has-service="loaded" @retry="retry" />
            <state-message v-if="noConfigs" title="No configs yet">
                <p>Mokapi has not loaded a specification or script. Start it with a folder or a file, for example</p>
                <pre><code>mokapi ./mocks</code></pre>
                <p class="config-providers"><a :href="sitePath('/docs/configuration/dynamic/overview')">Configure providers</a></p>
            </state-message>
        </template>

        <template v-if="hasConfigs" #list>
            <config-tree ref="fileTree" v-model:text="list.text" v-model:scroll-top="list.scrollTop" v-model:focused="list.focused"
                :sources="sources" :open="open" :current="id" @toggle="toggle" />
        </template>

        <template v-if="hasConfigs" #detail="{ single }">
            <detail-side :label="id ? 'Config' : 'Overview'" :entry-key="id" :back-label="single ? 'Configs' : undefined" @back="closeFile">
                <config-detail v-if="id" :id="id" :entries="entries" />
                <config-start v-else :sources="sources" />
            </detail-side>
        </template>
    </two-sides>
</template>
