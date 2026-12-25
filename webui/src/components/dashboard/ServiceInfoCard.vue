<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue';
import { useMarkdown } from '@/composables/markdown';
import { useToolbarItems } from '@/composables/toolbar-items';
import { useRoute } from '@/router';
import { Dropdown } from 'bootstrap';

const props = defineProps<{
    service: Service,
    type?: string
}>()

const route = useRoute()

const description = computed(() => useMarkdown(props.service.description, true).content)
const toolbar = useToolbarItems()
const exportButton = useTemplateRef('export-button')
const highlightItem = ref<string | null>(null)

watch(() => [route.query.demo, exportButton.value], async ([kind]) => {
    if (kind !== 'bruno' || !exportButton.value) {
        return
    }
    await nextTick()
    Dropdown.getOrCreateInstance(exportButton.value).show()
    highlightItem.value = 'Bruno collection'
}, { immediate: true })
</script>

<template>
    <section class="service-header" data-testid="service-info" aria-label="Info">
        <div class="service-header-row">
            <span class="badge bg-secondary api" title="Type of API" aria-label="Type of API" data-testid="service-type">{{ type ? type : service.type }}</span>
            <p class="service-name" aria-label="Name" data-testid="service-name">{{ service.name }}</p>
            <p v-if="service.version" class="service-meta" aria-label="Version" data-testid="service-version">{{ service.version }}</p>
            <ul v-if="service.contact" class="service-meta contact" aria-label="Contact" data-testid="service-contact">
                <li v-if="service.contact.name || service.contact.url">
                    <a v-if="service.contact.url" :href="service.contact.url">
                        <span v-if="service.contact.name">{{ service.contact.name }}</span>
                        <i v-else class="bi bi-link"></i>
                    </a>
                    <span v-else>{{ service.contact.name }}</span>
                </li>
                <li v-if="service.contact.email">
                    <a :href="'mailto:'+service.contact.email" :title="service.contact.email" data-testid="service-mail">
                        <span class="bi bi-envelope"></span>
                    </a>
                </li>
            </ul>
            <div class="dropdown ms-auto" v-if="toolbar.items.length > 0">
                <button
                    type="button"
                    class="btn btn-outline-secondary btn-compact dropdown-toggle"
                    data-bs-toggle="dropdown"
                    aria-expanded="false"
                    ref="export-button"
                >
                    <i class="bi bi-box-arrow-up me-1" aria-hidden="true"></i>Export
                </button>
                <ul class="dropdown-menu dropdown-menu-end export-menu">
                    <li v-for="item in toolbar.items" :key="item.id">
                        <button class="dropdown-item" @click.prevent="highlightItem = null; item.onClick()" :class="{ 'menu-highlight': highlightItem == item.label}">
                            <i v-if="item.icon" :class="['bi', item.icon, 'me-2']" aria-hidden="true"></i>{{ item.label }}
                        </button>
                    </li>
                </ul>
            </div>
        </div>
        <div v-if="description" class="service-description" aria-label="Description" v-html="description"></div>
    </section>
</template>

<style scoped>
.service-header {
    margin-bottom: 1rem;
}
/* wraps when the view is narrow, Export stays at the end of the last line */
.service-header-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: .25rem .75rem;
}
.service-header p, .service-header ul {
    margin: 0;
}
.service-name {
    font-size: 1.4rem;
    font-weight: 600;
    line-height: 1.3;
    min-width: 0;
    overflow-wrap: anywhere;
}
.service-header .badge {
    font-size: .8rem;
}
.service-meta {
    color: var(--layout-text-subtle);
    font-size: .8125rem;
}
ul.contact {
    list-style: none;
    padding: 0;
    display: flex;
    gap: .5rem;
}
ul.contact li span.bi {
    vertical-align: middle;
}
.service-description {
    margin-top: .25rem;
    max-width: 80ch;
    color: var(--layout-text-muted);
    font-size: .9rem;
}
.service-description :deep(p:last-child) {
    margin-bottom: 0;
}
/* same look as the "Add filter" menu (.filter-menu in dashboard.css) */
.export-menu {
    --bs-dropdown-font-size: .8125rem;
    --bs-dropdown-min-width: 12rem;
    --bs-dropdown-padding-y: .25rem;
    --bs-dropdown-border-color: var(--layout-border);
    --bs-dropdown-border-radius: 6px;
    --bs-dropdown-bg: var(--layout-popover-background);
    --bs-dropdown-box-shadow: var(--layout-popover-shadow);
    --bs-dropdown-color: var(--layout-text);
    --bs-dropdown-link-color: var(--layout-text);
    --bs-dropdown-link-hover-color: var(--layout-text);
    --bs-dropdown-link-hover-bg: var(--layout-hover-background);
    --bs-dropdown-link-active-color: var(--layout-text);
    --bs-dropdown-link-active-bg: var(--layout-hover-background);
    --bs-dropdown-item-padding-y: .3rem;
    --bs-dropdown-item-padding-x: .75rem;
}
.export-menu .dropdown-item:focus-visible {
    outline: 2px solid var(--layout-accent);
    outline-offset: -2px;
}
.menu-highlight {
  background: var(--bs-primary-bg-subtle);
  animation: menu-pulse 1.6s ease-in-out 3;
}
@keyframes menu-pulse {
  30% { background: var(--bs-primary-border-subtle); }
}
@media (prefers-reduced-motion: reduce) {
  .menu-highlight { animation: none; }
}
</style>