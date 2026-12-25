<script setup lang="ts">
import { usePrettyDates } from '@/composables/usePrettyDate'
import { useRoute } from '@/router'
import { orDash, recipients } from '@/composables/mail'
import MailAddresses from './MailAddresses.vue'
import MailStatusBadge from './MailStatusBadge.vue'
import DetailFact from '../../DetailFact.vue'
import DetailHeader from '../../DetailHeader.vue'

// The head of a mail. The full view shows the mail it loaded (`mail`), the detail panel the event
// (`event`, `data`), which also tells a rejected mail and one that is not stored anymore.
defineProps<{
    mail?: Message
    event?: ServiceEvent
    data?: SmtpEventData
}>()

const { format } = usePrettyDates()
const route = useRoute()
</script>

<template>
  <detail-header v-if="mail" kind="Subject" :name="orDash(mail.data.subject)" type="Mail">
    <detail-fact label="Service">
      <router-link :to="route.service(mail.service, 'mail')">{{ mail.service }}</router-link>
    </detail-fact>
    <detail-fact label="Date">{{ format(mail.data.date) }}</detail-fact>
    <mail-addresses label="From" :addresses="mail.data.from" />
    <mail-addresses label="To" :addresses="mail.data.to" />
    <mail-addresses label="Cc" :addresses="mail.data.cc" />
    <mail-addresses label="Bcc" :addresses="mail.data.bcc" />
  </detail-header>
  <template v-else-if="event && data">
    <div class="row mb-2">
      <div class="col-10 header">
        <p class="label">Subject</p>
        <p>{{ orDash(data.subject) }}</p>
      </div>
      <div class="col">
        <p class="label">Time</p>
        <p>{{ format(event.time) }}</p>
      </div>
    </div>
    <div class="row mb-2">
      <div class="col-3">
        <p class="label">Status</p>
        <p><mail-status-badge :data="data" /></p>
      </div>
      <div class="col">
        <p class="label">From</p>
        <p>{{ orDash(data.from) }}</p>
      </div>
      <div class="col">
        <p class="label">To</p>
        <p>{{ recipients(data.to) }}</p>
      </div>
    </div>
  </template>
</template>
