<script setup lang="ts">
import NumberCell from '../NumberCell.vue'

defineProps<{
    topic: KafkaTopic,
}>()
</script>

<template>
    <table class="table dataTable">
        <caption class="visually-hidden">Topic Partitions</caption>
        <thead>
            <tr>
                <th scope="col" class="text-left">ID</th>
                <th scope="col" class="num">Start Offset</th>
                <th scope="col" class="num">Offset</th>
                <th scope="col" class="num">Segments</th>
            </tr>
        </thead>
        <tbody>
            <tr v-for="partition in topic.partitions" :key="partition.id">
                <td>{{ partition.id }}</td>
                <number-cell :value="partition.startOffset" />
                <number-cell :value="partition.offset" />
                <number-cell :value="partition.segments" />
            </tr>
        </tbody>
    </table>
</template>
