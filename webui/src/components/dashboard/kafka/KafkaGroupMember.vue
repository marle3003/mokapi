<script setup lang="ts">
import { getRouteName } from '@/composables/dashboard';
import { usePrettyDates } from '@/composables/usePrettyDate';
import { useRoute, useRouter } from '@/router';
import { computed } from 'vue';
import DetailFact from '../DetailFact.vue';
import DetailHeader from '../DetailHeader.vue';
import DetailNotFound from '../DetailNotFound.vue';
import DetailSection from '../DetailSection.vue';
import NumberCell from '../NumberCell.vue';
import { useKafkaGroup } from '@/composables/kafka';
import { useBreadcrumb } from '@/composables/breadcrumb';

interface Partition {
  index: number
  topic: string
  // missing while the group has committed nothing for the partition
  commit?: number
  lag?: number
}

const route = useRoute();
const router = useRouter();
const { format } = usePrettyDates();

useBreadcrumb(() => route.params.group && route.params.member ? [
  { text: route.params.group.toString(), to: { name: getRouteName('kafkaGroup').value, params: { service: route.params.service, group: route.params.group } } },
  { text: route.params.member.toString() },
] : [])

const serviceName = route.params.service!.toString();
const groupName = route.params.group?.toString();
const memberName = route.params.member?.toString();

const { group, isLoading } = useKafkaGroup(serviceName, groupName!)

const member = computed(() => {
  if (!group.value) {
    return null;
  }
  for (const member of group.value.members){
    if (member.name == memberName) {
      return member;
    }
  }
  return null;
})
const partitions = computed(() => {
  const result: Partition[] = [];
  if (!member.value) {
    return result;
  }
  for (const topic in member.value.partitions) {
    for (const partition of member.value.partitions[topic]!) {
      const offsets = group.value?.metrics.topics[topic]?.find(t => t.partition == partition)
      result.push({
        index: partition,
        topic: topic,
        commit: offsets?.consumer_group_commit,
        lag: offsets?.consumer_group_lag,
      });
    }
  }
  result.sort((p1: Partition, p2: Partition) => {
    const c = p1.topic.localeCompare(p2.topic);
    if (c !== 0) {
      return c
    }
    return p1.index - p2.index;
  })
  return result;
})
function goToTopic(topicName: string, openInNewTab = false){
    if (getSelection()?.toString()) {
        return
    }

    const to = {
        name: getRouteName('kafkaTopic').value,
        params: {
          service: serviceName,
          group: groupName,
          topic: topicName,
        },
        hash: '#tab-partitions'
    }
    if (openInNewTab) {
        const routeData = router.resolve(to);
        window.open(routeData.href, '_blank')
    } else {
        router.push(to)
    }
}
</script>

<template>
  <div v-if="group && member">
    <detail-header kind="Member Name" type="Kafka">
      <template #name>
        <i v-if="group.leader === member.name" class="bi bi-star-fill text-warning me-2" title="Leader in Group"></i>
        <span>{{ member.name }}</span>
      </template>
      <detail-fact label="Group">
        <router-link :to="{ name: getRouteName('kafkaGroup').value, params: { service: serviceName, group: groupName } }">
          {{ groupName }}
        </router-link>
      </detail-fact>
      <detail-fact label="Client">
        <router-link v-if="member.clientId"
          :to="{ name: getRouteName('kafkaClient').value, params: { service: serviceName, clientId: member.clientId } }">
          {{ member.clientId }}
        </router-link>
        <span v-else>-</span>
      </detail-fact>
      <detail-fact label="Heartbeat">{{ format(member.heartbeat) }}</detail-fact>
    </detail-header>

    <detail-section title="Partitions" :empty="partitions.length ? undefined : 'No partition is assigned to this member.'">
      <div class="table-responsive-sm">
        <table class="table dataTable selectable" aria-label="Partitions">
          <thead>
            <tr>
              <th scope="col" class="text-left">Topic</th>
              <th scope="col" class="num">Partition</th>
              <th scope="col" class="num">Committed</th>
              <th scope="col" class="num">Lag</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in partitions" :key="`${p.topic}-${p.index}`" @click.left="goToTopic(p.topic)" @mousedown.middle="goToTopic(p.topic, true)">
              <td>
                <router-link @click.stop class="row-link" :to="{name: getRouteName('kafkaTopic').value, params: { service: serviceName, topic: p.topic }, hash: '#tab-partitions'}">
                  {{ p.topic }}
                </router-link>
              </td>
              <number-cell :value="p.index" identifier />
              <td v-if="p.commit === undefined" class="num num-muted">-</td>
              <number-cell v-else :value="p.commit" />
              <td v-if="p.lag === undefined" class="num num-muted">-</td>
              <number-cell v-else :value="p.lag" />
            </tr>
          </tbody>
        </table>
      </div>
    </detail-section>
  </div>
  <detail-not-found v-if="group && !member" :subject="`Kafka group member &quot;${memberName}&quot;`" />
  <detail-not-found v-else-if="!group && !isLoading" :subject="`Kafka group &quot;${groupName}&quot;`" />
</template>
