<script setup lang="ts">
import { useDashboard } from '@/composables/dashboard';
import { usePrettyBytes } from '@/composables/usePrettyBytes';
import type { PropType } from 'vue';

defineProps({
    messageId: { type: String, required: true },
    attachments: { type: Object as PropType<Attachment[]>, required: true },
  }
)

const { format } = usePrettyBytes()
const { dashboard } = useDashboard()
</script>

<template>
  <section class="mail-attachments" aria-labelledby="attachments-title">
    <h2 id="attachments-title" class="visually-hidden">Attachments</h2>

    <ul class="list-unstyled attachments">
      <li class="attachment" v-for="attach of attachments" :key="attach.name">
        <a :href="dashboard.getAttachmentUrl(messageId, attach.name)"
          download
          :aria-label="`${attach.name}, ${format(attach.size)}, disposition: ${attach.disposition}`"
          >
          <span class="bi bi-paperclip fs-4" aria-hidden="true"></span>
          <div>
            <p class="fw-semibold" aria-label="Name">{{ attach.name }}</p>
            <p class="small" aria-label="Disposition">{{ attach.disposition }}</p>
            <p class="small" aria-label="Size">{{ format(attach.size) }}</p>
          </div>
        </a>
      </li>
    </ul>

  </section>
</template>

<style scoped>
/* a file to download: a bordered link, not a card */
.attachments {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
  margin: 0;
}
.attachment {
  min-width: 200px;
}
.attachment a {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.4rem 0.6rem;
  border: 1px solid var(--layout-border);
  border-radius: 6px;
  color: var(--layout-text);
  text-decoration: none;
}
.attachment a:hover {
  background-color: var(--layout-hover-background);
}
.attachment a:focus-visible {
  outline: 2px solid var(--layout-accent);
}
.attachment p {
  margin: 0;
  font-size: 0.9rem;
}
.attachment .small {
  font-size: 0.8rem;
  color: var(--layout-text-muted);
}
</style>
