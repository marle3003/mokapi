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
import ConfigCard from '@/components/dashboard/ConfigCard.vue'
import FakerExplorer from '@/components/dashboard/faker/FakerExplorer.vue'
// loaded on the route only, the editor of the playground is large
const PlaygroundView = defineAsyncComponent(() => import('@/components/dashboard/playground/PlaygroundView.vue'))

import Config from '@/components/dashboard/Config.vue'
import WebsocketService from '@/components/dashboard/websocket/WebsocketService.vue'

import { getRouteName } from '@/composables/dashboard'
import type { AppInfo } from '@/types/dashboard'
import { outsideServiceBreadcrumb, provideBreadcrumb } from '@/composables/breadcrumb'
import { computed, defineAsyncComponent, type PropType } from 'vue'
import { useRoute } from 'vue-router'

const props = defineProps({
    appInfo: { type: Object as PropType<AppInfo>, required: true },
})

// Job and Config add their tail; the service views provide their own breadcrumb below this one.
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
        <div class="card-group" v-if="isServiceAvailable('http')">
            <http-services-card />
        </div>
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
        <div class="card-group" v-if="isServiceAvailable('kafka')">
            <kafka-clusters-card />
        </div>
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
        <div class="card-group" v-if="isServiceAvailable('mqtt')">
            <mqtt-clusters-card />
        </div>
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
        <div class="card-group" v-if="isServiceAvailable('websocket')">
            <websocket-services-card />
        </div>
        <div class="card-group" v-if="isServiceAvailable('websocket')">
            <websocket-messages />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('mail').value">
        <protocol-metric-tiles v-if="isServiceAvailable('mail')" type="mail" />
        <div class="card-group" v-if="isServiceAvailable('mail')">
            <mail-services-card />
        </div>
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
        <div class="card-group" v-if="isServiceAvailable('ldap')">
            <ldap-services-card />
        </div>
        <div class="card-group">
            <ldap-requests />
        </div>
    </div>

    <div v-if="$route.name === getRouteName('jobs').value">
        <jobs-page />
    </div>

    <div v-if="$route.name === getRouteName('job').value">
        <job />
    </div>

    <div v-if="$route.name === getRouteName('timeline').value" class="card-group">
        <timeline />
    </div>

    <div v-if="$route.name === getRouteName('configs').value">
        <div class="card-group">
            <config-card />
        </div>
    </div>
    <faker-explorer v-if="$route.name === getRouteName('faker').value" />
    <playground-view v-if="$route.name === getRouteName('playground').value" :enabled="appInfo.playground.enabled" />

    <div v-if="$route.name === getRouteName('search').value">
        <search v-if="$route.name === 'search'"></search>
    </div>

    <http-service v-if="$route.meta.service === 'http'" />
    <kafka-service v-if="$route.meta.service === 'kafka'" />
    <mqtt-service v-if="$route.meta.service === 'mqtt'" />
    <websocket-service v-if="$route.meta.service === 'websocket'" />
    <mail-service v-if="$route.meta.service === 'mail'" />
    <ldap-service v-if="$route.meta.service === 'ldap'" />
    <config v-if="$route.name === getRouteName('config').value"></config>
</template>
