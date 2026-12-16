<script setup lang="ts">
import type { RelatedCard } from '@/composables/related-links'

defineProps<{ cards: RelatedCard[] }>()
</script>

<template>
  <section class="related" aria-labelledby="related-heading">
    <h2 id="related-heading">Related</h2>
    <div class="row row-cols-1 row-cols-md-2 g-4 card-grid">
      <div v-for="card of cards" :key="card.path" class="col">
        <div class="card h-100">
          <div class="card-body">
            <h3 class="card-title">{{ card.title }}</h3>
            <div class="card-text">{{ card.description }}</div>
            <router-link class="stretched-link" :to="{ path: card.path }"><span class="visually-hidden">{{ card.title }}</span></router-link>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.related {
  margin-top: 4rem;
}
.related h2 {
  font-size: 1.75rem;
  font-weight: 700;
  margin-bottom: 1.5rem;
}
.related .card {
  color: var(--color-text);
  border-color: var(--card-border);
  background-color: var(--card-background);
  border-radius: 10px;
}
.related .card:hover {
  border-color: var(--card-border-active);
  cursor: pointer;
}
.related .card-title {
  font-size: 1.1rem;
  font-weight: bold;
}
.related .card-text {
  font-size: 0.9rem;
}
</style>
