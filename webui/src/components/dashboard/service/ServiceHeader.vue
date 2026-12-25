<script setup lang="ts">
import ExportMenu from '@/components/dashboard/ExportMenu.vue'
import TypeBadge from '@/components/dashboard/TypeBadge.vue'

// The header of a service on the left side: what it is, its name and Export in one row. Version, contact and
// description are in the overview. The name leads back to the overview, if the view has one beside the list.
defineProps<{
    type: string
    name: string
    overviewLink?: boolean
}>()

defineEmits<{ overview: [] }>()
</script>

<template>
    <section class="service-header" data-testid="service-info" aria-label="Service header">
        <type-badge :type="type" data-testid="service-type" />
        <button v-if="overviewLink" type="button" class="service-name" data-testid="service-name" title="Overview of the service" @click="$emit('overview')">{{ name }}</button>
        <p v-else class="service-name" data-testid="service-name">{{ name }}</p>
        <export-menu />
    </section>
</template>

<style scoped>
.service-header {
    display: flex;
    align-items: center;
    gap: .5rem .625rem;
    min-width: 0;
    /* the height of the Export button (.btn-compact), so that a service without Export (Mail, LDAP) has a header and tabs at the same place */
    min-height: calc(1.325rem + 2px);
}
.service-header .badge {
    flex: none;
    font-size: .8rem;
}
.service-name {
    flex: 1 1 0;
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
    background: none;
    color: var(--layout-text);
    font-size: 1rem;
    font-weight: 600;
    line-height: 1.3;
    text-align: left;
    overflow-wrap: anywhere;
}
button.service-name:hover {
    text-decoration: underline;
}
.service-name:focus-visible {
    outline: 2px solid var(--layout-accent);
    outline-offset: 2px;
    border-radius: 4px;
}
</style>
