import { defineAsyncComponent } from 'vue'
import type { ApplicationPlugin } from '@gomnium/vue'
import { monitoringApplication } from './monitoring.js'
import { administrationApplication } from './accounts.js'

export function monitorPlugin(icon: string): ApplicationPlugin {
  return { id: 'settings', api: 1, navigation: t => monitoringApplication(t, icon),
    view: defineAsyncComponent(() => import('./AdministrationView.vue')) }
}

export function administrationPlugin(icon: string): ApplicationPlugin {
  return { id: 'administration', api: 1, navigation: (t, session) => administrationApplication(t, icon, session),
    view: defineAsyncComponent(() => import('./AdministrationView.vue')) }
}
