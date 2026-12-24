<script setup lang="ts">
import { computed } from 'vue'
import { usePrettyBytes } from '@/composables/usePrettyBytes'
import { formatClock, usePrettyDates } from '@/composables/usePrettyDate'
import { usePrettyHttp } from '@/composables/http'
import { useHttpRequestLinks } from '@/composables/http-request-links'
import { describeEventOverride } from '@/composables/http-override'
import { scriptErrorStatus, shortDuration, statusTone } from '@/composables/http-request-row'
import { responseSentence } from '@/composables/http-trace'
import { failureTone } from '@/composables/overview'
import ScriptName from '../../ScriptName.vue'

// The head of the detail panel of a request or webhook call: what was asked, what came back and
// why, and where to go from there. The "Full details" page has RequestInfoCard instead.
const props = defineProps<{ event: ServiceEvent }>()

const { format: formatBytes } = usePrettyBytes()
const { formatStatusCode } = usePrettyHttp()
const { format } = usePrettyDates()
const data = computed(() => props.event.data as HttpEventData)
const failure = computed(() => props.event.failure)
const sentence = computed(() => failure.value ? undefined : responseSentence(data.value))

// The box of a failure already names the status. A script error is the exception: the client got
// a response of its own.
const status = computed(() => {
    const response = data.value.response
    if (!response || (failure.value && failure.value.status !== scriptErrorStatus)) {
        return undefined
    }
    return { text: formatStatusCode(response.statusCode.toString()), tone: statusTone(response.statusCode) }
})
const time = computed(() => formatClock(props.event.time, Date.now()))
const date = computed(() => format(props.event.time))

const { webhookRoute, operationRoute, apiRoute, scriptLink } = useHttpRequestLinks(() => props.event)
const isWebhook = computed(() => !!props.event.traits.webhook)
const hasLinks = computed(() => !!(apiRoute.value || operationRoute.value || webhookRoute.value || scriptLink.value
    || data.value.override || data.value.deprecated))
</script>

<template>
    <div>
        <h3 class="problem-heading request-url">
            <span class="badge operation" :class="data.request.method.toLowerCase()">{{ data.request.method }}</span>
            {{ data.request.url }}
        </h3>
        <p class="request-facts">
            <span v-if="status" :class="status.tone && ['problem-status', status.tone]">{{ status.text }}</span>
            <span title="Duration">{{ shortDuration(data) }}</span>
            <span v-if="data.response" title="Response size">{{ formatBytes(data.response.size) }}</span>
            <span :title="date">{{ time }}</span>
            <span v-if="!isWebhook && data.clientIP" title="Client IP">from {{ data.clientIP }}</span>
        </p>

        <div v-if="failure" class="problem-why" :class="failureTone(failure.status)">
            <strong>{{ failure.status }}</strong>
            <p>{{ failure.reason }}</p>
        </div>
        <p v-else-if="sentence" class="request-how">{{ sentence }}</p>

        <dl v-if="hasLinks" class="problem-facts request-links">
            <div v-if="webhookRoute">
                <dt>Webhook</dt>
                <dd>
                    <router-link class="request-url" :to="webhookRoute">
                        <span class="badge operation" :class="event.traits.method.toLowerCase()">{{ event.traits.method }}</span>
                        {{ event.traits.webhook }}
                    </router-link>
                </dd>
            </div>
            <div v-if="scriptLink">
                <dt>Script</dt>
                <dd><router-link :to="scriptLink.to"><script-name :name="scriptLink.name" /></router-link></dd>
            </div>
            <div v-if="operationRoute || apiRoute">
                <dt>Operation</dt>
                <dd v-if="operationRoute">
                    <router-link class="request-url" :to="operationRoute">
                        <span class="badge operation" :class="event.traits.method.toLowerCase()">{{ event.traits.method }}</span>
                        {{ event.traits.path }}
                    </router-link>
                </dd>
                <dd v-else>none matches, see <router-link :to="apiRoute!">all paths</router-link></dd>
            </div>
            <div v-if="apiRoute">
                <dt>API</dt>
                <dd><router-link :to="apiRoute">{{ event.traits.name }}</router-link></dd>
            </div>
            <div v-if="data.override">
                <dt>Override</dt>
                <dd data-testid="override">{{ describeEventOverride(data.override) }}</dd>
            </div>
            <div v-if="data.deprecated">
                <dt>Warning</dt>
                <dd><i class="bi bi-exclamation-triangle-fill yellow" aria-hidden="true"></i> Deprecated</dd>
            </div>
        </dl>
    </div>
</template>
