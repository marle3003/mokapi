import { app, type WebsocketEventMessage } from 'mokapi'

export default function() {
    // Answers every message on /chat/{roomId} of Chat Service with the same message.
    app.api('Chat Service').websocket().channel('/chat/{roomId}')
        .message((event: WebsocketEventMessage) => {
            event.reply(event.message)
        })
}
