import { test, expect } from '../../models/fixture-dashboard'
import { useTable } from '../../components/table'

// Mock data of e2e/mocks/mqtt.ts: the server Broker has an mqtt server binding. Mokapi sorts the
// fields of the mock response by name, like the real API (a Go map).
const service = '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API'

test('the server binding is listed in the Bindings table', async ({ page }) => {
    await page.goto(`${service}/servers/Broker`)

    const bindings = useTable(page.getByRole('table', { name: 'Bindings' }), ['Name', 'Value'])
    await expect(bindings.getByRole('row')).toHaveCount(8)
    const expected = [
        ['bindingVersion', '0.2.0'],
        ['cleanSession', 'true'],
        ['clientId', 'temperature-dashboard'],
        ['keepAlive', '60'],
        ['lastWill', '{"message":"offline","qos":1,"retain":true,"topic":"sensors/status"}'],
        ['maximumPacketSize', '1200'],
        ['sessionExpiryInterval', '3600'],
    ]
    for (const [i, [name, value]] of expected.entries()) {
        await expect(bindings.getRow(i + 1).getCellByName('Name')).toHaveText(name)
        await expect(bindings.getRow(i + 1).getCellByName('Value')).toHaveText(value)
    }
})
