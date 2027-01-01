import { h } from 'vue'

// SchemaValidate.vue pulls in ace and the connection: a test that only needs to know where its button is uses this.
export default { render: () => h('button', { type: 'button' }, 'Validate') }
