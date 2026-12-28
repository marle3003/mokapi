<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { resolveEndpoint, serviceErrors, useSelectedMethod } from '@/composables/http-path'
import { useRequestEvent } from '@/composables/request-event'
import { openAsTabLocation, protocolLabel } from '@/composables/search'
import { eventSubject, serviceOf } from '@/composables/search-detail'
import { searchKeyOf } from '@/composables/search-key'
import { useServiceByName } from '@/composables/service'
import type { SearchView } from '@/composables/use-search'
import { useTabs } from '@/composables/use-tabs'
import DetailHeader from '../DetailHeader.vue'
import DetailLoadNotice from '../DetailLoadNotice.vue'
import DetailNotFound from '../DetailNotFound.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import StateMessage from '../StateMessage.vue'
import HttpPath from '../http/HttpPath.vue'
import KafkaTopic from '../kafka/KafkaTopic.vue'
import LdapEntry from '../ldap/LdapEntry.vue'
import EventPanel from '../log/EventPanel.vue'
import Mailbox from '../mail/Mailbox.vue'
import MqttTopic from '../mqtt/MqttTopic.vue'
import DetailSide from '../service/DetailSide.vue'
import ServiceOverview from '../service/ServiceOverview.vue'
import WebsocketChannel from '../websocket/WebsocketChannel.vue'
import LogEntryView from './LogEntryView.vue'
import SearchFile from './SearchFile.vue'

// The right side of the search: the view that the dashboard has for the selected result, not a new one. An event shows the
// detail panel of its log, a path the path view, a topic its view and so on. Previous, Next and Open as tab are above it.
// Links and logs inside of these views work as they do everywhere, except that a log opens the page of a request (role `link`):
// the search has no third column for a request.
//
// A view that reads its name or id once is keyed by it, so another result mounts it again. The buttons stay mounted
// while the user steps, so they keep the focus.
const props = defineProps<{
    search: SearchView
    // there is room for one side only: the button back leads to the results
    single: boolean
}>()
const { selectedKey, selectedTarget: target, selectedItem: item, neighbours, state, step, select, selectionLocation } = props.search

const router = useRouter()
const { openInNewTab } = useTabs()

// The event is loaded by its id: a link to a result that isn't on the page has nothing else, and the store may have lost the event
// of a listed result since the answer. The panel asks for the same event, so it is one request. The event of the list shows the
// panel at once, while this one is on its way.
const eventId = computed(() => target.value?.kind === 'event' ? target.value.id : undefined)
const loadedEvent = useRequestEvent<unknown>(eventId)
const event = computed(() => loadedEvent.event.value ?? item.value?.event)
const eventGone = computed(() => loadedEvent.state.value.status === 'notFound')
const eventName = computed(() => target.value?.kind === 'event'
    ? eventSubject(target.value.namespace, item.value?.params['traits.type'] ?? event.value?.traits.type)
    : '')

// The service of a path, topic or mailbox, and the overview of a service
const serviceName = computed(() => serviceOf(target.value))
const { service, loadState, retry: retryService } = useServiceByName<Service>(() => serviceName.value?.type ?? 'http', () => serviceName.value?.name)

// The path view shows the method of the key, or the first one. The buttons lead to the key of the other method.
const endpoint = computed(() => {
    const t = target.value
    return t?.kind === 'path'
        ? resolveEndpoint((service.value as HttpService | undefined)?.paths, [...t.path.substring(1).split('/'), ...(t.method ? [t.method.toLowerCase()] : [])])
        : undefined
})
const endpointPath = computed(() => endpoint.value && 'path' in endpoint.value ? endpoint.value.path : undefined)
const { methods, selected: selectedMethod } = useSelectedMethod(
    () => endpointPath.value?.operations,
    () => endpoint.value && 'method' in endpoint.value ? endpoint.value.method : undefined,
    () => endpointPath.value?.path,
)
const methodTarget = (method: string) => selectionLocation(searchKeyOf({
    kind: 'path', service: serviceName.value!.name, path: endpointPath.value!.path, method: method.toUpperCase(),
}))

// an event that is gone has no page
const openAsTab = computed(() => target.value && !eventGone.value ? openAsTabLocation(target.value, event.value) : undefined)
const openAsTabHref = computed(() => openAsTab.value ? router.resolve(openAsTab.value).href : undefined)

// a new tab also if the page is open already, the Search tab stays as it is
function openAsNewTab(e: MouseEvent) {
    e.preventDefault()
    void openInNewTab(router.resolve(openAsTab.value!).fullPath)
}

const steps: { direction: 'previous' | 'next', text: string, title: string }[] = [
    { direction: 'previous', text: 'Previous', title: 'Previous (arrow up)' },
    { direction: 'next', text: 'Next', title: 'Next (arrow down)' },
]
</script>

<template>
    <detail-side label="Result" :back-label="single ? 'Results' : undefined" log-role="link" @back="select(undefined)">
        <!-- before there is a list there is nothing to ask for -->
        <template v-if="selectedKey === undefined">
            <state-message v-if="state.kind === 'results'" title="Select a result">
                <p>It opens here, the list stays.</p>
            </state-message>
        </template>

        <state-message v-else-if="!target" title="No such result">
            <p>The address does not name a result of the search.</p>
        </state-message>

        <template v-else>
            <div class="search-detail-actions">
                <!-- not `disabled`: the button keeps the keyboard focus at the end of the list -->
                <button v-for="s in steps" :key="s.direction" type="button" class="btn btn-outline-secondary btn-compact"
                    :class="{ disabled: !neighbours[s.direction] }" :aria-disabled="neighbours[s.direction] ? undefined : 'true'"
                    :title="s.title" @click="neighbours[s.direction] && step(s.direction)">
                    {{ s.text }}
                </button>
                <a v-if="openAsTabHref" :href="openAsTabHref" class="btn btn-outline-secondary btn-compact search-open-tab" @click="openAsNewTab">
                    <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i> Open as tab
                </a>
            </div>

            <template v-if="target.kind === 'event'">
                <detail-load-notice v-if="!event" :state="loadedEvent.state.value" :subject="eventName" event @retry="loadedEvent.retry" />
                <log-entry-view v-else-if="event.traits.type === 'log'" :key="event.id" :event="event" />
                <event-panel v-else :key="event.id" :event="event" embedded hide-full-details />
            </template>

            <search-file v-else-if="target.kind === 'config'" :key="target.id" :id="target.id" />

            <ldap-entry v-else-if="target.kind === 'entry' && target.protocol === 'ldap'" :key="`${target.service}/${target.name}`"
                :service="target.service" :dn="target.name" />

            <template v-else>
                <service-load-notice v-if="loadState.status !== 'ready'" :state="loadState" :service-name="target.service"
                    :has-service="service != null" @retry="retryService" />

                <template v-if="service">
                    <template v-if="target.kind === 'service'">
                        <detail-header kind="API" :name="service.name" :type="protocolLabel(target.protocol)" />
                        <service-overview :type="target.protocol" :service="service"
                            :errors="target.protocol === 'http' ? serviceErrors((service as HttpService).paths) : undefined" />
                    </template>

                    <template v-else-if="target.kind === 'path'">
                        <http-path v-if="endpointPath" :key="endpointPath.path" :service="service as HttpService" :path="endpointPath" :methods="methods"
                            :selected="selectedMethod" :method-target="methodTarget" />
                        <detail-not-found v-else-if="endpoint && 'notFound' in endpoint" :subject="endpoint.notFound" />
                    </template>

                    <template v-else-if="target.kind === 'entry'">
                        <kafka-topic v-if="target.protocol === 'kafka'" :key="target.name" :service="service as KafkaService" :name="target.name" />
                        <mqtt-topic v-else-if="target.protocol === 'mqtt'" :key="target.name" :service="service as MqttService" :name="target.name" />
                        <websocket-channel v-else-if="target.protocol === 'websocket'" :key="target.name" :service="service as WebsocketService"
                            :name="target.name" />
                        <mailbox v-else-if="target.protocol === 'mail'" :key="target.name" :service="service as MailService" :mailbox-name="target.name" />
                    </template>
                </template>
            </template>
        </template>
    </detail-side>
</template>
