import { useTabLink } from '@/composables/tab-link'

// The addresses of the Playground: the start page and a script.
export function usePlaygroundLinks() {
    const link = useTabLink()
    return {
        script: (name: string) => link('playgroundScript', { name }),
        start: () => link('playground'),
    }
}
