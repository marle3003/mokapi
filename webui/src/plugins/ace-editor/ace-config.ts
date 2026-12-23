import ace from "ace-builds/src-noconflict/ace";

import 'ace-builds/src-noconflict/mode-json'
import 'ace-builds/src-noconflict/mode-xml'
import 'ace-builds/src-noconflict/mode-yaml'
import 'ace-builds/src-noconflict/mode-javascript'
import 'ace-builds/src-noconflict/ext-searchbox'
import '@/plugins/ace-editor/ace-theme-mokapi-dark.js'
import '@/plugins/ace-editor/ace-theme-mokapi-light.js'
import '@/plugins/ace-editor/mode-ldif.js'

ace.config.set("useWorker", false);

// ace.config.setModuleUrl('ace/mode/json', modeJsonUrl)
// ace.config.setModuleUrl('ace/mode/xml', xmlUrl)
// ace.config.setModuleUrl('ace/mode/yaml', yamlUrl)
// ace.config.setModuleUrl('ace/mode/javascript', jsUrl)

// ace.config.setModuleUrl('ace/theme/mokapi-dark', mokapi_dark)
// ace.config.setModuleUrl('ace/theme/mokapi-light', mokapi_light)
