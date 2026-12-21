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
  // for a narrow place such as the request panel: only Event (SSE) and Data are columns, the
  // rest is in the expanded row of a message
  compact?: boolean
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

// Decided by the content type, so the columns don't change from page to page.
const showSseColumns = computed(() => streamFormat(props.contentType) === 'SSE')
const showIndexAndOffset = computed(() => !props.compact)
const showId = computed(() => showSseColumns.value && !props.compact)
const columnCount = computed(() =>
  (showIndexAndOffset.value ? 2 : 0) + (showSseColumns.value ? 1 : 0) + (showId.value ? 1 : 0) + 1)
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
    <select class="form-select form-select-sm ms-auto" style="width:auto" aria-label="Order" v-model="storedOrder">
      <option value="newest">Newest first</option>
      <option value="oldest">Oldest first</option>
    </select>
  </div>
  <div class="table-responsive">
    <table class="table dataTable selectable" aria-label="Events">
      <thead>
        <tr>
          <th scope="col" class="text-left fit-content" v-if="showIndexAndOffset">#</th>
          <th scope="col" class="text-left fit-content" v-if="showIndexAndOffset">Offset</th>
          <th scope="col" class="text-left fit-content" v-if="showSseColumns">Event</th>
          <th scope="col" class="text-left fit-content" v-if="showId">Id</th>
          <th scope="col" class="text-left">Data</th>
        </tr>
      </thead>
      <tbody>
        <template v-for="e in events" :key="e.id">
          <tr :aria-expanded="expanded.has(e.id)" @click="toggle(e.id)">
            <td class="fit-content" v-if="showIndexAndOffset">{{ message(e).index }}</td>
            <td class="fit-content" v-if="showIndexAndOffset">{{ formatOffset(message(e).offset) }}</td>
            <td class="fit-content" v-if="showSseColumns">{{ message(e).event }}</td>
            <td class="fit-content" v-if="showId">{{ message(e).id }}</td>
            <td class="data">
              <span v-if="message(e).truncated" class="badge bg-secondary me-2" title="Cut at 1 MiB">truncated</span>
              {{ oneLine(message(e).data) }}
            </td>
          </tr>
          <tr v-if="expanded.has(e.id)">
            <td :colspan="columnCount">
              <template v-if="compact">
                <p class="label">#</p>
                <p>{{ message(e).index }}</p>
                <p class="label">Offset</p>
                <p>{{ formatOffset(message(e).offset) }}</p>
                <template v-if="message(e).id">
                  <p class="label">Id</p>
                  <p>{{ message(e).id }}</p>
                </template>
              </template>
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
/* The short columns stay as narrow as their content, so Data gets the rest. */
.fit-content {
  width: 1%;
  white-space: nowrap;
}

.data {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 0;
}
</style>
