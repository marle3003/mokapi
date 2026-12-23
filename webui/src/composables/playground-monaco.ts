// Loaded only through a dynamic import from ScriptEditor.vue, so Monaco ends up in its own chunk
// that the dashboard fetches on the playground route only. Importing it from the website's
// server-side render (`vite build --ssr`) would pull Monaco and its workers in for nothing.
import * as monaco from 'monaco-editor/editor/editor.api.js'
// editor.api.js has no editor features: these are the ones a script editor needs (completion, hover
// with the error message, signature help, comment, find, bracket matching, line commands), picked from
// editor.main.js instead of importing the whole thing
import 'monaco-editor/editor/contrib/bracketMatching/browser/bracketMatching.js'
import 'monaco-editor/editor/contrib/comment/browser/comment.js'
import 'monaco-editor/editor/contrib/find/browser/findController.js'
import 'monaco-editor/editor/contrib/hover/browser/hoverContribution.js'
import 'monaco-editor/editor/contrib/linesOperations/browser/linesOperations.js'
import 'monaco-editor/editor/contrib/parameterHints/browser/parameterHints.js'
import 'monaco-editor/editor/contrib/snippet/browser/snippetController2.js'
import 'monaco-editor/editor/contrib/suggest/browser/suggestController.js'
import 'monaco-editor/languages/definitions/typescript/register.js'
import 'monaco-editor/languages/definitions/javascript/register.js'
import { javascriptDefaults, typescriptDefaults } from 'monaco-editor/languages/features/typescript/register.js'
import EditorWorker from 'monaco-editor/editor/editor.worker.js?worker'
import TypeScriptWorker from 'monaco-editor/languages/features/typescript/ts.worker.js?worker'
import { registerMokapiTypes } from './playground-types'

self.MonacoEnvironment = {
  getWorker: (_workerId, label) =>
    label === 'typescript' || label === 'javascript' ? new TypeScriptWorker() : new EditorWorker()
}

let typesRegistered: Promise<void> | undefined

export function loadMonaco() {
  typesRegistered ??= registerMokapiTypes([typescriptDefaults, javascriptDefaults])
  return typesRegistered.then(() => monaco)
}
