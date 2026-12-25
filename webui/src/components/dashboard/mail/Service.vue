<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import Servers from './Servers.vue'
import Mailboxes from './Mailboxes.vue'
import Settings from './Settings.vue'
import ServiceInfoCard from '../ServiceInfoCard.vue'
import ServiceTabs from '../ServiceTabs.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import Mails from './Mails.vue'
import Mail from './Mail.vue'
import Rules from './Rules.vue'
import Configs from '../Configs.vue'
import Mailbox from './Mailbox.vue'
import { getRouteName } from '@/composables/dashboard';
import type { ServiceTab } from '@/composables/service-tabs'
import { useService } from '@/composables/service.ts'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import Breadcrumb from '../Breadcrumb.vue'

const route = useRoute()
const { service, serviceName, loadState, retry, onServicePage } = useService<MailService>('mail')

const tabs = computed<ServiceTab[]>(() => [
  { id: 'mailboxes', label: 'Mailboxes', count: service.value?.mailboxes?.length ?? 0 },
  { id: 'mails', label: 'Mails' },
  { id: 'servers', label: 'Servers' },
  ...(service.value?.rules?.length ? [{ id: 'rules', label: 'Rules' }] : []),
  { id: 'settings', label: 'Settings' },
  { id: 'configs', label: 'Configs' },
])

const tail = provideBreadcrumb()
const breadcrumb = computed<BreadcrumbItem[]>(() =>
  [...serviceBreadcrumb('mail', service.value?.name, route), ...tail.value])
</script>

<template>
  <Breadcrumb :items="breadcrumb" />

  <service-load-notice v-if="onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

  <div v-if="$route.name == getRouteName('mailService').value && service != null">
      <service-info-card :service="service" type="Mail" />

      <service-tabs :tabs="tabs" selection-key="message">
        <template #mailboxes>
          <mailboxes :service="service" />
        </template>
        <template #mails>
          <div class="d-flex justify-content-end mb-2">
            <router-link :to="{ name: getRouteName('mailServiceLog').value, params: { service: service.name }, query: { refresh: route.query.refresh } }">
              Open as tab
            </router-link>
          </div>
          <div class="card-group">
            <mails :service="service" />
          </div>
        </template>
        <template #servers>
          <servers :service="service" />
        </template>
        <template #rules>
          <rules :rules="service.rules!" />
        </template>
        <template #settings>
          <settings :settings="service.settings" />
        </template>
        <template #configs>
          <configs :configs="service.configs" />
        </template>
      </service-tabs>
  </div>
  <div class="card-group" v-if="$route.name == getRouteName('mailServiceLog').value && service != null">
    <mails :service="service" />
  </div>
  <Mailbox v-if="$route.name === getRouteName('smtpMailbox').value && service" :service="service" :mailbox-name="$route.params.name!.toString()" />
  
  <mail v-if="$route.name == getRouteName('smtpMail').value"></mail>
</template>