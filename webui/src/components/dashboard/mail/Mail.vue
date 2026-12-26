<script setup lang="ts">
import { useRoute } from "@/router";
import DetailLoadNotice from '../DetailLoadNotice.vue'
import MailBody from './MailBody.vue'
import MailDetails from './blocks/MailDetails.vue'
import MailSummary from './blocks/MailSummary.vue'
import MailAttachments from './MailAttachments.vue'
import { useMail } from "@/composables/use-mail";
import { eventBreadcrumb, useBreadcrumb } from "@/composables/breadcrumb";

const route = useRoute()

// the id changes with the In-Reply-To link, which stays in this view
const { mail, state, retry } = useMail(() => route.params.id as string)

// a mail is no event, so the service name takes the place of the traits
useBreadcrumb(() => mail.value ? eventBreadcrumb('mail', { name: mail.value.service }, route, 'Mail') : [])
</script>

<template>
  <detail-load-notice :state="state" subject="Mail" :has-data="!!mail" @retry="retry" />
  <div v-if="mail">
    <mail-summary :mail="mail" />
    <mail-body :messageId="mail.data.messageId" :body="mail.data.body" :contentType="mail.data.contentType" />
    <mail-attachments v-if="mail.data.attachments && mail.data.attachments.length > 0" :messageId="mail.data.messageId" :attachments="mail.data.attachments" />
    <!-- no title: the facts of the mail, Footer is the name of the region -->
    <section class="detail-section" aria-label="Footer">
      <mail-details :contentType="mail.data.contentType" :encoding="mail.data.contentTransferEncoding" :messageId="mail.data.messageId" :inReplyTo="mail.data.inReplyTo" />
    </section>
  </div>
</template>