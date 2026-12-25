<script setup lang="ts">
import { sitePath } from '@/composables/site-base'
import { usePrettyDates } from '@/composables/usePrettyDate'
import type { PropType } from 'vue'
import ActionParameters from './ActionParameters.vue'
import { usePrettyText } from '@/composables/usePrettyText'
import { getRouteName } from '@/composables/dashboard'
import ScriptName from './ScriptName.vue'

defineProps({
    actions: { type: Object as PropType<Action[]>, required: true },
})

const { duration } = usePrettyDates()
const { parseUrls } = usePrettyText()
let status: string | null

function getName(action: Action){
    for (const key in action.tags){
        if (key == 'name'){
            return action.tags[key]
        }
    }
    return null
}
function getStatus(action: Action) {
    if (action.error) {
        return 'error'
    }
    let hasError = false
    let hasWarning = false
    if (!action.logs) {
        return 'success'
    }
    for (const log of action.logs) {
        switch (log.level) {
            case 'error': 
                hasError = true
                break
            case 'warn':
                hasWarning = true
                break
        }
    }
    if (hasError) {
        return 'error'
    }
    if (hasWarning) {
        return 'warning'
    }
    return 'success'
}

</script>

<template>
    <table class="table dataTable actions">
        <thead>
            <tr>
                <th scope="col" class="text-left" style="width: 30px;"></th>
                <th scope="col" class="text-left col-1">Status</th>
                <th scope="col" class="text-left col">Name</th>
                <th scope="col" class="text-center col-1 action-duration">Duration</th>
            </tr>
        </thead>
        <tbody>
            <template v-for="(action, index) of actions" :key="index">
                <tr data-bs-toggle="collapse" :data-bs-target="'#action_'+index" aria-expanded=false>
                    <td><span class="bi bi-chevron-right"></span><span class="bi bi-chevron-down"></span></td>
                    <td :set="status = getStatus(action)">
                        <span class="badge bg-danger" v-if="status === 'error'">Error</span>
                        <span class="badge bg-warning" v-else-if="status === 'warning'">Warning</span>
                        <span class="badge bg-success" v-else>Success</span>
                    </td>
                    <td>{{ getName(action) }}</td>
                    <td class="text-center action-duration">{{ duration(action.duration) }}</td>
                </tr>
                <tr class="collapse-row">
                    <td colspan="4">
                        <div class="collapse" :id="'action_'+index" style="padding: 2rem;">
                            <div class="alert alert-danger" role="alert" v-if="action.error">
                                <h5 class="alert-heading">Error</h5>
                                <p>{{ action.error?.message }}</p>
                            </div>
                            <action-parameters :action="action" :id-prefix="'action-'+index" />
                            <h5>Logs</h5>
                            <div class="mb-3">
                                <ul class="list-group">
                                    <li v-for="(log, logIndex) in action.logs" :key="logIndex" class="list-group-item">
                                        <span class="text-body log">
                                            <span class="bi bi-exclamation-triangle-fill text-warning" v-if="log.level == 'warn'"></span>
                                            <span class="bi bi-x-circle-fill text-danger" v-else-if="log.level == 'error'"></span>
                                            <span class="bi bi-bug-fill text-info" v-else-if="log.level == 'debug'"></span>
                                            <span class="bi bi-chat-dots text-primary" v-else></span>
                                            <span class="ms-2" v-html="parseUrls(log.message)"></span>
                                        </span>
                                    </li>
                                </ul>
                                <p v-if="!action.logs || action.logs.length == 0">This event handler did not produce any logs. You can use <code>console.log()</code> or <code>console.error()</code> in your script to output information.</p>
                            </div>
                            <h5>
                                Tags
                                <a :href="sitePath('/docs/javascript-api/mokapi/eventhandler/eventargs')" class="ms-1" title="Learn how to define tags for your event handler" rel="noopener">
                                    <span class="bi bi-question-circle" aria-hidden="true"></span>
                                </a>
                            </h5>
                            <table class="table dataTable">
                                <thead>
                                    <tr>
                                        <th scope="col" class="text-left">Name</th>
                                        <th scope="col" class="text-left w-75">Value</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    <template v-for="(value, key) of action.tags" :key="key">
                                        <tr>
                                            <td>{{ key }}</td>
                                            <td>
                                                <router-link v-if="key === 'file' && action.tags.fileKey" :to="{ name: getRouteName('config').value, params: { id: action.tags.fileKey } }">
                                                    <script-name :name="value" />
                                                </router-link>
                                                <script-name v-else-if="key === 'file'" :name="value" />
                                                <span v-else>{{ value }}</span>
                                            </td>
                                        </tr>
                                    </template>
                                </tbody>
                            </table>
                        </div>
                    </td>
                </tr>
            </template>
        </tbody>
    </table>
</template>

<style scoped>
.actions tbody td {
    border-bottom-width: 0;
    padding-bottom: 1px;
    margin-bottom: 0;
}
.actions tbody tr.collapse-row td{
    border-bottom-width: 2px;
    border-top-width: 0;
    background-color: var(--color-background-soft);
}
/* a collapsed handler has no band of its own: the cell only has room while the details are open */
.actions tbody tr.collapse-row td:has(.collapse:not(.show)) {
    padding: 0;
}
/* "20 [ms]" stays in one line in a narrow view */
.action-duration {
    white-space: nowrap;
}
.collapse {
    padding: 2rem;
}

tr[aria-expanded=true] .bi-chevron-right{
    display:none;
}
tr[aria-expanded=false] .bi-chevron-down{
    display:none;
}
.log {
    font-family: 'Fira Code', monospace;
}

h5 span.bi {
    font-size: 0.8rem;
    vertical-align: top;
}
</style>