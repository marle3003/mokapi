<script setup lang="ts" generic="Channel extends BaseChannel">
import { computed, reactive } from 'vue'
import router from '@/router'
import { getRouteName, } from '@/composables/dashboard'
import { usePageSize } from '@/composables/paging'
import Paging from '../Paging.vue'
import DetailSection from '../DetailSection.vue'
import NumberCell from '../NumberCell.vue'
import LastCell from '../LastCell.vue'

const props = defineProps<{
    serviceName: string
    channel: Channel
    instances: ChannelInstance[]
    instancesLabel: string
    instanceLabel: string
    channelRoute: string
}>()

const paging = reactive({
    current: 1,
    size: usePageSize(25),
})

const data = computed(() => {
    return props.instances.slice((paging.current - 1) * paging.size, paging.current * paging.size)
})

function goToChannel(instance: string, openInNewTab = false) {
    if (getSelection()?.toString()) {
        return
    }

    const to: { name: string, params: Record<string, string> } = {
        name: getRouteName(props.channelRoute).value,
        params: { service: props.serviceName }
    }
    if (props.channelRoute === 'websocketChannel') {
        to.params.channel = instance
    } else {
        to.params.topic = instance
    }

    if (openInNewTab) {
        const routeData = router.resolve(to);
        window.open(routeData.href, '_blank')
    } else {
        router.push(to)
    }
}

</script>

<template>
    <detail-section :title="instancesLabel">
        <div class="table-responsive-sm">
            <table class="table dataTable selectable" :aria-label="instancesLabel">
                <thead>
                    <tr>
                        <th scope="col" class="text-left">{{ instanceLabel }}</th>
                        <th scope="col" class="num">Messages</th>
                        <th scope="col" class="num" title="Time of the last message">Last</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="instance in data" :key="instance.name" @mouseup.left="goToChannel(instance.name)"
                        @mousedown.middle="goToChannel(instance.name, true)">
                        <td>
                            <router-link @click.stop class="row-link"
                                :to="{ name: getRouteName(channelRoute).value, params: { service: props.serviceName, ...(channelRoute === 'websocketChannel' ? {channel: instance.name} : { topic: instance.name }) } }">
                                {{ instance.name }}
                            </router-link>
                        </td>
                        <number-cell :value="instance.metrics?.messages_total ?? 0" />
                        <last-cell :timestamp="instance.metrics?.message_timestamp" />
                    </tr>
                </tbody>
            </table>
        </div>

        <Paging v-if="instances"
            :item-label="instancesLabel.toLowerCase()"
            :count="data.length"
            :total="instances.length"
            v-model:current="paging.current"
            v-model:size="paging.size"
        />
    </detail-section>
</template>
