<script setup lang="ts">
import FailedLast from '../service/FailedLast.vue'
import NextRuns from './NextRuns.vue'

// The right side of the Jobs page while nothing is selected: the runs that failed last and the jobs that run next.
defineProps<{ jobs: JobInfo[] }>()
</script>

<template>
    <div class="jobs-overview">
        <failed-last type="job" />
        <next-runs :jobs="jobs" />
    </div>
</template>
