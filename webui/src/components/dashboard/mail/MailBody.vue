<script setup lang="ts">
import { useDashboard } from '@/composables/dashboard'
import { saveToStorage } from '@/composables/local-storage'
import { useTheme } from '@/composables/theme'
import { computed, onMounted, ref, useTemplateRef, watch } from 'vue'

const props = defineProps({
    messageId: { type: String, required: true },
    body: { type: String, required: true },
    contentType: { type: String, required: true },
  }
)

const { dashboard } = useDashboard()
const { theme } = useTheme()
// The mail's own switch, it holds while the dashboard theme changes. Without it (undefined) the mail
// follows the dashboard. Only a stored `light` counts on load.
const mailTheme = ref<'light' | 'dark' | undefined>(localStorage.getItem('mail-body-theme') === 'light' ? 'light' : undefined)
const isDark = computed(() => (mailTheme.value ?? theme.value) === 'dark')

function parseHtmlBody(body: string) {
    body = body.replace(/cid:(?<name>[^"]*)/g, function(_: string, name: string){
      return dashboard.value.getAttachmentUrl(props.messageId, name)
    })
    body = `<style>:host{ all: initial; }</style>${body}`

    return body
}

const bodyElement = useTemplateRef<HTMLElement>('body')

onMounted(setBody)
// the panel shows another mail without a new component, and the body element comes and goes with the content type
watch([isDark, bodyElement, () => props.body, () => props.messageId], setBody, { flush: 'post' })

function setBody() {
  const element = bodyElement.value
  if (!element) {
    return
  }
  const shadowRoot = element.shadowRoot ?? element.attachShadow({mode: 'open'})
  shadowRoot.innerHTML = parseHtmlBody(props.body)

  for (const sheet of shadowRoot.styleSheets) {
    for (const rule of sheet.cssRules) {
      const r = rule as CSSMediaRule
      if (r.media?.mediaText === '(prefers-color-scheme: dark)') {
        r.media.mediaText = isDark.value ? '' : '(original-prefers-color-scheme)'
      }
      if (r.media?.mediaText === '(prefers-color-scheme: light)') {
        r.media.mediaText = isDark.value ? '(original-prefers-color-scheme)' : ''
      }
    }
  }
}

function switchTheme() {
  mailTheme.value = isDark.value ? 'light' : 'dark'
  saveToStorage('mail-body-theme', mailTheme.value)
}
</script>

<template>
  <section class="mail-body" id="mail-body" aria-label="Mail Body" :data-theme="isDark ? 'dark' : 'light'">
    <div class="float-end tools">
      <span class="bi bi-brightness-high-fill" @click="switchTheme" v-if="isDark"></span>
      <span class="bi bi-moon-fill" @click="switchTheme" v-if="!isDark"></span>
    </div>
    <div class="row">
      <div class="col">
        <div ref="body" v-if="contentType.startsWith('text/html')" style="display: inline-block; width: 100%;" :style="isDark ? 'color: #fff;' : 'color: #000;'"></div>
        <p v-else>{{ body }}</p>
      </div>
    </div>
  </section>
</template>

<style scoped>
  /* the mail is a page of its own with the colors of its theme, so it keeps a surface and no card around it */
  .mail-body {
    padding: 0.8rem;
    border: 1px solid var(--layout-border);
    border-radius: 6px;
    background-color: var(--color-background-soft);
    font-size: 0.9rem;
  }
  .mail-body[data-theme="light"] {
    background-color: white;
  }
  /* Many mails have a fixed width: they scroll in here, beside the tools, and not the panel or view around them.
     Positioned, so that content of the mail with an absolute position stays in here too. */
  .mail-body .col {
    position: relative;
    overflow-x: auto;
  }
  /* a plain text mail as it was written, a long link wraps */
  .mail-body p {
    padding: 0;
    margin: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .tools {
    margin-left: 0.5rem;
  }
  .tools span.bi {
    cursor: pointer;
  }
</style>
