<script setup lang="ts">
import { useId } from 'vue'
import LogMessage from '../../LogMessage.vue'

// What the script logged during a run, one line per message with its level as text. The backend sends `logs: null` for a run without logs.
defineProps<{ data: JobExecution }>()

const headingId = useId()
</script>

<template>
    <section class="run-logs-section" :aria-labelledby="headingId">
        <h3 :id="headingId">Logs</h3>
        <div v-if="data.logs?.length" class="run-logs">
            <div v-for="(log, index) in data.logs" :key="index" :class="log.level">
                <b>{{ log.level }}</b>
                <log-message :message="log.message" />
            </div>
        </div>
        <p v-else class="run-note">This run logged nothing. Use <code>console.log()</code> in the script to see values here.</p>
    </section>
</template>
