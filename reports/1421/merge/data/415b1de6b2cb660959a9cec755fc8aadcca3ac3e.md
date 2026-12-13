# Instructions

- Following Playwright test failed.
- Explain why, be concise, respect Playwright best practices.
- Provide a snippet of code with the fix, if possible.

# Test info

- Name: dashboard/mqtt/request-log.spec.ts >> MQTT request log >> Pause >> a new request appears on top and the selection stays on the same request
- Location: e2e/tests/dashboard/mqtt/request-log.spec.ts:385:9

# Error details

```
Error: expect(locator).toHaveCount(expected) failed

Locator:  getByRole('region', { name: 'Connection & Subscription Requests' }).getByRole('table', { name: 'Connection & Subscription Requests' }).locator('tbody tr')
Expected: 4
Received: 3
Timeout:  5000ms

Call log:
  - Expect "toHaveCount" getByRole('region', { name: 'Connection & Subscription Requests' }).getByRole('table', { name: 'Connection & Subscription Requests' }).locator('tbody tr') with timeout 5000ms
  - waiting for getByRole('region', { name: 'Connection & Subscription Requests' }).getByRole('table', { name: 'Connection & Subscription Requests' }).locator('tbody tr')
    13 × locator resolved to 3 elements
       - unexpected value "3"

```

# Page snapshot

```yaml
- generic [ref=e2]:
  - banner [ref=e3]:
    - navigation "Main" [ref=e4]:
      - generic [ref=e5]:
        - link [ref=e6] [cursor=pointer]:
          - /url: ./
          - img "Mokapi - Open-Source Multi-Protocol Mock API Tool" [ref=e7]
        - text:     
        - generic [ref=e8]:
          - list [ref=e10]:
            - listitem [ref=e11]:
              - link "Dashboard" [ref=e12] [cursor=pointer]:
                - /url: /dashboard?refresh=20
            - listitem [ref=e13]:
              - generic [ref=e14]:
                - generic [ref=e15]:
                  - link "Docs" [ref=e16] [cursor=pointer]:
                    - /url: /docs
                  - text:  
                - text:                                              
            - listitem [ref=e17]:
              - generic [ref=e18]:
                - generic [ref=e19]:
                  - link "Resources" [ref=e20] [cursor=pointer]:
                    - /url: https://mokapi.io/resources
                  - text:  
                - text:      
          - generic [ref=e21]:
            - button "Classic view" [ref=e22] [cursor=pointer]
            - link "v0.11.0" [ref=e23] [cursor=pointer]:
              - /url: https://github.com/marle3003/mokapi
            - button "Search" [ref=e24] [cursor=pointer]:
              - generic "Search" [ref=e25]: 
            - button "" [ref=e26] [cursor=pointer]:
              - generic "Switch to light mode" [ref=e27]: 
              - text: 
  - text: 
  - main [ref=e30]:
    - status
    - region "Dashboard" [ref=e31]:
      - heading "Dashboard" [level=1] [ref=e32]
      - generic [ref=e33]:
        - navigation "Activity bar" [ref=e34]:
          - button "Services" [pressed] [ref=e35] [cursor=pointer]:
            - generic [aria-hidden] [ref=e36]: 
          - button "Search" [ref=e37] [cursor=pointer]:
            - generic [aria-hidden] [ref=e38]: 
          - link "Jobs" [ref=e39] [cursor=pointer]:
            - /url: /dashboard/jobs
            - generic [aria-hidden] [ref=e40]: 
          - link "Configs" [ref=e41] [cursor=pointer]:
            - /url: /dashboard/configs
            - generic [aria-hidden] [ref=e42]: 
          - link "Faker" [ref=e43] [cursor=pointer]:
            - /url: /dashboard/faker
            - generic [aria-hidden] [ref=e44]: 
        - complementary "Sidebar" [ref=e45]:
          - searchbox "Filter services" [ref=e48]
          - list [ref=e49]:
            - listitem [ref=e50]:
              - link "Overview" [ref=e51] [cursor=pointer]:
                - /url: /dashboard
          - generic [ref=e52]:
            - heading "Pinned" [level=2] [ref=e53]
            - paragraph [ref=e54]: Pin a tab with its star.
          - generic [ref=e55]:
            - generic [ref=e56]:
              - button "Collapse HTTP" [expanded] [ref=e57] [cursor=pointer]:
                - generic [aria-hidden] [ref=e58]: 
              - link "HTTP" [ref=e59] [cursor=pointer]:
                - /url: /dashboard/http
            - list "HTTP services" [ref=e60]:
              - listitem [ref=e61]:
                - link "Books API 0" [ref=e62] [cursor=pointer]:
                  - /url: /dashboard/http/services/Books%20API
                  - generic [ref=e63]: Books API
                  - generic [ref=e64]: "0"
              - listitem [ref=e65]:
                - link "Swagger Petstore Service has errors 4" [ref=e66] [cursor=pointer]:
                  - /url: /dashboard/http/services/Swagger%20Petstore
                  - generic [ref=e67]: Swagger Petstore
                  - img "Service has errors" [ref=e68]: 
                  - generic [ref=e69]: "4"
          - generic [ref=e70]:
            - generic [ref=e71]:
              - button "Collapse Kafka" [expanded] [ref=e72] [cursor=pointer]:
                - generic [aria-hidden] [ref=e73]: 
              - link "Kafka" [ref=e74] [cursor=pointer]:
                - /url: /dashboard/kafka
            - list "Kafka services" [ref=e75]:
              - listitem [ref=e76]:
                - link "Kafka World 12" [ref=e77] [cursor=pointer]:
                  - /url: /dashboard/kafka/service/Kafka%20World
                  - generic [ref=e78]: Kafka World
                  - generic [ref=e79]: "12"
          - generic [ref=e80]:
            - generic [ref=e81]:
              - button "Collapse MQTT" [expanded] [ref=e82] [cursor=pointer]:
                - generic [aria-hidden] [ref=e83]: 
              - link "MQTT" [ref=e84] [cursor=pointer]:
                - /url: /dashboard/mqtt
            - list "MQTT services" [ref=e85]:
              - listitem [ref=e86]:
                - link "MQTT Temperature Sensor API 2" [ref=e87] [cursor=pointer]:
                  - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API
                  - generic [ref=e88]: MQTT Temperature Sensor API
                  - generic [ref=e89]: "2"
          - generic [ref=e90]:
            - generic [ref=e91]:
              - button "Collapse Websocket" [expanded] [ref=e92] [cursor=pointer]:
                - generic [aria-hidden] [ref=e93]: 
              - link "Websocket" [ref=e94] [cursor=pointer]:
                - /url: /dashboard/websocket
            - list "Websocket services" [ref=e95]:
              - listitem [ref=e96]:
                - link "WebSocket Chat API 12" [ref=e97] [cursor=pointer]:
                  - /url: /dashboard/websocket/service/WebSocket%20Chat%20API
                  - generic [ref=e98]: WebSocket Chat API
                  - generic [ref=e99]: "12"
          - generic [ref=e100]:
            - generic [ref=e101]:
              - button "Collapse Mail" [expanded] [ref=e102] [cursor=pointer]:
                - generic [aria-hidden] [ref=e103]: 
              - link "Mail" [ref=e104] [cursor=pointer]:
                - /url: /dashboard/mail
            - list "Mail services" [ref=e105]:
              - listitem [ref=e106]:
                - link "Mail Second Server 4" [ref=e107] [cursor=pointer]:
                  - /url: /dashboard/mail/service/Mail%20Second%20Server
                  - generic [ref=e108]: Mail Second Server
                  - generic [ref=e109]: "4"
              - listitem [ref=e110]:
                - link "Mail Testserver 8" [ref=e111] [cursor=pointer]:
                  - /url: /dashboard/mail/service/Mail%20Testserver
                  - generic [ref=e112]: Mail Testserver
                  - generic [ref=e113]: "8"
          - generic [ref=e114]:
            - generic [ref=e115]:
              - button "Collapse LDAP" [expanded] [ref=e116] [cursor=pointer]:
                - generic [aria-hidden] [ref=e117]: 
              - link "LDAP" [ref=e118] [cursor=pointer]:
                - /url: /dashboard/ldap
            - list "LDAP services" [ref=e119]:
              - listitem [ref=e120]:
                - link "LDAP Second Server 3" [ref=e121] [cursor=pointer]:
                  - /url: /dashboard/ldap/service/LDAP%20Second%20Server
                  - generic [ref=e122]: LDAP Second Server
                  - generic [ref=e123]: "3"
              - listitem [ref=e124]:
                - link "LDAP Testserver 12" [ref=e125] [cursor=pointer]:
                  - /url: /dashboard/ldap/service/LDAP%20Testserver
                  - generic [ref=e126]: LDAP Testserver
                  - generic [ref=e127]: "12"
        - generic [ref=e128]:
          - navigation "Tabs" [ref=e129]:
            - list "Open tabs" [ref=e130]:
              - listitem [ref=e131]:
                - link "mqtt-client-2" [ref=e132] [cursor=pointer]:
                  - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API/clients/mqtt-client-2
                - button "Pin mqtt-client-2" [ref=e134] [cursor=pointer]:
                  - generic [aria-hidden] [ref=e135]: 
                - button "Close mqtt-client-2" [ref=e136] [cursor=pointer]:
                  - generic [aria-hidden] [ref=e137]: 
          - generic [ref=e138]:
            - navigation "Breadcrumb" [ref=e139]:
              - list [ref=e140]:
                - listitem [ref=e141]:
                  - link "MQTT" [ref=e142] [cursor=pointer]:
                    - /url: /dashboard/mqtt
                - listitem [ref=e143]:
                  - text: ›
                  - link "MQTT Temperature Sensor API" [ref=e144] [cursor=pointer]:
                    - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API
                - listitem [ref=e145]:
                  - text: ›
                  - generic "mqtt-client-2" [ref=e146]
            - generic [ref=e148]:
              - region "Info" [ref=e150]:
                - generic [ref=e151]:
                  - generic [ref=e152]:
                    - generic [ref=e153]:
                      - paragraph [ref=e154]: Client Id
                      - paragraph [ref=e155]: mqtt-client-2
                    - generic [ref=e156]:
                      - paragraph [ref=e157]: Cluster
                      - paragraph [ref=e158]:
                        - link "MQTT Temperature Sensor API" [ref=e159] [cursor=pointer]:
                          - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API
                    - generic "Type of API" [ref=e161]: MQTT
                  - generic [ref=e162]:
                    - generic [ref=e163]:
                      - paragraph [ref=e164]: Address
                      - paragraph [ref=e165]: 127.0.0.1:83374
                    - generic [ref=e166]:
                      - paragraph [ref=e167]: Broker
                      - paragraph [ref=e168]: localhost:1883
                    - generic [ref=e169]:
                      - paragraph [ref=e170]: Protocol Version
                      - paragraph [ref=e171]: 5 (v5)
              - region "Recent Messages" [ref=e174]:
                - generic [ref=e175]:
                  - heading "Recent Messages" [level=2] [ref=e176]
                  - generic [ref=e177]:
                    - button "Add filter" [ref=e180] [cursor=pointer]:
                      - generic [aria-hidden] [ref=e181]: 
                      - text: Add filter
                    - button "Pause" [ref=e183] [cursor=pointer]:
                      - generic [aria-hidden] [ref=e184]: 
                      - text: Pause
                  - table "Recent Messages" [ref=e186]:
                    - rowgroup [ref=e187]:
                      - row [ref=e188]:
                        - columnheader "Topic" [ref=e189]
                        - columnheader "Value" [ref=e190]
                        - columnheader "Time" [ref=e191]
                    - rowgroup [ref=e192]:
                      - row [ref=e193]:
                        - cell [ref=e194]:
                          - link "sensors/123/data" [ref=e195] [cursor=pointer]:
                            - /url: /dashboard/mqtt/messages/0d39cc83-2eda-4b36-9645-107186ae401d
                        - 'cell "{\"temp\":33,\"timestamp\":\"2026-02-14T09:49:25.482366+01:00\"}" [ref=e196]'
                        - cell "2026-02-14 08:49:25" [ref=e197]
                      - row [ref=e198]:
                        - cell [ref=e199]:
                          - link "home/livingroom/temperature" [ref=e200] [cursor=pointer]:
                            - /url: /dashboard/mqtt/messages/3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a01
                        - 'cell "{\"sensorId\":\"12345\",\"temperature\":21.5,\"unit\":\"celsius\",\"timestamp\":\"2026-02-15T08:00:00.000000+01:00\"}" [ref=e201]'
                        - cell "2026-02-15 07:00:00" [ref=e202]
                      - row [ref=e203]:
                        - cell [ref=e204]:
                          - link "sensors/456/data" [ref=e205] [cursor=pointer]:
                            - /url: /dashboard/mqtt/messages/3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a05
                        - 'cell "{\"temp\":19,\"timestamp\":\"2026-02-15T08:04:00.000000+01:00\"}" [ref=e206]'
                        - cell "2026-02-15 07:04:00" [ref=e207]
                      - row [ref=e208]:
                        - cell [ref=e209]:
                          - link "sensors/123/data" [ref=e210] [cursor=pointer]:
                            - /url: /dashboard/mqtt/messages/3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a07
                        - 'cell "{\"temp\":35,\"timestamp\":\"2026-02-15T08:06:00.000000+01:00\"}" [ref=e211]'
                        - cell "2026-02-15 07:06:00" [ref=e212]
                      - row [ref=e213]:
                        - cell [ref=e214]:
                          - link "home/livingroom/temperature" [ref=e215] [cursor=pointer]:
                            - /url: /dashboard/mqtt/messages/3b1f6a52-5c0e-4a52-9d1a-0c7f0b6f2a0a
                        - 'cell "{\"sensorId\":\"12345\",\"temperature\":24.5,\"unit\":\"celsius\",\"timestamp\":\"2026-02-15T08:09:00.000000+01:00\"}" [ref=e216]'
                        - cell "2026-02-15 07:09:00" [ref=e217]
                  - generic [ref=e219]:
                    - generic [ref=e220]: Showing 5 of 5 requests
                    - combobox [ref=e221]:
                      - option "10"
                      - option "25" [selected]
                      - option "50"
                      - option "100"
              - generic [ref=e223]:
                - region "Connection & Subscription Requests" [ref=e224]:
                  - generic [ref=e225]:
                    - heading "Connection & Subscription Requests" [level=2] [ref=e226]
                    - button "Pause" [ref=e229] [cursor=pointer]:
                      - generic [aria-hidden] [ref=e230]: 
                      - text: Pause
                    - table "Connection & Subscription Requests" [ref=e232]:
                      - rowgroup [ref=e233]:
                        - row [ref=e234]:
                          - columnheader "Type" [ref=e235]
                          - columnheader "Summary" [ref=e236]
                          - columnheader "Time" [ref=e237]
                      - rowgroup [ref=e238]:
                        - row [ref=e239]:
                          - cell [ref=e240]:
                            - link "Connect" [ref=e241] [cursor=pointer]:
                              - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API/requests/93834ead-6c61-47eb-8068-c269fb3f606b
                          - cell "clean=true will=sensors/123/data" [ref=e242]
                          - cell "2026-02-14 08:49:25" [ref=e243]
                        - row [selected] [ref=e244]:
                          - cell [ref=e245]:
                            - link "Subscribe" [ref=e246] [cursor=pointer]:
                              - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API/requests/8897df7c-c3bb-4e57-8bbe-ef5a1f71d978
                          - cell "sensors/123/data" [ref=e247]
                          - cell "2026-02-14 08:49:25" [ref=e248]
                        - row [ref=e249]:
                          - cell [ref=e250]:
                            - link "Disconnect" [ref=e251] [cursor=pointer]:
                              - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API/requests/469a585e-9254-4c05-bbb6-3369fde147a9
                          - cell "0 (Normal disconnection)" [ref=e252]
                          - cell "2026-02-14 08:49:25" [ref=e253]
                    - generic [ref=e255]:
                      - generic [ref=e256]: Showing 3 of 3 requests
                      - combobox [ref=e257]:
                        - option "10"
                        - option "25" [selected]
                        - option "50"
                        - option "100"
                - region "Request details" [ref=e258]:
                  - generic [ref=e259]:
                    - link "Open as tab" [ref=e260] [cursor=pointer]:
                      - /url: /dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API/requests/8897df7c-c3bb-4e57-8bbe-ef5a1f71d978
                    - button "Close" [ref=e261] [cursor=pointer]
                  - generic [ref=e264]:
                    - generic [ref=e265]:
                      - paragraph [ref=e266]: Type
                      - paragraph [ref=e267]: Subscribe
                    - generic [ref=e268]:
                      - paragraph [ref=e269]: Time
                      - paragraph [ref=e270]: 2026-02-14 08:49:25
                  - tablist [ref=e271]:
                    - tab "Request" [selected] [ref=e272] [cursor=pointer]
                    - tab "Response" [ref=e273] [cursor=pointer]
                  - tabpanel [ref=e274]:
                    - table "Topics" [ref=e278]:
                      - rowgroup [ref=e279]:
                        - row [ref=e280]:
                          - columnheader "Topic" [ref=e281]
                          - columnheader "QoS" [ref=e282]
                      - rowgroup [ref=e283]:
                        - row [ref=e284]:
                          - cell "sensors/123/data" [ref=e285]
                          - cell "1 (at least once)" [ref=e286]
            - text:  
```

# Test source

```ts
  293 |         const messages = (page: Page) => new MqttMessageLogModel(page)
  294 | 
  295 |         test('selecting a request removes the selected message', async ({ page }) => {
  296 |             const { log } = useRequestLog(page)
  297 |             await page.goto(`${client}?message=${message}`)
  298 |             await expect(messages(page).panel.element).toBeVisible()
  299 | 
  300 |             await log.time(log.row(connect)).click()
  301 | 
  302 |             await expect(log.panel.element).toBeVisible()
  303 |             await expect(messages(page).panel.element).toHaveCount(0)
  304 |             await expect(page).toHaveURL(new RegExp(`\\?request=${connect}$`))
  305 |         })
  306 | 
  307 |         test('selecting a message removes the selected request', async ({ page }) => {
  308 |             const { log } = useRequestLog(page)
  309 |             await page.goto(`${client}?request=${connect}`)
  310 |             await expect(log.panel.element).toBeVisible()
  311 | 
  312 |             await messages(page).time(messages(page).row(message)).click()
  313 | 
  314 |             await expect(messages(page).panel.element).toBeVisible()
  315 |             await expect(log.panel.element).toHaveCount(0)
  316 |             await expect(page).toHaveURL(new RegExp(`\\?message=${message}$`))
  317 |         })
  318 | 
  319 |         test('a link with both opens the message panel and drops the request without a history entry', async ({ page }) => {
  320 |             const { log } = useRequestLog(page)
  321 |             await page.goto('/dashboard/configs')
  322 |             await page.goto(`${client}?message=${message}&request=${connect}`)
  323 | 
  324 |             await expect(messages(page).panel.element).toBeVisible()
  325 |             await expect(log.panel.element).toHaveCount(0)
  326 |             await expect(page).toHaveURL(new RegExp(`\\?message=${message}$`))
  327 | 
  328 |             await page.goBack()
  329 |             await expect(page).toHaveURL(/\/dashboard\/configs/)
  330 |         })
  331 | 
  332 |         test('Escape acts on the open panel only', async ({ page }) => {
  333 |             const { log } = useRequestLog(page)
  334 |             await page.goto(`${client}?request=${connect}`)
  335 |             await expect(log.panel.element).toBeVisible()
  336 | 
  337 |             await page.keyboard.press('Escape')
  338 | 
  339 |             await expect(log.panel.element).toHaveCount(0)
  340 |             await expect(messages(page).panel.element).toHaveCount(0)
  341 |             await expect(page).toHaveURL(new RegExp(`${client}$`))
  342 |         })
  343 |     })
  344 | 
  345 |     test.describe('Pause', () => {
  346 |         // A request of mqtt-client-2, served on top of the request log once `arrive()` was called.
  347 |         const arrivingRequest = {
  348 |             id: '469a585e-9254-4c05-bbb6-3369fde14999',
  349 |             traits: { namespace: 'mqtt', name: cluster, type: 'request', clientId: 'mqtt-client-2' },
  350 |             time: '2026-02-14T10:00:00+01:00',
  351 |             data: { type: 8, request: { messageId: 5, topics: [{ name: 'home/#', qos: 0 }] }, response: { reasonCodes: [0] } }
  352 |         }
  353 | 
  354 |         async function serveArrivingRequest(page: Page) {
  355 |             let arrived = false
  356 |             let loads = 0
  357 |             await page.route('**/api/events?*', async route => {
  358 |                 // only the request log is served here, the message log of the client view loads as it is
  359 |                 if (new URL(route.request().url()).searchParams.get('traits[type]') !== 'request') {
  360 |                     return route.fallback()
  361 |                 }
  362 |                 loads++
  363 |                 const response = await route.fetch()
  364 |                 if (!arrived) {
  365 |                     return route.fulfill({ response })
  366 |                 }
  367 |                 const body = await response.json()
  368 |                 return route.fulfill({ response, json: { ...body, items: [arrivingRequest, ...body.items], total: body.total + 1 } })
  369 |             })
  370 |             return { arrive: () => { arrived = true }, loads: () => loads }
  371 |         }
  372 | 
  373 |         // The log reloads every second (?refresh=1). The clock stays paused after the page has loaded,
  374 |         // so only runFor() lets a reload happen.
  375 |         async function openRefreshingLog(page: Page) {
  376 |             const { log } = useRequestLog(page)
  377 |             const events = await serveArrivingRequest(page)
  378 |             await page.clock.install()
  379 |             await page.goto(`${client}?refresh=1`)
  380 |             await expect(log.rows).toHaveCount(3)
  381 |             await pauseClock(page)
  382 |             return { log, events }
  383 |         }
  384 | 
  385 |         test('a new request appears on top and the selection stays on the same request', async ({ page }) => {
  386 |             const { log, events } = await openRefreshingLog(page)
  387 |             await log.time(log.row(subscribe)).click()
  388 |             await expect(log.selectedRow).toHaveCount(1)
  389 | 
  390 |             events.arrive()
  391 |             await page.clock.runFor(1000)
  392 | 
> 393 |             await expect(log.rows).toHaveCount(4)
      |                                    ^ Error: expect(locator).toHaveCount(expected) failed
  394 |             await expect(log.rows.first().locator(`a[href$="/requests/${arrivingRequest.id}"]`)).toHaveCount(1)
  395 |             await expect(log.selectedRow.locator(`a[href$="/requests/${subscribe}"]`)).toHaveCount(1)
  396 |             await expect(page).toHaveURL(new RegExp(`request=${subscribe}`))
  397 |         })
  398 | 
  399 |         test('the Pause button is on the right, as in the message logs', async ({ page }) => {
  400 |             const { log } = await openRefreshingLog(page)
  401 | 
  402 |             const card = await log.log.boundingBox()
  403 |             const pause = await log.pause.boundingBox()
  404 |             expect(pause!.x).toBeGreaterThan(card!.x + card!.width / 2)
  405 |         })
  406 | 
  407 |         test('Pause stops reloading and shows Paused', async ({ page }) => {
  408 |             const { log, events } = await openRefreshingLog(page)
  409 |             await expect(log.paused).toHaveCount(0)
  410 | 
  411 |             await log.pause.click()
  412 | 
  413 |             await expect(log.paused).toBeVisible()
  414 |             await expect(log.resume).toBeVisible()
  415 |             await expect(log.pause).toHaveCount(0)
  416 |             const before = events.loads()
  417 |             events.arrive()
  418 |             await page.clock.runFor(3000)
  419 |             expect(events.loads()).toBe(before)
  420 |             await expect(log.rows).toHaveCount(3)
  421 |         })
  422 | 
  423 |         test('Resume loads at once and keeps the selection', async ({ page }) => {
  424 |             const { log, events } = await openRefreshingLog(page)
  425 |             await log.time(log.row(subscribe)).click()
  426 |             await log.pause.click()
  427 |             await expect(log.paused).toBeVisible()
  428 |             events.arrive()
  429 |             await page.clock.runFor(3000)
  430 |             await expect(log.rows).toHaveCount(3)
  431 | 
  432 |             await log.resume.click()
  433 | 
  434 |             await expect(log.rows).toHaveCount(4)
  435 |             await expect(log.paused).toHaveCount(0)
  436 |             await expect(log.pause).toBeVisible()
  437 |             await expect(log.selectedRow.locator(`a[href$="/requests/${subscribe}"]`)).toHaveCount(1)
  438 |         })
  439 | 
  440 |         test('no Pause without ?refresh', async ({ page }) => {
  441 |             const { log } = useRequestLog(page)
  442 |             await page.goto(client)
  443 |             await expect(log.rows).toHaveCount(3)
  444 |             await expect(log.pause).toHaveCount(0)
  445 |             await expect(log.paused).toHaveCount(0)
  446 |         })
  447 | 
  448 |         test('the pause is not kept after a reload', async ({ page }) => {
  449 |             const { log } = useRequestLog(page)
  450 |             await page.goto(`${client}?refresh=1`)
  451 |             await log.pause.click()
  452 |             await expect(log.paused).toBeVisible()
  453 | 
  454 |             await page.reload()
  455 | 
  456 |             await expect(log.rows).toHaveCount(3)
  457 |             await expect(log.paused).toHaveCount(0)
  458 |             await expect(log.pause).toBeVisible()
  459 |         })
  460 |     })
  461 | })
  462 | 
  463 | // The Classic layout is the default of the fixture.
  464 | test.describe('MQTT request log: Classic layout', () => {
  465 |     test.use({ layout: 'classic' })
  466 | 
  467 |     test('a request can be selected', async ({ page }) => {
  468 |         const { log, view } = useRequestLog(page)
  469 |         await page.goto(client)
  470 |         await expect(log.rows).toHaveCount(3)
  471 | 
  472 |         await log.time(log.row(connect)).click()
  473 | 
  474 |         await expect(log.panel.element).toBeVisible()
  475 |         await expect(view.field(log.panel.element, 'Type')).toHaveText('Connect')
  476 |         await expect(log.selectedRow).toHaveCount(1)
  477 |     })
  478 | 
  479 |     test('the log can be paused and resumed', async ({ page }) => {
  480 |         const { log } = useRequestLog(page)
  481 |         await page.goto(`${client}?refresh=1`)
  482 |         await expect(log.rows).toHaveCount(3)
  483 | 
  484 |         await log.pause.click()
  485 |         await expect(log.paused).toBeVisible()
  486 |         await log.resume.click()
  487 | 
  488 |         await expect(log.paused).toHaveCount(0)
  489 |         await expect(log.pause).toBeVisible()
  490 |     })
  491 | })
  492 | 
```