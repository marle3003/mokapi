<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import Servers from './Server.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import ServiceOverview from '../service/ServiceOverview.vue'
import ServiceSides from '../service/ServiceSides.vue'
import LdapRequests from './Requests.vue'
import Configs from '../Configs.vue'
import Request from './Request.vue'
import { getRouteName } from '@/composables/dashboard';
import type { ServiceTab } from '@/composables/service-tabs'
import '@/assets/ldap.css'
import { useService } from '@/composables/service.ts'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { sidesOf } from '@/composables/service-sides'
import Breadcrumb from '../Breadcrumb.vue'

const route = useRoute();
const { service, serviceName, loadState, retry, onServicePage } = useService<LdapService>('ldap')

// the first tab is the log, it has no count
const tabs: ServiceTab[] = [
  { id: 'requests', label: 'Requests' },
  { id: 'servers', label: 'Servers' },
  { id: 'configs', label: 'Configs' },
]

// the service has no breadcrumb, its name is the header on the left
const framed = computed(() => sidesOf(route) !== undefined)

const tail = provideBreadcrumb()
const breadcrumb = computed<BreadcrumbItem[]>(() =>
  [...serviceBreadcrumb('ldap', service.value?.name, route), ...tail.value])
</script>

<template>
  <Breadcrumb v-if="!framed" :items="breadcrumb" />

  <service-load-notice v-if="!framed && onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

  <!-- LDAP has no entries: the log is on the left, the overview on the right until a request is selected -->
  <service-sides v-if="framed" type-label="LDAP" :service-name="serviceName" :service="service" :load-state="loadState" :tabs="tabs"
    selection-key="request" :side-tabs="['requests']" :log-tabs="['requests']" @retry="retry">
    <template #requests>
      <ldap-requests :service="service!" />
    </template>
    <template #servers>
      <servers :service="service!" />
    </template>
    <template #configs>
      <configs :configs="service!.configs" />
    </template>

    <template #overview>
      <service-overview type="ldap" :service="service!" />
    </template>
  </service-sides>

  <ldap-requests v-if="$route.name == getRouteName('ldapServiceLog').value && service != null" :service="service" />
  <request v-if="$route.name == getRouteName('ldapRequest').value"></request>
</template>
