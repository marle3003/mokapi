import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

vi.mock('../../SchemaExpand.vue', () => ({ default: { template: '<button type="button">Expand</button>' } }))
vi.mock('../../SchemaValidate.vue', () => ({ default: { props: ['name'], template: '<button type="button" :data-name="name">Example & Validate</button>' } }))
vi.mock('../../SourceView.vue', () => import('@/test-support/source-view-stub'))

import HttpRequestCard from './HttpRequestCard.vue'

function schema(property: string): Schema {
  return { type: 'object', properties: { [property]: { type: 'string' } } } as unknown as Schema
}

function body(types = ['application/json', 'application/xml']): HttpRequestBody {
  return { description: 'The pet to add', required: true, contents: types.map(type => ({ type, schema: schema(type === 'application/json' ? 'petJson' : 'petXml') })) } as unknown as HttpRequestBody
}

const operation = (requestBody?: HttpRequestBody) => ({ method: 'post', requestBody }) as unknown as HttpOperation

function mountCard(op = operation(body()), path = '/pet/{petId}/photos') {
  return mount(HttpRequestCard, { props: { operation: op, path } })
}

type Card = ReturnType<typeof mountCard>
const typeSelect = (card: Card) => card.find('select[aria-label="Request content type"]')
const schemaText = (card: Card) => card.find('pre').text()

describe('HttpRequestCard', () => {
  it('is the region Request body', () => {
    const card = mountCard()

    expect(card.get('section').attributes('aria-labelledby')).toBe(card.get('h2').attributes('id'))
    expect(card.get('h2').text()).toBe('Request body')
  })

  it('shows the description, that the body is required, its schema and the controls below it', () => {
    const card = mountCard()

    expect(card.get('.io-description').text()).toBe('The pet to add')
    expect(card.get('[aria-label="Required"]').text()).toBe('true')
    expect(schemaText(card)).toContain('petJson')
    expect(card.get('.io-controls').text()).toContain('Expand')
    expect(card.get('.io-controls').text()).toContain('Example & Validate')
  })

  it('shows false when the specification does not say that the body is required', () => {
    const card = mountCard(operation({ ...body(), required: undefined } as unknown as HttpRequestBody))

    expect(card.get('[aria-label="Required"]').text()).toBe('false')
  })

  it('names the validation of the schema by the last segment of the path that is no parameter', () => {
    const card = mountCard()

    expect(card.get('[data-name]').attributes('data-name')).toBe('photos')
  })

  it('says that a method has no request body and shows no schema', () => {
    const card = mountCard(operation(undefined))

    expect(card.get('.io-note').text()).toBe('This method has no request body.')
    expect(card.find('pre').exists()).toBe(false)
    expect(card.find('.io-controls').text()).toBe('')
  })

  it('shows the content type as text when there is only one', () => {
    const card = mountCard(operation(body(['application/json'])))

    expect(typeSelect(card).exists()).toBe(false)
    expect(card.get('span[aria-label="Request content type"]').text()).toBe('application/json')
  })

  it('shows the schema of the picked content type', async () => {
    const card = mountCard()

    await typeSelect(card).setValue('application/xml')

    expect(schemaText(card)).toContain('petXml')
  })

  it('keeps the picked content type when the service is loaded again', async () => {
    const card = mountCard()
    await typeSelect(card).setValue('application/xml')

    await card.setProps({ operation: operation(body()) })

    expect(schemaText(card)).toContain('petXml')
    expect((typeSelect(card).element as HTMLSelectElement).value).toBe('application/xml')
  })

  it('falls back to the first content type when the picked one is removed', async () => {
    const card = mountCard()
    await typeSelect(card).setValue('application/xml')

    await card.setProps({ operation: operation(body(['application/json', 'application/yaml'])) })

    expect(schemaText(card)).toContain('petJson')
  })
})
