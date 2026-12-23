export function downloadFile(filename: string, contentType: string, content: string) {
    const element = document.createElement('a')
    element.setAttribute('href', `data:${contentType};charset=utf-8,${encodeURIComponent(content)}`)
    element.setAttribute('download', filename)

    element.style.display = 'none'
    document.body.appendChild(element)
    element.click()
    document.body.removeChild(element)
}
