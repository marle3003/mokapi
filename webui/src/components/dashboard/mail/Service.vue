<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import Servers from './Servers.vue'
import Settings from './Settings.vue'
import ServiceLoadNotice from '../ServiceLoadNotice.vue'
import EntryList from '../service/EntryList.vue'
import ServiceOverview from '../service/ServiceOverview.vue'
import ServiceSides from '../service/ServiceSides.vue'
import Mails from './Mails.vue'
import Mail from './Mail.vue'
import Rules from './Rules.vue'
import Configs from '../Configs.vue'
import Mailbox from './Mailbox.vue'
import { getRouteName } from '@/composables/dashboard';
import type { ServiceTab } from '@/composables/service-tabs'
import { useService } from '@/composables/service.ts'
import { provideBreadcrumb, serviceBreadcrumb } from '@/composables/breadcrumb.ts'
import { mailboxEntries, useEntryList, type ListEntry } from '@/composables/entry-list'
import { sidesOf } from '@/composables/service-sides'
import Breadcrumb from '../Breadcrumb.vue'

const route = useRoute()
const { service, serviceName, loadState, retry, onServicePage } = useService<MailService>('mail')
const sides = computed(() => sidesOf(route))
const framed = computed(() => sides.value !== undefined)

const tabs = computed<ServiceTab[]>(() => [
  { id: 'mailboxes', label: 'Mailboxes', count: service.value?.mailboxes?.length ?? 0 },
  { id: 'mails', label: 'Mails' },
  { id: 'servers', label: 'Servers' },
  ...(service.value?.rules?.length ? [{ id: 'rules', label: 'Rules' }] : []),
  { id: 'settings', label: 'Settings' },
  { id: 'configs', label: 'Configs' },
])

// where the list of the frame is: the filter stays while the service is open, also in another tab
const mailboxList = useEntryList(() => service.value && mailboxEntries(service.value), entry => entry, `mail-${serviceName.value}`)

const mailboxTo = (entry: ListEntry) => ({ name: getRouteName('smtpMailbox').value, params: { service: serviceName.value, name: entry.name } })

const tail = provideBreadcrumb()
const breadcrumb = computed<BreadcrumbItem[]>(() =>
  [...serviceBreadcrumb('mail', service.value?.name, route), ...tail.value])
</script>

<template>
  <!-- the frame has no breadcrumb: the service is beside the mailbox -->
  <Breadcrumb v-if="!framed" :items="breadcrumb" />

  <service-load-notice v-if="!framed && onServicePage" :state="loadState" :service-name="serviceName" :has-service="service != null" @retry="retry" />

  <service-sides v-if="framed" type-label="Mail" :service-name="serviceName" :service="service" :load-state="loadState" :tabs="tabs"
    selection-key="message" :side-tabs="['mailboxes']" :entry-key="sides?.entry" @retry="retry">
    <template #mailboxes="{ position }">
      <entry-list v-model:scroll-top="position.scrollTop" v-model:focused="position.focused" :list="mailboxList" kind="mailboxes"
        :current="sides?.entry" :to="mailboxTo" />
    </template>
    <template #mails>
      <div class="d-flex justify-content-end mb-2">
        <router-link :to="{ name: getRouteName('mailServiceLog').value, params: { service: service!.name }, query: { refresh: route.query.refresh } }">
          Open as tab
        </router-link>
      </div>
      <mails :service="service!" />
    </template>
    <template #servers>
      <servers :service="service!" />
    </template>
    <template #rules>
      <rules :rules="service!.rules!" />
    </template>
    <template #settings>
      <settings :settings="service!.settings" />
    </template>
    <template #configs>
      <configs :configs="service!.configs" />
    </template>

    <template #entry>
      <mailbox v-if="service && sides?.entry" :service="service" :mailbox-name="sides.entry" />
    </template>
    <template #overview>
      <service-overview type="mail" :service="service!" />
    </template>
  </service-sides>

  <mails v-if="$route.name == getRouteName('mailServiceLog').value && service != null" :service="service" />

  <mail v-if="$route.name == getRouteName('smtpMail').value"></mail>
</template>
