<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { emptyOutputOf, waitsForRequest } from '@/composables/playground-entries'
import type { DraftStatus, PlaygroundScriptError } from '@/composables/playground-drafts'
import type { ShownEntry } from '@/composables/playground-output'
import { useKeptScroll, type ReadingPlace } from '@/composables/use-kept-scroll'
import StateMessage from '../StateMessage.vue'
import OutputEntry from './OutputEntry.vue'

// What the script did, one entry per load, request, message and job run with the newest on top. The list is not a live region,
// a screen reader would read every new entry while the user is somewhere else.
const props = defineProps<{
    entries: ShownEntry[]
    // error lines and failed loads of all entries
    errors: number
    // whether Mokapi can run scripts: the option is off, or this is the recorded demo
    mode: 'ready' | 'off' | 'demo'
    status: DraftStatus
    // the load error of the script as it runs now
    error?: PlaygroundScriptError
}>()
defineEmits<{ clear: [], toggle: [key: string] }>()

// where the user reads, kept for the next time the output is shown (another script, another dashboard tab)
const place = defineModel<ReadingPlace>('place', { default: () => ({ top: 0 }) })
const scroller = useTemplateRef<HTMLElement>('scroller')
const { onScroll } = useKeptScroll(scroller, place)

const empty = computed(() => emptyOutputOf(props.mode, props.status))
const waiting = computed(() => waitsForRequest(props.status, props.entries[0]?.kind))
const newestFailed = computed(() => props.entries.find(e => e.kind === 'failed')?.key)
</script>

<template>
    <section class="playground-output" aria-label="Output">
        <div class="playground-output-header">
            <h3>Output</h3>
            <span v-if="errors" class="playground-output-errors">{{ errors }} {{ errors === 1 ? 'error' : 'errors' }}</span>
            <button v-if="entries.length" type="button" class="btn btn-outline-secondary btn-compact playground-output-clear" @click="$emit('clear')">Clear</button>
        </div>
        <!-- focusable, so the keyboard can scroll an output that has no link or button to stop at -->
        <div ref="scroller" class="output-scroll" role="group" aria-label="Output entries" tabindex="0" @scroll.passive="onScroll">
            <p v-if="waiting" class="output-hint">The script is active. Send a request to one of your mocks to see here what the script does with it.</p>
            <ol v-if="entries.length" class="output-entries">
                <output-entry v-for="entry in entries" :key="entry.key" :entry="entry" :load-error="entry.key === newestFailed ? error : undefined"
                    @toggle="key => $emit('toggle', key)" />
            </ol>
            <state-message v-else :title="empty.title">
                <p>{{ empty.text }}</p>
            </state-message>
        </div>
    </section>
</template>
