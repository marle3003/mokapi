<script setup lang="ts">
import type { DraftStatus } from '@/composables/playground-drafts'

defineProps<{
    scripts: { name: string, status: DraftStatus }[]
    selected?: string
}>()
defineEmits<{ select: [name: string] }>()

const icons: Record<DraftStatus, string> = {
    running: 'bi-circle-fill text-success',
    error: 'bi-x-circle-fill text-danger',
    stopped: 'bi-circle text-body-secondary',
}
</script>

<template>
    <ul class="list-group" aria-label="Scripts">
        <li v-for="script in scripts" :key="script.name" class="list-group-item p-0">
            <button type="button" class="btn btn-link text-start text-decoration-none w-100 d-flex align-items-center gap-2"
                :class="{ 'fw-bold': script.name === selected }" :aria-current="script.name === selected ? 'true' : undefined"
                @click="$emit('select', script.name)">
                <span class="bi" :class="icons[script.status]" role="img" :aria-label="script.status" style="font-size: 0.7rem;"></span>
                <span class="text-truncate">{{ script.name }}</span>
            </button>
        </li>
    </ul>
</template>
