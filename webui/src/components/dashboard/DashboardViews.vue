<script setup lang="ts">
import Search from './Search.vue'
import ProtocolMetricTiles from './ProtocolMetricTiles.vue'
import Overview from './overview/Overview.vue'

import HttpServicesCard from './http/HttpServicesCard.vue'
import HttpService from './http/HttpService.vue'
import HttpRequests from './http/Requests.vue'

import KafkaClustersCard from './kafka/KafkaServicesCard.vue'
import KafkaService from './kafka/KafkaService.vue'
import KafkaMessages from '@/components/dashboard/kafka/KafkaMessages.vue'

import LdapServicesCard from '@/components/dashboard/ldap/LdapServicesCard.vue'
import LdapService from './ldap/Service.vue'
import LdapRequests from '@/components/dashboard/ldap/Requests.vue'

import MailServicesCard from './mail/MailServicesCard.vue'
import MailService from './mail/Service.vue'
import Mails from '@/components/dashboard/mail/Mails.vue'

import MqttClustersCard from './mqtt/MqttServicesCard.vue'
import MqttService from './mqtt/MqttService.vue'
import MqttMessages from '@/components/dashboard/mqtt/MqttMessages.vue'

import WebsocketServicesCard from './websocket/WebsocketServicesCard.vue'
import WebsocketMessages from '@/components/dashboard/websocket/WebsocketMessages.vue'

import Breadcrumb from './Breadcrumb.vue'

import JobsPage from '@/components/dashboard/job/JobsPage.vue'
import Job from '@/components/dashboard/job/Job.vue'
import Timeline from '@/components/dashboard/timeline/Timeline.vue'
import ConfigsView from '@/components/dashboard/configs/ConfigsView.vue'
import FakerExplorer from '@/components/dashboard/faker/FakerExplorer.vue'
import SystemView from '@/components/dashboard/system/SystemView.vue'
// loaded on the route only, the editor of the playground is large
const PlaygroundView = defineAsyncComponent(() => import('@/components/dashboard/playground/PlaygroundView.vue'))

import WebsocketService from '@/components/dashboard/websocket/WebsocketService.vue'

import { getRouteName } from '@/composables/dashboard'
import { isSystemRoute } from '@/composables/system-sides'
import type { AppInfo } from '@/types/dashboard'
import { outsideServiceBreadcrumb, provideBreadcrumb } from '@/composables/breadcrumb'
import { computed, defineAsyncComponent, type PropType } from 'vue'
import { useRoute } from 'vue-router'

const props = defineProps({
    appInfo: { type: Object as PropType<AppInfo>, required: true },
})

// Job adds its tail; the service views provide their own breadcrumb below this one.
const route = useRoute()
const tail = provideBreadcrumb()
const breadcrumb = computed(() => [...outsideServiceBreadcrumb(route), ...tail.value])

function isServiceAvailable(service: string): boolean {
    if (!props.appInfo.activeServices) {
        return false
    }
    return props.appInfo.activeServices.includes(service)
}
</script>

<template>
    <Breadcrumb :items="breadcrumb" />
    <div v-if="$route.name === getRouteName('dashboard').value">
        <overview :app-info="appInfo" />
    </div>

    <div v-if="$route.name === getRouteName('http').value">
        <protocol-metric-tiles v-if="isServiceAvailable('http')" type="http" />
        <http-services-card v-if="isServiceAvailable('http')" />
        <div class="card-group">
            <http-requests />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('httpLog').value">
        <div class="card-group">
            <http-requests />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('kafkaLog').value">
        <div class="card-group">
            <kafka-messages />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('kafka').value">
        <protocol-metric-tiles v-if="isServiceAvailable('kafka')" type="kafka" />
        <kafka-clusters-card v-if="isServiceAvailable('kafka')" />
        <div class="card-group" v-if="isServiceAvailable('kafka')">
            <kafka-messages />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('mqttLog').value">
        <div class="card-group">
            <mqtt-messages />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('mqtt').value">
        <protocol-metric-tiles v-if="isServiceAvailable('mqtt')" type="mqtt" />
        <mqtt-clusters-card v-if="isServiceAvailable('mqtt')" />
        <div class="card-group" v-if="isServiceAvailable('mqtt')">
            <mqtt-messages />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('websocketLog').value">
        <div class="card-group">
            <websocket-messages />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('websocket').value">
        <protocol-metric-tiles v-if="isServiceAvailable('websocket')" type="websocket" />
        <websocket-services-card v-if="isServiceAvailable('websocket')" />
        <div class="card-group" v-if="isServiceAvailable('websocket')">
            <websocket-messages />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('mail').value">
        <protocol-metric-tiles v-if="isServiceAvailable('mail')" type="mail" />
        <mail-services-card v-if="isServiceAvailable('mail')" />
        <div class="card-group">
            <mails />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('mailLog').value">
        <div class="card-group">
            <mails />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('ldapLog').value">
        <div class="card-group">
            <ldap-requests />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('ldap').value">
        <protocol-metric-tiles v-if="isServiceAvailable('ldap')" type="ldap" />
        <ldap-services-card v-if="isServiceAvailable('ldap')" />
        <div class="card-group">
            <ldap-requests />
        </div>
    </div>

    <jobs-page v-if="$route.name === getRouteName('jobs').value" />

    <div v-if="$route.name === getRouteName('job').value">
        <job />
    </div>

    <timeline v-if="$route.name === getRouteName('timeline').value" />

    <!-- one element for both routes, so that the list stays mounted -->
    <configs-view v-if="[getRouteName('configs').value, getRouteName('config').value].includes($route.name as string)" />
    <!-- one element for the overview, the stores and the startup values -->
    <system-view v-if="isSystemRoute($route.name)" />
    <faker-explorer v-if="$route.name === getRouteName('faker').value" />
    <!-- one element for both routes, the start page and a script -->
    <playground-view v-if="[getRouteName('playground').value, getRouteName('playgroundScript').value].includes($route.name as string)" :enabled="appInfo.playground.enabled" />

    <search v-if="$route.name === getRouteName('search').value" />

    <http-service v-if="$route.meta.service === 'http'" />
    <kafka-service v-if="$route.meta.service === 'kafka'" />
    <mqtt-service v-if="$route.meta.service === 'mqtt'" />
    <websocket-service v-if="$route.meta.service === 'websocket'" />
    <mail-service v-if="$route.meta.service === 'mail'" />
    <ldap-service v-if="$route.meta.service === 'ldap'" />
</template>
