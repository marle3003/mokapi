<script setup lang="ts">
import NameCell from '@/components/dashboard/NameCell.vue'
import { type PropType, computed } from 'vue';
import { useRouter, useRoute } from '@/router';
import { useLocalStorage } from '@/composables/local-storage';
import { operationOrderValue } from '@/composables/http'
import { groupRows, selectedTags, type TagGrouping } from '@/composables/tag-group'
import TagToolbar from '@/components/dashboard/TagToolbar.vue'
import TagGroupHeading from '@/components/dashboard/TagGroupHeading.vue'
import TableFilter from '@/components/dashboard/TableFilter.vue'
import TableNoMatch from '@/components/dashboard/TableNoMatch.vue'
import NumberCell from '@/components/dashboard/NumberCell.vue'
import LastCell from '@/components/dashboard/LastCell.vue'
import PathOperations from './PathOperations.vue'
import StateMessage from '@/components/dashboard/StateMessage.vue'
import { useTableFilter } from '@/composables/table-filter'

const route = useRoute()
const router = useRouter()

const props = defineProps({
    service: { type: Object as PropType<HttpService>, required: true },
})
const tags = useLocalStorage<string[]>(`http-${props.service.name}-tags`, ['__all'])
const grouping = useLocalStorage<TagGrouping>(`http-${props.service.name}-group`, 'az')
const allTags = computed(() => {
    if (!props.service.tags) {
        return [];
    }
    const result = [...props.service.tags];
    const names = Object.assign({}, ... result.map(x => {return {[x.name]: x.name}}));
    
    for (const path of props.service.paths ?? []) {
        for (const op of path.operations ?? []) {
            if (!op.tags) {
                continue;
            }
            for (const tag of op.tags) {
                if (!names[tag]) {
                    result.push({name: tag});
                    names[tag] = tag;
                }
            }
        }
    }
    return result;
})

const tagInfos = computed(() => allTags.value.map(t => ({ name: t.name, description: t.description ?? t.summary })))

const filteredPaths = computed(() => {
    let result = [...(props.service.paths ?? [])]
    if (!tags.value.includes('__all')) {
        result = result.filter((p) => {
            for (const o of p.operations ?? []) {
                if (o.tags && o.tags.some(t => tags.value.some(x => x == t))) {
                    return true
                }
            }
            return false;
        })
    }
    return result;
})

// the text filter looks at what the row shows: the path and its summary
const filter = useTableFilter(filteredPaths, path => [path.path, summary(path)])

const groups = computed(() => groupRows(filter.rows.value, grouping.value, {
    nameOf: path => path.path,
    tagsOf: pathTags,
    tags: tagInfos.value,
    onlyTags: selectedTags(tags.value),
}))

function pathTags(path: HttpPath): string[] {
    return (path.operations ?? []).flatMap(o => o.tags ?? [])
}

function goToPath(path: HttpPath, openInNewTab = false){
    if (getSelection()?.toString()) {
        return
    }

    const to = route.httpPath(props.service, path);
    if (openInNewTab) {
        const routeData = router.resolve(to);
        window.open(routeData.href, '_blank')
    } else {
        router.push(to)
    }
}
function lastRequestTimestamp(path: HttpPath): number {
    let lastRequest = 0
    for (const op of path.operations ?? []) {
        if (op.metrics.request_timestamp > lastRequest) {
            lastRequest = op.metrics.request_timestamp
        }
    }
    return lastRequest
}

function requests(path: HttpPath){
    let totalRequests = 0
    for (const op of path.operations ?? []) {
        totalRequests += op.metrics.requests_total
    }
    return totalRequests
}

function errors(path: HttpPath){
    let totalErrors = 0
    for (const op of path.operations ?? []) {
        totalErrors += op.metrics.requests_errors_total
    }
    return totalErrors
}

function summary(path: HttpPath): string | undefined {
    if (path.summary) {
        return path.summary
    }
    return path.operations?.length === 1 ? path.operations[0]?.summary : undefined
}

function allOperationsDeprecated(path: HttpPath): boolean{
    if (!path.operations) {
        return false;
    }
    for (const op of path.operations){
        if (!op.deprecated){
            return false
        }
    }
    return true
}

function operations(path: HttpPath) {
    if (!path || !path.operations) {
        return []
    }

    let result = [...path.operations]
    if (!tags.value.includes('__all')) {
        result = result.filter((o) => {
            if (o.tags && o.tags.some(t => tags.value.some(x => x == t))) {
                return true;
            }
            return false;
        })
    }

    return result.sort(function (o1, o2) {
        return operationOrderValue(o1)- (operationOrderValue(o2))
    })
}
</script>

<template>
    <section aria-label="Paths">
        <state-message v-if="!service.paths?.length" title="No paths">
            <p>The specification of this service defines no paths.</p>
        </state-message>

        <template v-else>
            <tag-toolbar v-model:selected="tags" v-model:grouping="grouping" :tags="tagInfos" noun="paths">
                <template #filter>
                    <table-filter v-model="filter.text.value" noun="paths" />
                </template>
            </tag-toolbar>

            <table-no-match v-if="filter.noMatch.value" :text="filter.term.value" @clear="filter.clear" />

            <div v-else class="table-responsive-sm">
                <table class="table dataTable selectable" data-testid="endpoints" aria-label="Paths">
                    <thead>
                        <tr>
                            <th scope="col" class="text-left col-path">Path</th>
                            <th scope="col" class="text-left col-operations">Operations</th>
                            <th scope="col" class="text-left col-summary">Summary</th>
                            <th scope="col" class="num" title="Total requests">Requests</th>
                            <th scope="col" class="num" title="Requests that failed">Failed</th>
                            <th scope="col" class="num col-last" title="Time of the last request">Last</th>
                        </tr>
                    </thead>
                    <tbody v-for="group in groups" :key="group.heading ?? ''">
                        <tag-group-heading v-if="group.heading" :heading="group.heading" :description="group.description" :columns="6" />
                        <tr v-for="path in group.rows" :key="path.path" @mouseup.left="goToPath(path)" @mousedown.middle="goToPath(path, true)">
                            <name-cell :to="route.httpPath(props.service, path)" :label="path.path">
                                <router-link @click.stop class="row-link" :class="{ deprecated: allOperationsDeprecated(path) }" :title="allOperationsDeprecated(path) ? 'deprecated' : undefined" data-row-target :to="route.httpPath(props.service, path)">
                                    {{ path.path }}<span v-if="allOperationsDeprecated(path)" class="visually-hidden"> deprecated</span>
                                </router-link>
                                <!-- the operations column is left out when the view is narrow, see dashboard.css -->
                                <div class="operations-below">
                                    <path-operations :service="service" :path="path" :operations="operations(path)" />
                                </div>
                            </name-cell>
                            <td class="col-operations">
                                <path-operations :service="service" :path="path" :operations="operations(path)" />
                            </td>
                            <td class="col-summary">{{ summary(path) }}</td>
                            <number-cell :value="requests(path)" />
                            <number-cell :value="errors(path)" failure />
                            <last-cell :timestamp="lastRequestTimestamp(path)" />
                        </tr>
                    </tbody>
                </table>
            </div>
        </template>
    </section>
</template>
