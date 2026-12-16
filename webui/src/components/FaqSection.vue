<script setup lang="ts">
defineProps<{ items: { question: string, answer: string }[] }>()
</script>

<template>
  <section class="py-4">
    <div class="container">
      <h2>Frequently asked questions</h2>
      <div v-for="item in items" :key="item.question" class="faq-item">
        <h3>{{ item.question }}</h3>
        <p>{{ item.answer }}</p>
      </div>
    </div>
  </section>
</template>

<style scoped>
.faq-item h3 {
  font-size: 1.1rem;
}
</style>
