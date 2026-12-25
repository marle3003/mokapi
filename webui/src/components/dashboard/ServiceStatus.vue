<script setup lang="ts">
defineProps<{
    errors?: Error[]
}>()
</script>

<template>
    <section v-if="errors && errors.length > 0" class="service-errors" aria-labelledby="errors">
        <h2 id="errors">Errors</h2>

        <div class="table-responsive-sm">
            <table class="table dataTable" aria-labelledby="errors">
                <thead>
                    <tr>
                        <th scope="col" class="visually-hidden">Message</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="(err, errIndex) of errors" :key="errIndex">
                        <td>{{ err.message }}</td>
                    </tr>
                </tbody>
            </table>
        </div>
    </section>
</template>

<style scoped>
/* the errors of the specification, flat below the header: the error color marks them, not a frame */
.service-errors {
    margin-bottom: 1rem;
    padding-left: .75rem;
    border-left: 3px solid var(--layout-status-error);
}
.service-errors h2 {
    margin: 0 0 .25rem;
    font-size: .9rem;
    font-weight: 600;
    color: var(--layout-status-error);
}
.service-errors table {
    margin-bottom: 0;
}
.service-errors :deep(td) {
    background-color: transparent;
    padding-left: 0;
}
</style>
