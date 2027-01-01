import { describe, expect, it } from 'vitest'
import { failedStatusTone, failureReason, failureTone, reasonLine, rowFailure, scriptErrorStatus } from './event-failure'

const failure = (status: string, reason = 'something is wrong'): EventFailure => ({ status, reason })

describe('failureReason', () => {
  describe('in a log without a status column', () => {
    it.each(['Rejected', 'Invalid message', scriptErrorStatus])('starts with the status "%s"', status => {
      expect(failureReason(failure(status), false)).toEqual({ prefix: `${status}:`, text: 'something is wrong' })
    })

    it('shows the status alone for an empty reason', () => {
      expect(failureReason(failure('Rejected', ''), false)).toEqual({ prefix: 'Rejected', text: '' })
    })
  })

  describe('in a log with a status column', () => {
    it('is the reason alone, the column has the status', () => {
      expect(failureReason(failure('EntryAlreadyExists'), true)).toEqual({ text: 'something is wrong' })
    })

    it('names a script error, because the column can say success then', () => {
      expect(failureReason(failure(scriptErrorStatus), true)).toEqual({ prefix: 'Script error:', text: 'something is wrong' })
    })

    it('has nothing to show for an empty reason, the column says enough', () => {
      expect(failureReason(failure('Rejected', ''), true)).toBeUndefined()
    })

    it('still names a script error with an empty reason', () => {
      expect(failureReason(failure(scriptErrorStatus, ''), true)).toEqual({ prefix: 'Script error', text: '' })
    })
  })

  describe('of an effect (failedIn)', () => {
    it('puts the protocol of the effect in front of the reason, without the status', () => {
      expect(failureReason(failure('Error', 'dial tcp 10.2.0.7:443: refused'), true, 'HTTP→'))
        .toEqual({ prefix: 'HTTP→:', text: 'dial tcp 10.2.0.7:443: refused' })
    })

    it('names the status after the protocol of an effect without a reason, also with a status column', () => {
      expect(failureReason(failure('Busy', ''), true, 'LDAP')).toEqual({ prefix: 'LDAP: Busy', text: '' })
      expect(failureReason(failure('Busy', ''), false, 'LDAP')).toEqual({ prefix: 'LDAP: Busy', text: '' })
    })

    it('names the script error of an effect, the status of the root can say success', () => {
      expect(failureReason(failure(scriptErrorStatus, 'boom'), true, 'Kafka')).toEqual({ prefix: 'Kafka: Script error:', text: 'boom' })
      expect(failureReason(failure(scriptErrorStatus, ''), true, 'Kafka')).toEqual({ prefix: 'Kafka: Script error', text: '' })
    })
  })

  it('keeps all lines of a reason, the row cuts them off and the tooltip shows them', () => {
    expect(failureReason(failure('Rejected', '2 validation errors:\n\t- /id: missing'), false)?.text)
      .toBe('2 validation errors:\n\t- /id: missing')
  })
})

describe('failureTone', () => {
  it.each([
    ['400 Bad Request', 'warning'], ['404 Not Found', 'warning'],
    ['500 Internal Server Error', 'error'], ['Rejected', 'error'], [scriptErrorStatus, 'error'], ['4000', 'error'],
  ])('of "%s" is %s', (status, tone) => {
    expect(failureTone(status)).toBe(tone)
  })
})

describe('reasonLine', () => {
  it('joins the prefix and the text, or takes the one there is', () => {
    expect(reasonLine({ prefix: 'Rejected:', text: 'no such mailbox' })).toBe('Rejected: no such mailbox')
    expect(reasonLine({ text: 'no such mailbox' })).toBe('no such mailbox')
    expect(reasonLine({ prefix: 'Rejected', text: '' })).toBe('Rejected')
  })
})

describe('failedStatusTone', () => {
  it('is the tone of the failure the status column names', () => {
    expect(failedStatusTone(failure('EntryAlreadyExists'))).toBe('error')
    expect(failedStatusTone(failure('404 Not Found'))).toBe('warning')
  })

  it('leaves the status alone after a script error, or without a failure', () => {
    expect(failedStatusTone(failure(scriptErrorStatus))).toBeUndefined()
    expect(failedStatusTone(undefined)).toBeUndefined()
  })
})

describe('rowFailure', () => {
  const event = (data: object, failure?: EventFailure) => ({ data, failure }) as unknown as ServiceEvent
  const rejected = { status: 'Rejected', reason: '1 validation error:\n\t- /a: invalid type (type)' }

  it('has the first violation as the reason, and keeps the status', () => {
    const data = { validationErrors: [{ path: '/a', message: 'invalid type' }] }

    expect(rowFailure(event(data, rejected))).toEqual({ status: 'Rejected', reason: '/a: invalid type' })
  })

  it('is the failure as it is without violations', () => {
    expect(rowFailure(event({}, rejected))).toBe(rejected)
  })

  it('is none for an event that did not fail, also with violations', () => {
    expect(rowFailure(event({ validationErrors: [{ message: 'x' }] }))).toBeUndefined()
  })
})
