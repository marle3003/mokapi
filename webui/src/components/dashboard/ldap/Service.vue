<script setup lang="ts">
import { useRoute } from 'vue-router'
import Servers from './Server.vue'
import ServiceFacts from '../service/ServiceFacts.vue'
import ServiceHeader from '../service/ServiceHeader.vue'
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
import { sidesOf } from '@/composables/service-sides'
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

// the service has no breadcrumb, like the services with two sides: its name is the header
const framed = computed(() => sidesOf(route) !== undefined)

const tail = provideBreadcrumb()
const breadcrumb = computed<BreadcrumbItem[]>(() =>
  [...serviceBreadcrumb('ldap', service.value?.name, route), ...tail.value])
</script>

<template>
  <Breadcrumb v-if="!framed" :items="breadcrumb" />

  <service-load-notice v-if="onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

  <div v-if="$route.name == getRouteName('ldapService').value && service != null">
      <!-- LDAP has no list with an entry beside it yet: the header and the facts, then its tabs as before -->
      <service-header type="LDAP" :name="service.name" />
      <service-facts :service="service" class="ldap-facts" />
      <service-tabs :tabs="tabs" selection-key="request" class="ldap-tabs">
        <template #requests>
          <div class="d-flex justify-content-end mb-2">
            <router-link :to="{ name: getRouteName('ldapServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
              Open as tab
            </router-link>
          </div>
          <ldap-requests :service="service" />
        </template>
        <template #servers>
          <servers :service="service" />
        </template>
        <template #configs>
          <configs :configs="service.configs" />
        </template>
      </service-tabs>
  </div>
  <ldap-requests v-if="$route.name == getRouteName('ldapServiceLog').value && service != null" :service="service" />
  <request v-if="$route.name == getRouteName('ldapRequest').value"></request>
</template>

<style scoped>
.ldap-facts {
  margin-top: .5rem;
}
.ldap-tabs {
  margin-top: 1rem;
}
</style>
