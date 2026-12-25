<script setup lang="ts">
// What a view says instead of its data: why it is empty, why it failed, what to do next.
// The slot brings the explanation (`<p>`) and the button.
defineProps<{
    title: string
    // `alert` for a failure, `status` for something that changes by itself
    role?: 'alert' | 'status'
}>()
</script>

<template>
    <div class="state-message" :role="role">
        <h3>{{ title }}</h3>
        <slot />
    </div>
</template>

<style scoped>
.state-message {
    padding: 2rem 1rem;
    text-align: center;
    color: var(--layout-text-muted);
}
.state-message h3 {
    margin: 0 0 .4rem;
    font-size: 1rem;
    font-weight: 600;
    color: var(--layout-text);
}
.state-message :deep(p) {
    margin: 0 0 .8rem;
    font-size: .9rem;
    overflow-wrap: anywhere;
}
/* what fills an empty log, e.g. a command to run */
.state-message :deep(pre) {
    display: inline-block;
    max-width: 100%;
    margin: 0;
    padding: .6rem .8rem;
    border-radius: 6px;
    background-color: var(--code-background);
    color: var(--code-color);
    text-align: left;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
}
</style>
