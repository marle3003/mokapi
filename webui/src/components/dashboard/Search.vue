<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { provideBreadcrumb } from '@/composables/breadcrumb'
import { useCoveredResults } from '@/composables/use-covering-panel'
import { useSearch } from '@/composables/use-search'
import TwoSides from './TwoSides.vue'
import SearchDetail from './search/SearchDetail.vue'
import SearchList from './search/SearchList.vue'

// The search: the results on the left, the selected one on the right in the view that the dashboard has for it (see `useSearch`
// for the state and the address). Both sides are always there, what the search has to say (nothing typed, nothing found, a
// failure) is in the list. Below 760 px one side is shown, the result replaces the list while one is selected.
const search = useSearch()
const selected = computed(() => search.selectedKey.value !== undefined)

// The views on the right (a file, a topic) add their name to the breadcrumb of their page, which the search doesn't show.
provideBreadcrumb()

// closing the result leads back to the scroll position and the row
const frame = useTemplateRef<InstanceType<typeof TwoSides>>('frame')
useCoveredResults(computed(() => frame.value?.$el ?? null), search.selectedKey)
</script>

<template>
    <two-sides ref="frame" split :detail-wanted="selected" :keep-list="selected" list-label="Search">
        <template #list>
            <search-list :search="search" />
        </template>

        <template #detail="{ single }">
            <search-detail :search="search" :single="single" />
        </template>
    </two-sides>
</template>
