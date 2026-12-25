<script setup lang="ts">
import { useRouter } from 'vue-router';
import {  onUnmounted, type PropType } from 'vue';
import { usePrettyDates } from "@/composables/usePrettyDate";
import DetailFact from '../DetailFact.vue';
import DetailHeader from '../DetailHeader.vue';
import DetailNotFound from '../DetailNotFound.vue';
import DetailSection from '../DetailSection.vue';
import { getRouteName, useDashboard } from "@/composables/dashboard";
import { useBreadcrumb } from '@/composables/breadcrumb';

const props = defineProps({
  service: { type: Object as PropType<MailService>, required: true },
  mailboxName: { type: String, required: true },
});

const { dashboard } = useDashboard()
const { mailbox, isLoading } = dashboard.value.getMailbox(props.service.name, props.mailboxName)
const { messages, isLoading: messagesLoading, close } = dashboard.value.getMailboxMessages(props.service.name, props.mailboxName)
const router = useRouter();
const { format } = usePrettyDates();

onUnmounted(() => close());

function goToMail(msg: MessageInfo, openInNewTab = false) {
  if (getSelection()?.toString()) {
    return
  }

  const to = {
    name: getRouteName('smtpMail').value,
    params: { id: msg.messageId },
  };
  if (openInNewTab) {
    const routeData = router.resolve(to);
    window.open(routeData.href, '_blank')
  } else {
    router.push(to)
  }
}

useBreadcrumb(() => {
  if (!props.mailboxName) return []
  return [ { text: props.mailboxName } ]
})
</script>

<template>
  <detail-not-found v-if="!mailbox && !isLoading" :subject="`Mailbox &quot;${mailboxName}&quot;`" />
  <div v-else>
    <detail-header v-if="mailbox" label="Mailbox" kind="Mailbox Name" :name="mailbox.name" type="Mail" :description="mailbox.description">
      <detail-fact label="Username">{{ mailbox.username }}</detail-fact>
      <detail-fact label="Password">{{ mailbox.password }}</detail-fact>
    </detail-header>

    <detail-section title="Folders" :empty="mailbox && !mailbox.folders?.length ? 'This mailbox has no folders.' : undefined">
      <div class="table-responsive-sm">
        <table class="table dataTable" aria-label="Folders">
          <thead>
            <tr>
              <th scope="col" class="text-left">Name</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="folder in mailbox?.folders" :key="folder">
              <td>{{ folder }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </detail-section>

    <detail-section title="Mails" :empty="!messagesLoading && !messages?.length ? 'This mailbox has no mails yet.' : undefined">
      <div class="table-responsive-sm">
        <table class="table dataTable selectable" aria-label="Mails">
          <thead>
            <tr>
              <th scope="col" class="text-left col-4">Subject</th>
              <th scope="col" class="text-left col-3">From</th>
              <th scope="col" class="text-left col-3 col-detail">To</th>
              <th scope="col" class="num col-last">Date</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="message in messages"
              :key="message.messageId"
              @mouseup.left="goToMail(message)" @mousedown.middle="goToMail(message, true)"
            >
              <td>
                <router-link @click.stop class="row-link" :to="{ name: getRouteName('smtpMail').value, params: { id: message.messageId } }">
                  {{ message.subject }}
                </router-link>
              </td>
              <td class="address-list">
                <ul class="list-unstyled">
                  <li v-for="addr of message.from" :key="addr.address">
                    <strong v-if="addr.name">{{ addr.name }}</strong>
                    <span v-if="addr.name"> &lt;{{ addr.address }}&gt;</span>
                    <span v-else>{{ addr.address }}</span>
                  </li>
                </ul>
              </td>
              <td class="address-list col-detail">
                <ul class="list-unstyled">
                  <li v-for="addr of message.to" :key="addr.address">
                    <strong v-if="addr.name">{{ addr.name }}</strong>
                    <span v-if="addr.name"> &lt;{{ addr.address }}&gt;</span>
                    <span v-else>{{ addr.address }}</span>
                  </li>
                </ul>
              </td>
              <td class="num col-last">{{ format(message.date) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </detail-section>
  </div>
</template>

<style scoped>
.address-list ul {
    margin-bottom: 0;
}
</style>