import { computed } from 'vue'
import type { MaybeRefOrGetter } from 'vue'
import { useRequestEvent } from '@/composables/request-event'
import { useMail } from '@/composables/use-mail'
import { mailStatus } from '@/composables/mail'
import type { ServiceLoadState } from '@/composables/service'

// A recorded mail event by id and, for an accepted mail, the mail it names. The content of the mail
// has a load state of its own (`contentState`): the mail is gone when it is not (or no longer) in a mailbox
// store, and it can fail to load while the event is there. The event still tells what happened. Used by the
// detail panel of the mail log.
export function useMailEvent(id: MaybeRefOrGetter<string>) {
    const { event, data, state, retry } = useRequestEvent<SmtpEventData>(id)

    const rejected = computed(() => !!data.value && mailStatus(data.value) === 'Rejected')
    const messageId = computed(() => rejected.value ? undefined : data.value?.messageId)
    const { mail, state: mailState, retry: retryContent } = useMail(messageId)

    // A rejected mail has no content. An accepted one without message id names no mail to ask for.
    const contentState = computed<ServiceLoadState | undefined>(() => {
        if (!data.value || rejected.value) return undefined
        return messageId.value ? mailState.value : { status: 'notFound' }
    })

    return { event, data, state, retry, mail, rejected, contentState, retryContent }
}
