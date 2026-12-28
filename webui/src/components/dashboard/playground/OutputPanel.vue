<script setup lang="ts">
import { getRouteName } from '@/composables/dashboard'
import type { PlaygroundLine } from '@/composables/playground-api'
import { formatLineTime, type EventLink } from '@/composables/playground-output'

const props = defineProps<{
    lines: PlaygroundLine[]
    eventOf: (id: string) => EventLink | undefined
}>()
defineEmits<{ clear: [] }>()

function eventLocation(line: PlaygroundLine) {
    const link = line.eventId ? props.eventOf(line.eventId) : undefined
    return link?.state === 'found' ? { name: getRouteName(link.view.route).value, params: link.view.params } : undefined
}

const isEventGone = (line: PlaygroundLine) => !!line.eventId && props.eventOf(line.eventId)?.state === 'gone'

const levelClass: Record<string, string> = { error: 'is-error', warn: 'is-warn' }
</script>

<template>
    <section class="playground-output" aria-label="Output">
        <div class="playground-output-header">
            <h3>Output</h3>
            <button type="button" class="btn btn-outline-secondary btn-compact" @click="$emit('clear')">Clear</button>
        </div>
        <ol class="list-unstyled font-monospace small mb-0 output-lines">
            <li v-for="(line, index) in lines" :key="index" class="d-flex gap-2" :class="levelClass[line.level]" data-testid="output-line">
                <span class="text-body-secondary">{{ formatLineTime(line.time) }}</span>
                <span>{{ line.level }}</span>
                <span class="flex-grow-1 text-break">{{ line.message }}</span>
                <router-link v-if="eventLocation(line)" class="text-nowrap" :to="eventLocation(line)!">View event</router-link>
                <span v-else-if="isEventGone(line)" class="text-body-secondary text-nowrap">Event not found</span>
            </li>
        </ol>
    </section>
</template>
