<script setup lang="ts">
// The text filter above a table, see `useTableFilter`. Keep it in the toolbar of the table, together
// with the tag filter.
defineProps<{
    // what the table lists, plural: "paths", "topics"
    noun: string
}>()

const text = defineModel<string>({ required: true })
</script>

<template>
    <input v-model="text" type="search" class="table-filter" :aria-label="`Filter ${noun}`" :placeholder="`Filter ${noun}`">
</template>

<style scoped>
.table-filter {
    width: 14rem;
    max-width: 100%;
    height: 30px;
    padding: 0 .625rem;
    border: 1px solid var(--layout-input-border);
    border-radius: 8px;
    background-color: var(--layout-input-background);
    color: var(--layout-text);
    font-size: .8125rem;
}
.table-filter::placeholder {
    color: var(--layout-text-subtle);
}
.table-filter:focus-visible {
    outline: 2px solid var(--layout-accent);
    outline-offset: 0;
}
</style>
