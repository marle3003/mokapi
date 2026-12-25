<script setup lang="ts">
import { toggleTag, type TagInfo } from '@/composables/tag-group'

// The tag filter of a list: one box per tag and "All", see `TagToolbar`.
const props = defineProps<{
    tags: TagInfo[],
    noun: string,
}>()

const selected = defineModel<string[]>('selected', { required: true })

function toggle(name: string) {
    selected.value = toggleTag(selected.value, name, props.tags.map(t => t.name))
}
</script>

<template>
    <fieldset aria-describedby="tag-help">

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
