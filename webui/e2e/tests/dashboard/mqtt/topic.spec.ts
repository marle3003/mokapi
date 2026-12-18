import { test, expect } from '../../models/fixture-dashboard'
import { MqttTopicConfigModel } from '../../models/mqtt'
import { useTable } from '../../components/table'

// Mock data of e2e/mocks/mqtt.ts: home/livingroom/temperature has two operations (unsorted in the
// mock) and a message with bindings, the template sensors/{sensorId}/data has neither.
const service = '/dashboard/mqtt/service/MQTT%20Temperature%20Sensor%20API'
const home = `${service}/topics/home%2Flivingroom%2Ftemperature`
const sensors = `${service}/topics/sensors%2F%7BsensorId%7D%2Fdata`

test.describe('MQTT topic: operations', () => {
    test('lists the operations sorted by name with their bindings', async ({ page }) => {
        const topic = new MqttTopicConfigModel(page)
        await page.goto(home)
        await topic.configTab.click()

        const operations = useTable(topic.operations, ['Name', 'Action', 'Bindings'])
        await expect(operations.getByRole('row')).toHaveCount(3)
        await expect(operations.getRow(1).getCellByName('Name')).toHaveText('publishMeasurement')
        await expect(operations.getRow(1).getCellByName('Action')).toHaveText('send')
        await expect(operations.getRow(1).getCellByName('Bindings')).toHaveText('messageExpiryInterval: 60, qos: 1, retain: true')
        await expect(operations.getRow(2).getCellByName('Name')).toHaveText('receiveMeasurement')
        await expect(operations.getRow(2).getCellByName('Action')).toHaveText('receive')
        await expect(operations.getRow(2).getCellByName('Bindings')).toHaveText('')
    })

    test('a topic without operations shows no table', async ({ page }) => {
        const topic = new MqttTopicConfigModel(page)
        await page.goto(sensors)
        await topic.configTab.click()

        await expect(topic.operations).toHaveCount(0)
    })
})

test.describe('MQTT topic: message bindings', () => {
    test('the Bindings tab lists all bindings of the message', async ({ page }) => {
        const topic = new MqttTopicConfigModel(page)
        await page.goto(home)
        await topic.configTab.click()

        await expect(topic.messageTabs).toHaveText(['Key', 'Value', 'Bindings'])
        await topic.bindingsTab.click()

        const bindings = useTable(topic.bindings, ['Name', 'Value'])
        await expect(bindings.getByRole('row')).toHaveCount(6)
        await expect(bindings.getRow(1).getCellByName('Name')).toHaveText('bindingVersion')
        await expect(bindings.getRow(1).getCellByName('Value')).toHaveText('0.2.0')
        await expect(bindings.getRow(2).getCellByName('Name')).toHaveText('contentType')
        await expect(bindings.getRow(2).getCellByName('Value')).toHaveText('application/json')
        await expect(bindings.getRow(3).getCellByName('Name')).toHaveText('correlationData')
        await expect(bindings.getRow(3).getCellByName('Value')).toHaveText('{"format":"uuid","type":"string"}')
        await expect(bindings.getRow(4).getCellByName('Name')).toHaveText('payloadFormatIndicator')
        await expect(bindings.getRow(4).getCellByName('Value')).toHaveText('1')
        await expect(bindings.getRow(5).getCellByName('Name')).toHaveText('responseTopic')
        await expect(bindings.getRow(5).getCellByName('Value')).toHaveText('home/livingroom/temperature/ack')
    })

    test('a message without bindings has no Bindings tab', async ({ page }) => {
        const topic = new MqttTopicConfigModel(page)
        await page.goto(sensors)
        await topic.configTab.click()

        await expect(topic.messageTabs).toHaveText(['Key', 'Value'])
        await expect(topic.bindingsTab).toHaveCount(0)
    })
})
