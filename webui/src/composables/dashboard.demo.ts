import { reactive, ref, shallowRef, watchEffect } from "vue";
import { useFetch } from "./fetch";
import { transformPath } from "./site-base";
import type { AppInfoResponse, EventQuery, Dashboard, ExampleResult, MailboxMessagesResult, MailboxResult, SystemResult } from "@/types/dashboard";
import type { Response } from "./fetch";
import { match, matchTraits, pageOfEvents } from '../../lib/events'

export function useDemoDashboard() {

    const db = useFetch('/demo/dashboard.json', undefined, false);

    // An object (service, event, mail) of the recording, not found when the recording doesn't have it.
    function recordedObject<T>(find: () => T | null | undefined) {
        const object = ref<T | null>(null)
        const isLoading = ref<boolean>(true)
        const error = ref<string | null>(null)
        const notFound = ref<boolean>(false)

        watchEffect(() => {
            isLoading.value = db.isLoading
            error.value = db.error
            if (!db.data) {
                return
            }
            object.value = find() ?? null
            notFound.value = !object.value
        })
        return { object, isLoading, error, notFound, refresh: () => db.refresh(), close: () => {} }
    }

    // An answer of the recording that the dashboard shows as it is. A recording made before the answer existed has none.
    function recordedAnswer<T>(key: string): SystemResult<T> {
        const data = shallowRef<T | null>(null)
        const isLoading = ref<boolean>(true)
        const error = ref<string | null>(null)
        const status = ref<number | undefined>(undefined)

        watchEffect(() => {
            isLoading.value = db.isLoading
            error.value = db.error
            status.value = db.status
            if (db.data) {
                data.value = db.data[key] ?? null
                error.value = data.value ? null : 'The recording has no such data.'
            }
        })
        return { data, isLoading, error, status, retry: () => db.refresh(), close: () => {} }
    }

    const dashboard: Dashboard = {

        getAppInfo() {
            const response: AppInfoResponse = reactive({
                data: {
                    version: '0.0.0',
                    activeServices: [],
                    search: { enabled: false },
                    playground: { enabled: false }
                },
                isLoading: true,
                error: '',
                close: () => {},
            })

            watchEffect(() => {
                response.isLoading = db.isLoading
                response.error = db.error
                if (!db.data) {
                    return
                }
                // recordings made before the playground existed have no such field
                response.data = { playground: { enabled: false }, ...db.data.info }
            })
            return response
        },

        getServices(type) {
            const services = ref<Service[]>([])
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                isLoading.value = db.isLoading
                if (!db.data) {
                    return
                }
                let result = []
                if (type) {
                    for (const service of db.data['services']) {
                        if (service.type == type) {
                            result.push(service)
                        }
                    }
                } else {
                    result = db.data['services']
                }
                services.value = result.sort(compareService)
            })
            return { services, isLoading, close: () => {} }
        },

        getService(name) {
            const { object: service, ...state } = recordedObject<Service>(() => db.data['service_' + name])
            return { service, ...state }
        },

        // only the search shows an entry on its own, and the demo has no search
        getLdapEntry() {
            const { object: entry, ...state } = recordedObject<LdapEntry>(() => undefined)
            return { entry, ...state }
        },

        getHttpOperations(serviceName: string, path?: string, method?: string) {
            const operations = ref<HttpOperation[] | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                const result = db.data['service_' + serviceName + '_operations']
                operations.value = result?.filter((op: HttpOperation) => {
                    if (method && op.method != method) {
                        return false
                    }
                    return !(path && op.path != path);

                }) || []
                isLoading.value = db.isLoading
            })
            return { operations, isLoading, error: ref<string | null>(null), refresh: () => {}, close: () => {} }
        },

        // like the Kafka channels, every webhook is recorded under its own key
        getHttpWebhooks(serviceName: string, name: string, method?: string) {
            const operations = ref<HttpOperation[] | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                const result = db.data['service_' + serviceName + '_webhook_' + name]
                operations.value = result?.filter((op: HttpOperation) => !method || op.method.toLowerCase() === method.toLowerCase()) || []
                isLoading.value = db.isLoading
            })
            return { operations, isLoading, error: ref<string | null>(null), refresh: () => {}, close: () => {} }
        },

        getKafkaChannel(serviceName: string, topicName: string) {
            const channel = ref<KafkaChannel | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                channel.value = db.data['service_' + serviceName + '_channel_' + topicName]
                isLoading.value = db.isLoading
            })
            return { channel, isLoading, close: () => {} }
        },

        getKafkaTopic(serviceName: string, topicName: string) {
            const topic = ref<KafkaTopic | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                topic.value = db.data['service_' + serviceName + '_topic_' + topicName]
                isLoading.value = db.isLoading
            })
            return { topic, isLoading, close: () => {} }
        },

        getKafkaGroup(serviceName: string, groupName: string) {
            const group = ref<KafkaGroup | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                group.value = db.data['service_' + serviceName + '_group_' + groupName]
                isLoading.value = db.isLoading
            })
            return { group, isLoading, close: () => {} }
        },

        getKafkaClient(serviceName: string, clientId: string) {
            const client = ref<KafkaClient | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                client.value = db.data['service_' + serviceName + '_client_' + clientId]
                isLoading.value = db.isLoading
            })
            return { client, isLoading, close: () => {} }
        },

        getEvents(query?: EventQuery) {
            const page = query?.page ?? 1
            const size = query?.size ?? 25
            const data = ref<ServiceEventPage>({ items: [], page, size, total: 0 })
            const isLoading = ref<boolean>(true)
            const hasData = ref(false)
            const error = ref<string | null>(null)

            watchEffect(() => {
                isLoading.value = db.isLoading
                error.value = db.error
                if (!db.data) {
                    return
                }
                
                const result = []
                 for (const event of db.data['events']) {
                    if (query?.labels && !matchTraits(event, query?.labels)) {
                        continue
                    }
                    const detail = db.data['event_' + event.id]
                    if (!detail) {
                        continue
                    }
                    if (match(detail, query)) {
                        result.push(event)
                    }
                }

                const { items, total } = pageOfEvents(result, { page, size, order: query?.order })
                data.value.items = items
                data.value.total = total
                hasData.value = true
            })
            return { data, isLoading, hasData, error, refresh: () => db.refresh(), close: () => {} }
        },

        getEvent(id: string) {
            const { object: event, ...state } = recordedObject<ServiceEvent>(() => db.data['event_' + id])
            return { event, ...state }
        },

        getMetrics() {
            const response: Response = reactive({
                data: null,
                isLoading: false,
                error: null,
                close: () => {},
                refs: 1,
                refresh: () => { },
            })

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                response.data = db.data['metrics']
                response.isLoading = db.isLoading
            })
            return response
        },

        getExample() {
            const response: ExampleResult = {
                data: [],
                next: () => {},
                isLoading: false,
                error: 'Example is not working in demo dashboard',
            }
            return response
        },

        getMailbox(service: string, mailbox: string): MailboxResult {
            const mb = ref<SmtpMailbox | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                mb.value =  db.data[`mailbox_${mailbox}`]
                isLoading.value = db.isLoading
            })
            return { mailbox: mb, isLoading }
        },

        getMailboxMessages(service: string, mailbox: string): MailboxMessagesResult {
            const messages = ref<MessageInfo[]>([])
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }

                const result = [];
                for (const mail of db.data['mails']) {
                    if (mail.data.to.filter((x: MailAddress) => x.address === mailbox).length > 0) {
                        result.push({
                            messageId: mail.data.messageId,
                            subject: mail.data.subject,
                            from: mail.data.from,
                            to: mail.data.to,
                            date: mail.data.date
                        })
                    }
                }

                messages.value = result
                isLoading.value = db.isLoading
            })
            return { messages, isLoading, close: () => {} }
        },

        getMail(messageId: string) {
            const { object: mail, ...state } = recordedObject<Message>(() => db.data['mails'].find((x: Message) => x.data.messageId === messageId))
            return { mail, ...state }
        },

        getAttachmentUrl(messageId: string, name: string): string {
            const result = this.getMail(messageId)
            if (!result.mail.value) {
                return '';
            }
            const mail = result.mail.value;
            const attachment = mail.data.attachments.find((x) => x.name === name);
            if (!attachment) {
                return '';
            }
            return transformPath(`/demo/${getFilename(attachment.contentType)}`)
        },

        getJobs() {
            const jobs = ref<JobInfo[]>([])
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                jobs.value = db.data.jobs ?? []
                isLoading.value = db.isLoading
            })
            return { data: jobs, isLoading, error: ref<string | null>(null), status: ref<number | undefined>(undefined), retry: () => db.refresh(), close: () => {} }
        },

        getConfigs() {
            const configs = ref<Config[] | null>(null)
            const isLoading = ref<boolean>(true)
            const error = ref<string | null>(null)
            const status = ref<number | undefined>(undefined)

            watchEffect(() => {
                isLoading.value = db.isLoading
                error.value = db.error
                status.value = db.status
                if (!db.data) {
                    return
                }
                configs.value = db.data.configs ?? []
            })
            return { data: configs, isLoading, error, status, retry: () => db.refresh(), close: () => {} }
        },

        getConfig(id: string) {
            const config = ref<Config | null>(null)
            const isLoading = ref<boolean>(true)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                config.value =  db.data.configs.find((x: Config) => x.id === id);
                isLoading.value = db.isLoading
            })
            return { config, isLoading, close: () => {} }
        },

        getConfigData(id) {
            const response = useFetch(this.getConfigDataUrl(id), { asText: true });
            const data = ref<string | null>(null);
            const isLoading = ref<boolean>(true);
            const error = ref<string | null>(null);
            const status = ref<number | undefined>(undefined);

            watchEffect(() => {
                data.value = response.data;
                error.value = response.error;
                status.value = response.status;
                isLoading.value = response.isLoading;
            })

            return { data, isLoading, error, status, retry: () => response.refresh(), close: () => { } }
        },

        // recorded by id (collect-dashboard.ts), so the address is known before the recording is loaded
        getConfigDataUrl(id) {
            return '/demo/' + id
        },

        // recorded by collect-dashboard.ts as `system_memory` and `system_config`
        getSystemMemory() {
            return recordedAnswer<SystemMemory>('system_memory')
        },

        getSystemConfig() {
            return recordedAnswer<StartupReport>('system_config')
        },

        getBrunoCollectionUrl(type: 'http' | 'websocket', serviceName: string) {
            const url = ref<string | null>(null)

            watchEffect(() => {
                if (!db.data) {
                    return
                }
                const content = db.data['service_' + serviceName + '_bruno'] || null
                if (content) {
                    const blob = new Blob([content], { type: 'application/yaml' });
                    url.value = URL.createObjectURL(blob)
                }
            })

            return url
        }
    }

    function compareService(s1: Service, s2: Service) {
        const name1 = s1.name.toLowerCase()
        const name2 = s2.name.toLowerCase()
        return name1.localeCompare(name2)
    }

    function getFilename(contentType: string) {
        const match = contentType.match(/name=([^;]+)/);
        if (match && match[1]) {
            return match[1];
        }
        return null;
    }

    return dashboard
}