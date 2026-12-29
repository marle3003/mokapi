<script setup lang="ts">
import { nextTick, onMounted, onUnmounted, ref, useTemplateRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { activeHeadingId } from '@/composables/doc-toc'
import type { DocHeading } from '@/composables/markdown-headings'

const props = defineProps<{
  headings: DocHeading[]
}>()

// The reader takes over the scrolling with one of these
const READER_INPUT = ['wheel', 'touchmove', 'keydown', 'pointerdown'] as const

const route = useRoute()
const toc = useTemplateRef('toc')
const activeId = ref<string>()

let elements: HTMLElement[] = []
let frame: number | undefined
let lockedId: string | undefined

function updateActive() {
  frame = undefined
  const first = elements[0]
  if (lockedId || !first) {
    return
  }
  // a heading scrolled to by a link stops at its scroll margin below the header; read on every
  // update, because the header grows when the promo banner appears after mounting
  const offset = parseFloat(getComputedStyle(first).scrollMarginTop) + 1
  activeId.value = activeHeadingId(
    elements.map((element) => ({ id: element.id, top: element.getBoundingClientRect().top })),
    offset
  )
}

function scheduleUpdate() {
  frame ??= requestAnimationFrame(updateActive)
}

// The headings are part of the page content (RenderedHtml), so they are new elements after every
// navigation. Hydration keeps them.
function findHeadings() {
  elements = props.headings
    .map((heading) => document.getElementById(heading.id))
    .filter((element): element is HTMLElement => element !== null)
  lockToHash()
  updateActive()
}

// The last sections can't scroll up to the offset, so the heading of the URL hash (a click on an
// entry, a link, back) stays active until the reader scrolls on their own. A website page is
// mounted again for every URL, so the hash is the only state that survives a click.
function lockToHash() {
  const id = decodeURIComponent(route.hash.slice(1))
  lockedId = props.headings.some((heading) => heading.id === id) ? id : undefined
  if (lockedId) {
    activeId.value = lockedId
  }
}

function unlock() {
  lockedId = undefined
}

onMounted(() => {
  findHeadings()
  window.addEventListener('scroll', scheduleUpdate, { passive: true })
  window.addEventListener('resize', scheduleUpdate)
  READER_INPUT.forEach((type) => window.addEventListener(type, unlock, { passive: true }))
})
watch(() => route.hash, lockToHash)
// the ids, not the array: Markdown is rendered again with every route change (also a new hash),
// but the content of the page only changes with its headings
watch(() => props.headings.map((heading) => heading.id).join(), async () => {
  await nextTick()
  findHeadings()
})

onUnmounted(() => {
  window.removeEventListener('scroll', scheduleUpdate)
  window.removeEventListener('resize', scheduleUpdate)
  READER_INPUT.forEach((type) => window.removeEventListener(type, unlock))
  if (frame !== undefined) cancelAnimationFrame(frame)
})

// scrollIntoView would also scroll the page, when the entry is covered by the header
watch(activeId, async () => {
  await nextTick()
  const column = toc.value
  const entry = column?.querySelector('[aria-current="location"]')
  if (!column || !entry) {
    return
  }
  const columnBox = column.getBoundingClientRect()
  const entryBox = entry.getBoundingClientRect()
  if (entryBox.top < columnBox.top) {
    column.scrollTop -= columnBox.top - entryBox.top
  } else if (entryBox.bottom > columnBox.bottom) {
    column.scrollTop += entryBox.bottom - columnBox.bottom
  }
})
</script>

<template>
  <nav class="doc-toc" aria-label="On this page" ref="toc">
    <p class="doc-toc-title">On this page</p>
    <ul>
      <li v-for="heading of headings" :key="heading.id" :class="{ 'sub-heading': heading.level === 3 }">
        <!-- an own aria-current replaces the "page" of the router link -->
        <router-link
          :to="{ hash: '#' + heading.id }"
          :aria-current="heading.id === activeId ? 'location' : undefined">{{ heading.text }}</router-link>
      </li>
    </ul>
  </nav>
</template>

<style scoped>
.doc-toc {
  position: sticky;
  top: var(--header-height);
  max-height: calc(100vh - var(--header-height) - 2rem);
  padding-block: 2rem;
  overflow-y: auto;
  font-size: 0.875rem;
  line-height: 1.4;
}
.doc-toc-title {
  margin-bottom: 0.5rem;
  font-weight: 700;
  color: var(--color-text);
}
ul {
  list-style: none;
  margin: 0;
  padding: 0;
  border-left: 1px solid var(--color-background-mute);
}
li a {
  display: block;
  padding: 0.2rem 0.5rem 0.2rem 0.75rem;
  margin-left: -1px;
  border-left: 1px solid transparent;
  color: var(--nav-color);
  text-decoration: none;
}
li.sub-heading {
  padding-left: 0.75rem;
}
li a:hover,
li a[aria-current="location"] {
  color: var(--nav-color-active);
}
li a[aria-current="location"] {
  border-left-color: var(--nav-color-active);
}
</style>
