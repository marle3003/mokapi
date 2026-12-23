<script setup lang="ts">
import type { DiffRow } from '@/composables/line-diff'

// The response before and after a handler or the override as a unified diff. `rows` come from responseDiffs.
defineProps<{ rows: DiffRow[] }>()

const marks = { same: ' ', added: '+', removed: '-' }
</script>

<template>
    <pre class="diff" aria-label="Response changes"><code><template v-for="(row, index) in rows" :key="index"><span v-if="row.kind === 'skipped'" class="line skipped">⋯ {{ row.count }} unchanged lines
</span><span v-else class="line" :class="row.kind"><span class="sign" aria-hidden="true">{{ marks[row.kind] }}</span>{{ row.text }}
</span></template></code></pre>
</template>

<style scoped>
.diff {
    margin: 0.25rem 0 0;
    padding: 0.25rem 0;
    border: 1px solid var(--color-border);
    border-radius: 0.25rem;
    font-size: 0.85rem;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-height: 40rem;
    overflow: auto;
}
.line {
    display: block;
    padding: 0 0.5rem 0 0;
}
.sign {
    display: inline-block;
    width: 1.5rem;
    text-align: center;
    user-select: none;
}
.added {
    background-color: rgba(25, 135, 84, 0.2);
}
.removed {
    background-color: rgba(220, 53, 69, 0.2);
}
.skipped {
    padding-left: 1.5rem;
    opacity: 0.6;
}
</style>
