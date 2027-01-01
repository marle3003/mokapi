import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { tableRows, text } from '@/test-support/dom-queries'
import ValidationErrors from './ValidationErrors.vue'

const show = (errors: ValidationError[], total?: number) => mount(ValidationErrors, { props: { errors, total } })
const tables = (wrapper: ReturnType<typeof show>) => wrapper.findAll('table').map(t => t.element)
const headings = (wrapper: ReturnType<typeof show>) => wrapper.findAll('.validation-heading').map(h => text(h.element))

const price: ValidationError = { location: 'request.body', path: '/items/2/price', keyword: 'type', message: 'invalid type, expected number but got string' }
const customer: ValidationError = { location: 'request.body', path: '', keyword: 'required', message: 'required properties are missing: customer' }

describe('ValidationErrors', () => {
    it('is a table with an accessible name and a row of path, error and keyword per violation', () => {
        const wrapper = show([price, customer])

        const [table] = tables(wrapper)
        expect(table.getAttribute('aria-label')).toBe('Validation errors, Request body')
        expect([...table.querySelectorAll('th')].map(th => text(th))).toEqual(['Path', 'Error', 'Keyword'])
        // the keyword is below the message in a narrow view, CSS shows one of the two
        expect(tableRows(table)).toEqual([
            ['/items/2/price', 'invalid type, expected number but got string type', 'type'],
            ['/ whole document', 'required properties are missing: customer required', 'required'],
        ])
    })

    it('has a heading with the location and its number of violations', () => {
        expect(headings(show([price, customer]))).toEqual(['Request body 2 validation errors'])
    })

    it('has a table per location, with its own heading', () => {
        const wrapper = show([
            { location: 'request.query.status', path: '', keyword: 'enum', message: 'no match' },
            { location: 'request.query.limit', path: '', keyword: 'type', message: 'wrong type' },
        ])

        expect(headings(wrapper)).toEqual(['Query parameter status 1 validation error', 'Query parameter limit 1 validation error'])
        expect(tables(wrapper).map(t => tableRows(t)[0][0])).toEqual(['whole value', 'whole value'])
    })

    it('has no heading without a location', () => {
        const wrapper = show([{ path: '/a', keyword: 'type', message: 'wrong' }])

        expect(headings(wrapper)).toEqual([])
        expect(tables(wrapper)[0].getAttribute('aria-label')).toBe('Validation errors')
    })

    it('says "none" for an error without a path', () => {
        const wrapper = show([{ location: 'request.body', message: 'unexpected end of JSON input' }])

        expect(tableRows(tables(wrapper)[0])).toEqual([['none', 'unexpected end of JSON input', '']])
    })

    it('lets a long path wrap before a segment and keeps its text', () => {
        const wrapper = show([price])

        const path = wrapper.get('tbody td.path')
        expect(text(path.element)).toBe('/items/2/price')
        // a break opportunity before every segment but the first
        expect(path.findAll('wbr')).toHaveLength(2)
    })

    it('shows nested reasons as rows of their own, indented', () => {
        const wrapper = show([{ path: '/contact', keyword: 'anyOf', message: 'does not match any schema', errors: [{ path: '/contact/mail', keyword: 'format', message: 'no email' }] }])

        const rows = wrapper.findAll('tbody tr')
        expect(rows.map(row => row.attributes('data-depth'))).toEqual(['0', '1'])
        expect(rows[1].get('td').attributes('style')).toContain('--depth: 1')
    })

    it('says how many nested reasons are not recorded', () => {
        const wrapper = show([{ path: '/a', keyword: 'anyOf', message: 'no match', errors: [{ path: '/a', keyword: 'type', message: 'wrong' }], errorCount: 36 }])

        expect(tableRows(tables(wrapper)[0])[2]).toEqual(['35 more are not recorded.'])
    })

    it('says below a cut list how many violations are missing', () => {
        const wrapper = show([price, customer], 5000)

        expect(text(wrapper.get('.validation-cut').element)).toBe('4998 more are not recorded. An event keeps the first 2.')
    })

    it('has no such line for a complete list', () => {
        expect(show([price]).find('.validation-cut').exists()).toBe(false)
    })

    it('shows markup in path, message and keyword as text', () => {
        const markup = '<img src=x onerror=alert(1)>'
        const wrapper = show([{ location: `request.query.${markup}`, path: `/${markup}`, keyword: markup, message: markup }])

        expect(wrapper.element.querySelector('img')).toBeNull()
        expect(tableRows(tables(wrapper)[0])[0]).toEqual([`/${markup}`, `${markup} ${markup}`, markup])
        expect(headings(wrapper)[0]).toContain(markup)
    })
})
