<script setup lang="ts">
import type { ScriptSummary } from '@/composables/playground-drafts'
import { usePlaygroundLinks } from '@/composables/playground-links'
import { usePopupMenu } from '@/composables/popup-menu'
import ScriptStatus from './ScriptStatus.vue'

// The name of the open script as a button. The menu below switches to another script or leads to the start page.
defineProps<{
    current: string
    scripts: ScriptSummary[]
}>()

const links = usePlaygroundLinks()
const { open, root, toggle, close, onKeydown, onFocusOut } = usePopupMenu()
</script>

<template>
    <div ref="root" class="script-switcher" @keydown="onKeydown" @focusout="onFocusOut">
        <button type="button" class="script-switcher-button" aria-haspopup="menu" :aria-expanded="open" title="Switch script" @click="toggle">
            <span class="script-switcher-name">{{ current }}</span>
            <i class="bi bi-chevron-down" aria-hidden="true"></i>
        </button>
        <ul v-if="open" class="popup-menu script-switcher-menu" role="menu" aria-label="Scripts">
            <li v-for="script in scripts" :key="script.name" role="none">
                <router-link :to="links.script(script.name)" role="menuitem" :title="script.name" :aria-current="script.name === current ? 'true' : undefined" @click="close()">
                    <span class="script-switcher-name">{{ script.name }}</span>
                    <span v-if="script.changed" class="script-changed">changed</span>
                    <script-status :status="script.status" />
                </router-link>
            </li>
            <li role="none" class="popup-menu-separator">
                <router-link :to="links.start()" role="menuitem" @click="close()">
                    <i class="bi bi-plus-lg" aria-hidden="true"></i> New script or template...
                </router-link>
            </li>
        </ul>
    </div>
</template>
