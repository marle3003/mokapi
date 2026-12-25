<script setup lang="ts">
import { useRoute } from "@/router";
import Loading from '@/components/Loading.vue'
import DetailNotFound from '../DetailNotFound.vue'
import MailBody from './MailBody.vue'
import MailDetails from './blocks/MailDetails.vue'
import MailSummary from './blocks/MailSummary.vue'
import MailAttachments from './MailAttachments.vue'
import { useDashboard } from "@/composables/dashboard";
import { ref, watch } from "vue";
import { eventBreadcrumb, useBreadcrumb } from "@/composables/breadcrumb";

const route = useRoute()
const { dashboard } = useDashboard()

const mail = ref<Message | null>(null);
const isLoading = ref<boolean>(true)

// a mail is no event, so the service name takes the place of the traits
useBreadcrumb(() => mail.value ? eventBreadcrumb('mail', { name: mail.value.service }, route, 'Mail') : [])

// the id changes with the In-Reply-To link, which stays in this view
watch([() => dashboard.value, () => route.params.id as string],
  ([db, id], _, onCleanup) => {
    const res = db.getMail(id);

    const stop = watch(res.mail, (v) => { mail.value = v; isLoading.value = false }, { immediate: true })

    onCleanup(() => {
        stop()
    });
  },
  { immediate: true }
);
</script>

<template>
  <div v-if="mail">
    <mail-summary :mail="mail" />
    <mail-body :messageId="mail.data.messageId" :body="mail.data.body" :contentType="mail.data.contentType" />
    <mail-attachments v-if="mail.data.attachments && mail.data.attachments.length > 0" :messageId="mail.data.messageId" :attachments="mail.data.attachments" />
    <!-- no title: the facts of the mail, Footer is the name of the region -->
    <section class="detail-section" aria-label="Footer">
      <mail-details :contentType="mail.data.contentType" :encoding="mail.data.contentTransferEncoding" :messageId="mail.data.messageId" :inReplyTo="mail.data.inReplyTo" />
    </section>
  </div>
  <loading v-if="isLoading"></loading>
  <detail-not-found v-if="!mail && !isLoading" subject="Mail" />
</template>