<script setup lang="ts">
import { computed, ref } from 'vue'
import HttpBody from './HttpBody.vue'
import Paging from '../Paging.vue'
import Loading from '@/components/Loading.vue'
import { useEventLog } from '@/composables/use-event-log'
import { useStreamEventsOrder } from '@/composables/paging'
import { evictionText, expandedContentType, formatOffset, oneLine } from '@/composables/http-stream-events'
import { streamFormat } from '../../../../lib/http-stream'

// The messages of a stream, newest first unless the order is switched. Each message is an event
// of its own that points to the request event by `streamId`; the store of the path keeps only the
// newest ones.
const props = defineProps<{
  requestId: string
  contentType: string
  // all messages sent, including the ones that are no longer kept
  eventCount?: number
}>()

const storedOrder = useStreamEventsOrder()

const { paging, result, isLoading, events } = useEventLog(() => ({
  labels: [
    { name: 'namespace', value: 'http' },
    { name: 'type', value: 'stream-message' },
    { name: 'streamId', value: props.requestId },
  ],
  order: storedOrder.value,
}))

// Page 1 is set together with the order, so only one request goes out (a watch would send one
// for the old page first).
const order = computed({
  get: () => storedOrder.value,
  set: value => {
    storedOrder.value = value
    paging.current = 1
  },
})

// Decided by the content type, so the columns don't change from page to page.
const showSseColumns = computed(() => streamFormat(props.contentType) === 'SSE')
const columnCount = computed(() => showSseColumns.value ? 5 : 3)
const dropped = computed(() => result.value ? evictionText(props.eventCount, result.value.total) : undefined)

const expanded = ref(new Set<string>())

function toggle(id: string) {
  if (!expanded.value.delete(id)) {
    expanded.value.add(id)
  }
}

function message(event: ServiceEvent): HttpStreamEvent {
  return event.data as unknown as HttpStreamEvent
}
</script>

<template>
  <div class="d-flex align-items-center mb-2">
    <p v-if="dropped" class="mb-0 text-secondary">{{ dropped }}</p>
    <select class="form-select form-select-sm ms-auto" style="width:auto" aria-label="Order" v-model="order">
      <option value="newest">Newest first</option>
      <option value="oldest">Oldest first</option>
    </select>
  </div>
  <div class="table-responsive">
    <table class="table dataTable selectable" aria-label="Events">
      <thead>
        <tr>
          <th scope="col" class="text-left">#</th>
          <th scope="col" class="text-left">Offset</th>
          <th scope="col" class="text-left" v-if="showSseColumns">Event</th>
          <th scope="col" class="text-left" v-if="showSseColumns">Id</th>
          <th scope="col" class="text-left col-6">Data</th>
        </tr>
      </thead>
      <tbody>
        <template v-for="e in events" :key="e.id">
          <tr :aria-expanded="expanded.has(e.id)" @click="toggle(e.id)">
            <td>{{ message(e).index }}</td>
            <td>{{ formatOffset(message(e).offset) }}</td>
            <td v-if="showSseColumns">{{ message(e).event }}</td>
            <td v-if="showSseColumns">{{ message(e).id }}</td>
            <td class="data">
              <span v-if="message(e).truncated" class="badge bg-secondary me-2" title="Cut at 1 MiB">truncated</span>
              {{ oneLine(message(e).data) }}
            </td>
          </tr>
          <tr v-if="expanded.has(e.id)">
            <td :colspan="columnCount">
              <template v-if="message(e).retry">
                <p class="label">Retry</p>
                <p>{{ message(e).retry }}</p>
              </template>
              <http-body :content-type="expandedContentType(message(e).data)" :body="message(e).data" />
            </td>
          </tr>
        </template>
      </tbody>
    </table>
  </div>
  <loading v-if="isLoading && events.length === 0" />
  <Paging v-if="result"
    item-label="events"
    :count="events.length"
    :total="result.total"
    v-model:current="paging.current"
    v-model:size="paging.size"
  />
</template>

<style scoped>
.data {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 0;
}
</style>
