import type { MockEvent } from './dashboard-data'

// Log entries of Mokapi and of its scripts are events too (api/handler_events.go lists them with the
// traits level and type log). The mock does not list them in /api/events, because the Timeline and the
// logs would count them. The search finds them, and /api/events/{id} answers them.
export const logEntries: MockEvent[] = [
    {
        id: '1091e000-0000-4000-8000-000000000001',
        traits: { namespace: 'http', name: 'Swagger Petstore', level: 'error', type: 'log' },
        time: '2026-02-13T10:00:00.482366+01:00',
        data: {
            level: 'error',
            message: 'script examples/mokapi/pets.js failed: ReferenceError: foo is not defined'
        }
    },
    {
        id: '1091e000-0000-4000-8000-000000000002',
        traits: { level: 'info', type: 'log' },
        time: '2026-02-13T09:59:00.000000+01:00',
        data: { level: 'info', message: 'Mokapi is ready' }
    },
    {
        id: '1091e000-0000-4000-8000-000000000003',
        traits: { namespace: 'http', name: 'Swagger Petstore', level: 'warn', type: 'log' },
        time: '2026-02-13T09:58:00.000000+01:00',
        data: { level: 'warn', message: 'response of GET /pet/findByStatus is deprecated' }
    }
]
