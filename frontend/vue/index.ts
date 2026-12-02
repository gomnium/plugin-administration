import { defineAsyncComponent } from 'vue'
import type { ApplicationPlugin } from '@gomnium/vue'
import { monitoringApplication } from './monitoring.js'

export function monitorPlugin(icon: string): ApplicationPlugin {
  return { id: 'settings', api: 1, navigation: t => monitoringApplication(t, icon),
    view: defineAsyncComponent(() => import('./SettingsView.vue')) }
}
