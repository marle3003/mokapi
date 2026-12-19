import fs from 'fs/promises'

const output = '../../public/website/demo'
const api = 'http://localhost:8080/api/services'

export async function collectBruno() {
    await download(`${api}/http/Swagger%20Petstore/bruno.yaml?baseUrl=localhost%3A8080&folderArrangement=tags&itemName=summary`, 'bruno.yaml')
    await download(`${api}/websocket/WebSocket%20Chat%20API/bruno.yaml?baseUrl=localhost%3A8080`, 'bruno-websocket.yaml')
}

async function download(url: string, file: string) {
    const res = await fetch(url)
    await fs.writeFile(`${output}/${file}`, await res.text())
}
