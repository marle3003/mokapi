import http from 'http-status-codes'

// The order in which methods are listed: reading methods first, the rest as in the OpenAPI spec
export function operationOrderValue(operation: { method: string }): number {
    switch (operation.method.toLowerCase()) {
        case 'get': return 0
        case 'post': return 1
        case 'put': return 2
        case 'patch': return 3
        case 'delete': return 4
        case 'head': return 5
        case 'options': return 6
        case 'trace': return 7
        default: return 20
    }
}

export function usePrettyHttp() {
    function formatStatusCode(statusCode: string): string {
        if (statusCode === 'default') {
            return 'default'
        } else {
            try {
            return `${statusCode} ${http.getStatusText(statusCode)}`
            } catch (e) {
                console.error(e)
                return statusCode.toString()
            }
        }
    }
    function getClassByStatusCode(statusCode: string) {
        if (statusCode === 'default') {
            return 'default'
        }

        const value = parseInt(statusCode)
        switch (true) {
            case value >= 200 && value < 300:
                return 'success'
            case value >= 300 && value < 400:
                return 'redirect'
            case value >= 400 && value < 500:
                return 'client-error'
            case value >= 500 && value < 600:
                return 'server-error'
            default:
                return ''
        }
    }

    return {formatStatusCode, getClassByStatusCode}
}