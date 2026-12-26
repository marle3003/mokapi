<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { listWidth, sideBySideRoom, useSidesRoom } from '@/composables/sides-room'

// The frame of a view with a list on the left and what belongs to it on the right (a service, the Timeline). It measures the room
// and decides which side is shown, the view gives the content in three slots, each gets `single`, whether there is room for one side only:
// - `notice`, above both sides, full width, left out where there is nothing to say
// - `list`, the left side
// - `detail`, the right side, it brings its own element (see `DetailSide`)
//
// `split` is whether the view has two sides at all. A view without them shows its content in the full width of the page.
// Below 760 px only one side is shown: the right one if `detailWanted`, otherwise the list. The list stays mounted while the right
// side is shown if `keepList` says so (the owner of the selection), it is only hidden.
const props = defineProps<{
    split: boolean
    detailWanted: boolean
    keepList?: boolean
    // the accessible name of the list
    listLabel: string
}>()

const emit = defineEmits<{ listClick: [event: MouseEvent] }>()

defineSlots<{
    notice?: (props: { single: boolean }) => unknown
    list?: (props: { single: boolean }) => unknown
    detail?: (props: { single: boolean }) => unknown
}>()

const frame = useTemplateRef<HTMLElement>('frame')
const { room } = useSidesRoom(frame)

const single = computed(() => room.value !== undefined && room.value < sideBySideRoom)
const showDetail = computed(() => props.split && (!single.value || props.detailWanted))
const showList = computed(() => !props.split || !single.value || !props.detailWanted)
</script>

<template>
    <div ref="frame" class="two-sides" :class="{ 'is-split': split, 'is-single': single }"
        :style="{ '--list-width': room === undefined ? undefined : `${listWidth(room)}px` }">
        <!-- the room is measured when the frame is mounted: nothing is mounted twice for the wrong width -->
        <template v-if="room !== undefined">
            <div v-if="$slots.notice" class="sides-notice">
                <slot name="notice" :single="single" />
            </div>

            <div v-if="$slots.list || $slots.detail" class="sides-body">
                <section v-if="showList || keepList" v-show="showList" class="sides-left" :aria-label="listLabel" @click="emit('listClick', $event)">
                    <slot name="list" :single="single" />
                </section>

                <slot v-if="showDetail" name="detail" :single="single" />
            </div>
        </template>
    </div>
</template>
