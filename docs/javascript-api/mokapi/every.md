---
title: every( interval, handler, [args] )
description: Use every() in a Mokapi script to run a job at a fixed interval such as 30s or 5m, for example to produce Kafka messages or update shared state.
---
# every( interval, handler, [args] )

Schedules a new periodic job with an interval. Interval string 
is a possibly signed sequence of decimal numbers, each with 
optional fraction and a unit suffix, such as "300ms", "-1.5h" or "2h45m".

### Behavior

- By default, **`every` jobs run immediately**, then repeat according to the interval.
- To skip the immediate run, set `skipImmediateFirstRun: true` in `args`.
- `times` limits the number of runs, see [ScheduledEventArgs](/docs/javascript-api/mokapi/eventhandler/scheduledeventargs.md). The immediate first run counts as one of them.
- Each run appears in the jobs log of the dashboard, see [Jobs](/docs/get-started/dashboard.md#jobs).

| Parameter       | Type     | Description                                                                                                                      |
|-----------------|----------|----------------------------------------------------------------------------------------------------------------------------------|
| interval        | string   | Valid time units are "ns", "us" (or "µs"), "ms", "s", "m", "h".                                                                  |
| handler         | function | The handler function to be executed every `interval`. By default, the first execution happens immediately.                       |
| args (optional) | object   | [ScheduledEventArgs](/docs/javascript-api/mokapi/eventhandler/scheduledeventargs.md) object contains additional event arguments. |

## Example

Write every minute to console.

```javascript
import { every } from 'mokapi'

export default function() {
    every('1m', function() {
        console.log('foo')
    })
}
```

## Effects in the dashboard

What a run produces, such as a Kafka message, appears in the [Timeline](/docs/get-started/dashboard.md#timeline) as a chain below the run of the job. Messages from a `setTimeout` callback or after an `await` stay in that chain. Effects of Lua scripts don't appear.
