import { useTabLink } from '@/composables/tab-link'

// The addresses of the Configs view.
export function useConfigLinks() {
    const link = useTabLink()
    return {
        file: (id: string) => link('config', { id }),
        list: () => link('configs'),
    }
}
