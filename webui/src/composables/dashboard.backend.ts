import {reactive, ref, watchEffect} from "vue";
import { useFetch } from "./fetch";
import { transformPath } from "./site-base";
import type {
    Dashboard,
    EventQuery,
    ExampleRequest,
    ExampleResult,
    MailboxMessagesResult,
    MailboxResult
} from "@/types/dashboard";
import {usePrettyLanguage} from "./usePrettyLanguage";

const { formatLanguage } = usePrettyLanguage();

// The operations of an answer. A failed reload empties the response, the operations that are shown stay.
function operationsResult(response: ReturnType<typeof useFetch>) {
    const operations = ref<HttpOperation[] | null>(null)
    const isLoading = ref<boolean>(true)
    const error = ref<string | null>(null)

    watchEffect(() => {
        isLoading.value = response.isLoading
        if (response.data) {
            operations.value = response.data
            error.value = null
        } else if (response.error) {
            error.value = response.error
        }
    })
    return { operations, isLoading, error, refresh: response.refresh, close: response.close }
}

export const dashboard: Dashboard = {

    getAppInfo() {
        return useFetch('/api/info')
    },

    getServices(type, doRefresh) {
        const path = type ? `/api/services?type=${type}` : '/api/services'
        const response = useFetch(path, {}, doRefresh)
        const services = ref<Service[]>([])
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            isLoading.value = response.isLoading
            // a failed reload empties the response, the services that are shown stay
            if (response.data) {
                services.value = response.data.sort(compareService)
            }
        })
        return { services, isLoading, close: response.close }
    },

    getService(name, type) {
        const response = useFetch(`/api/services/${type}/${name}`)
        const service = ref<Service | null>(null)
        const isLoading = ref<boolean>(true)
        const error = ref<string | null>(null)
        const notFound = ref<boolean>(false)

        watchEffect(() => {
            isLoading.value = response.isLoading
            if (response.data) {
                service.value = response.data
                error.value = null
                notFound.value = false
            } else if (response.error) {
                // a failed reload empties the response, the service that is shown stays unless it is gone
                notFound.value = response.status === 404
                error.value = notFound.value ? null : response.error
                if (notFound.value) {
                    service.value = null
                }
            }
        })
        return { service, isLoading, error, notFound, refresh: response.refresh, close: response.close }
    },

    getHttpOperations(serviceName: string, path?: string, method?: string) {
        let url = `/api/services/http/${serviceName}/operations`
        if (method) {
            url += `?method=${method}`
        }
        if (path) {
            const separator = method ? '&' : '?'
            url += `${separator}path=${path}`
        }
        const response = useFetch(url)
        return operationsResult(response)
    },

    getHttpWebhooks(serviceName: string, name: string, method?: string) {
        const params = new URLSearchParams({ name })
        if (method) {
            params.append('method', method)
        }
        const response = useFetch(`/api/services/http/${serviceName}/webhooks?${params}`)
        return operationsResult(response)
    },

    getKafkaChannel(serviceName: string, channelName: string) {
        const response = useFetch(`/api/services/kafka/${serviceName}/channels/${channelName}`)
        const channel = ref<KafkaChannel | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            channel.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return {channel, isLoading, close: response.close} 
    },

    getKafkaTopic(serviceName: string, topicName: string) {
        const response = useFetch(`/api/services/kafka/${serviceName}/topics/${topicName}`)
        const topic = ref<KafkaTopic | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            topic.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return {topic, isLoading, close: response.close} 
    },

    getKafkaGroup(serviceName: string, groupName: string) {
        const response = useFetch(`/api/services/kafka/${serviceName}/groups/${groupName}`)
        const group = ref<KafkaGroup | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            group.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return {group, isLoading, close: response.close} 
    },

    getKafkaClient(serviceName: string, clientId: string) {
        const response = useFetch(`/api/services/kafka/${serviceName}/clients/${clientId}`)
        const client = ref<KafkaClient | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            client.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return {client, isLoading, close: response.close} 
    },

    getEvents(query?: EventQuery) {
        let url = `/api/events`

        if (query) {
            const params = new URLSearchParams()
            if (query.labels) {
                for (const label of query.labels) {
                    params.append(`traits[${label.name}]`, label.value)
                }
            }
            if (query.http) {
                if (query.http.methods) {
                    params.append('http[method]', query.http.methods.join(','))
                }
                if (query.http.url) {
                    params.append('http[url]', query.http.url)
                }
                for (const h of query.http.requestHeaders ?? []) {
                    params.append('http[requestHeader]', `${h.name}${h.value ? ':'+h.value : ''}`)
                }
                if (query.http.statusCode) {
                    params.append('http[statusCode]', query.http.statusCode)
                }
                for (const h of query.http.responseHeaders ?? []) {
                    params.append('http[responseHeader]', `${h.name}${h.value ? ':'+h.value : ''}`)
                }
                if (query.http.clientIP) {
                    params.append('http[clientIP]', query.http.clientIP)
                }
                if (query.http.webhook !== undefined) {
                    params.append('http[webhook]', String(query.http.webhook))
                }
                if (query.http.stream !== undefined) {
                    params.append('http[stream]', String(query.http.stream))
                }
            }
            if (query.page !== undefined) {
                params.append('page', query.page.toString())
            }
            if (query.size !== undefined) {
                params.append('size', query.size.toString())
            }
            if (query.order !== undefined) {
                params.append('order', query.order)
            }
            if (query.failed !== undefined) {
                params.append('failed', String(query.failed))
            }

            url += `?${params.toString()}`
        }
        

       
        const res = useFetch(url)
        const data = ref<ServiceEventPage>({ items: [], page: 1, size: 25, total: 0 })
        const isLoading = ref<boolean>(true)
        const hasData = ref(false)
        const error = ref<string | null>(null)

        watchEffect(() => {
            isLoading.value = res.isLoading
            error.value = res.error
            // a failed reload empties the response, the events that are shown stay
            if (res.data) {
                data.value = res.data
                hasData.value = true
            }
        })
        return { data, isLoading, hasData, error, refresh: () => res.refresh(), close: res.close }
    },

    getEvent(id: string){
        const event = ref<ServiceEvent | null>(null)
        const isLoading = ref<boolean>(true)
        const error = ref<string | null>(null)
        const notFound = ref<boolean>(false)
        const response = useFetch(`/api/events/${id}`)
        watchEffect(() =>{
            isLoading.value = response.isLoading
            if (response.data) {
                event.value = response.data
                error.value = null
                notFound.value = false
            } else if (response.error) {
                // a failed reload empties the response, the event that is shown stays unless it is gone
                notFound.value = response.status === 404
                error.value = notFound.value ? null : response.error
                if (notFound.value) {
                    event.value = null
                }
            }
        })
        return {event, isLoading, error, notFound, refresh: response.refresh, close: response.close}
    },

    getMetrics(type?: string) {
        const path = type ? `/api/metrics/${type}` : '/api/metrics'
        return useFetch(path)
    },

    getExample(request: ExampleRequest) {
        const response = useFetch('/api/schema/example', {
            method: 'POST', 
            body: JSON.stringify({name: request.name, schema: request.schema.schema, format: request.schema.format, contentTypes: request.contentTypes}), 
            headers: {'Content-Type': 'application/json', 'Accept': 'application/json'}},
            false, false)
        const res: ExampleResult =  reactive({
            data: [],
            next: () => response.refresh(),
            error: null
        })

        watchEffect(() => {
            if (response.isLoading) {
                return
            }
            if (response.error) {
                res.error = response.error
                res.data = []
                return
            }

            res.data = response.data
            for (const example of res.data) {
                example.value = atob(example.value)
                example.value = formatLanguage(example.value, example.contentType!)
            }
        })
        return res
    },

    getMailbox(service: string, mailbox: string): MailboxResult {
        const mb = ref<SmtpMailbox | null>(null)
        const isLoading = ref<boolean>(true)
        const response = useFetch(`/api/services/mail/${service}/mailboxes/${mailbox}`, {
                headers: {'Accept': 'application/json'}
            },
            false, false)
        
        watchEffect(() =>{
            mb.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return {mailbox: mb, isLoading}
    },

    getMailboxMessages(service: string, mailbox: string): MailboxMessagesResult {
        const messages = ref<MessageInfo[]>([])
        const isLoading = ref<boolean>(true)
        const response = useFetch(`/api/services/mail/${service}/mailboxes/${mailbox}/messages`, {
                headers: {'Accept': 'application/json'}
            })
        
        watchEffect(() =>{
            messages.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return { messages: messages, isLoading, close: response.close }
    },

    getMail(messageId: string) {
        const response = useFetch(`/api/services/mail/messages/${messageId}`, undefined, false)
        const mail = ref<Message | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            mail.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return { mail, isLoading }
    },
    
    getAttachmentUrl(messageId: string, name: string): string {
        return transformPath(`/api/services/mail/messages/${messageId}/attachments/${name}`)
    },

    getJobs() {
        const response = useFetch('/api/jobs')
        const jobs = ref<JobInfo[] | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            jobs.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return { data: jobs, isLoading, close: response.close }
    },

    getConfigs() {
        const response = useFetch('/api/configs')
        const configs = ref<Config[] | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            configs.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return {data: configs, isLoading, close: response.close}
    },

    getConfig(id: string) {
        const response = useFetch(`/api/configs/${id}`)
        const config = ref<Config | null>(null)
        const isLoading = ref<boolean>(true)

        watchEffect(() => {
            config.value = response.data ? response.data : null
            isLoading.value = response.isLoading
        })
        return {config, isLoading, close: response.close}
    },

    getConfigData(id) {
        const response = useFetch(this.getConfigDataUrl(id)); 
        const data = ref<string | null>(null);
        const isLoading = ref<boolean>(true);
        const filename = ref<string | undefined>();

        watchEffect(() => {
            data.value = response.data ? response.data : null
            isLoading.value = response.isLoading
            if (response.header) {
                const h = response.header.get('Content-Disposition')!
                const matches = h.match(/filename="([^\"]*)"/)
                if (matches && matches.length > 1) {
                    filename.value = matches[1]
                }
            }
        })

        return { data, isLoading, filename, close: response.close }
    },

    getConfigDataUrl(id: string) {
        return `/api/configs/${id}/data`
    },

    getBrunoCollectionUrl(type: 'http' | 'websocket', serviceName: string, params?: URLSearchParams) {
        const url = ref<string | null>(null)
        const base = `/api/services/${type}/${encodeURIComponent(serviceName)}`
        let fullUrl = `${base}/bruno.yaml`
        if (params) {
            const query = params.toString()
            if (query) {
                fullUrl += `?${query}`
            }
        }
        url.value = transformPath(fullUrl)
        return url
    }
}

function compareService(s1: Service, s2: Service) {
    const name1 = s1.name.toLowerCase()
    const name2 = s2.name.toLowerCase()
    return name1.localeCompare(name2)
}