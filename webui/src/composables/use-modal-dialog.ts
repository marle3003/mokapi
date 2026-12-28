import { onBeforeUnmount, onMounted, type Ref } from 'vue'
import { Modal } from 'bootstrap'

// A Bootstrap modal that opens when its component is mounted. `onHidden` tells that the user closed it (Escape, X, Cancel or
// a click outside), the component then goes away. The focus starts in the first field. `hideThen` closes it after the action and
// runs `action` once it is hidden: a component that goes away while Bootstrap still hides the modal breaks it.
export function useModalDialog(element: Readonly<Ref<HTMLElement | null>>, onHidden: () => void) {
    let modal: Modal | undefined
    let afterwards: (() => void) | undefined

    onMounted(() => {
        const el = element.value!
        modal = new Modal(el)
        el.addEventListener('hidden.bs.modal', () => (afterwards ?? onHidden)())
        el.addEventListener('shown.bs.modal', () => el.querySelector<HTMLElement>('.modal-body input, .modal-body select')?.focus())
        modal.show()
    })

    onBeforeUnmount(() => modal?.dispose())

    function hideThen(action: () => void) {
        afterwards = action
        modal?.hide()
    }

    return { hideThen }
}
