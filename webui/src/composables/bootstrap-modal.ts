import type { Collapse, Modal } from 'bootstrap'

// Bootstrap's JavaScript touches `document` when it is imported, so it can't be imported at module
// level in code that is also rendered on the server. Dialogs are only opened in the browser.
export async function loadModal(): Promise<typeof Modal> {
    return (await import('bootstrap')).Modal
}

export async function loadCollapse(): Promise<typeof Collapse> {
    return (await import('bootstrap')).Collapse
}
