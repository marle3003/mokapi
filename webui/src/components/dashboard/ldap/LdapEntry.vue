<script setup lang="ts">
import { computed } from 'vue'
import { serviceRoute } from '@/composables/breadcrumb'
import { ldapEntryTitle } from '@/composables/search-detail'
import { useLdapEntry } from '@/composables/use-ldap-entry'
import DetailFact from '../DetailFact.vue'
import DetailHeader from '../DetailHeader.vue'
import DetailLoadNotice from '../DetailLoadNotice.vue'
import DetailSection from '../DetailSection.vue'

// An entry of the directory with its attributes, as the search shows it on the right. The service has no page for its entries, so
// this is the only place that has them. The service and the DN are read once, a view for another entry is mounted again.
// Mokapi masks the value of a password.
const props = defineProps<{ service: string, dn: string }>()
const { entry, state, retry } = useLdapEntry(props.service, props.dn)

// the attributes in the order of their names, the values in the order of the directory
const attributes = computed(() => Object.entries(entry.value?.attributes ?? {}).sort(([a], [b]) => a.localeCompare(b)))
</script>

<template>
    <detail-load-notice :state="state" :subject="props.dn ? 'LDAP entry' : 'Root entry'" :has-data="!!entry" @retry="retry" />

    <template v-if="entry">
        <detail-header kind="Entry" :name="ldapEntryTitle(entry.dn)" type="LDAP">
            <detail-fact label="Service">
                <router-link :to="serviceRoute('ldap', service)">{{ service }}</router-link>
            </detail-fact>
        </detail-header>

        <detail-section title="Attributes" :empty="attributes.length === 0 ? 'This entry has no attributes.' : undefined">
            <div class="table-responsive-sm">
                <table class="table dataTable" aria-label="Attributes">
                    <thead>
                        <tr>
                            <th scope="col" class="text-left">Name</th>
                            <th scope="col" class="text-left">Values</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr v-for="[name, values] in attributes" :key="name">
                            <td class="ldap-attribute-name">{{ name }}</td>
                            <td>
                                <ul class="ldap-attribute-values">
                                    <li v-for="(value, i) in values" :key="i">{{ value }}</li>
                                </ul>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
        </detail-section>
    </template>
</template>
