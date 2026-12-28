<script setup lang="ts">
import type { DraftStatus, ScriptSummary } from '@/composables/playground-drafts'
import { usePlaygroundLinks } from '@/composables/playground-links'
import { runShortcutLabel } from '@/composables/playground-shortcut'
import { usePopupMenu } from '@/composables/popup-menu'
import ScriptStatus from './ScriptStatus.vue'
import ScriptSwitcher from './ScriptSwitcher.vue'

// The line above the editor: the way back, the script with its status and what the user can do with it.
defineProps<{
    name: string
    status: DraftStatus
    // the scripts the switcher offers
    scripts: ScriptSummary[]
    // Run and Stop need the option, a Mokapi that runs scripts (not the demo) and a connection
    canRun: boolean
    // an action runs, a second one has to wait
    busy: boolean
}>()
const emit = defineEmits<{
    run: []
    stop: []
    download: []
    rename: []
    delete: []
}>()

const links = usePlaygroundLinks()
const shortcut = runShortcutLabel()
const { open, root, toggle, close, onKeydown, onFocusOut } = usePopupMenu()

function choose(action: 'rename' | 'delete') {
    close()
    if (action === 'rename') {
        emit('rename')
    } else {
        emit('delete')
    }
}
</script>

<template>
    <div class="script-header">
        <router-link class="script-back" :to="links.start()" title="All scripts and templates">
            <i class="bi bi-arrow-left" aria-hidden="true"></i> Playground
        </router-link>
        <script-switcher :current="name" :scripts="scripts" />
        <script-status :status="status" />
        <div ref="root" class="script-actions" @keydown="onKeydown" @focusout="onFocusOut">
            <button type="button" class="btn btn-primary btn-compact script-run" :disabled="!canRun || busy" aria-keyshortcuts="Control+Enter Meta+Enter"
                @click="emit('run')">
                <i class="bi bi-play-fill" aria-hidden="true"></i> {{ status === 'stopped' ? 'Run' : 'Run again' }}
                <span class="script-shortcut" aria-hidden="true">{{ shortcut }}</span>
            </button>
            <button v-if="status !== 'stopped'" type="button" class="btn btn-outline-secondary btn-compact" :disabled="!canRun || busy" @click="emit('stop')">
                <i class="bi bi-stop-fill" aria-hidden="true"></i> Stop
            </button>
            <button type="button" class="btn btn-outline-secondary btn-compact" aria-label="Download" title="Download" @click="emit('download')">
                <i class="bi bi-download" aria-hidden="true"></i>
            </button>
            <button type="button" class="btn btn-outline-secondary btn-compact" aria-label="More actions" title="More actions" aria-haspopup="menu"
                :aria-expanded="open" @click="toggle">
                <i class="bi bi-three-dots" aria-hidden="true"></i>
            </button>
            <ul v-if="open" class="popup-menu popup-menu-end" role="menu" aria-label="More actions">
                <li role="none">
                    <button type="button" role="menuitem" :disabled="busy" @click="choose('rename')">
                        <i class="bi bi-pencil" aria-hidden="true"></i> Rename
                    </button>
                </li>
                <li role="none">
                    <button type="button" role="menuitem" class="is-danger" :disabled="busy" @click="choose('delete')">
                        <i class="bi bi-trash" aria-hidden="true"></i> {{ status === 'stopped' ? 'Delete' : 'Stop and delete' }}
                    </button>
                </li>
            </ul>
        </div>
    </div>
</template>
