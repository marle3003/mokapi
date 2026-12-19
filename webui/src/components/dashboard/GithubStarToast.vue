<script setup lang="ts">
import { useGithubStarHint } from '@/composables/github-star-hint'

const { visible, dismiss } = useGithubStarHint()
</script>

<template>
    <!-- The live region exists before the toast appears, so screen readers announce it. -->
    <div class="github-star-region" role="status" aria-live="polite">
        <div v-if="visible" class="github-star-toast">
            <p class="github-star-title mb-1">
                <span class="bi bi-github me-2" aria-hidden="true"></span>Enjoying Mokapi?
            </p>
            <p class="mb-2">Give me a star on GitHub to let me know!</p>
            <div class="d-flex justify-content-end gap-2">
                <a href="https://github.com/marle3003/mokapi" target="_blank" rel="noopener" class="btn btn-primary btn-sm" @click="dismiss">Star on GitHub</a>
                <button type="button" class="btn btn-outline-secondary btn-sm" @click="dismiss">Dismiss</button>
            </div>
        </div>
    </div>
</template>

<style scoped>
/* Below the header (z-index 99) and the Bootstrap modals, above the dashboard content */
.github-star-region {
    position: fixed;
    right: 1rem;
    bottom: 1rem;
    z-index: 90;
    max-width: calc(100vw - 2rem);
}
.github-star-toast {
    width: 24rem;
    max-width: 100%;
    padding: 0.75rem 1rem;
    font-size: 0.875rem;
    border: 1px solid var(--bs-border-color);
    border-radius: 0.5rem;
    background-color: var(--color-background-soft);
    color: var(--color-text);
    box-shadow: 0 0.5rem 1rem rgba(0, 0, 0, 0.3);
}
.github-star-title {
    font-weight: 600;
}
</style>
