<script setup lang="ts">
import SourceView from '../SourceView.vue'
import SchemaExpand from '../SchemaExpand.vue'
import SchemaValidate from '../SchemaValidate.vue'
import { usePrettyLanguage } from '@/composables/usePrettyLanguage'
import { computed, onMounted, ref } from 'vue'
import { useMarkdown } from '@/composables/markdown'
import { formatBindingValue, sortedEntries } from '@/composables/mqtt-bindings'

const props = defineProps<{
    topic: MqttTopic,
}>()

const { formatSchema } = usePrettyLanguage()

const types: { [name: string]: string } = {
    'application/json': '.json',
    'application/xml': '.xml'
}

const selected = ref<MqttMessage | null>(null)

function filename() {
    let ext = '.dat'
    if (selected.value) {   
        if (types[selected.value.contentType]) {
            ext = types[selected.value.contentType]!
        }
    }

    return `${props.topic.name}-example${ext}`
}

onMounted(() => {
    if (!props.topic) {
        return
    }
    const first = messages(props.topic)[0]
    if (first) {
        const msg = props.topic.messages[first]
        if (msg) {
            selected.value = msg
        }
    }

})

function selectedMessageChange(event: Event){
    for (const messageId in props.topic.messages){
        const msg = props.topic.messages[messageId]!
        if (msg.name == (event.target as HTMLSelectElement).value){
            selected.value = msg
        }
    }
}

function getContentType(msg: MqttMessage): string {
    if (msg.payload.format?.includes('application/vnd.apache.avro')) {
        switch (msg.contentType) {
            case 'avro/binary':
            case 'application/avro':
            case 'application/octet-stream':
                return 'application/json'
        }
    }

    return msg.contentType
}

const source = computed(() => {
    const source: {
        filename?: string
        preview?: Data,
        binary?: Data
    } = {
        filename: filename(), 
        preview: { content: '', contentType: getContentType(selected.value!), contentTypeTitle: selected.value!.contentType, description: '' }, 
    }

    switch (selected.value?.contentType) {
            case 'avro/binary':
            case 'application/avro':
            case 'application/octet-stream':
                source.preview!.description = 'Avro content in JSON format'
                source.binary = { content: '', contentType: selected.value.contentType}
    }
    return source
})

function messages(topic: MqttTopic): string[] {
    if (!topic.messages) {
        return [];
    }
    return Object.keys(topic.messages).sort((a, b) => {
        return a.localeCompare(b)
    })
}
const examplePath = computed(() => {
    return props.topic.name.split(/[.-_]/).reverse()
})
</script>

<template>
    <div class="row" v-if="topic.messages && Object.keys(topic.messages).length > 1">
        <div class="col-auto">
            <div class="label">
                Messages
            </div>
        </div>
        <hr />
    </div>
    <div class="row" v-if="!topic.messages || Object.keys(topic.messages).length == 0">
        <div class="col-auto">
            No message defined for this topic.
        </div>
    </div>
    <div v-if="selected">
        <div class="row">
            <div class="col-auto">
                <p id="message-name" class="label">Name</p>
                <select class="form-select form-select-sm mb-2" aria-labelledby="message-name" @change="selectedMessageChange" v-if="Object.keys(topic.messages).length > 1">
                    <option v-for="msg in messages(topic)" :key="msg" :selected="msg == selected.name">{{ msg }}</option>
                </select>
                <p aria-labelledby="message-name" v-else>{{ selected.name }}</p>
            </div>
        </div>
        <div class="row mt-2" v-if="selected.title">
            <div class="col">
                <p id="message-title" class="label">Title</p>
                <p aria-labelledby="message-title">{{ selected.title }}</p>
            </div>
        </div>
        <div class="row mt-2">
            <div class="col" v-if="selected.summary">
                <p id="message-summary" class="label">Summary</p>
                <p aria-labelledby="message-summary">{{ selected.summary }}</p>
            </div>
            <div class="col" v-if="selected.description">
                <p id="message-description" class="label">Description</p>
                <div v-html="useMarkdown(selected.description).content" aria-labelledby="message-description"></div>
            </div>
        </div>
        <div class="row mt-2">
            <div class="col">
                <p id="message-content-type" class="label">Message Content Type</p>
                <p aria-labelledby="message-content-type">{{ selected.contentType }}</p>
            </div>
            
        </div>
        <div class="row mt-2" :key="selected.name">
            <ul class="nav nav-pills tab-sm" role="tablist">
                <li class="nav-link" :class="selected.key ? '' : 'disabled'" id="tab-config-schemas-key" data-bs-toggle="pill" data-bs-target="#tabpanel-config-schemas-key" type="button" role="tab" aria-controls="tabpanel-config-schemas-key" aria-selected="false">Key</li>
                <li class="nav-link active" id="tab-config-schemas-message" data-bs-toggle="pill" data-bs-target="#tabpanel-config-schemas-message" type="button" role="tab" aria-controls="tabpanel-config-schemas-message" aria-selected="true">Value</li>
                <li v-if="selected.bindings" class="nav-link" id="tab-config-schemas-bindings" data-bs-toggle="pill" data-bs-target="#tabpanel-config-schemas-bindings" type="button" role="tab" aria-controls="tabpanel-config-schemas-bindings" aria-selected="false">Bindings</li>
            </ul>

            <div class="tab-content" id="tab-config-schemas">
                <div class="tab-pane fade" id="tabpanel-config-schemas-key" role="tabpanel" v-if="selected.key" aria-labelledby="tab-config-schemas-key">
                    <source-view :source="{ preview: { content: JSON.stringify(selected.key.schema), contentType: 'application/json' } }" :hide-content-type="true" />
                </div>
                <div class="tab-pane fade show active" id="tabpanel-config-schemas-message" role="tabpanel" aria-labelledby="tab-config-schemas-message">
                    <section aria-label="Schema">
                        <source-view :source="{ preview: {content: formatSchema(selected.payload), contentType: 'application/json' } }" :hide-content-type="true" :height="500" class="mb-2" :filename="topic.name+'-message.json'" />
                        <div class="row">
                            <div class="col-auto pe-2 mt-1">
                                <schema-expand :schema="selected.payload" :title="'Value - '+topic.name" :source="{filename: topic.name+'-message.json'}" />
                            </div>
                            <div class="col-auto pe-2 mt-1">
                                <schema-validate :title="'Value Validator - '+topic.name" :schema="selected.payload" :source="source" :example="{ path: examplePath }"/>
                            </div>
                        </div>
                    </section>
                </div>
                <div class="tab-pane fade" id="tabpanel-config-schemas-bindings" role="tabpanel" v-if="selected.bindings" aria-labelledby="tab-config-schemas-bindings">
                    <div class="table-responsive-sm">
                        <table class="table dataTable" aria-label="Message Bindings">
                            <thead>
                                <tr>
                                    <th scope="col" class="text-left col-4">Name</th>
                                    <th scope="col" class="text-left col">Value</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr v-for="[name, value] in sortedEntries(selected.bindings)" :key="name">
                                    <td>{{ name }}</td>
                                    <td>{{ formatBindingValue(value) }}</td>
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>

<style scoped>
.tab-pane {
    padding: 0;
}
</style>