<script setup lang="ts">
import { getRouteName, useDashboard } from '@/composables/dashboard';
import { usePrettyDates } from '@/composables/usePrettyDate';
import { useRoute, useRouter } from '@/router';
import { computed, type Ref } from 'vue';
import DetailFact from '../DetailFact.vue';
import DetailHeader from '../DetailHeader.vue';
import DetailNotFound from '../DetailNotFound.vue';
import DetailSection from '../DetailSection.vue';
import LastCell from '../LastCell.vue';
import NumberCell from '../NumberCell.vue';
import { useKafka, useKafkaGroup } from '@/composables/kafka';
import { useBreadcrumb } from '@/composables/breadcrumb';

const route = useRoute();
const router = useRouter();
const { format } = usePrettyDates();
const { formatAddress } = useKafka();
const { dashboard } = useDashboard();

useBreadcrumb(() => route.params.group ? [{ text: route.params.group.toString() }] : [])

const serviceName = route.params.service!.toString();
const groupName = route.params.group!.toString();
const { group, isLoading } = useKafkaGroup(serviceName, groupName)

const result = dashboard.value.getService(serviceName, 'kafka');
const service = result.service as Ref<KafkaService | null>

const lastRebalancing = computed(() => {
  if (!group.value) {
    return '-'
  }
  const timestamp = group.value.metrics.rebalance_timestamp;
  if (!timestamp) {
    return '-'
  }
  return format(timestamp)
})

function goToMember(member: KafkaMember, openInNewTab = false) {
  if (getSelection()?.toString()) {
    return
  }

  const to = {
    name: getRouteName('kafkaGroupMember').value,
    params: {
      service: service.value?.name,
      group: groupName,
      member: member.name
    }
  }
  if (openInNewTab) {
    const routeData = router.resolve(to);
    window.open(routeData.href, '_blank')
  } else {
    router.push(to)
  }
}

function goToTopic(topic: string, openInNewTab = false) {
  if (getSelection()?.toString()) {
    return
  }

  const to = {
    name: getRouteName('kafkaTopic').value,
    params: { service: route.params.service, topic: topic }
  }
  if (openInNewTab) {
    const routeData = router.resolve(to);
    window.open(routeData.href, '_blank')
  } else {
    router.push(to)
  }
}
const partitions = computed(() => {
  if (!group.value) {
    return []
  }
  const result: { topic: string, partition: number, commit: number, lag: number }[] = []
  for (const topic in group.value.metrics.topics) {
    const topicMetrics = group.value.metrics.topics[topic]
    for (const partition of topicMetrics) {
      if (!partition.consumer_group_commit) {
        continue
      }
      result.push({
        topic: topic,
        partition: partition.partition,
        commit: partition.consumer_group_commit,
        lag: partition.consumer_group_lag
      })
    }
  }
  return result
})
</script>

<template>
  <div v-if="$route.name == getRouteName('kafkaGroup').value && service && group">
    <detail-header kind="Group Name" :name="group.name" type="Kafka">
      <detail-fact label="Cluster">
        <router-link :to="{ name: getRouteName('kafkaService').value, params: { service: service.name } }">
          {{ service.name }}
        </router-link>
      </detail-fact>
      <detail-fact label="State">{{ group.state }}</detail-fact>
      <detail-fact label="Protocol">{{ group.protocol }}</detail-fact>
      <detail-fact label="Generation">{{ group.generation }}</detail-fact>
      <detail-fact label="Last Rebalancing">{{ lastRebalancing }}</detail-fact>
    </detail-header>

    <detail-section title="Members" :empty="group.members?.length ? undefined : 'This group has no members.'">
      <div class="table-responsive-sm">
        <table class="table dataTable selectable" aria-label="Members">
          <thead>
            <tr>
              <th scope="col" class="col-icon">
                <span class="visually-hidden">Group leader</span>
              </th>
              <th scope="col" class="text-left">Name</th>
              <th scope="col" class="text-left">Address</th>
              <th scope="col" class="text-left col-detail">Client Software</th>
              <th scope="col" class="num col-last" title="Time of the last heartbeat">Heartbeat</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="member in group.members" :key="member.name" @click.left="goToMember(member)"
              @mousedown.middle="goToMember(member, true)">
              <td>
                <i v-if="group.leader === member.name" class="bi bi-star-fill text-warning"
                  aria-label="Group leader" title="Group leader">
                </i>
              </td>
              <td class="key">
                <router-link @click.stop class="row-link"
                  :to="{ name: getRouteName('kafkaGroupMember').value, params: { service: service.name, group: groupName, member: member.name } }">
                  {{ member.name }}
                </router-link>
              </td>
              <td>{{ formatAddress(member.addr) }}</td>
              <td class="col-detail">{{ member.software || '-' }}</td>
              <last-cell :timestamp="member.heartbeat" />
            </tr>
          </tbody>
        </table>
      </div>
    </detail-section>

    <detail-section title="Committed Offsets" :empty="partitions.length ? undefined : 'This group has committed no offsets yet.'">
      <div class="table-responsive-sm">
        <table class="table dataTable selectable" aria-label="Committed Offsets">
          <thead>
            <tr>
              <th scope="col" class="text-left">Topic</th>
              <th scope="col" class="num">Partition</th>
              <th scope="col" class="num">Committed Offset</th>
              <th scope="col" class="num">Lag</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in partitions" :key="`${row.topic}-${row.partition}`" @click.left="goToTopic(row.topic)"
              @mousedown.middle="goToTopic(row.topic, true)">
              <td>
                <router-link @click.stop class="row-link"
                  :to="{ name: getRouteName('kafkaTopic').value, params: { service: service.name, topic: row.topic } }">
                  {{ row.topic }}
                </router-link>
              </td>
              <number-cell :value="row.partition" identifier />
              <number-cell :value="row.commit" />
              <number-cell :value="row.lag" />
            </tr>
          </tbody>
        </table>
      </div>
    </detail-section>
  </div>
  <detail-not-found v-if="!isLoading && !group" :subject="`Kafka group &quot;${groupName}&quot;`" />
</template>
