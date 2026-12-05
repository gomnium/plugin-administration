<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useNavigationBadges, type ApplicationViewProps } from '@gomnium/vue'
import { attentionBadges, monitoringSource } from './monitoring.js'
import GomniumMonitoring from './GomniumMonitoring.vue'
import UptimePanel from './UptimePanel.vue'
import TranslationsView from './TranslationsView.vue'
import FrontendRoutes from './FrontendRoutes.vue'
import NavigationEditor from './NavigationEditor.vue'
import ManagementView from './ManagementView.vue'
import { accountsSource, hasManagementPage } from './accounts.js'
import AccountsView from './AccountsView.vue'
import ServiceAccountsView from './ServiceAccountsView.vue'

const props = defineProps<ApplicationViewProps>()
const emit = defineEmits<{ select: [page: string] }>()
const source = computed(() => monitoringSource(props.client))
const readPolicy = computed(() => ['accounts:read', 'accounts:inactivity'].every(key => props.session.permissions.includes(key))
  ? accountsSource(props.client).policy : undefined)
const reviewVersion = ref(0)
const setBadges = useNavigationBadges()
async function loadBadges(signal:AbortSignal) {
  if (!props.session.permissions.includes('settings:read') || !setBadges) return
  try {
    const overview=await source.value.overview(signal)
    if (!signal.aborted) setBadges(attentionBadges(overview.attention))
  } catch { /* An unavailable monitor cannot report a new count. */ }
}
watch(() => [props.client, props.page, props.session, reviewVersion.value], (_,__,cleanup) => {
  if (props.page === 'settings.dashboard' || props.page === 'settings.scheduler') return
  const request = new AbortController()
  cleanup(() => request.abort())
  void loadBadges(request.signal)
}, {immediate:true})
</script>
<template>
  <TranslationsView v-if="page === 'administration.translations' && hasManagementPage(session, page)" :client="client" />
  <FrontendRoutes v-if="page === 'administration.routes' && hasManagementPage(session, page)" :client="client" />
  <NavigationEditor v-if="page === 'administration.navigation' && hasManagementPage(session, page)" :client="client" :permissions="session.permissions"/>
  <ManagementView @review-saved="reviewVersion++" :key="page" v-if="page === 'administration.roles' && hasManagementPage(session, page)" :client="client" />
  <AccountsView v-if="page === 'administration.accounts' && session.permissions.includes('accounts:read')" :client="client" :session="session" />
  <ServiceAccountsView v-if="page === 'administration.service-accounts' && session.permissions.includes('api-keys:read')" :client="client" />
  <GomniumMonitoring :inspect-sql="session.permissions.includes('policy:manage')" :read-policy="readPolicy" :user-id="session.user.id" v-if="page === 'settings.dashboard' || page === 'settings.scheduler'" :page="page" :source="source" @attention="items => setBadges?.(attentionBadges(items))" @scheduler-refreshed="loadBadges" @select="emit('select', $event)">
    <template #uptime><UptimePanel v-if="session.permissions.includes('settings:read')" :client="client" compact @open-uptime="emit('select','settings.uptime')" /></template>
  </GomniumMonitoring>
  <UptimePanel v-if="page === 'settings.uptime' && session.permissions.includes('settings:read')" :client="client" />
</template>
