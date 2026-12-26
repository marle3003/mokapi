<script setup lang="ts">
// The query syntax in a few lines: what a word does, and what a field and a number can do. It stands below the list of the search.
const tips: { query: string, meaning: string }[] = [
    { query: '+pet -kafka', meaning: 'must contain, must not contain' },
    { query: '"pet/10"', meaning: 'exactly this text' },
    { query: 'pet*', meaning: 'starts with' },
    { query: 'pet~', meaning: 'similar, allows typos' },
    { query: 'method:POST', meaning: 'only in this field' },
    { query: '+statusCode:>=400', meaning: 'compares numbers' },
]
</script>

<template>
    <section class="search-tips" aria-label="Search tips">
        <p>Words are combined with OR.</p>
        <dl>
            <template v-for="tip in tips" :key="tip.query">
                <dt><code>{{ tip.query }}</code></dt>
                <dd>{{ tip.meaning }}</dd>
            </template>
        </dl>
    </section>
</template>

<style scoped>
.search-tips {
    margin-top: .875rem;
    padding-top: .625rem;
    border-top: 1px solid var(--layout-border);
    color: var(--layout-text-muted);
    font-size: .8rem;
}
.search-tips p {
    margin: 0 0 .375rem;
}
.search-tips dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: .3rem .75rem;
    margin: 0;
}
.search-tips dd {
    margin: 0;
}
.search-tips code {
    color: var(--layout-accent);
    font-size: .75rem;
    font-weight: 400;
}
</style>
