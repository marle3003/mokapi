<script setup lang="ts">
defineProps<{ error: string }>()
</script>

<template>
    <section class="card" aria-labelledby="message-error">
        <div class="card-body">
            <h2 id="message-error" class="card-title text-center">Error</h2>
            <div class="alert alert-danger mb-0" role="alert">{{ error }}</div>
        </div>
    </section>
</template>
