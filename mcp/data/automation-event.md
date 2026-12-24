# Events

Definitions for debugging activity via getEvents() and traits. 

```typescript
interface Traits {
    type?: ApiType;
    name?: string;
}

interface HttpTraits extends Traits {
    /**
     * Path value specified by the OpenAPI path
     * @example /pet/{petId}
     */
    path?: string

    /**
     * Request method.
     * @example GET
     */
    method?: string
}

interface KafkaTraits extends Traits {
    /**
     * Topic name specified by the AsyncAPI channel
     * @example user.signedup
     */
    topic?: string

    /**
     * Partition in which message was written
     */
    partition?: number

    /**
     * Which client produced the message
     * The value 'mokapi-script' indicates the message was produced by a Mokapi Script
     * The value 'mokapi-mcp' indicates the messages was produced by MCP server
     */
    clientId?: string
}

interface Event {
    /**
     * ID of the event
     */
    id: string;

    /**
     * The type of event
     */
    type: 'http' | 'kafka' | 'log'

    /**
     * List of traits
     */
    traits: Traits;

    /**
     * Time of the event in the format RFC3339
     * @example 2026-07-21T17:32:28Z
     */
    time: string
}

interface HttpEvent extends Event {
    api: string
    path: string
    method: string
    statusCode: number
    request: {
        method: string
        url: string
        parameters: {
            name: string
            type: string
            value: string
        }[] 
        contentType?: string
        body?: string
    }
    response: {
        statusCode: number
        headers?: Record<string, string>
        body: string
        size: number
        /**
         * Number of items sent in a streamed response, including those that are no longer kept in events.
         */
        eventCount?: number
        /**
         * Items of a streamed response that are still kept, oldest first. offset is the time in
         * milliseconds since status and headers were sent. Only returned by getEvent(), not by getEvents().
         */
        events?: {
            index: number
            offset: number
            event?: string
            id?: string
            retry?: string
            data?: string
            /**
             * true if data was cut off at 1 MiB
             */
            truncated?: boolean
        }[]
    }
}

/**
 * One item of a streamed response. Its streamId is the ID of the HttpEvent of the request.
 */
interface HttpStreamMessageEvent extends Event {
    streamId: string
    message: {
        index: number
        offset: number
        event?: string
        id?: string
        retry?: string
        data?: string
        truncated?: boolean
    }
}

interface KafkaEvent extends Event {
    api: string
    topic: string
    partition: number
    offset: number
    key: string
    message: string
    // why the message was rejected, it is not stored in the topic then
    error?: string
}

interface LogEvent extends Event {
    level: string
    message: string
}
```