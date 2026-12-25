import { describe, expect, it } from 'vitest'
import { channelTabs, findChannel, kafkaTopicTabs } from './channel'

const ids = (tabs: { id: string }[]) => tabs.map(t => t.id)

const topic = { name: 'mokapi.shop.products' }
const template = {
  name: 'orders.{region}',
  parameters: ['region'],
  instances: [{ name: 'orders.us' } as ChannelInstance],
}

describe('kafkaTopicTabs', () => {
  it('are Messages, Partitions, Groups and Configs for a topic', () => {
    expect(ids(kafkaTopicTabs(findChannel([topic], 'mokapi.shop.products')))).toEqual(['messages', 'partitions', 'groups', 'configs'])
  })

  it('are Messages and Configs for a template, it has no partitions and no groups of its own', () => {
    expect(ids(kafkaTopicTabs(findChannel([template], 'orders.{region}')))).toEqual(['messages', 'configs'])
  })

  it('are those of a topic for an instance of a template', () => {
    expect(ids(kafkaTopicTabs(findChannel([template], 'orders.us')))).toEqual(['messages', 'partitions', 'groups', 'configs'])
  })

  it('are Messages and Configs for a topic that the service doesn\'t have, its page only says so', () => {
    expect(ids(kafkaTopicTabs(findChannel([topic], 'unknown')))).toEqual(['messages', 'configs'])
  })

  it('do not depend on the topic having loaded: the service data decides, so a link to Partitions never shows Messages first', () => {
    expect(ids(kafkaTopicTabs({ channel: { name: 'x' } }))).toContain('partitions')
  })
})

describe('channelTabs', () => {
  it('are Messages and Config for a topic or channel of MQTT and WebSocket, whatever it is', () => {
    expect(ids(channelTabs)).toEqual(['messages', 'config'])
  })
})
