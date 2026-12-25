<script setup lang="ts">
import { useRoute } from 'vue-router'
import Servers from './Server.vue'
import ServiceInfoCard from '../ServiceInfoCard.vue'
import ServiceTabs from '../ServiceTabs.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import LdapRequests from './Requests.vue'
import Configs from '../Configs.vue'
import Request from './Request.vue'
import { getRouteName } from '@/composables/dashboard';
import type { ServiceTab } from '@/composables/service-tabs'
import '@/assets/ldap.css'
import { useService } from '@/composables/service.ts'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { computed } from 'vue'
import Breadcrumb from '../Breadcrumb.vue'

const route = useRoute();
const { service, serviceName, loadState, retry, onServicePage } = useService<LdapService>('ldap')

// the first tab is the log, it has no count
const tabs: ServiceTab[] = [
  { id: 'requests', label: 'Requests' },
  { id: 'servers', label: 'Servers' },
  { id: 'configs', label: 'Configs' },
]

const tail = provideBreadcrumb()
const breadcrumb = computed<BreadcrumbItem[]>(() =>
  [...serviceBreadcrumb('ldap', service.value?.name, route), ...tail.value])
</script>

<template>
  <Breadcrumb :items="breadcrumb" />

  <service-load-notice v-if="onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

  <div v-if="$route.name == getRouteName('ldapService').value && service != null">
      <service-info-card :service="service" type="LDAP" />
      <service-tabs :tabs="tabs" selection-key="request">
        <template #requests>
          <div class="d-flex justify-content-end mb-2">
            <router-link :to="{ name: getRouteName('ldapServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
              Open as tab
            </router-link>
          </div>
          <div class="card-group">
            <ldap-requests :service="service" />
          </div>
        </template>
        <template #servers>
          <servers :service="service" />
        </template>
        <template #configs>
          <configs :configs="service.configs" />
        </template>
      </service-tabs>
  </div>
  <div class="card-group" v-if="$route.name == getRouteName('ldapServiceLog').value && service != null">
    <ldap-requests :service="service" />
  </div>
  <request v-if="$route.name == getRouteName('ldapRequest').value"></request>
</template>
