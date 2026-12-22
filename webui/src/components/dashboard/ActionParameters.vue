<script setup lang="ts">
import SourceView from './SourceView.vue'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'
import { formatParameter } from '@/composables/action-parameter'

// The parameters of an event handler call (the request and response of an HTTP handler, the message
// of a Kafka handler, ...) as an accordion. `idPrefix` keeps the ids unique when several are on a page.
defineProps<{ action: Action, idPrefix: string }>()

const { formatLanguage } = usePrettyLanguage()

function formatParameters(action: Action): {name?: string, value: string}[] {
    switch (action.tags.event) {
        case 'http':
            return [
                {
                    name: 'request',
                    value: formatParameter(action.parameters[0])
                },
                {
                    name: 'response',
                    value: formatParameter(action.parameters[1])
                }
            ]
        case 'kafka':
            return [
                {
                    name: 'message',
                    value: formatParameter(action.parameters[0])
                }
            ]
        case 'mqtt':
            return [
                { name: 'message', value: formatParameter(action.parameters[0]) }
            ]
        case 'websocket':
            return [
                { name: 'event', value: formatParameter(action.parameters[0]) }
            ]
        case 'ldap':
            return [
                {
                    name: 'request',
                    value: formatParameter(action.parameters[0])
                },
                {
                    name: 'response',
                    value: formatParameter(action.parameters[1])
                }
            ]
        case 'smtp':
            return [
                {
                    name: 'message',
                    value: formatParameter(action.parameters[0])
                }
            ]
    }
    
    const list = []
    for (const p of action.parameters) {
        list.push({ value: formatLanguage(p, 'application/json') })
    }
    return list
}

</script>

<template>
    <div v-if="action.parameters && action.parameters.length > 0">
        <h5>Parameters</h5>
        <div class="accordion mb-3" :id="idPrefix+'-parameters'">

            <div class="accordion-item" v-for="(item, paramIndex) in formatParameters(action)" :key="paramIndex">
                <h2 class="accordion-header mt-0" :id="idPrefix+'-param-heading-'+paramIndex">
                <button class="accordion-button p-2 collapsed" type="button" data-bs-toggle="collapse" :data-bs-target="'#'+idPrefix+'-param-'+paramIndex" aria-expanded="false" :aria-controls="idPrefix+'-param-'+paramIndex">
                    {{ item.name ?? paramIndex }}
                </button>
                </h2>
                <div :id="idPrefix+'-param-'+paramIndex" class="accordion-collapse collapse p-0" :aria-labelledby="idPrefix+'-param-heading-'+paramIndex" :data-bs-parent="'#'+idPrefix+'-parameters'">
                    <div class="accordion-body p-0">
                        <source-view :source="{ preview: { content: item.value, contentType: 'application/json' }}" :hide-header="true" :max-height="250"></source-view>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>

<style scoped>
.accordion-button{
    color: var(--color-text);
    border: 1px solid transparent;
}
.accordion-button::after {
    color: var(--color-text);
    filter: hue-rotate(130deg) brightness(2);
}
.accordion-button:not(.collapsed) {
    background-color: transparent;
}

.accordion-button:hover {
  border: 1px solid;
  border-color: var(--color-button-link) !important;
  background-color: transparent;
}
.accordion-button:focus {
    border-color: var(--color-button-link);
    box-shadow: none;
}
</style>
