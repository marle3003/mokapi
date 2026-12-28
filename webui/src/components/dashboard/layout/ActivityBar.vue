<script setup lang="ts">
import { computed, type PropType } from 'vue'
import { useRoute } from 'vue-router'
import { getRouteName } from '@/composables/dashboard'
import { useSectionVisibility } from '@/composables/dashboard-sections'
import { useDashboardLayout } from '@/composables/dashboard-layout'
import { useNarrowWindow } from '@/composables/narrow-window'
import { isSystemRoute } from '@/composables/system-sides'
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

// The Playground has two routes, the start page and a script. router-link only knows the route it points to.
const isPlaygroundShown = computed(() => [getRouteName('playground').value, getRouteName('playgroundScript').value].includes(route.name as string))

// The System view has three routes: the overview, the startup values and a store.
const isSystemShown = computed(() => isSystemRoute(route.name))

const links = computed(() => [
    { label: 'Timeline', icon: 'bi-list-nested', isVisible: true, to: { name: getRouteName('timeline').value } },
    { label: 'Jobs', icon: 'bi-clock-history', isVisible: true, to: { name: getRouteName('jobs').value } },
    { label: 'Configs', icon: 'bi-file-earmark-code', isVisible: true, to: { name: getRouteName('configs').value } },
    { label: 'Faker', icon: 'bi-magic', isVisible: sections.value.faker, to: { name: getRouteName('faker').value } },
    { label: 'Playground', icon: 'bi-terminal', isVisible: sections.value.playground, to: { name: getRouteName('playground').value }, isCurrent: isPlaygroundShown.value },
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
            <router-link v-if="link.isVisible" class="activity-bar-item" :class="{ active: link.isCurrent }" :to="link.to"
                :aria-label="link.label" :title="link.label" :aria-current="link.isCurrent ? 'page' : undefined">
                <i class="bi" :class="link.icon" aria-hidden="true"></i>
            </router-link>
        </template>
        <router-link class="activity-bar-item activity-bar-bottom" :class="{ active: isSystemShown }"
            :to="{ name: getRouteName('system').value }" aria-label="System" title="System"
            :aria-current="isSystemShown ? 'page' : undefined">
            <i class="bi bi-cpu" aria-hidden="true"></i>
        </router-link>
    </nav>
</template>
