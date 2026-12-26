<script setup lang="ts">
import { computed, type PropType } from 'vue'
import { useRoute } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { useSectionVisibility } from '@/composables/dashboard-sections'
import { useDashboardLayout } from '@/composables/dashboard-layout'
import { useNarrowWindow } from '@/composables/narrow-window'
import { useTabs } from '@/composables/use-tabs'
import type { AppInfo } from '@/types/dashboard'

const props = defineProps({
    appInfo: { type: Object as PropType<AppInfo>, required: true },
})

const sections = useSectionVisibility(() => props.appInfo)
const { isSidebarOpen, toggleSidebar } = useDashboardLayout()
const isNarrow = useNarrowWindow()
const { openSearch } = useTabs()

// The search is a tab like the other sections, the icon marks it while it is shown.
const route = useRoute()
const isSearchShown = computed(() => route.name === getRouteName('search').value)

const links = computed(() => [
    { label: 'Timeline', icon: 'bi-list-nested', isVisible: true, to: { name: getRouteName('timeline').value } },
    { label: 'Jobs', icon: 'bi-clock-history', isVisible: true, to: { name: getRouteName('jobs').value } },
    { label: 'Configs', icon: 'bi-file-earmark-code', isVisible: true, to: { name: getRouteName('configs').value } },
    { label: 'Faker', icon: 'bi-magic', isVisible: sections.value.faker, to: { name: getRouteName('faker').value } },
    { label: 'Playground', icon: 'bi-terminal', isVisible: sections.value.playground, to: { name: getRouteName('playground').value } },
])
</script>

<template>
    <nav class="activity-bar" aria-label="Activity bar">
        <button type="button" class="activity-bar-item" :class="{ active: isSidebarOpen(isNarrow) }"
            aria-label="Services" title="Services" :aria-pressed="isSidebarOpen(isNarrow)"
            @click="toggleSidebar(isNarrow)">
            <i class="bi bi-layout-sidebar" aria-hidden="true"></i>
        </button>
        <button v-if="sections.search" type="button" class="activity-bar-item" :class="{ active: isSearchShown }"
            aria-label="Search" title="Search" :aria-current="isSearchShown ? 'page' : undefined"
            @click="openSearch">
            <i class="bi bi-search" aria-hidden="true"></i>
        </button>
        <template v-for="link in links" :key="link.label">
            <router-link v-if="link.isVisible" class="activity-bar-item" :to="link.to"
                :aria-label="link.label" :title="link.label">
                <i class="bi" :class="link.icon" aria-hidden="true"></i>
            </router-link>
        </template>
    </nav>
</template>
