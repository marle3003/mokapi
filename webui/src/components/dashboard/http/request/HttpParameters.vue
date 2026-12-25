<script setup lang="ts">
import { useSchema } from '@/composables/schema'
import SourceView from '../../SourceView.vue'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'
import { useDashboard } from '@/composables/dashboard'
import type { ExampleResult } from '@/types/dashboard'
import { computed, ref, type PropType } from 'vue'
import { useMarkdown } from '@/composables/markdown'

const { printType } = useSchema()
const { formatSchema } = usePrettyLanguage()

const props = defineProps({
    parameters: { type: Array as PropType<Array<HttpParameter>> }
})

const opened = ref<{[name: string]: boolean}>({})

const examples = computed(() => {
    const result: {[key: string]: ExampleResult} = {}
    if (props.parameters){
        for (const parameter of props.parameters){
            if (!parameter.schema || !opened.value[parameter.name]) {
                continue;
            }
            const { dashboard } = useDashboard()
            const example = dashboard.value.getExample({schema: { schema: parameter.schema }, contentTypes: ['text/plain'] })
            result[parameter.name+parameter.type] = example
        }
    }
    return result
})
const sortedParameters = computed(() => {
    return props.parameters ? [...props.parameters].sort((p1, p2) => {
        const r = getParameterTypeSortOrder(p1.type) - getParameterTypeSortOrder(p2.type)
        if (r !== 0) {
            return r
        }
        return p1.name.localeCompare(p2.name)
    }) : undefined
})
function getParameterTypeSortOrder(type: string): number{
    switch (type) {
        case "path": return 0
        case "query": return 1
        case "header": return 2
        case "cookie": return 3
        default: return 4
    }
}
function getExample(key: string): Source {
    const example = examples.value[key]
    if (!example || !example.data[0] || !example.data[0].value){
        return { preview: { content: '', contentType: 'text/plain' } }
    }

    return { 
        preview: { 
            content: example.data[0].value,
            contentType: 'text/plain' 
        }
    }
}

function showWarningColumn(){
    if (!props.parameters){
        return false
    }
    for (const parameter of props.parameters){
        if (parameter.deprecated){
            return true
        }
    }
    return false
}
</script>

<template>
    <table class="table dataTable selectable" aria-label="Parameters">
        <thead>
            <tr>
                <th scope="col" class="text-left col-3">Name</th>
                <th scope="col" class="text-left col-1">Location</th>
                <th scope="col" class="text-left col-1 col-type">Type</th>
                <th scope="col" class="text-left col-1 col-required">Required</th>
                <th scope="col" class="text-left col-1" v-if="showWarningColumn()">Warning</th>
                <th scope="col" class="text-left col">Description</th>
            </tr>
        </thead>
        <tbody>
            <tr v-for="(parameter, index) in sortedParameters" :key="'parameter-'+index" @click="opened[parameter.name] = true" data-bs-toggle="modal" :data-bs-target="'#modal-parameter-'+index">
                <td>
                    <span role="button" @click.stop="opened[parameter.name] = true" data-bs-toggle="modal" :data-bs-target="'#modal-parameter-'+index" tabindex="0">
                    {{ parameter.name }}
                    </span>
                </td>
                <td>{{ parameter.type }}</td>
                <td class="col-type">{{ printType(parameter.schema) }}</td>
                <td class="col-required">{{ parameter.required }}</td>
                <td v-if="showWarningColumn()">
                    <span v-if="parameter.deprecated"><span class="bi bi-exclamation-triangle-fill yellow"></span> deprecated</span>
                </td>
                <td><div v-html="useMarkdown(parameter.description).content" class="description"></div></td>
            </tr>
        </tbody>
    </table>
    <!-- in the body: the view is a container, which would hold a dialog inside of it -->
    <teleport to="body">
    <div v-for="(parameter, index) in sortedParameters" :key="'parameter-'+index">
        <div class="modal fade spec-details" :id="'modal-parameter-'+index" tabindex="-1" aria-hidden="true" :aria-labelledby="'modal-parameter-'+index+'title'">
            <div class="modal-dialog modal-lg modal-dialog-centered modal-dialog-scrollable">
                <div class="modal-content">
                    <div class="modal-header">
                        <h6 :id="'modal-parameter-'+index+'title'" class="modal-title">Parameter Details</h6>
                        <button type="button" class="btn-close" data-bs-dismiss="modal" aria-label="Close"></button>
                    </div>
                    <div class="modal-body">
                        <div class="card-group">
                            <div class="card">
                                <div class="card-body">
                                    <div class="row">
                                        <div class="col">
                                            <p id="parameter-name" class="label">Name</p>
                                            <p aria-labelledby="parameter-name">{{ parameter.name }}</p>
                                        </div>
                                        <div class="col">
                                            <p id="parameter-location" class="label">Location</p>
                                            <p aria-labelledby="parameter-location">{{ parameter.type }}</p>
                                        </div>
                                        <div class="col">
                                            <p v-if="parameter.deprecated"><span class="bi bi-exclamation-triangle-fill yellow"></span> Deprecated</p>
                                        </div>
                                    </div>
                                    <div class="row mt-2">
                                        <div class="col-2">
                                            <p id="parameter-required" class="label">Required</p>
                                            <p aria-labelledby="parameter-required">{{ parameter.required }}</p>
                                        </div>
                                        <div class="col-2">
                                            <p id="parameter-style" class="label">Style</p>
                                            <p aria-labelledby="parameter-style">{{ parameter.style ?? 'simple' }}</p>
                                        </div>
                                        <div class="col-2">
                                            <p id="parameter-explode" class="label">Explode</p>
                                            <p aria-labelledby="parameter-explode">{{ parameter.explode }}</p>
                                        </div>
                                        <div class="col-2">
                                            <p id="parameter-reserved" class="label">Allow Reserved</p>
                                            <p aria-labelledby="parameter-reserved">{{ parameter.allowReserved }}</p>
                                        </div>
                                    </div>
                                    <div class="row mt-2">
                                        <p id="parameter-description" class="label">Description</p>
                                        <div v-html="useMarkdown(parameter.description).content" aria-labelledby="parameter-description"></div>
                                    </div>
                                    <div class="row">
                                        <ul class="nav nav-pills tab-sm tab-params" role="tabList">
                                            <li class="nav-link show active" :id="'pills-body-tab-parameter-'+index" data-bs-toggle="pill" :data-bs-target="'#pills-schema-parameter-'+index" type="button" role="tab" :aria-controls="'pills-schema-parameter-'+index" aria-selected="true">Schema</li>
                                            <li class="nav-link" :id="'pills-header-tab-parameter-'+index" data-bs-toggle="pill" :data-bs-target="'#pills-example-parameter-'+index" type="button" role="tab" :aria-controls="'pills-example-parameter-'+index" aria-selected="false">Example</li>
                                        </ul>

                                        <div class="tab-content" :id="'pills-tabParameter-parameter-'+index">
                                            <div class="tab-pane fade show active" :id="'pills-schema-parameter-'+index" role="tabpanel">
                                                <source-view :source="{preview: { content: formatSchema(parameter.schema), contentType: 'application/json' }}" :hide-content-type="true" />
                                            </div>
                                            <div class="tab-pane fade" :id="'pills-example-parameter-'+index" role="tabpanel">
                                                <source-view :source="getExample(parameter.name+parameter.type)" :hide-content-type="true" />
                                            </div>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>                             
                    </div>
                </div>
            </div>
        </div>
    </div>
    </teleport>
</template>

<style scoped>
.nav-pills li:first-child {
    padding-left: 12px;
}
.tab-sm.tab-params li + li::before {
    padding-left: 6px;
    padding-right: 6px;
}
.tab-pane {
    padding: 0;
}
</style>