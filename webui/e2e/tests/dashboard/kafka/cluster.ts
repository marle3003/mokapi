import { formatDate, formatTimestamp } from '../../helpers/format'

export const cluster = {
    name: 'Kafka World',
    version: '4.01',
    contact: {
        name: 'mokapi',
    },
    description: 'To ours significant why upon tomorrow her faithful many motionless.',
    lastMessage: formatDate(1676278165),
    lastMessageTitle: formatTimestamp(1676278165),
    messages: '12',
    brokers: [{
        name: 'Broker',
        url: 'localhost:9092',
        description: 'kafka broker'
    }],
    topics: [
        {
            name: 'mokapi.shop.products',
            title: '',
            summary: 'Though literature second anywhere fortnightly am this either so me.',
            description: '',
            lastMessage: formatDate(1652135690),
            lastMessageTitle: formatTimestamp(1652135690),
            messages: '10',
            partitions: [
                {
                    id: '0',
                    startOffset: '0',
                    offset: '4',
                    segments: '1'
                },
                {
                    id: '1',
                    startOffset: '0',
                    offset: '3',
                    segments: '1'
                },
                {
                    id: '2',
                    startOffset: '0',
                    offset: '3',
                    segments: '1'
                }
            ],
            messageConfigs: [
                {
                    title: 'Shop New Order notification',
                    name: 'shopOrder',
                    summary: 'A message containing details of a new order',
                    description: 'More info about how the order notifications are created and used.',
                    contentType: 'application/json',
                    value: {
                        lines: '35 lines',
                        size: '500 B'
                    }
                }
            ]
        },
        {
            name: 'mokapi.shop.userSignedUp',
            title: '',
            summary: 'This channel contains a message per each user who signs up in our application.',
            description: '',
            lastMessage: 'never',
            messages: '0',
            partitions: [
                {
                    id: '0',
                    startOffset: '0',
                    offset: '0',
                    segments: '1'
                },
            ],
            messageConfigs: [
                {
                    name: 'second',
                    title: '',
                    summary: '',
                    description: '',
                    contentType: 'application/json',
                    value: {
                        lines: '11 lines',
                        size: '131 B'
                    }
                },
                {
                    name: 'userSignedUp',
                    title: 'title',
                    summary: '',
                    description: '',
                    contentType: 'application/xml',
                    value: {
                        lines: '22 lines',
                        size: '408 B'
                    }
                },
            ]
        }
    ],
    groups: [
        {
            name: 'foo',
            state: 'Stable',
            protocol: 'Range',
            generation: '-',
            lastRebalancing: '-',
            members: 2,
        },
        {
            name: 'bar',
            state: 'Stable',
            protocol: 'Range',
            generation: '-',
            lastRebalancing: '-',
            members: 2
        }
    ]
}