import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'

vi.mock('@/components/dashboard/SourceView.vue', () => import('@/test-support/source-view-stub'))
vi.mock('../../SchemaExpand.vue', () => ({ default: { template: '<button type="button">Expand</button>' } }))
vi.mock('../../SchemaValidate.vue', () => ({ default: { template: '<button type="button">Example & Validate</button>' } }))
vi.mock('../../SourceView.vue', () => import('@/test-support/source-view-stub'))

import HttpResponseCard from './HttpResponseCard.vue'

function schema(property: string): Schema {
  return { type: 'object', properties: { [property]: { type: 'string' } } } as unknown as Schema
}

function responses(): HttpResponse[] {
  return [
    { statusCode: 'default', description: 'Unexpected error', contents: [{ type: 'application/json', schema: schema('fault') }] },
    { statusCode: 404, description: 'Pet not found' },
    {
      statusCode: 200, description: 'The pet',
      contents: [{ type: 'application/json', schema: schema('petJson') }, { type: 'application/xml', schema: schema('petXml') }],
      headers: [{ name: 'X-Rate-Limit', description: 'calls per hour', schema: { type: 'integer' } }],
    },
  ] as unknown as HttpResponse[]
}

const operation = (list: HttpResponse[] = responses()) => ({ method: 'get', responses: list }) as unknown as HttpOperation

function mountCard(op = operation()) {
  return mount(HttpResponseCard, { props: { operation: op, path: '/pet/{petId}' }, attachTo: document.body })
}

type Card = ReturnType<typeof mountCard>
const buttons = (card: Card) => card.findAll('[role="group"][aria-label="Response status"] button')
const statuses = (card: Card) => buttons(card).map(b => b.text())
const pressed = (card: Card) => buttons(card).filter(b => b.attributes('aria-pressed') === 'true').map(b => b.text())
const schemaText = (card: Card) => card.find('pre').text()
const typeSelect = (card: Card) => card.find('select[aria-label="Response content type"]')

describe('HttpResponseCard', () => {
  it('is the region Response with its status codes in the row of the title', () => {
    const card = mountCard()

    expect(card.get('section').attributes('aria-labelledby')).toBe(card.get('h2').attributes('id'))
    expect(card.get('h2').text()).toBe('Response')
    expect(card.get('.io-title').findAll('button')).toHaveLength(3)
  })

  it('lists the status codes with their reason, the default last, and marks the first', () => {
    const card = mountCard()

    expect(statuses(card)).toEqual(['200 OK', '404 Not Found', 'default'])
    expect(pressed(card)).toEqual(['200 OK'])
  })

  it('shows the description and the schema of the status code', async () => {
    const card = mountCard()
    expect(card.get('[aria-label="Response body description"]').text()).toBe('The pet')
    expect(schemaText(card)).toContain('petJson')

    await buttons(card)[2]!.trigger('click')

    expect(pressed(card)).toEqual(['default'])
    expect(card.get('[aria-label="Response body description"]').text()).toBe('Unexpected error')
    expect(schemaText(card)).toContain('fault')
  })

  it('shows the headers of the status code below the schema', () => {
    const card = mountCard()

    expect(card.get('.io-extra').text()).toContain('X-Rate-Limit')
  })

  it('has no schema and no controls for a status code without a body', async () => {
    const card = mountCard()

    await buttons(card)[1]!.trigger('click')

    expect(card.find('pre').exists()).toBe(false)
    expect(card.text()).not.toContain('Expand')
    expect(card.get('[aria-label="Response body description"]').text()).toBe('Pet not found')
  })

  it('offers the content types of the status code and shows the picked one', async () => {
    const card = mountCard()
    expect(typeSelect(card).findAll('option').map(o => o.text())).toEqual(['application/json', 'application/xml'])

    await typeSelect(card).setValue('application/xml')

    expect(schemaText(card)).toContain('petXml')
  })

  it('keeps the picked content type of a status code while another status code is shown', async () => {
    const card = mountCard()
    await typeSelect(card).setValue('application/xml')

    await buttons(card)[2]!.trigger('click')
    await buttons(card)[0]!.trigger('click')

    expect(schemaText(card)).toContain('petXml')
  })

  it('keeps the status code and the content type when the service is loaded again', async () => {
    const card = mountCard()
    await buttons(card)[0]!.trigger('click')
    await typeSelect(card).setValue('application/xml')

    // new objects, as after a reload
    await card.setProps({ operation: operation() })

    expect(pressed(card)).toEqual(['200 OK'])
    expect(schemaText(card)).toContain('petXml')
  })

  it('falls back to the first status code when the selected one is removed', async () => {
    const card = mountCard()
    await buttons(card)[2]!.trigger('click')
    expect(pressed(card)).toEqual(['default'])

    await card.setProps({ operation: operation(responses().filter(r => r.statusCode !== 'default')) })

    expect(pressed(card)).toEqual(['200 OK'])
    expect(schemaText(card)).toContain('petJson')
  })

  it('falls back to the first content type when the picked one is removed', async () => {
    const card = mountCard()
    await typeSelect(card).setValue('application/xml')

    const reloaded = responses()
    reloaded[2]!.contents = reloaded[2]!.contents.slice(0, 1)
    await card.setProps({ operation: operation(reloaded) })

    expect(schemaText(card)).toContain('petJson')
  })

  it('says that an operation defines no responses', () => {
    const card = mountCard(operation([]))

    expect(buttons(card)).toHaveLength(0)
    expect(card.get('h2').text()).toBe('Response')
    expect(card.get('.io-note').text()).toBe('This method defines no responses.')
  })
})
