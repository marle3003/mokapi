<script setup lang="ts">
import NameCell from '@/components/dashboard/NameCell.vue'
import ChannelName from '@/components/dashboard/ChannelName.vue'
import { useRouter } from 'vue-router'
import { getRouteName } from '@/composables/dashboard';
import TagToolbar from '@/components/dashboard/TagToolbar.vue'
import TagGroupHeading from '@/components/dashboard/TagGroupHeading.vue'
import TableFilter from '@/components/dashboard/TableFilter.vue'
import TableNoMatch from '@/components/dashboard/TableNoMatch.vue'
import NumberCell from '@/components/dashboard/NumberCell.vue'
import LastCell from '@/components/dashboard/LastCell.vue'
import StateMessage from '@/components/dashboard/StateMessage.vue'
import { useChannelRows } from '@/composables/channel-table'

const props = defineProps<{
    service: WebsocketService,
}>()

const router = useRouter()
const { tags, grouping, allTags, filter, groups } = useChannelRows(() => props.service.channels, `websocket-${props.service.name}`)

function routeOf(channel: { name: string }) {
    return { name: getRouteName('websocketChannel').value, params: { service: props.service.name, channel: channel.name } }
}

function goToChannel(channel: WebsocketChannel, openInNewTab = false) {
    if (getSelection()?.toString()) {
        return
    }

    const to = routeOf(channel)
    if (openInNewTab) {
        const routeData = router.resolve(to);
        window.open(routeData.href, '_blank')
    } else {
        router.push(to)
    }
}
</script>

<template>
    <section aria-label="Channels">
        <state-message v-if="!service.channels?.length" title="No channels">
            <p>The specification of this service defines no channels.</p>
        </state-message>

        <template v-else>
            <tag-toolbar v-model:selected="tags" v-model:grouping="grouping" :tags="allTags" noun="channels">
                <template #filter>
                    <table-filter v-model="filter.text.value" noun="channels" />
                </template>
            </tag-toolbar>

            <table-no-match v-if="filter.noMatch.value" :text="filter.term.value" @clear="filter.clear" />

            <div v-else class="table-responsive-sm">
                <table class="table dataTable selectable" aria-label="Channels">
                    <thead>
                        <tr>
                            <th scope="col" class="text-left col-path">Path</th>
                            <th scope="col" class="text-left col-summary">Summary</th>
                            <th scope="col" class="num" title="Total messages">Messages</th>
                            <th scope="col" class="num" title="Messages that failed">Failed</th>
                            <th scope="col" class="num col-last" title="Time of the last message">Last</th>
                        </tr>
                    </thead>
                    <tbody v-for="group in groups" :key="group.heading ?? ''">
                        <tag-group-heading v-if="group.heading" :heading="group.heading" :description="group.description" :columns="5" />
                        <tr v-for="channel in group.rows" :key="channel.name" @mouseup.left="goToChannel(channel)"
                            @mousedown.middle="goToChannel(channel, true)">
                            <name-cell :to="routeOf(channel)" :label="channel.name">
                                <router-link @click.stop class="row-link"
                                    :to="routeOf(channel)">
                                    <channel-name :channel="channel" noun="path" />
                                </router-link>
                            </name-cell>
                            <td class="col-summary">
                                <div>{{ channel.summary }}</div>
                            </td>
                            <number-cell :value="channel.metrics.messages_total" />
                            <number-cell :value="channel.metrics.messages_error_total" failure />
                            <last-cell :timestamp="channel.metrics.message_timestamp" />
                        </tr>
                    </tbody>
                </table>
            </div>
        </template>
    </section>
</template>
