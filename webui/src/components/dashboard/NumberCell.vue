<script setup lang="ts">
// A number of a table, right-aligned like its header (`class="num"`, see dashboard.css). A zero is
// muted, so that the numbers that matter stand out. With `failure` a number above zero is a number
// of failures: in the error color. An `identifier` (a partition) isn't a count, so its zero is a value like
// any other.
defineProps<{
    value: number
    failure?: boolean
    identifier?: boolean
}>()
</script>

<template>
    <td class="num" :class="{ 'num-muted': value === 0 && !identifier, 'num-failure': failure && value > 0 }">{{ value }}</td>
</template>
