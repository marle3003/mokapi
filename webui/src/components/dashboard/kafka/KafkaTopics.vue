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
    service: KafkaService,
}>()

const router = useRouter()
const { tags, grouping, allTags, filter, groups } = useChannelRows(() => props.service.topics, `kafka-${props.service.name}`)

function routeOf(topic: { name: string }) {
    return { name: getRouteName('kafkaTopic').value, params: { service: props.service.name, topic: topic.name } }
}

function goToTopic(topic: KafkaTopicInfo, openInNewTab = false) {
    if (getSelection()?.toString()) {
        return
    }

    const to = routeOf(topic)
    if (openInNewTab) {
        const routeData = router.resolve(to);
        window.open(routeData.href, '_blank')
    } else {
        router.push(to)
    }
}
</script>

<template>
    <section aria-label="Topics">
        <state-message v-if="!service.topics?.length" title="No topics">
            <p>The specification of this service defines no topics.</p>
        </state-message>

        <template v-else>
            <tag-toolbar v-model:selected="tags" v-model:grouping="grouping" :tags="allTags" noun="topics">
                <template #filter>
                    <table-filter v-model="filter.text.value" noun="topics" />
                </template>
            </tag-toolbar>

            <table-no-match v-if="filter.noMatch.value" :text="filter.term.value" @clear="filter.clear" />

            <div v-else class="table-responsive-sm">
                <table class="table dataTable selectable" aria-label="Topics">
                    <thead>
                        <tr>
                            <th scope="col" class="text-left col-path">Name</th>
                            <th scope="col" class="text-left col-summary">Summary</th>
                            <th scope="col" class="num" title="Total messages">Messages</th>
                            <th scope="col" class="num col-last" title="Time of the last message">Last</th>
                        </tr>
                    </thead>
                    <tbody v-for="group in groups" :key="group.heading ?? ''">
                        <tag-group-heading v-if="group.heading" :heading="group.heading" :description="group.description" :columns="4" />
                        <tr v-for="topic in group.rows" :key="topic.name" @mouseup.left="goToTopic(topic)"
                            @mousedown.middle="goToTopic(topic, true)">
                            <name-cell :to="routeOf(topic)" :label="topic.name">
                                <router-link @click.stop class="row-link"
                                    :to="routeOf(topic)">
                                    <channel-name :channel="topic" noun="topic" />
                                </router-link>
                            </name-cell>
                            <td class="col-summary">
                                <div class="table-markdown">{{ topic.summary }}</div>
                            </td>
                            <number-cell :value="topic.metrics.messages_total" />
                            <last-cell :timestamp="topic.metrics.message_timestamp" />
                        </tr>
                    </tbody>
                </table>
            </div>
        </template>
    </section>
</template>
