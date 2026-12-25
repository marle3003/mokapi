<script setup lang="ts">
import { onMounted, onUnmounted, ref, useTemplateRef } from 'vue'
import type { EntryKind } from '@/composables/entry-list'
import type { TagGrouping, TagInfo } from '@/composables/tag-group'
import TagCheckboxes from '@/components/dashboard/TagCheckboxes.vue'
import TagGroupSwitch from '@/components/dashboard/TagGroupSwitch.vue'

defineProps<{
    tags: TagInfo[],
    noun: EntryKind,
    // the tag filter is a button that opens the boxes, and the selected tags are a chip below the row
    // (the list of a service, which has little room). Otherwise the boxes are in the row.
    menu?: boolean,
}>()

defineSlots<{
    // the text filter of the table, in the same row. Without tags the row holds only this.
    filter?: () => unknown
}>()

const selected = defineModel<string[]>('selected', { required: true })
const grouping = defineModel<TagGrouping>('grouping', { required: true })

const open = ref(false)
const button = useTemplateRef('button')
const menuBox = useTemplateRef('menu-box')

function closeMenu() {
    open.value = false
    button.value?.focus()
}

// a menu that stays open over the list would cover it until the button is pressed again
function closeOnOutsidePress(event: Event) {
    if (open.value && !menuBox.value?.contains(event.target as Node)) {
        open.value = false
    }
}
onMounted(() => document.addEventListener('pointerdown', closeOnOutsidePress))
onUnmounted(() => document.removeEventListener('pointerdown', closeOnOutsidePress))

function selectedNames(): string {
    return selected.value.length > 0 ? selected.value.join(', ') : 'none'
}
</script>

<template>
    <div v-if="menu && (tags.length > 0 || $slots.filter)" class="tag-toolbar">
        <div class="tag-toolbar-row">
            <slot name="filter" />

            <div v-if="tags.length > 1" ref="menu-box" class="tag-menu" @keydown.esc.stop="open && closeMenu()">
                <button ref="button" type="button" class="btn btn-outline-secondary btn-compact" :aria-expanded="open"
                    aria-controls="tag-menu-box" @click="open = !open">
                    Tags <i class="bi bi-chevron-down" aria-hidden="true"></i>
                </button>
                <div v-if="open" id="tag-menu-box" class="tag-menu-box">
                    <tag-checkboxes v-model:selected="selected" :tags="tags" :noun="noun" />
                </div>
            </div>

            <tag-group-switch v-if="tags.length > 0" v-model="grouping" class="flex-shrink-0" />
        </div>

        <div v-if="!selected.includes('__all')" class="tag-chip filter-chip">
            <span class="tag-chip-label">Tags: {{ selectedNames() }}</span>
            <button type="button" class="filter-chip-remove" aria-label="Remove the tag filter" @click="selected = ['__all']">
                <i class="bi bi-x" aria-hidden="true"></i>
            </button>
        </div>
    </div>

    <div v-else-if="!menu && (tags.length > 0 || $slots.filter)" class="d-flex flex-wrap align-items-center gap-3 mt-2 mb-2">
        <slot name="filter" />

        <tag-checkboxes v-if="tags.length > 1" v-model:selected="selected" :tags="tags" :noun="noun" />
        <tag-group-switch v-if="tags.length > 0" v-model="grouping" class="ms-auto flex-shrink-0" />
    </div>
</template>

<style scoped>
.tag-toolbar-row {
    display: flex;
    align-items: center;
    gap: .5rem;
}
/* the text filter takes what the buttons leave */
.tag-toolbar-row > :deep(input) {
    flex: 1 1 0;
    min-width: 0;
    width: auto;
}
.tag-menu {
    position: relative;
    flex-shrink: 0;
}
.tag-menu-box {
    position: absolute;
    right: 0;
    top: 100%;
    z-index: 30;
    margin-top: 2px;
    padding: .5rem .875rem;
    border: 1px solid var(--layout-border);
    border-radius: 6px;
    background-color: var(--layout-popover-background);
    box-shadow: var(--layout-popover-shadow);
    color: var(--layout-text);
}
/* one box per line */
.tag-menu-box :deep(.form-check),
.tag-menu-box :deep(#tag-list) {
    display: block;
}
.tag-chip {
    margin-top: .5rem;
}
.tag-chip-label {
    padding: .15rem .2rem .15rem .6rem;
}
</style>
