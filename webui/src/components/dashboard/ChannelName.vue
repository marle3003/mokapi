<script setup lang="ts">
import { computed } from 'vue'
import { instanceCount, splitTemplate } from '@/composables/channel'

// The name of a topic or channel in a table. A template ("orders.{region}") shows its parameters in
// color and how many topics or paths exist from it by now. Name and badge are separated by a space
// instead of a margin: a badge that wraps to its own line starts at the edge, like the name.
const props = defineProps<{
    channel: { name: string, parameters?: unknown[], instances?: ChannelInstance[] }
    // what an instance of a template is called: "topic" or "path"
    noun: string
}>()

const instances = computed(() => instanceCount(props.channel))
const instancesLabel = computed(() => {
    if (instances.value === 0) return `no ${props.noun}s yet`
    return instances.value === 1 ? `1 ${props.noun}` : `${instances.value} ${props.noun}s`
})
</script>

<template>
    <template v-if="channel.parameters?.length">
        <span class="visually-hidden">Template </span>
        <span class="channel-name">
            <template v-for="(part, i) in splitTemplate(channel.name)" :key="i">
                <span v-if="part.param" class="param">{{ part.text }}</span>
                <template v-else>{{ part.text }}</template>
            </template>
        </span>
        <span class="visually-hidden">, </span>
        {{ ' ' }}
        <span class="badge" :class="instances ? 'bg-secondary' : 'bg-light text-muted'">{{ instancesLabel }}</span>
    </template>
    <template v-else>{{ channel.name }}</template>
</template>
