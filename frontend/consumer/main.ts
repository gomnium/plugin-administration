import { createApp, h } from 'vue'
import { createVuetify } from 'vuetify'
import { createClient, type Session } from '@gomnium/vue'
import { administrationPlugin, monitorPlugin } from '@gomnium/plugin-administration-vue'
import '@gomnium/vue/style.css'

const monitor = new URLSearchParams(location.search).has('monitor')
const plugin = monitor ? monitorPlugin('') : administrationPlugin('')
const page = monitor ? 'settings.dashboard' : 'administration.roles'
const permission = monitor ? 'settings:read' : 'inventory:manage'
const session: Session = {
  user: { id: 'operator' }, permissions: [permission],
  pages: { [plugin.id]: [{ id: page, title: 'Inventory', permission }] },
}
const client = createClient()
createApp({ render: () => h(plugin.view, { session, page, client }) })
  .use(createVuetify()).mount('#app')
