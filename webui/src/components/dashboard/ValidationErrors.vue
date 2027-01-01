<script setup lang="ts">
import { computed } from 'vue'
import { errorCountText, notRecordedCount, validationGroups } from '@/composables/validation-errors'

// The violations of a schema validation as a table per checked part. Messages and paths quote the validated
// data, therefore they are never rendered as HTML. `total` is the full number of a cut list, `heading`
// names errors that have no location, e.g. with the message id they were checked against.
const props = defineProps<{ errors: ValidationError[], total?: number, heading?: string }>()
// what the user can do about the errors, next to their heading
defineSlots<{ actions?: () => unknown }>()

const groups = computed(() => validationGroups(props.errors, props.total)
    .map(group => ({ ...group, heading: group.heading ?? props.heading })))
const notRecorded = computed(() => notRecordedCount(props.errors, props.total))
// a long path wraps before a segment, not in the middle of a name
const segments = (path: string) => path.split(/(?=\/)/)
</script>

<template>
    <div class="validation-errors">
        <template v-for="(group, groupIndex) in groups" :key="groupIndex">
            <div v-if="group.heading" class="validation-heading">
                <strong>{{ group.heading }}</strong> <span class="validation-count">{{ errorCountText(group.count) }}</span>
                <span v-if="$slots.actions" class="validation-actions"><slot name="actions" /></span>
            </div>
            <table :aria-label="group.heading ? `Validation errors, ${group.heading}` : 'Validation errors'">
                <thead>
                    <tr>
                        <th scope="col" class="path">Path</th>
                        <th scope="col">Error</th>
                        <th scope="col" class="keyword">Keyword</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="(row, rowIndex) in group.rows" :key="rowIndex" :data-depth="row.depth">
                        <template v-if="row.kind === 'error'">
                            <td class="path" :style="{ '--depth': row.depth }"><template v-for="(segment, index) in segments(row.path ?? '')" :key="index"><wbr v-if="index">{{ segment }}</template> <span v-if="row.note" class="note">{{ row.note }}</span></td>
                            <td>{{ row.message }} <span class="keyword-below">{{ row.keyword }}</span></td>
                            <td class="keyword">{{ row.keyword }}</td>
                        </template>
                        <td v-else colspan="3" class="note missing" :style="{ '--depth': row.depth }">{{ row.count }} more are not recorded.</td>
                    </tr>
                </tbody>
            </table>
        </template>
        <p v-if="notRecorded" class="validation-cut">
            {{ notRecorded }} more are not recorded. An event keeps the first {{ errors.length }}.
        </p>
    </div>
</template>

<style scoped>
/* the layout follows the width of the component: a detail panel is narrow in any window */
.validation-errors {
    container-type: inline-size;
    color: var(--color-text);
    font-size: 0.9rem;
}
.validation-heading {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 0.6rem;
    margin: 0 0 0.25rem;
    /* a message id can be longer than a detail panel is wide */
    overflow-wrap: anywhere;
}
.validation-count {
    color: var(--layout-text-subtle);
    font-size: 0.8rem;
}
.validation-actions {
    display: flex;
    gap: 0.5rem;
    align-self: center;
    margin-left: auto;
}
table {
    width: 100%;
    margin-bottom: 0.9rem;
    border-collapse: collapse;
}
table:last-child {
    margin-bottom: 0;
}
th, td {
    padding: 0.3rem 0.75rem 0.3rem 0;
    border-bottom: 1px solid var(--layout-row-separator);
    text-align: left;
    vertical-align: top;
    overflow-wrap: anywhere;
}
th:last-child, td:last-child {
    padding-right: 0;
}
th {
    color: var(--layout-text-subtle);
    font-size: 0.7rem;
    font-weight: 400;
}
th.path {
    width: 35%;
}
td.path {
    font-family: 'Fira Code', monospace;
    font-size: 0.8rem;
    font-weight: 600;
}
tr:not([data-depth='0']) td.path {
    font-weight: 400;
}
td.path, td.missing {
    padding-left: calc(var(--depth) * 1.1rem);
}
.note {
    color: var(--layout-text-subtle);
    font-family: var(--bs-body-font-family);
    font-weight: 400;
}
.keyword {
    width: 1%;
    white-space: nowrap;
}
td.keyword, .keyword-below {
    color: var(--layout-text-subtle);
    font-family: 'Fira Code', monospace;
    font-size: 0.75rem;
}
.keyword-below {
    display: none;
}
.validation-cut {
    margin: 0.5rem 0 0;
    color: var(--layout-text-subtle);
    font-size: 0.8rem;
}
@container (max-width: 560px) {
    .keyword {
        display: none;
    }
    .keyword-below {
        display: block;
    }
    td:nth-child(2) {
        padding-right: 0;
    }
}
</style>
