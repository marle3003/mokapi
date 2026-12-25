<script setup lang="ts">
import { computed, useId } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { useMarkdown } from '@/composables/markdown'
import PinButton from './layout/PinButton.vue'
import TypeBadge from './TypeBadge.vue'

// The header of every view below a service (topic, group, client, message, request, ...): what it is, its
// name, the protocol badge at the end, the facts in a row that wraps, the description below. It lies on the
// background like the header of a service. The facts are `DetailFact`s in the default slot, or the markup
// that a detail panel shares with its full view (rows of `.col` with `p.label`), see "Detail views" in
// dashboard.css. A view without a name of its own (the head of a request) leaves `kind` out.
const props = defineProps<{
    // what the name names: "Topic", "Group Name"
    kind?: string
    // the name, without it the slot `name` holds it
    name?: string
    // the badge with the protocol: "Kafka"
    type?: string
    // the star beside the badge that pins the view, for a topic or channel (the list has no star)
    pin?: { to: RouteLocationRaw, label: string }
    // the name of the region, "Info" if the view says nothing
    label?: string
    // what the specification says about it (AsyncAPI title, summary and description)
    title?: string
    summary?: string
    description?: string
}>()

defineSlots<{
    // the name with markup, e.g. a topic template with its parameters
    name?: () => unknown
    default?: () => unknown
}>()

const kindId = useId()
// A long name breaks after a slash or a dot before it breaks inside a word.
const nameParts = computed(() => props.name?.split(/(?<=[/.])/) ?? [])
const descriptionHtml = computed(() => useMarkdown(props.description).content)
</script>

<template>
    <section class="detail-header" :aria-label="label ?? 'Info'">
        <div v-if="kind" class="row">
            <div class="col header">
                <p :id="kindId" class="label">{{ kind }}</p>
                <h1 class="detail-name" :aria-labelledby="kindId"><slot name="name"><template v-for="(part, i) in nameParts" :key="i">{{ part }}<wbr></template></slot></h1>
            </div>
            <div v-if="type" class="col text-end">
                <pin-button v-if="pin" :to="pin.to" :label="pin.label" />
                <type-badge :type="type" />
            </div>
        </div>
        <div v-if="$slots.default" class="row">
            <slot />
        </div>
        <div v-if="title || summary || description" class="detail-description">
            <p v-if="title" class="detail-title" aria-label="Title">{{ title }}</p>
            <p v-if="summary" aria-label="Summary">{{ summary }}</p>
            <div v-if="description" aria-label="Description" v-html="descriptionHtml"></div>
        </div>
    </section>
</template>
