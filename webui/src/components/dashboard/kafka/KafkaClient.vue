<script setup lang="ts">
import { getRouteName, useDashboard } from '@/composables/dashboard';
import { useKafka, useKafkaClient } from '@/composables/kafka';
import { useRoute, useRouter } from '@/router';
import { ref, watch } from 'vue';
import DetailFact from '../DetailFact.vue';
import DetailHeader from '../DetailHeader.vue';
import DetailNotFound from '../DetailNotFound.vue';
import DetailSection from '../DetailSection.vue';
import KafkaMessages from './KafkaMessages.vue'
import KafkaRequests from './KafkaRequests.vue'
import { useBreadcrumb } from '@/composables/breadcrumb.ts';

const route = useRoute();
const router = useRouter();
const { formatAddress } = useKafka();
const { dashboard } = useDashboard();

const serviceName = route.params.service!.toString();
const service = ref<KafkaService | null>(null)
const clientId = route.params.clientId!.toString();
const { client, isLoading } = useKafkaClient(serviceName, clientId)

watch(
  () => dashboard.value,
  (db, _, onCleanup) => {
    const res = db.getService(serviceName, 'kafka')
    
    const stop = watch(
      () => res.service.value,
      (v) => {
        service.value = v as KafkaService
      },
      { immediate: true }
    )

    onCleanup(() => {
      stop();
      res.close();
    });
  },
  { immediate: true }
);


function gotToMember(memberId: string, groupName: string, openInNewTab = false){
    if (getSelection()?.toString()) {
        return
    }

    const to = {
        name: getRouteName('kafkaGroupMember').value,
        params: {
          service: serviceName,
          group: groupName,
          member: memberId,
        },
    }
    if (openInNewTab) {
        const routeData = router.resolve(to);
        window.open(routeData.href, '_blank')
    } else {
        router.push(to)
    }
}

useBreadcrumb(() => {
  if (!clientId) return []
  return  [{ text: clientId }]
})
</script>

<template>
  <div v-if="client">
    <detail-header kind="ClientId" :name="client.clientId" type="Kafka">
      <detail-fact label="Address">{{ formatAddress(client.address) }}</detail-fact>
      <detail-fact label="Broker">{{ formatAddress(client.brokerAddress) || '-' }}</detail-fact>
      <detail-fact label="Client Software">{{ client.software || '-' }}</detail-fact>
    </detail-header>

    <detail-section v-if="client.groups?.length > 0" title="Groups">
      <table class="table dataTable selectable" aria-label="Groups">
        <thead>
          <tr>
            <th scope="col" class="text-left">MemberId</th>
            <th scope="col" class="text-left">Group</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="g in client.groups" :key="g.memberId" @click.left="gotToMember(g.memberId, g.group)" @mousedown.middle="gotToMember(g.memberId, g.group, true)">
            <td>
              <router-link @click.stop class="row-link" :to="{name: getRouteName('kafkaGroupMember').value, params: { service: serviceName, group: g.group, member: g.memberId }}">
                {{ g.memberId }}
              </router-link>
            </td>
            <td class="text-left">
              <router-link @click.stop class="row-link" :to="{name: getRouteName('kafkaGroup').value, params: { service: serviceName, group: g.group }}">
                {{ g.group }}
              </router-link>
            </td>
          </tr>
        </tbody>
      </table>
    </detail-section>
    <kafka-messages v-if="service" :service="service" :client-id="clientId" :hide-when-empty="true" />
    <kafka-requests v-if="service" :service="service" :client-id="clientId" />
  </div>
  <detail-not-found v-else-if="!isLoading" :subject="`Kafka client &quot;${clientId}&quot;`" />
</template>
