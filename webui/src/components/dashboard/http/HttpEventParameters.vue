<script setup lang="ts">
import { usePrettyLanguage } from '@/composables/usePrettyLanguage';
import { Modal } from 'bootstrap';
import { computed, ref, useTemplateRef, type PropType } from 'vue';
import SourceView from '../SourceView.vue'

const props = defineProps({
    parameters: { type: Object as PropType<HttpEventParameter[]>, required: true },
    operation: { type: Object as PropType<HttpOperation> },
})

const { formatSchema } = usePrettyLanguage()

const sorted = computed(() => {
    const result = [...props.parameters].sort((p1, p2) => {
        if (p1.value && p2.value) {
            return p1.name.localeCompare(p2.name)
        }
        if (p1.value) {
            return -1
        }
        return 1
    });
    return result.map(p => ({
        ...p,
        rendered: renderJsonValue(p.value)
    }))
})
const showRaw = ref<{[name: string]: boolean}>({})
const dialogShowRaw = ref(false)
const selected = ref<HttpEventParameter & { schema?: Schema} | undefined>()
const dialogRef = useTemplateRef('dialogRef')
const dialog = ref<Modal | undefined>()
function renderJsonValue(value: unknown) {
    try {
        const parsed = typeof value === 'string' ? JSON.parse(value) : value;
        if (typeof parsed === 'string') {
            return parsed;
        }
        return JSON.stringify(parsed, null, 2);
    } catch {
        return value
    }
}
const useValueSwitcher = computed(() => {
    for (const p of sorted.value) {
        if (!p.value || !p.raw) {
            continue;
        }
        if (p.rendered != p.raw) {
            return true
        }
    }
    return false;
})
function openDialog(p: HttpEventParameter) {
  selected.value = Object.assign(p, { schema: schema(p)})
  dialogShowRaw.value = false
  if (!dialog.value) {
    dialog.value = new Modal(dialogRef.value!)
  }
  dialog.value.show()
}
function schema(p: HttpEventParameter) {
    if (!props.operation) {
        return undefined
    }
    return props.operation.parameters?.find(x => x.name === p.name)?.schema
}
</script>

<template>
    <table class="table table.sm dataTable">
        <thead>
            <tr>
                <th scope="col" style="width:40px" v-if="useValueSwitcher"></th>
                <th scope="col" class="text-left col-1">Type</th>
                <th scope="col" class="text-left col-3">Name</th>
                <th scope="col" class="text-left col">Value</th>
                <th scope="col" class="text-center col-2">OpenAPI Defined</th>
            </tr>
        </thead>
        <tbody>
            <tr v-for="p in sorted" :key="`${p.type}-${p.name}`"  @click="openDialog(p)" class="table-row-clickable">
                <td v-if="useValueSwitcher">
                    <button v-if="p.value && p.rendered !== p.raw && p.raw" class="btn btn-outline-secondary btn-compact btn-compact-icon"
                        @click.stop="showRaw[p.name] = !showRaw[p.name]">
                        <i v-if="showRaw[p.name]" class="bi bi-layout-text-sidebar" title="Show parsed value"></i>
                        <i v-else class="bi bi-code" title="Show raw value"></i>
                    </button>
                </td>
                <td class="align-middle">{{ p.type }}</td>
                <td class="align-middle">{{ p.name }}</td>
                <td class="align-middle text-truncate">{{ p.value ? (showRaw[p.name] ? p.raw : p.rendered) : p.raw }}</td>
                <td class="text-center align-middle">{{ p.value ? 'true' : 'false' }}</td>
            </tr>
        </tbody>
    </table>
    <!-- in the body: a sticky detail panel stacks its content below the backdrop of the dialog -->
    <Teleport to="body">
    <div class="modal fade" ref="dialogRef" tabindex="-1">
      <div class="modal-dialog modal-lg modal-dialog-centered">
        <div class="modal-content">
          <div class="modal-header">
            <h5 class="modal-title">{{ selected?.name }}</h5>
            <button type="button" class="btn-close" data-bs-dismiss="modal"></button>
          </div>
          <div class="modal-body">
            <div class="row mb-3">
                <div class="col">
                    <p class="label">Type</p>
                    <p>{{ selected?.type }}</p>
                </div>
                <div class="col">
                    <p class="label">OpenAPI Defined</p>
                    <p>{{ selected?.value ? 'true' : 'false' }}</p>
                </div>
            </div>
            <div class="row mb-3" v-if="!selected?.value">
                <div class="col">
                    <p class="label">Value</p>
                    <p class="scrollable">{{ selected?.raw }}</p>
                </div>
            </div>
            <div class="row mb-3" v-else-if="!selected?.raw">
                <div class="col">
                    <p class="label">Value</p>
                    <p class="scrollable">{{ selected?.value }}</p>
                </div>
            </div>
            <div class="row mb-3" v-else>
                <div class="col">
                    <section>
                        <div class="header">
                            <div data-v-d7e2f089="" class="view controls">
                                <button type="button" class="btn btn-link" :class="{ active: !dialogShowRaw }" @click="dialogShowRaw = false">Value</button>
                                <button type="button" class="btn btn-link" :class="{ active: dialogShowRaw }" @click="dialogShowRaw = true">Raw</button>
                            </div>
                        </div>
                        <div class="body scrollable">
                                {{ dialogShowRaw || !selected?.value ? selected?.raw : renderJsonValue(selected?.value) }}
                        </div>
                    </section>
                </div>
            </div>
            <div class="row mb-3" v-if="selected?.schema">
                <div class="col">
                    <p class="label">Schema</p>
                    <source-view :source="{preview: { content: formatSchema(selected?.schema), contentType: 'application/json' }}" :hide-content-type="true" />
                </div>
            </div>
          </div>
        </div>
      </div>
    </div>
    </Teleport>
</template>

<style scoped>
.modal-body p {
    margin: 0 0 0.3rem;
    font-size: 0.9rem;
}
.modal-body p.label {
    font-size: 0.7rem;
    color: var(--color-text-light);
}
.w-10{
    width: 10%;
}
.w-20{
    width: 20%;
}
.table-row-clickable {
    cursor: pointer;
}
.header {
    border: 1px solid var(--source-border);
    border-radius: 6px 6px 0 0;
    color: var(--color-text-light);
    display: flex;
    padding: 6px;
}
.header .controls {
    border: 1px solid var(--source-border);
    border-radius: 6px;
    line-height: 12px;
}
.header .controls > button {
    font-size: 0.7rem;
    vertical-align: middle;
    color: var(--source-header-color);
    display: inline-grid;
    place-content: center;
    border-right: 1px solid var(--source-border);
}
.header .controls > button {
    height: 20px;
    position: relative;
    text-decoration: none;
    border-top-right-radius: 0 !important;
    border-bottom-right-radius: 0 !important;
}
.header .controls > button.active {
    background-color: var(--color-button-link-active);
    color: var(--color-button-text-hover);
    outline: 1px solid var(--source-border);
    border-radius: 6px;
}
.header .controls > button + button {
    border-top-left-radius: 0 !important;
    border-bottom-left-radius: 0 !important;
}
.header .controls > *:last-child {
    border-right: 0;
    border-top-right-radius: 6px !important;
    border-bottom-right-radius: 6px !important;
}
.body {
    border: 1px solid var(--source-border);
    border-top: 0;
    border-radius: 0 0 6px 6px;
    padding: 8px;
}
.scrollable {
    max-height: 300px;
    overflow-y: auto;
    overflow-x: hidden;
    white-space: pre-wrap;
    word-break: break-word;
    padding-right: 0.5rem;
}
</style>