<script setup lang="ts">
import { toggleTag, type TagGrouping, type TagInfo } from '@/composables/tag-group'
import TagGroupSwitch from '@/components/dashboard/TagGroupSwitch.vue'

const props = defineProps<{
    tags: TagInfo[],
    noun: 'paths' | 'topics' | 'channels',
}>()

defineSlots<{
    // the text filter of the table, in the same row. Without tags the row holds only this.
    filter?: () => unknown
}>()

const selected = defineModel<string[]>('selected', { required: true })
const grouping = defineModel<TagGrouping>('grouping', { required: true })

function toggle(name: string) {
    selected.value = toggleTag(selected.value, name, props.tags.map(t => t.name))
}
</script>

<template>
    <div v-if="tags.length > 0 || $slots.filter" class="d-flex flex-wrap align-items-center gap-3 mt-2 mb-2">
        <slot name="filter" />

        <fieldset v-if="tags.length > 1" aria-describedby="tag-help">

            <legend class="visually-hidden">
                Filter {{ noun }} by tags
            </legend>

            <p id="tag-help" class="visually-hidden">
                Select one or more tags to filter the {{ noun }}. Selecting "All" enables all tags.
            </p>

            <div class="form-check form-check-inline mb-0">
                <input class="form-check-input tag-checkbox" type="checkbox" id="all" value="all"
                    @change="toggle('__all')" :checked="selected.includes('__all')" aria-controls="tag-list">
                <label class="form-check-label" for="all">All</label>
            </div>

            <div id="tag-list" style="display: inline-block">
                <div class="form-check form-check-inline mb-0" v-for="tag in tags" :key="tag.name" :title="tag.description">
                    <input class="form-check-input tag-checkbox" type="checkbox" :id="tag.name" :value="tag.name"
                        @change="toggle(tag.name)" :checked="selected.includes(tag.name) || selected.includes('__all')"
                        :aria-describedby="tag.description ? `desc-${tag.name}` : undefined">
                    <label class="form-check-label" :for="tag.name">{{ tag.name }}</label>

                    <span v-if="tag.description" :id="`desc-${tag.name}`" class="visually-hidden">
                        {{ tag.description }}
                    </span>
                </div>
            </div>

        </fieldset>
        <tag-group-switch v-if="tags.length > 0" v-model="grouping" class="ms-auto flex-shrink-0" />
    </div>
</template>

<style scoped>
/* the labels are as small as the text filter beside them, the boxes no higher than the text */
fieldset {
    font-size: .8125rem;
}
fieldset .form-check {
    min-height: 0;
}
fieldset .form-check-input {
    width: 1em;
    height: 1em;
    margin-top: .25em;
}
</style>
