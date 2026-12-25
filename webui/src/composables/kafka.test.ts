import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { formatKey, messageKey } from './kafka'

describe('formatKey', () => {
  it.each([
    [null, 'null'],
    [undefined, 'null'],
    ['"abc"', 'abc'],
    ['null', 'null'],
    ['{"a":1}', '{"a":1}'],
    ['42', '42'],
    ['true', 'true'],
    ['plain text', 'plain text'],
  ])('%s is shown as %s', (json, expected) => {
    expect(formatKey(json)).toBe(expected)
  })
})

describe('messageKey', () => {
  it('shows a text key without JSON quotes', () => {
    expect(messageKey({ value: '"GGOEWXXX0827"' })).toBe('GGOEWXXX0827')
    expect(messageKey({ value: 'GGOEWXXX0827' })).toBe('GGOEWXXX0827')
  })

  it('decodes a binary key as text', () => {
    expect(messageKey({ binary: btoa('order-1') })).toBe('order-1')
  })

  it('prefers the value over the binary form', () => {
    expect(messageKey({ value: 'text', binary: btoa('binary') })).toBe('text')
  })

  it('is empty without a key', () => {
    expect(messageKey(null)).toBe('')
    expect(messageKey(undefined)).toBe('')
    expect(messageKey({})).toBe('')
  })
})

describe('useKafkaGroup and useKafkaClient', () => {
  // The dashboard returns a result that fills in later, like the real one.
  function fakeResult<K extends string, T>(key: K, value: T | null, loading: boolean) {
    return { [key]: ref(value), isLoading: ref(loading), close: vi.fn() } as Record<K, Ref<T | null>> & { isLoading: Ref<boolean>, close: () => void }
  }

  afterEach(() => {
    vi.doUnmock('@/composables/dashboard')
  })

  it('shows the group of the cluster once it has arrived', async () => {
    const answer = fakeResult<'group', KafkaGroup>('group', null, true)
    const getKafkaGroup = vi.fn(() => answer)
    vi.resetModules()
    vi.doMock('@/composables/dashboard', () => ({ useDashboard: () => ({ dashboard: ref({ getKafkaGroup }) }) }))
    const { useKafkaGroup } = await import('./kafka')
    let state!: ReturnType<typeof useKafkaGroup>
    const wrapper = mount(defineComponent({ setup() { state = useKafkaGroup('Kafka World', 'foo'); return () => null } }))

    expect(getKafkaGroup).toHaveBeenCalledWith('Kafka World', 'foo')
    expect(state.isLoading.value).toBe(true)
    expect(state.group.value).toBeNull()

    answer.group.value = { name: 'foo' } as never
    answer.isLoading.value = false
    await nextTick()

    expect(state.isLoading.value).toBe(false)
    expect(state.group.value).toEqual({ name: 'foo' })

    wrapper.unmount()
    expect(answer.close).toHaveBeenCalled()
  })

  it('is not loading and has no client when the cluster does not know it', async () => {
    const answer = fakeResult<'client', KafkaClient>('client', null, false)
    vi.resetModules()
    vi.doMock('@/composables/dashboard', () => ({ useDashboard: () => ({ dashboard: ref({ getKafkaClient: () => answer }) }) }))
    const { useKafkaClient } = await import('./kafka')
    let state!: ReturnType<typeof useKafkaClient>
    mount(defineComponent({ setup() { state = useKafkaClient('Kafka World', 'nobody'); return () => null } }))

    expect(state.isLoading.value).toBe(false)
    expect(state.client.value).toBeNull()
  })
})
