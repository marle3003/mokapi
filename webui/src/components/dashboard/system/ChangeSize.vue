<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from 'vue'
import { formatBinaryBytes as bytes } from '@/composables/binary-bytes'
import { countOf } from '@/composables/count-text'
import { eventStoreSnippets, parseSize, type SizeProblem } from '@/composables/event-store-snippet'
import { protocolLabel } from '@/composables/search'
import { apiNoun, estimateNewSize, storesOf } from '@/composables/system-memory'
import { copyAnnouncements, copyLabels, useCopyText } from '@/composables/use-copy-text'

// The help for the size of the event stores of an API or of the default size: what applies now and where it comes from, what the size
// applies to, a field for a new size that shows the new estimate at once, and what to write in the config file, on the command line or in
// the environment to get it. The view is read only, Mokapi has to be restarted for a new size.
const props = defineProps<{
  // the name of the entry: the name of the API, or `default`
  name: string
  current: EventStoreSize
  // the stores the estimate covers: the groups of the API, or all that use the default size
  groups: EventStoreGroup[]
  // the protocol of an API, none for the default size
  apiType?: string
  // the protocols of other APIs with the same name, which the entry applies to as well
  alsoApplies?: string[]
  // the number of APIs that use the default size
  defaultApis?: number
}>()

// What the user entered. Without it the field starts with a tenth of the current size, to show something.
const entered = defineModel<string>()
const presetSize = computed(() => String(Math.max(1, Math.round(props.current.size / 10))))
const text = computed({
  get: () => entered.value ?? presetSize.value,
  set: value => { entered.value = value },
})

const parsed = computed(() => parseSize(text.value))
const newSize = computed(() => 'size' in parsed.value ? parsed.value.size : undefined)
const estimate = computed(() => newSize.value === undefined ? undefined : estimateNewSize(props.groups, newSize.value))

const problems: Record<SizeProblem, string> = {
  empty: 'Enter the number of events to keep.',
  'not-a-whole-number': 'The size is a whole number of events, such as 100.',
  'below-one': 'The size is 1 or more.',
}

// The snippets have the size that is entered, the current one while the input is invalid
const snippets = computed(() => eventStoreSnippets(props.name, newSize.value ?? props.current.size))

const forms = [
  { id: 'file', label: 'Config file' },
  { id: 'cli', label: 'CLI' },
  { id: 'env', label: 'Environment' },
] as const
type FormId = typeof forms[number]['id']
const form = ref<FormId>('file')
const available = computed(() => forms.filter(f => f.id === 'file' || snippets.value[f.id] !== undefined))
const shownForm = computed(() => available.value.some(f => f.id === form.value) ? form.value : 'file')
const snippet = computed(() => snippets.value[shownForm.value]!)
const leftOut = computed(() => forms.flatMap(f => f.id !== 'file' && snippets.value.leftOut[f.id] ? [{ label: f.label, reason: snippets.value.leftOut[f.id]! }] : []))

const forDefault = computed(() => props.apiType === undefined)
const units = { path: ['path and webhook', 'path or webhook', 'paths and webhooks'], topic: ['topic', 'topic', 'topics'], channel: ['channel', 'channel', 'channels'] }
const appliesTo = computed(() => {
  const noun = props.apiType === undefined ? undefined : apiNoun(props.apiType)
  if (!noun) {
    return undefined
  }
  const [per, one, many] = units[noun]
  const stores = storesOf(props.groups).filter(store => ['path', 'webhook', 'topic', 'channel'].includes(store.kind)).length
  return { per, stores: `${stores === 1 ? 'its' : 'each of its'} ${countOf(stores, one, many)}` }
})
const alsoAppliesTo = computed(() => {
  const labels = (props.alsoApplies ?? []).map(protocolLabel)
  return labels.length > 0 ? `${labels.join(' and ')} API${labels.length > 1 ? 's' : ''}` : undefined
})

const snippetElement = useTemplateRef<HTMLElement>('snippetElement')
const { copied, copy } = useCopyText(() => snippet.value, () => snippetElement.value)
watch(snippet, () => { copied.value = undefined })

const field = useTemplateRef<HTMLInputElement>('field')
const fieldId = useId()
const resultId = useId()

// The new size is what the user comes for when the warning leads here
function focus() {
  field.value?.focus()
  field.value?.select()
}
defineExpose({ focus })
</script>

<template>
  <section class="system-change-size" aria-label="Change size">
    <h3 class="system-section">Change size</h3>
    <p class="system-explain">
      Now <b>{{ current.size.toLocaleString('en') }}</b>
      <template v-if="current.sizeFrom.entry === 'builtin'"> (the built-in value)</template>
      <template v-else>
        from {{ current.sizeFrom.entry === 'api' ? 'its own entry' : 'the default entry' }}
        <code v-if="current.sizeFrom.key">{{ current.sizeFrom.key }}</code>
        <template v-if="current.sizeFrom.source === 'file'">, in the config file</template>
        <template v-else-if="current.sizeFrom.source === 'env'">, set by the environment variable <code>{{ current.sizeFrom.name }}</code></template>
        <template v-else-if="current.sizeFrom.source === 'cli'">, set by the flag <code>{{ current.sizeFrom.name }}</code></template>
        <template v-else-if="current.sizeFrom.source === 'arg'">, set by an argument</template>
      </template>.
      <template v-if="forDefault">
        It applies to every store without an entry of its own: {{ countOf(defaultApis ?? 0, 'API') }},
        the jobs, the logs and the outgoing HTTP requests.
      </template>
      <template v-else-if="appliesTo">
        The size applies per {{ appliesTo.per }}, so {{ name }} keeps up to {{ current.size.toLocaleString('en') }} events for {{ appliesTo.stores }}.
      </template>
      <template v-else>The size is the number of events that are kept.</template>
      <template v-if="current.streamSize !== undefined">
        Stream messages have their own maximum, <code>streamSize</code>: {{ current.streamSize.toLocaleString('en') }} per HTTP path.
      </template>
    </p>
    <p v-if="apiType === 'mail'" class="system-explain">
      The size only applies to the log of the mail server. The stored mails are limited by <code>maxInboxMails</code>.
    </p>
    <p v-if="alsoAppliesTo" class="system-explain">The entry also applies to the {{ alsoAppliesTo }} with this name.</p>

    <div class="system-new-size">
      <label :for="fieldId">New size</label>
      <input :id="fieldId" ref="field" v-model="text" type="text" inputmode="numeric" class="form-control" :class="{ 'is-invalid': newSize === undefined }"
        :aria-invalid="newSize === undefined" :aria-describedby="resultId">
      <span :id="resultId" role="status" class="system-result">
        <template v-if="'problem' in parsed"><span class="system-failed">{{ problems[parsed.problem] }}</span></template>
        <template v-else-if="estimate">
          {{ current.size.toLocaleString('en') }} → {{ newSize!.toLocaleString('en') }}: at least ≈ {{ bytes(estimate.whenFullNow) }} → <b>≈ {{ bytes(estimate.whenFullAfter) }}</b> when full
        </template>
        <template v-else>No events yet, so there is no estimate.</template>
      </span>
    </div>

    <div class="btn-group" role="group" aria-label="Where to set it">
      <button v-for="f in available" :key="f.id" type="button" class="btn btn-outline-secondary btn-compact" :class="{ active: shownForm === f.id }"
        :aria-pressed="shownForm === f.id" @click="form = f.id">{{ f.label }}</button>
    </div>

    <div class="system-snippet">
      <pre ref="snippetElement" :class="{ 'is-file': shownForm === 'file' }" :tabindex="shownForm === 'file' ? 0 : undefined"><code>{{ snippet }}</code></pre>
      <button type="button" class="btn btn-outline-secondary btn-compact" @click="copy">
        <i class="bi" :class="copied === 'copied' ? 'bi-check' : 'bi-clipboard'" aria-hidden="true"></i>
        {{ copied ? copyLabels[copied] : 'Copy' }}
      </button>
      <span class="visually-hidden" aria-live="polite">{{ copied ? copyAnnouncements[copied] : '' }}</span>
    </div>

    <p v-for="reason in leftOut" :key="reason.label" class="system-note">{{ reason.label }} is not offered for this name. {{ reason.reason }}</p>
    <p class="system-note">
      <template v-if="shownForm !== 'file' && snippets.oneEntryOnly">This form takes one entry only, a second one replaces the first. Use the config file for more than one API. </template>
      Restart Mokapi to apply the size.
    </p>
  </section>
</template>
