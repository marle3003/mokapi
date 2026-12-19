<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useMeta } from '@/composables/meta'
import { compareTools, findCompareTool, formatLastChecked } from '@/composables/compare-tools'
import { featureLabels, featureRows, mokapiFeatures, type FeatureCell } from '@/views/compare/types'
import CodeBlock from '@/components/CodeBlock.vue'
import FaqSection from '@/components/FaqSection.vue'
import Footer from '@/components/Footer.vue'
import '@/assets/compare.css'

const route = useRoute()
// The route guard only lets known tools through
const tool = findCompareTool(String(route.params.tool))!
const otherTools = computed(() => compareTools.filter((t) => t.id !== tool.id))
const supportLabels: Record<FeatureCell['support'], string> = { yes: 'Yes', partial: 'Partial', no: 'No' }
const rows = featureRows.map((row) => ({
  label: featureLabels[row],
  cells: [
    { owner: 'mokapi', ...mokapiFeatures[row] },
    { owner: tool.id, ...tool.features[row] },
  ],
}))

useMeta(tool.meta.title, tool.meta.description, `https://mokapi.io/compare/${tool.id}`)
</script>

<template>
  <main class="compare-page home">

    <section class="py-5 hero-section">
      <div class="container text-center">
        <h1 class="mb-3">Mokapi vs {{ tool.name }}</h1>
        <p class="lead mb-4">{{ tool.lead }}</p>
        <router-link to="/docs/get-started/installation" class="btn btn-primary">Get Started</router-link>
      </div>
    </section>

    <section class="py-4">
      <div class="container">
        <h2 class="mb-3">Short answer</h2>
        <div class="row g-3">
          <div class="col-md-6">
            <div class="choose-box choose-them">
              <span class="choose-label">Choose {{ tool.name }} if</span>
              <p class="mb-0">{{ tool.chooseThem }}</p>
            </div>
          </div>
          <div class="col-md-6">
            <div class="choose-box choose-mokapi">
              <span class="choose-label">Choose Mokapi if</span>
              <p class="mb-0">{{ tool.chooseMokapi }}</p>
            </div>
          </div>
        </div>
      </div>
    </section>

    <section class="py-4">
      <div class="container">
        <h2 class="mb-3">Feature comparison</h2>
        <div class="table-responsive">
          <table class="table dataTable">
            <thead>
              <tr>
                <th>Feature</th>
                <th class="text-mokapi">Mokapi</th>
                <th>{{ tool.name }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.label">
                <td>{{ row.label }}</td>
                <td v-for="cell in row.cells" :key="cell.owner">
                  <strong>{{ supportLabels[cell.support] }}</strong>
                  <span v-if="cell.note" class="text-muted">, {{ cell.note }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <section class="py-4">
      <div class="container">
        <h2 class="mb-3">Migrating from {{ tool.name }}</h2>
        <h3 class="snippet-title">{{ tool.migration.theirs.title }}</h3>
        <CodeBlock :code="tool.migration.theirs.code" :language="tool.migration.theirs.language" />
        <template v-for="snippet in tool.migration.mokapi" :key="snippet.title">
          <h3 class="snippet-title">{{ snippet.title }}</h3>
          <CodeBlock :code="snippet.code" :language="snippet.language" />
        </template>
      </div>
    </section>

    <FaqSection :items="tool.faq" />

    <section class="py-4">
      <div class="container">
        <h2 class="mb-3">More comparisons</h2>
        <ul>
          <li v-for="other in otherTools" :key="other.id">
            <router-link :to="`/compare/${other.id}`">Mokapi vs {{ other.name }}</router-link>
          </li>
          <li><router-link to="/compare">All comparisons</router-link></li>
          <li v-for="doc in tool.docs" :key="doc.path">
            <router-link :to="doc.path">{{ doc.title }}</router-link>
          </li>
        </ul>
        <p class="text-muted last-checked">Last checked: {{ formatLastChecked(tool.lastChecked) }}</p>
      </div>
    </section>

  </main>
  <Footer />
</template>

<style scoped>
.snippet-title {
  font-size: 1rem;
  margin-top: 1rem;
}
</style>
