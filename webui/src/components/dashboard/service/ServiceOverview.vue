<script setup lang="ts">
import ServiceStatus from '@/components/dashboard/ServiceStatus.vue'
import FailedLast from './FailedLast.vue'
import ServiceFacts from './ServiceFacts.vue'

// The right side of a service while nothing is selected: what its specification says (description, version, contact),
// the errors of the specification and the last failures. The service view gives the errors, because where they sit
// differs per protocol.
defineProps<{
    type: ServiceType
    service: Pick<Service, 'name' | 'description' | 'version' | 'contact'>
    errors?: Error[]
}>()
</script>

<template>
    <div class="service-overview">
        <service-facts :service="service" />
        <service-status :errors="errors" />
        <failed-last :type="type" :service-name="service.name" />
    </div>
</template>

<style scoped>
/* the parts are one under the other with the same distance, so the errors that sit between them don't need their own */
.service-overview {
    display: flex;
    flex-direction: column;
    gap: 1.25rem;
}
.service-overview :deep(.service-errors) {
    margin-bottom: 0;
}
</style>
