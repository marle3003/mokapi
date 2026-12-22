---
title: EventArgs
description: EventArgs is an object used to configure event handlers registered with the on function.
---
# EventArgs

`EventArgs` is an optional configuration object passed to the
[`on`](/docs/javascript-api/mokapi/on.md) function when registering an event handler.
It allows controlling how and when an event handler is executed.

<div class="table-responsive-sm">
<table>
  <thead>
    <tr>
      <th scope="col" class="col-2">Name</th>
      <th scope="col" class="col-2">Type</th>
      <th scope="col" class="col">Description</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td>tags</td>
      <td><code>object</code></td>
      <td>Adds or overrides existing tags that are used in dashboard.</td>
    </tr>
    <tr>
      <td>track</td>
      <td><code>boolean | <br />(params) => boolean</code></td>
      <td>Controls whether this event handler is tracked in the dashboard. A tracked handler gets <strong>Show request/response</strong> in the trace. The trace lists the handler either way.</td>
    </tr>
    <tr>
      <td>priority</td>
      <td><code>integer</code></td>
      <td>Defines the execution priority of the event handler. Handlers with a higher value are executed first. If no priority is specified, the default priority is <code>0</code>.</td>
    </tr>
  </tbody>
</table>
</div>

## Example: Adding custom tags

The following example registers an event handler and adds a custom tag.

```javascript
import { every } from 'mokapi'

export default function() {
    on('1m', function(request, response) {
        // handler logic
    }, { tags: { foo: 'bar' } })
}
```

## Example: Controlling whether an event handler is tracked in the dashboard

The track field controls whether Mokapi records the execution of an event handler with its request, response
and log entries, so that the dashboard offers **Show request/response** for it. For an HTTP request, the
[Trace](/docs/http/dashboard.md#trace) lists every handler that was called, also one with `track: false`.

It supports two modes:
- true / false — always track or never track 
- a function — decide dynamically per request

### Static tracking

```javascript
on('http', handler, { track: true })
```

### Dynamic tracking (function)

```javascript
on('http', handler, {
    track: (request, response) => request.key !== '/health'
})
```

### Full example: Delay simulation with tracking

```javascript
import { on, delay } from 'mokapi'

export default () => {
    let duration = undefined
    
    on('http', (request, response) => {
        if (request.key === '/simulations/delay') {
            switch (request.method) {
                case 'PUT': 
                    duration = request.query.duration;
                    break;
                case 'DELETE':
                    duration = undefined;
                    break;
            }
        }
    }, { track: true })
    on('http', async (request, response) => {
        if (duration) {
            await delay(duration);
        }
    }, { track: () => duration !== undefined } )
}
```

#### Explanation
- The first handler exposes a control endpoint to configure the delay. 
  - track: true ensures all configuration changes are visible in the dashboard. 
- The second handler applies the delay to incoming requests. 
  - Tracking is enabled only while a delay is active, keeping the dashboard clean when no simulation is running.

## Example: Controlling execution order with priority

When multiple handlers are registered for the same event, the priority
property controls the order in which they are executed.

```javascript
import { on } from 'mokapi'

export default function() {
    on('http', (req, res) => {
        res.data.stage = 'early'
    }, { priority: 10 })

    on('http', (req, res) => {
        res.data.stage = 'default'
    })

    on('http', (req, res) => {
        res.data.stage = 'late'
    }, { priority: -10 })
}
```

In this example:
- The handler with priority 10 is executed first 
- The handler without a priority is executed next (priority 0)
- The handler with priority -10 is executed last