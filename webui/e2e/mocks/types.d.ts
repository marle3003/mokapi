interface Config {
    name: string;
    description?: string;
    version?: string;
    contact?: Contact;
    status?: string;
}

interface Info {
    type: string;
    name: string;
    description?: string;
    version?: string;
    contact?: Contact;
    status?: string;
}

interface Contact {
    name?: string;
    email?: string;
    url?: string;
}

interface Label {
    name: string;
    value: string;
}

type Traits = Record<string, string | undefined>;

// as in src/types/service.d.ts
interface EventFailure {
    status: string;
    reason: string;
}

interface ServiceEvent {
    id: string;
    traits: Traits;
    time: string;
    // eslint-disable-next-line @typescript-eslint/no-explicit-any -- event data differs per namespace (http, kafka, mail, ...)
    data: any
}