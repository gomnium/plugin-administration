<script setup lang="ts">
import { computed, watch } from 'vue'
import { useNavigationBadges, type ApplicationViewProps } from '@gomnium/vue'
import { attentionBadges, monitoringSource } from './monitoring.js'
import GomniumMonitoring from './GomniumMonitoring.vue'
import TranslationsView from './TranslationsView.vue'
import ManagementView from './ManagementView.vue'
import AccountsView from './AccountsView.vue'
import ServiceAccountsView from './ServiceAccountsView.vue'

const props = defineProps<ApplicationViewProps>()
const emit = defineEmits<{ select: [page: string] }>()
const source = computed(() => monitoringSource(props.client))
const setBadges = useNavigationBadges()
async function loadBadges(signal:AbortSignal) {
  if (!props.session.permissions.includes('settings:read') || !setBadges) return
  try {
    const overview=await source.value.overview(signal)
    if (!signal.aborted) setBadges(attentionBadges(overview.attention))
  } catch { /* An unavailable monitor cannot report a new count. */ }
}
watch(() => [props.client, props.page, props.session], (_,__,cleanup) => {
  if (props.page === 'settings.dashboard' || props.page === 'settings.scheduler') return
  const request = new AbortController()
  cleanup(() => request.abort())
  void loadBadges(request.signal)
}, {immediate:true})
</script>
<template>
  <TranslationsView v-if="page === 'administration.translations' && session.permissions.includes('policy:manage')" :client="client" />
  <ManagementView :key="page" v-if="(page === 'administration.roles' || page === 'administration.navigation') && session.permissions.includes('policy:manage')" :client="client" :navigation="page === 'administration.navigation'" />
  <AccountsView v-if="page === 'administration.accounts' && session.permissions.includes('accounts:read')" :client="client" :session="session" />
  <ServiceAccountsView v-if="page === 'administration.service-accounts' && session.permissions.includes('api-keys:read')" :client="client" />
  <GomniumMonitoring v-if="page === 'settings.dashboard' || page === 'settings.scheduler'" :page="page" :source="source" @attention="items => setBadges?.(attentionBadges(items))" @scheduler-refreshed="loadBadges" @select="emit('select', $event)" />
</template>
