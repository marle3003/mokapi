<script setup lang="ts">
import { onMounted, onUnmounted, ref, inject, computed, watch, defineAsyncComponent } from 'vue';
import { useRoute } from 'vue-router';
import { useMarkdown } from '@/composables/markdown'
import { getLastModified, getLoadedMarkdown, getRelatedCatalog, loadMarkdown } from '@/composables/docs-content'
import { removeArticleMeta, removeStructuredData, useArticleMeta, useMeta, useStructuredData } from '@/composables/meta'
import { articleNode, author, breadcrumbNode, graph, toDay } from '@/composables/structured-data'
import PageNotFound from './PageNotFound.vue';
import KofiLink from '@/components/KofiLink.vue'
import type { Modal } from 'bootstrap'
import { loadModal } from '@/composables/bootstrap-modal'
import { useFileResolver } from '@/composables/file-resolver';
import DocNav from '@/components/docs/DocNav.vue';
import DocToc from '@/components/docs/DocToc.vue';
import RelatedLinks from '@/components/docs/RelatedLinks.vue'
import RenderedHtml from '@/components/docs/RenderedHtml'
import { relatedCardsOf } from '@/composables/related-links'
import { copyCode, selectCode } from '@/composables/code-block'

// The footer (merch shop, landing pages) is not part of the dashboard build
const Footer = import.meta.env.VITE_WEBSITE === 'true'
  ? defineAsyncComponent(() => import('@/components/Footer.vue'))
  : undefined

const nav = inject<DocConfig>('nav')!
const dialog = ref<Modal>()
const imageUrl = ref<string>()
const imageDescription = ref<string>()

const route = useRoute()
const { resolve, getBreadcrumb } = useFileResolver()
const current = computed(() => resolve(nav, route))

const raw = ref<string>()
const loading = ref(false)

watch(current, async (entry) => {
  const source = entry?.source
  raw.value = source ? getLoadedMarkdown(source) : undefined
  if (!source || raw.value !== undefined) {
    loading.value = false
    return
  }

  loading.value = true
  const markdown = await loadMarkdown(source)
  if (current.value === entry) {
    raw.value = markdown
    loading.value = false
  }
}, { immediate: true })

const data = computed(() => useMarkdown(raw.value, false, { headingIds: true }))
const headings = computed(() => data.value?.headings ?? [])

const metadata = computed(() => {
  const meta = data.value?.metadata
  if (meta) {
    return meta
  }
  return (current.value?.index || current.value) as DocMeta
})

const component = computed(() => {
  return current.value?.index?.component
})

const breadcrumb = computed(() => {
  return getBreadcrumb(nav, route)
})

const showNavigation = computed(() => {
  if (!current.value) {
    return true
  }
  if (current.value.hideNavigation) {
    return false
  }
  return !current.value.index?.hideNavigation
})

// The block is part of the website, the dashboard build has neither the resources nor the catalog.
const relatedCards = computed(() =>
  import.meta.env.VITE_WEBSITE === 'true' && data.value?.content && current.value
    ? relatedCardsOf(current.value, metadata.value, nav, getRelatedCatalog())
    : [])

// the column right of the content needs two entries to be an overview
const showToc = computed(() => showNavigation.value && !component.value && headings.value.length >= 2)

onMounted(async () => {
  const Modal = await loadModal()
  dialog.value = new Modal('#imageDialog', {})
})

watch([current, metadata], () => {
  if (current.value && metadata.value && breadcrumb.value) {
    let extension = ''
    if (breadcrumb.value.length >= 3) {
      extension = ` - ${breadcrumb.value[1]?.label} | Mokapi ${breadcrumb.value[0]?.label}`
    }
    else if (breadcrumb.value[0]?.label){
      extension = ` | Mokapi ${breadcrumb.value[0]?.label}`
    }

    let title = (metadata.value.title || current.value?.label)!
    if ((title.length + extension.length) <= 70) {
      title +=  extension
    }
    if (metadata.value) {
      useMeta(title, metadata.value.description, getCanonicalUrl(current.value), metadata.value.image)
      useStructuredDataOf(current.value, metadata.value, breadcrumb.value)
    }
  } else {
    removeArticleMeta()
    removeStructuredData()
  }
}, { immediate: true })

// The next page sets its own head tags, a landing page has no structured data.
onUnmounted(() => {
  removeArticleMeta()
  removeStructuredData()
})

// Blogs and tutorials are articles, every page with a trail gets a breadcrumb.
function useStructuredDataOf(entry: DocEntry, meta: DocMeta, trail: DocEntry[]) {
  const modified = entry.source ? getLastModified(entry.source) : undefined
  const article = modified && meta.date
    ? articleNode({ path: entry.path ?? '', title: meta.title || entry.label, description: meta.description, published: meta.date, modified, image: meta.image })
    : undefined
  if (modified && meta.date && article) {
    useArticleMeta({ published: toDay(meta.date), modified, author: author.name })
  } else {
    removeArticleMeta()
  }
  useStructuredData(graph(...(article ? [article] : []), breadcrumbNode(trail)))
}

function getCanonicalUrl(entry: DocEntry) {
  if (entry.canonical) {
    return entry.canonical
  }
  if (entry.path) {
    return 'https://mokapi.io' + entry.path
  }
  throw new Error('canonical url')
}
function onContentClick(event: MouseEvent) {
  showImage(event.target)
  copyCode(event)
}
function showImage(target: EventTarget | null) {
  if (hasTouchSupport() || !target || !(target instanceof HTMLImageElement)) {
    return
  }
  const element = target as HTMLImageElement
  imageUrl.value = element.src
  imageDescription.value = element.title
  dialog.value?.show()
}
function hasTouchSupport() {
  return 'ontouchstart' in window || navigator.maxTouchPoints > 0;
}
function isLast(breadcrumb: DocEntry[], index: number) {
  return breadcrumb.length - 1 === index
}
</script>

<template>
  <main :class="{ 'has-sidebar': showNavigation, 'has-toc': showToc, 'resources': route.path.startsWith('/resources') && !route.params.level2, 'resource-article': route.name === 'resources' && route.params.level2 }">
    <aside class="d-none d-md-block sidebar" v-if="showNavigation">
      <DocNav :config="nav" />
    </aside>
    <div class="container doc-main">
      <!--Breadcrumbs should include only site pages, not logical categories in your IA. -->
      <nav aria-label="breadcrumb" v-if="route.name === 'resources' && route.params.level2" class="mb-3">
        <ol class="breadcrumb" v-if="breadcrumb">
          <li class="breadcrumb-item text-truncate" v-for="(item, index) of breadcrumb" :key="item.label" :class="isLast(breadcrumb, index) ? 'active' : ''">
            <router-link v-if="item.path && !isLast(breadcrumb, index)" :to="{ path: item.path }">{{ item.label }}</router-link>
            <template v-else>{{ item.label }}</template>
          </li>
        </ol>
      </nav>
      <div :style="showNavigation ? 'max-width:50em;' : ''">
        <RenderedHtml v-if="data?.content" :html="data.content" class="content" @click="onContentClick" @dblclick="selectCode" />
        <div v-else-if="component" class="content"><component :is="component" /></div>
        <page-not-found v-else-if="!loading" />
        <RelatedLinks v-if="relatedCards.length" :cards="relatedCards" />
      </div>
    </div>
    <aside class="d-none d-xxl-block toc" v-if="showToc">
      <DocToc :headings="headings" />
    </aside>
  </main>
  <component :is="Footer" v-if="Footer" />
  <div v-else class="d-flex justify-content-center py-4">
    <KofiLink />
  </div>
  <div class="modal fade" id="imageDialog" tabindex="-1" aria-hidden="true">
    <div class="modal-dialog modal-xl modal-dialog-centered modal-dialog-scrollable">
      <div class="modal-content">
        <div class="modal-body">
          <img :src="imageUrl" style="width:100%;" />
          <div class="pt-2" style="text-align:center; font-size:0.9rem;">
            {{ imageDescription }}
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style>
main.has-sidebar {
  display: grid;
  grid-template-columns: 290px minmax(0, 1fr);
  grid-template-areas: "sd doc";
}
main.resources {
  width: 100%;
  margin-inline: auto;
  max-width: 1200px;
}
main.resource-article {
  width: 100%;
  margin-inline: auto;
  max-width: 750px;
}

.sidebar {
  grid-area: sd;
  position: sticky;
  top: var(--header-height);
  width: 100%;
  height: calc(100vh - var(--header-height) - 2rem);
  padding-block: 2rem;
  overflow-y: auto;
}
.doc-main {
  grid-area: doc;
  width: auto;
  margin-left: 1rem;
  margin-right: 0;
  padding-top: calc(1.5rem + var(--promo-height));
  padding-bottom: 3rem;
}
/* Bootstrap xxl: sidebar 290px, content 800px (50em) and the column of the table of contents */
@media (min-width: 1400px) {
  main.has-sidebar.has-toc {
    grid-template-columns: 290px minmax(0, 54em) 220px;
    grid-template-areas: "sd doc toc";
    justify-content: start;
  }
}
.toc {
  grid-area: toc;
}
.content :is(h2, h3, h4, h5, h6)[id] {
  scroll-margin-top: calc(var(--header-height) + 1rem);
}
.breadcrumb {
  --bs-breadcrumb-divider: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='10' height='10' fill='currentColor' class='bi bi-chevron-right' viewBox='0 0 16 16'%3E%3Cpath fill-rule='evenodd' d='M4.646 1.646a.5.5 0 0 1 .708 0l6 6a.5.5 0 0 1 0 .708l-6 6a.5.5 0 0 1-.708-.708L10.293 8 4.646 2.354a.5.5 0 0 1 0-.708'/%3E%3C/svg%3E");;

  width: 100%;
  font-size: 0.85rem;
}
ol.breadcrumb {
  margin-bottom: 0;
}
.breadcrumb-item + .breadcrumb-item {
  padding-left: 4px;
}
.breadcrumb-item + .breadcrumb-item::before {
  line-height: 21px;
  padding-right: 4px;
}
.content {
  line-height: 1.5rem;
  font-size: 1rem;
}

.content h1 {
  margin-top: 0;
  font-weight: 900
}

.content h2 {
  margin-top: 3rem;
  font-size: 1.75rem;
  font-weight: 700;
}

.content h2 > * {
  vertical-align: middle;display: inline-block;
  padding-right: 5px;
}

.content h2 > a {
  padding-right: 0;
}

.content h2 > svg path {
  fill: var(--link-color);
}

.content h3 {
  font-size: 1.25rem;
  font-weight: 700;;
}

.content p {
  margin-bottom: 12px;
}

.content > ul {
  padding-left: 1.5rem;
  margin-top: 1.25rem;
  margin-bottom: 1.5rem;
}


.content a {
  color: var(--color-doc-link);
}

.content a:hover{
  color: var(--color-doc-link-active);
}

.content em {
  font-style: italic;
}

.content img {
  max-width:100%;
  max-height:100%;
  cursor: pointer;
  margin: auto auto;
  margin-bottom: 1.5rem;
}

.content .image-with-caption img {
  text-align: center;
  margin-bottom: 0;
}

.content .image-with-caption .image-caption {
  padding: 12px 16px;
  text-align: center;
  font-size: 0.95rem;;
  color: var(--color-text-light);
}

table {
    color:var(--color-text);
    text-align: start;
    width: 100%;
    margin-bottom: 20px;
    font-size: 0.9rem;
}
.content table tbody td {
    padding: 4px 0 3px 12px;
}
table.selectable td {
    cursor: pointer;
}
table td, table th {
  overflow-wrap: anywhere;
  word-break: normal;
}
table thead th {
    color: var(--table-header-color);
    padding: 3px 12px 3px 12px;
    border-color: var(--table-border-color);
    border-top-width: 0px;
    border-bottom-width: 2px;
    font-weight: bold;
}
table td {
    border-bottom-width: 1px;
    border-color: var(--table-border-color);
    border-style: solid;
    padding: 8px;
    border-left-style: hidden;
    border-right-style: hidden;
    line-height: 1.4;
}

table.selectable tbody tr:hover {
    cursor: pointer;
    background-color: var(--color-background-mute);
}

pre {
  margin: 0;
  white-space: pre;
  word-break: normal;
  overflow-x: auto;
  box-shadow: none;
  line-height: 1.4;
  font-family: Menlo,Monaco,Consolas,"Courier New",monospace !important;
  font-size: 0.85rem;
}
@media only screen and (max-width: 767.98px)  {
  main.has-sidebar {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    grid-template-areas: "doc";
  }

  .doc-main {
    margin-left: 0;
  }
}
.content code:not(pre code) {
  color: var(--color-code-inline);

  font-weight: 500
}
.content .code {
  margin-bottom: 8px;
}
.content .code pre code.hljs {
  font-family: Menlo,Monaco,Consolas,"Courier New",monospace !important;
  padding-left: 0 !important;
}

.content ul li h3 {
  font-size: 1rem;
  margin-bottom: 0.5rem;
}

.box {
  padding: 16px 20px;
  margin-top: 2rem;
  margin-bottom: 2rem;
  border-left-width: 0.2rem ;
  border-left-style: solid;
  border-radius: 0.2rem;
  font-size: 1rem;
  box-shadow: 0 0.2rem 0.5rem rgba(0, 0, 0, 0.2), 0 0.25rem 0.5rem rgba(0, 0, 0, 0.2);
}
.box.no-title {
  padding: 0;
  padding-left: 0.6rem;
}
.box .box-heading {
  margin: 0 -0.6rem;
  padding-left: 1rem;
  font-weight: 700;
}
.box .box-heading:not(.box-custom-heading) {
  text-transform: capitalize;
}
.box .box-body {
  padding: 0.5rem;
  margin: 0;
}
.box mark {
  background-color: var(--color-yellow);
  color: rgb(3,6,11);
  padding: 0.1em;
  border-radius: 0.3em;
}
.box.info, .box.tip{
  border-color: var(--bs-primary-border-subtle);
  background-color: var(--card-background);
}
.box.info .box-heading, .box.tip .box-heading {
  color: var(--bs-primary-text-emphasis);
}
.box.limitation{
  border-color: var(--color-orange);
}
.box.limitation .box-heading {
  background-color: var(--card-background);
}
.box.warning{
  border-color: var(--bs-warning-border-subtle);
  background-color: var(--card-background);
}
.box.warning .box-heading {
  color: var(--bs-warning-text-emphasis);
}
.box.result {
  border-color: var(--bs-success-border-subtle);
  background-color: var(--bs-success-bg-subtle);
}
.box.result .box-heading {
  color: var(--bs-success-text-emphasis);
}
.box .table > :not(caption) > * > * {
  background-color: transparent;
}
.anchor {
  display: block;
  position: relative;
  top: -64px;
  visibility: hidden;
}

blockquote {
  width: 100%;
  margin-top: 2rem;
  max-width: 700px;
  padding: 1.5em 2em 1.5em 2em;
  border-left: 4px solid var(--blockquote-border-color);
  position: relative;
  background-color: var(--blockquote-background-color);
  font-style: italic;
}
blockquote span:before {
  content: '- '
}
blockquote span {
  color: #6c757d;
  display:block;
  font-style: normal;
  font-size: 0.95rem;
  margin: 0;
  margin-top: 0.5rem;
}

.content a.card {
  background-color: var(--card-background);
  color: var(--color-text);
  border-color: var(--card-border);
  border-radius: 10px;
}
.content a.card:hover {
  border-color: var(--card-border-active);
  cursor: pointer;
}
.content .card .card-title {
  font-weight: bold;
}
.content li:has(p) {
  padding: 8px 6px 8px 6px
}
.content li > p {
  margin-bottom: 0;
}

.carousel-caption {
  background: rgba(0, 0, 0, 0.5); /* semi-transparent black */
  padding: 1rem;
  border-radius: 0.5rem;
  background-color: rgb(255,255,255,0.5);
  padding-top: 5px;
  line-height: 18px;
  color: #fff;
  opacity: 0;
  transform: translateY(20px);
  transition: all 0.6s ease-in-out;
}
.carousel-item.active .carousel-caption {
    opacity: 1;
    transform: translateY(0);
}
.carousel-caption h6, .carousel-caption p {
    text-shadow: 1px 1px 3px rgba(0,0,0,0.9);
}
.carousel-caption h6 {
  color: #fff;
  animation: fadeInUp 0.6s ease-in-out 0.2s forwards;
}
.carousel-caption p {
  margin-bottom: 5px;
  animation: fadeInUp 0.6s ease-in-out 0.4s forwards;
}
@keyframes fadeInUp {
    0% {
        opacity: 0;
        transform: translateY(20px);
    }
    100% {
        opacity: 1;
        transform: translateY(0);
    }
}
.carousel-item {
  height: 400px; 
}
.carousel-item img {
  height: 100%;
  width: 100%;
  object-fit: contain;
}
.carousel-control-prev-icon,
.carousel-control-next-icon {
  width: 4rem;
  height: 4rem;
  background-size: 100% 100%;
}
[data-bs-theme="light"] .carousel-control-prev-icon {
  background-image: url("data:image/svg+xml,%3csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16' fill='%23000'%3e%3cpath d='M11.354 1.646a.5.5 0 0 1 0 .708L5.707 8l5.647 5.646a.5.5 0 0 1-.708.708l-6-6a.5.5 0 0 1 0-.708l6-6a.5.5 0 0 1 .708 0'/%3e%3c/svg%3e") 
}
[data-bs-theme="light"] .carousel-control-next-icon {
  background-image: url("data:image/svg+xml,%3csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 16 16' fill='%23000'%3e%3cpath d='M4.646 1.646a.5.5 0 0 1 .708 0l6 6a.5.5 0 0 1 0 .708l-6 6a.5.5 0 0 1-.708-.708L10.293 8 4.646 2.354a.5.5 0 0 1 0-.708'/%3e%3c/svg%3e") 
}
a[name], a[id] {
  scroll-margin-top: calc(2 * var(--header-height));
}
.flags table tr th:nth-child(1){
  width: 40%;
}
.flags h3 {
  margin-top: 1.5rem;
}
.flags table {
  margin-bottom: 1rem;
}

.content p.subtitle {
  margin-bottom: 1.6rem;
  font-size: 1.2rem;
  font-weight: 550;
  line-height: 1.6;
  color: rgba(var(--bs-secondary-rgb))
}

.tags {
  display: flex;
  gap: 0.5rem;
  list-style: none;
  padding: 0;
  margin: 0.5rem 0 1.5rem;
}

.tags li {
  background: #eef2ff;
  color: #3730a3;
  padding: 0.2rem 0.6rem;
  border-radius: 999px;
  font-size: 0.8rem;
}

.box:has(+ .box) {
  margin-bottom: 0 !important;
}

.box.benefits {
  margin-top: 1rem;
  margin-bottom: 2rem;
  padding: 24px;
  border-left: 3px solid var(--color-green);
  background-color: var(--card-background);
}

.box.benefits .box-heading {
  color: var(--color-green);
  font-size: 1.1rem;
}

.box.feature {
  margin-top: 1rem;
  margin-bottom: 2rem;
  padding: 24px;
  border: 2px solid var(--card-border);
  background-color: var(--card-background);
  text-align: center;
}
.box.feature .box-heading {
  font-size: 1.1rem;
}

.box.tree {
  margin-top: 1rem;
  margin-bottom: 2rem;
  padding: 24px;
  border: 1px solid var(--card-border);
  background-color: rgba(22, 27, 34, 0.3);
  box-shadow: none;
  border-radius: 6px;
}
[data-theme="light"] .box.tree {
  background-color: rgb(246, 248, 250);
}
.box.tree ul {
  list-style-type: none;
  margin-bottom: 0;
}
.box.tree .box-body {
  padding-bottom: 0;
}
.box.tree ul li {
  padding-bottom: 0.5rem;
}
.box.tree .box-body > ul {
  padding-left: 0;
}
.box.tree  ul li:last-child {
  padding-bottom: 0;
}

.content h1 .bi,
.content h2 .bi,
.content h3 .bi,
.content h4 .bi,
.content h5 .bi {
  color: var(--color-doc-link)
}

.card.accented {
  border: none
}

.card.accented a {
  text-decoration: none;
  color: var(--color-text);
}

.content .card.cta:hover {
  background-color: var(--badge-background);
}
.content .card.cta .card-title {
  text-align: center;
  margin: 0;
}
.content .card.cta:hover .card-title {
  color: #FFF;
}

.emoji {
  vertical-align: 0.15em;
}

pre.simple {
  padding: 24px;
  border-radius: 6px;
  overflow-x: auto;
  margin: 0;
  border: 1px solid #21262d;
  position: relative;
}
pre.simple code {
  padding: 0;
}
pre.simple:has(+ p) {
  margin-bottom: 12px;
}
pre::before {
    content: attr(data-label);
    position: absolute;
    top: 8px;
    right: 16px;
    font-size: 11px;
    color: #6e7681;
    text-transform: uppercase;
    letter-spacing: 0.5px;
    font-family: 'JetBrains Mono', monospace;
    font-weight: 600;
}
</style>