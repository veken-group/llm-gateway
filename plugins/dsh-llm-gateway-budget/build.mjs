import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
const path = name => new URL(name, import.meta.url)
mkdirSync(path('lib/'), { recursive: true })
// Concatenate named ESM declarations in dependency order. Only local named imports are stripped.
function join(side, names) {
  return names.split(' ').map(name => readFileSync(path('src/' + side + '/' + name + '.js'), 'utf8')
    .replaceAll('\r\n','\n').replace(/^import .* from '.*'\n/gm,'').replace(/^export \{ Config \}$/gm,'').replace(/^export /gm,'')).join('\n')
}
const host = "import { createRequire } from 'node:module'\n" + join('host','config discovery client service index')
const ui = join('client','api format i18n styles store Sparkline SidebarWidget SettingsSection index')
writeFileSync(path('lib/index.js'), host + '\nexport { name, inject, Config, apply }\n')
writeFileSync(path('lib/client.js'), `window.__ModuleLoader__.load({ id: "dsh-llm-gateway-budget", factory(require) {
"use strict"
const React = require("react"), { createPortal } = require("react-dom")
${ui}
return { inject, apply }
} })
`)
