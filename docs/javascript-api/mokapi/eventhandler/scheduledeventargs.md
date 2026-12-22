---
title: ScheduledEventArgs
description: ScheduledEventArgs sets how often a job from every() or cron() runs, whether it starts immediately and which tags identify the job.
---
# ScheduledEventArgs

ScheduledEventArgs is an object used by [every](/docs/javascript-api/mokapi/every.md) and
[cron](/docs/javascript-api/mokapi/cron.md) function.

| Name                  | Type    | Default                        | Description                                                                                                           |
|-----------------------|---------|--------------------------------|-----------------------------------------------------------------------------------------------------------------------|
| times                 | number  | -1                             | How many times the job should execute (-1 for unlimited). The immediate first run counts as one of them.              |
| skipImmediateFirstRun | boolean | `false` (every), `true` (cron) | If true, the job does not run immediately but waits for the first interval or the first match of the cron expression. |
| tags                  | object  | {}                             | Optional tags for identifying the job.                                                                                |

## Examples

Write once to console after one minute

```javascript
import { every } from 'mokapi'

export default function() {
    every('1m', function() {
        console.log('foo')
    }, { times: 1, skipImmediateFirstRun: true })
}
```

The [Timeline](/docs/get-started/dashboard.md#timeline) shows what a run produced as a chain below the run of the job.
