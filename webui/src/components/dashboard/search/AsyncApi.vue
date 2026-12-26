<script setup lang="ts">
import { usePrettyText } from '@/composables/usePrettyText';
import { computed } from 'vue';
import { resultRoute } from '@/composables/search-result';

// The card of an MQTT or Websocket service, topic or channel. The title of a topic or channel says which it is.
const props = defineProps<{
    item: SearchItem
}>()

const { adaptiveTruncate } = usePrettyText()

const title = computed(() => adaptiveTruncate(props.item.title))
// the types of this card always have a detail page
const route = computed(() => resultRoute(props.item)!)
const entries = computed(() => props.item.params.topics
    ? `Topics ${props.item.params.topics}`
    : props.item.params.channels && `Channels ${props.item.params.channels}`)
</script>

<template>
    <RouterLink :to="route" class="card-body">

        <div class="d-flex justify-content-between">
            <h6 class="mb-1">{{ title }}</h6>
        </div>

        <div class="text-muted small mb-1">
            <span v-if="item.domain"> {{ item.domain }} &middot; </span>
            <span v-if="entries"> {{ entries }} &middot; </span>
            <span>{{ item.type }}</span>
        </div>

        <div v-if="item.description" class="small">{{ item.description }}</div>

        <p class="small mb-0" v-html="item.fragments?.join(' ... ')"></p>

    </RouterLink>
</template>
