<script setup lang="ts">
import { getRouteName, useDashboard } from '@/composables/dashboard';
import { usePrettyDates } from '@/composables/usePrettyDate';
import { useRoute, useRouter } from '@/router';
import { computed, ref, watch, type Ref } from 'vue';
import Message from '../../Message.vue';
import { useKafka } from '@/composables/kafka';
import { useBreadcrumb } from '@/composables/breadcrumb';

const route = useRoute();
const router = useRouter();
const { format } = usePrettyDates();
const { formatAddress } = useKafka();
const { dashboard } = useDashboard();

useBreadcrumb(() => route.params.group ? [{ text: route.params.group.toString() }] : [])

const serviceName = route.params.service!.toString();
const groupName = route.params.group?.toString();
const group = ref<KafkaGroup | null>(null)

watch(
  () => dashboard.value,
  (db, _, onCleanup) => {
    const res = db.getKafkaGroup(serviceName, groupName)

    const stop = watch(
      () => res.group.value,
      (v) => {
        group.value = v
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
    <div class="card-group">
      <section class="card" aria-label="Info">
        <div class="card-body">
          <div class="row">
            <div class="col-8 header mb-3">
              <p id="group-name" class="label">Group Name</p>
              <p aria-labelledby="group-name">{{ group.name }}</p>
            </div>
            <div class="col">
              <p id="cluster" class="label">Cluster</p>
              <p>
                <router-link :to="{
                  name: getRouteName('kafkaService').value,
                  params: { service: service?.name },
                }" aria-labelledby="cluster">
                  {{ service.name }}
                </router-link>
              </p>
            </div>
            <div class="col text-end">
              <span class="badge bg-secondary api" title="Type of API" aria-label="Type of API">Kafka</span>
            </div>
          </div>
          <div class="row">
            <div class="col-3 col-sm-2">
              <p id="state" class="label">State</p>
              <p aria-labelledby="state">{{ group.state }}</p>
            </div>
            <div class="col-3 col-sm-2">
              <p id="protocol" class="label">Protocol</p>
              <p aria-labelledby="protocol">{{ group.protocol }}</p>
            </div>
            <div class="col-3 col-sm-2">
              <p id="generation" class="label">Generation</p>
              <p aria-labelledby="generation">{{ group.generation }}</p>
            </div>
            <div class="col-3 col-sm-2">
              <p id="rebalancing" class="label">Last Rebalancing</p>
              <p aria-labelledby="rebalancing">{{ lastRebalancing }}</p>
            </div>
          </div>
        </div>
      </section>
    </div>
    <div class="card-group">
      <section class="card" aria-labelledby="members">
        <div class="card-body">
          <h2 id="members" class="card-title text-center">Members</h2>
          <div class="table-responsive-sm">
            <table class="table dataTable selectable" aria-labelledby="members">
              <thead>
                <tr>
                  <th scope="col" style="width: 5px;">
                    <span class="visually-hidden">Group leader</span>
                  </th>
                  <th scope="col" class="text-left col-4">Name</th>
                  <th scope="col" class="text-left col-3">Address</th>
                  <th scope="col" class="text-left col-3">Client Software</th>
                  <th scope="col" class="text-center col-2">Heartbeat</th>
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
                  <td>{{ member.software || '-' }}</td>
                  <td class="text-center">{{ format(member.heartbeat) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>

    <div class="card-group">
      <section class="card" aria-labelledby="commits">
        <div class="card-body">
          <h2 id="commits" class="card-title text-center">Committed Offsets</h2>
          <div class="table-responsive-sm">
            <table class="table dataTable selectable" aria-labelledby="commits">
              <thead>
                <tr>
                  <th scope="col" class="text-left">Topic</th>
                  <th scope="col" class="text-center col-2">Partition</th>
                  <th scope="col" class="text-center col-2">Committed Offset</th>
                  <th scope="col" class="text-center col-2">Lag</th>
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
                  <td class="text-center">{{ row.partition }}</td>
                  <td class="text-center">{{ row.commit }}</td>
                  <td class="text-center">{{ row.lag }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>
    </div>
  </div>
  <div v-if="!result.isLoading.value && !group">
    <message :message="`Kafka Group ${groupName} not found`"></message>
  </div>
</template>