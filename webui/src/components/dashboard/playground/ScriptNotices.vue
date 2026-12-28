<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import type { Notice } from '@/composables/playground-notices'
import { sitePath } from '@/composables/site-base'

// What the user needs to know about the script before they go on: above both sides, one line each. The view decides what is shown
// (`noticesOf`), this only draws it and tells what the buttons ask for.
defineProps<{ notices: Notice[] }>()
defineEmits<{
    goToLine: [line: number]
    discard: []
    dismiss: []
}>()

const securityNote = sitePath('/docs/configuration/local-setup#script-playground')

const copied = ref(false)
let copiedTimer: ReturnType<typeof setTimeout> | undefined
function copy(command: string) {
    void navigator.clipboard.writeText(command)
    copied.value = true
    clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => { copied.value = false }, 1500)
}
onBeforeUnmount(() => clearTimeout(copiedTimer))
</script>

<template>
    <div v-if="notices.length > 0" class="script-notices">
        <div v-for="notice in notices" :key="notice.kind" class="script-notice" :class="{ 'is-error': notice.kind === 'failed' || notice.kind === 'rejected' }"
            :role="notice.role">
            <span class="script-notice-text">
                <template v-if="notice.kind === 'failed'">
                    <b class="script-notice-title">{{ notice.title }}</b><br>
                </template>
                {{ notice.text }}
                <code v-if="notice.kind === 'off'">{{ notice.command }}</code>
            </span>
            <button v-if="notice.kind === 'failed' && notice.line" type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('goToLine', notice.line)">Go to line {{ notice.line }}</button>
            <button v-else-if="notice.kind === 'changed'" type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('discard')">Discard changes</button>
            <button v-else-if="notice.kind === 'rejected'" type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('dismiss')">Dismiss</button>
            <template v-else-if="notice.kind === 'off'">
                <button type="button" class="btn btn-outline-secondary btn-compact" @click="copy(notice.command)">
                    <i class="bi bi-copy" aria-hidden="true"></i> {{ copied ? 'Copied' : 'Copy' }}
                </button>
                <a :href="securityNote">Security note</a>
            </template>
        </div>
    </div>
</template>
