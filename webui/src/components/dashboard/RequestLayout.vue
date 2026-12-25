<script setup lang="ts">
import DetailHeader from './DetailHeader.vue'
import DetailSection from './DetailSection.vue'

// The full view of a protocol request: the head, then the parts Request, Event Handlers and Response.
// The protocol fills the slots; a part whose slot is left out (a request type without response, an
// unknown type, a protocol without handlers) is not shown.
</script>

<template>
    <detail-header>
        <slot name="head" />
    </detail-header>
    <detail-section v-if="$slots.request" title="Request">
        <slot name="request" />
    </detail-section>
    <detail-section v-if="$slots.handlers" title="Event Handlers">
        <slot name="handlers" />
    </detail-section>
    <detail-section v-if="$slots.response" title="Response">
        <slot name="response" />
    </detail-section>
</template>
