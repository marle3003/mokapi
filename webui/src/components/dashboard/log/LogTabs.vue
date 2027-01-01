<script setup lang="ts" generic="T extends string">
// The sub tabs of a detail panel. The selected tab belongs to the panel, not to the address: the
// next row opens on the same tab. The panel puts the content of the tab below, in a `tabpanel`.
// `counts` is the number of errors that a tab shows next to its name
defineProps<{ tabs: readonly T[], counts?: Partial<Record<T, string>> }>()
const active = defineModel<T>({ required: true })
</script>

<template>
    <div class="nav card-tabs" role="tablist">
        <button v-for="tab in tabs" :key="tab" type="button" role="tab" :class="{ active: active === tab }"
            :aria-selected="active === tab" @click="active = tab">
            {{ tab }}
            <span v-if="counts?.[tab]" class="tab-count">{{ counts[tab] }}</span>
        </button>
    </div>
</template>
