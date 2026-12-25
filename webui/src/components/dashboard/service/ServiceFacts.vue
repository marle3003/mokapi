<script setup lang="ts">
import { computed } from 'vue'
import { useMarkdown } from '@/composables/markdown'

// What the specification says about the service itself: description, version and contact. They are
// shown on the right side while no entry is selected.
const props = defineProps<{
    service: Pick<Service, 'description' | 'version' | 'contact'>
}>()

const description = computed(() => useMarkdown(props.service.description, true).content)
</script>

<template>
    <section class="service-facts" aria-label="Facts">
        <div v-if="description" class="service-description" aria-label="Description" v-html="description"></div>
        <dl v-if="service.version || service.contact" class="facts">
            <div v-if="service.version">
                <dt>Version</dt>
                <dd aria-label="Version" data-testid="service-version">{{ service.version }}</dd>
            </div>
            <div v-if="service.contact">
                <dt>Contact</dt>
                <dd>
                    <ul class="contact" aria-label="Contact" data-testid="service-contact">
                        <li v-if="service.contact.name || service.contact.url">
                            <a v-if="service.contact.url" :href="service.contact.url">
                                <span v-if="service.contact.name">{{ service.contact.name }}</span>
                                <i v-else class="bi bi-link"></i>
                            </a>
                            <span v-else>{{ service.contact.name }}</span>
                        </li>
                        <li v-if="service.contact.email">
                            <a :href="'mailto:' + service.contact.email" :title="service.contact.email" data-testid="service-mail">
                                <span class="bi bi-envelope"></span>
                            </a>
                        </li>
                    </ul>
                </dd>
            </div>
        </dl>
    </section>
</template>

<style scoped>
.service-description {
    max-width: 80ch;
    color: var(--layout-text-muted);
    font-size: .9rem;
}
.service-description :deep(p:last-child) {
    margin-bottom: 0;
}
.facts {
    display: flex;
    flex-wrap: wrap;
    gap: .75rem 2.5rem;
    margin: .75rem 0 0;
    font-size: .9rem;
}
.facts dt {
    font-size: .7rem;
    font-weight: 400;
    color: var(--layout-text-muted);
}
.facts dd {
    margin: 0;
}
ul.contact {
    display: flex;
    gap: .5rem;
    margin: 0;
    padding: 0;
    list-style: none;
}
ul.contact li span.bi {
    vertical-align: middle;
}
</style>
