<script setup lang="ts">
import { computed, ref, useId, useTemplateRef } from 'vue'
import { countOf } from '@/composables/count-text'
import { defaultValues, replacedFrom, setValueCount, startupGroups } from '@/composables/startup-values'
import { copyAnnouncements, copyLabels, useCopyText } from '@/composables/use-copy-text'
import MaskedValue from './MaskedValue.vue'

// The Startup tab: how Mokapi was started. The path of the config file, or where Mokapi looked, and the values that were set in one
// group per source. A value that several sources set is under the one that won and names what it replaced. The defaults are the last group,
// behind a switch.
const props = defineProps<{ report: StartupReport }>()

const groups = computed(() => startupGroups(props.report))
const defaults = computed(() => defaultValues(props.report))
const setCount = computed(() => setValueCount(props.report))
const showDefaults = ref(false)
const defaultsSwitch = useId()

const summary = computed(() => setCount.value === 0
  ? 'No value was set, Mokapi runs with its defaults.'
  : `${countOf(setCount.value, 'value')} set`)

const path = useTemplateRef<HTMLElement>('path')
const { copied, copy } = useCopyText(() => props.report.configFile ?? '', () => path.value)
</script>

<template>
  <div class="system-startup">
    <p v-if="report.configFile" class="startup-file">
      <span class="system-note">Config file</span>
      <code ref="path">{{ report.configFile }}</code>
      <button type="button" class="btn btn-outline-secondary btn-compact btn-compact-icon" aria-label="Copy path" title="Copy path" @click="copy">
        <i class="bi" :class="copied === 'copied' ? 'bi-check' : 'bi-clipboard'" aria-hidden="true"></i>
      </button>
      <span v-if="copied" class="system-note">{{ copyLabels[copied] }}</span>
      <span class="visually-hidden" aria-live="polite">{{ copied ? copyAnnouncements[copied] : '' }}</span>
    </p>
    <div v-else class="startup-file">
      <p><b>No config file found.</b> <span class="system-note">Mokapi looked for:</span></p>
      <ul>
        <li v-for="place in report.searched" :key="place"><code>{{ place }}</code></li>
      </ul>
    </div>

    <div class="startup-tools">
      <span class="system-note">{{ summary }}</span>
      <div class="form-check form-switch">
        <input :id="defaultsSwitch" v-model="showDefaults" class="form-check-input" type="checkbox" role="switch">
        <label class="form-check-label" :for="defaultsSwitch">Show defaults</label>
      </div>
    </div>

    <section v-for="group in groups" :key="group.source" class="startup-group">
      <h3 class="system-section">{{ group.title }} <small v-if="group.values.length > 0">{{ group.values.length }}</small></h3>
      <table v-if="group.values.length > 0" class="table dataTable startup-table">
        <thead>
          <tr>
            <th scope="col" class="startup-key">Key</th>
            <th scope="col">Value</th>
            <th v-if="group.nameColumn" scope="col" class="startup-name">{{ group.nameColumn }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="value in group.values" :key="value.key">
            <td class="startup-key">
              <code>{{ value.key }}</code>
              <div v-if="group.nameColumn" class="startup-name-below"><code>{{ value.name }}</code></div>
            </td>
            <td>
              <code><masked-value :value="value.value" :secret="value.secret" /></code>
              <div v-if="value.replaces" class="startup-replaced">
                replaces
                <template v-for="(replaced, i) in value.replaces" :key="i">
                  <code><masked-value :value="replaced.value" /></code> from {{ replacedFrom(replaced) }}<template v-if="i < value.replaces.length - 1">, </template>
                </template>
              </div>
            </td>
            <td v-if="group.nameColumn" class="startup-name"><code>{{ value.name }}</code></td>
          </tr>
        </tbody>
      </table>
      <p v-else class="system-note">{{ group.empty }}</p>
    </section>

    <section v-if="showDefaults && defaults.length > 0" class="startup-group">
      <h3 class="system-section">Defaults <small>{{ defaults.length }}</small></h3>
      <table class="table dataTable startup-table startup-defaults">
        <thead>
          <tr>
            <th scope="col" class="startup-key">Key</th>
            <th scope="col">Value</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="value in defaults" :key="value.key">
            <td class="startup-key"><code>{{ value.key }}</code></td>
            <td><code><masked-value :value="value.value" /></code></td>
          </tr>
        </tbody>
      </table>
    </section>

    <p class="system-note startup-foot">A value that is set in several places is listed once, under the source that won.</p>
  </div>
</template>
