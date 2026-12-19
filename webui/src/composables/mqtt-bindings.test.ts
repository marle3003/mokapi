import { describe, expect, it } from 'vitest'
import { sortedEntries, formatBindings, formatBindingValue, sortOperations } from './mqtt-bindings'

describe('sortedEntries', () => {
    it('sorts the fields by name', () => {
        expect(sortedEntries({ qos: 1, bindingVersion: '0.2.0' })).toEqual([['bindingVersion', '0.2.0'], ['qos', 1]])
    })

    it('is empty without fields', () => {
        expect(sortedEntries(undefined)).toEqual([])
    })
})

describe('formatBindingValue', () => {
    it('shows primitives as text', () => {
        expect(formatBindingValue(1)).toBe('1')
        expect(formatBindingValue(false)).toBe('false')
        expect(formatBindingValue('offline')).toBe('offline')
    })

    it('shows objects as compact JSON', () => {
        expect(formatBindingValue({ topic: 'a', qos: 1 })).toBe('{"qos":1,"topic":"a"}')
    })

    it('sorts the fields of nested objects and keeps arrays in order', () => {
        expect(formatBindingValue({ type: 'object', enum: ['b', 'a'], properties: { z: { x: true }, a: 1 } }))
            .toBe('{"enum":["b","a"],"properties":{"a":1,"z":{"x":true}},"type":"object"}')
    })
})

describe('formatBindings', () => {
    it('lists name and value sorted by name', () => {
        expect(formatBindings({ retain: true, qos: 1 })).toBe('qos: 1, retain: true')
    })

    it('is empty without bindings', () => {
        expect(formatBindings(undefined)).toBe('')
    })
})

describe('sortOperations', () => {
    it('sorts by name without changing the given list', () => {
        const operations: MqttOperation[] = [
            { name: 'b', action: 'send' },
            { name: 'a', action: 'receive' },
        ]
        expect(sortOperations(operations).map(o => o.name)).toEqual(['a', 'b'])
        expect(operations.map(o => o.name)).toEqual(['b', 'a'])
    })

    it('is empty without operations', () => {
        expect(sortOperations(undefined)).toEqual([])
    })
})
