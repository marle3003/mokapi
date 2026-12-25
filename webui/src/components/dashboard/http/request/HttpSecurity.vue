<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { Tooltip } from 'bootstrap'

const props = defineProps<{
    security: HttpSecurity[]
}>()

onMounted(() => {
    const tooltipTriggerList = document.querySelectorAll('[data-bs-toggle="tooltip"]')
    tooltipTriggerList.forEach(tooltipTriggerEl => new Tooltip(tooltipTriggerEl))
})

const schemes = computed(() => {
    if (!props.security) {
        return null
    }

    const schemes: {[name: string]: HttpSecurityScheme & { name: string} } = {}
    for (let i = 0; i < props.security.length; i++) {
        const item = props.security[i]!
        const keys = Object.keys(item)
        for (let j = 0; j < keys.length; j++) {
            const schemeName = keys[j]!
            schemes[`${i}-${j}`] = {  ...item[schemeName], ...{ name: schemeName } } as HttpSecurityScheme & { name: string} 
        }
    }
    return schemes
})
const hasOneSecurityScheme = computed(() => {
    if (!props.security) {
        return false
    }
    if (props.security.length === 1) {
        return Object.keys(props.security[0]!).length === 1
    }
    return false
})
function getSchemeClass(scheme: HttpSecurityScheme) {
    switch (scheme.configs['type']) {
        case 'http':
            return scheme.configs.scheme
        default:
            return scheme.configs.type
    }
}
</script>

<template>
    <div class="security">
        <div class="d-flex">
                        <ul id="security-list" class="security-schemes nav nav-pills" role="tablist" v-if="!hasOneSecurityScheme">
                            <li v-for="(sec, index) of security" :key="index">
                                <button class="badge" v-for="(name, index2) of Object.keys(sec)" :key="name" type="button" role="tab"
                                    :id="`sec-scheme-${index}-${index2}-tab`" :class="getSchemeClass(sec[name]!) + (index === 0 && index2 === 0 ? ' active' : '')"
                                    data-bs-toggle="pill" :data-bs-target="`#sec-scheme-${index}-${index2}`"
                                :aria-controls="`sec-scheme-${index}-${index2}`" :aria-selected="index === 0 && index2 === 0"
                                >
                                    {{ name + ' (' + sec[name]?.configs['type'] + ')' }}
                                </button>
                            </li>
                        </ul>
                        <div class="tab-content security-details">
                            <div v-for="(scheme, name) of schemes" :key="name"
                                class="tab-pane fade"
                                :class="name === '0-0' ? 'show active' : ''" :id="`sec-scheme-${name}`" role="tabpanel" :aria-labelledby="`sec-scheme-${name}-tab`"
                            >
                                <div v-if="scheme.configs.type.toUpperCase() === 'APIKEY'">
                                    <div class="row">
                                        <div class="col-2">
                                            <p :id="`security-${name}-name`" class="label">Name</p>
                                            <p :aria-labelledby="`security-${name}-name`">{{ scheme.name }}</p>
                                        </div>
                                        <div class="col">
                                            <p :id="`security-${name}-type`" class="label">Type</p>
                                            <p :aria-labelledby="`security-${name}-name`">{{ scheme.configs.type }}</p>
                                        </div>
                                    </div>
                                    <div class="row">
                                        <div class="col-2">
                                            <p :id="`security-${name}-param-name`" class="label">Parameter Name</p>
                                            <p :aria-labelledby="`security-${name}-param-name`">{{ scheme.configs.name }}</p>
                                        </div>
                                        <div class="col">
                                            <p :id="`security-${name}-location`" class="label">Location</p>
                                            <p :aria-labelledby="`security-${name}-location`">{{ scheme.configs.in }}</p>
                                        </div>
                                    </div>
                                </div>

                                <div v-if="scheme.configs.type.toUpperCase() === 'OAUTH2'">
                                    <div class="row">
                                        <div class="col-2">
                                            <p :id="`security-${name}-name`" class="label">Name</p>
                                            <p :aria-labelledby="`security-${name}-name`">{{ scheme.name }}</p>
                                        </div>
                                        <div class="col">
                                            <p :id="`security-${name}-type`" class="label">Type</p>
                                            <p :aria-labelledby="`security-${name}-type`">{{ scheme.configs.type }}</p>
                                        </div>
                                    </div>
                                    <div class="row">
                                        <div class="col">
                                            <div v-if="scheme.scopes.length > 0">
                                                <p :id="`security-${name}-scopes`" class="label">Scopes</p>
                                                <p :aria-labelledby="`security-${name}-scopes`">{{ scheme.scopes.join(', ') }}</p>
                                            </div>
                                        </div>
                                    </div>
                                    <div class="row">
                                        <div class="col">
                                            <p :id="`security-${name}-flows`" class="label">Flows</p>
                                            <table class="table dataTable" :aria-labelledby="`security-${name}-flows`">
                                                <thead>
                                                    <tr>
                                                        <th scope="col" class="text-left" style="width: 15%">Type</th>
                                                        <th scope="col" class="text-left">Scopes</th>
                                                        <th scope="col" class="text-left">Authorization URL</th>
                                                        <th scope="col" class="text-left">Token URL</th>
                                                        <th scope="col" class="text-left">Refresh URL</th>
                                                    </tr>
                                                </thead>
                                                <tbody>
                                                    <tr v-for="(flow, name) of scheme.configs.flows" :key="name">
                                                        <td>{{ name }}</td>
                                                        <td>
                                                            <div v-for="scope of Object.keys(flow.scopes)" :key="scope" :data-bs-title="flow.scopes[scope]" data-bs-toggle="tooltip" data-bs-placement="top">
                                                                {{ scope }}
                                                            </div>
                                                        </td>
                                                        <td>{{ flow.authorizationUrl }}</td>
                                                        <td>{{ flow.TokenUrl }}</td>
                                                        <td>{{ flow.RefreshUrl }}</td>
                                                    </tr>
                                                </tbody>
                                            </table>
                                        </div>
                                    </div>
                                </div>

                                <div v-if="scheme.configs.type.toUpperCase() === 'HTTP' && scheme.configs.scheme.toUpperCase() === 'BASIC'">
                                    <div class="row">
                                        <div class="col-2">
                                            <p :id="`security-${name}-name`" class="label">Name</p>
                                            <p :aria-labelledby="`security-${name}-name`">{{ scheme.name }}</p>
                                        </div>
                                        <div class="col">
                                            <p :id="`security-${name}-type`" class="label">Type</p>
                                            <p :aria-labelledby="`security-${name}-type`">{{ scheme.configs.type }}</p>
                                        </div>
                                    </div>
                                    <div class="row">
                                        <div class="col-2">
                                            <p :id="`security-${name}-scheme`" class="label">Scheme</p>
                                            <p :aria-labelledby="`security-${name}-scheme`">{{ scheme.configs.scheme }}</p>
                                        </div>
                                    </div>
                                </div>

                                <div v-if="scheme.configs.type.toUpperCase() === 'HTTP' && scheme.configs.scheme.toUpperCase() === 'BEARER'">
                                    <div class="row">
                                        <div class="col-2">
                                            <p :id="`security-${name}-name`" class="label">Name</p>
                                            <p :aria-labelledby="`security-${name}-name`">{{ scheme.name }}</p>
                                        </div>
                                        <div class="col">
                                            <p :id="`security-${name}-type`" class="label">Type</p>
                                            <p :aria-labelledby="`security-${name}-type`">{{ scheme.configs.type }}</p>
                                        </div>
                                    </div>
                                    <div class="row">
                                        <div class="col-2">
                                            <p :id="`security-${name}-scheme`" class="label">Scheme</p>
                                            <p :aria-labelledby="`security-${name}-scheme`">{{ scheme.configs.scheme }}</p>
                                        </div>
                                        <div class="col-2">
                                            <p :id="`security-${name}-format`" class="label">Format</p>
                                            <p :aria-labelledby="`security-${name}-format`">{{ scheme.configs.bearerFormat }}</p>
                                        </div>
                                    </div>
                                </div>

                            </div>
                        </div>
                    </div>
    </div>
</template>

<style scoped>
/* flat: the schemes are a plain list, a hairline separates them from their details */
.security {
    font-size: 0.9rem;
}
.security-schemes {
    flex: none;
    flex-direction: column;
    flex-wrap: nowrap;
    align-items: flex-start;
    gap: 0.5rem;
    margin: 0;
    padding: 0 1rem 0 0;
    list-style: none;
}
.security-schemes li {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.3rem;
}
.security-details {
    flex: 1;
    min-width: 0;
    padding-left: 1rem;
}
.security-schemes + .security-details {
    border-left: 1px solid var(--layout-border);
}
.security p {
    margin: 0 0 0.5rem;
}
.security .label {
    margin-bottom: 0.15rem;
    font-size: 0.7rem;
    color: var(--layout-text-muted);
}
.security button.badge {
    font-size: 0.75rem;
    border: 0;
}
.security button.badge.oauth2 {
    --badge-color: var(--badge-bg-blue);
    background-color: var(--badge-color);
}
.security button.badge.apiKey {
    --badge-color: var(--badge-bg-green);
    background-color: var(--badge-color);
}
.security button.badge.basic {
    --badge-color: var(--badge-bg-olive);
    background-color: var(--badge-color);
}
.security button.badge.bearer {
    --badge-color: var(--badge-bg-blue);
    background-color: var(--badge-color);
}
.security button.badge.active {
    outline: 3px solid color-mix(in srgb, var(--badge-color) 50%, transparent);
}
.security .tab-pane {
    padding: 0;
}
.security .row {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr));
    gap: 0 1rem;
    margin: 0 0 0.8rem;
}
/* the columns of a row share the room by their content, not by the 12 columns of the grid */
.security .row > * {
    width: auto;
    max-width: 100%;
    padding: 0;
}
</style>
