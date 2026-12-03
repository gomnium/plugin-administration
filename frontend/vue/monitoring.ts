import type { Client, NavigationApplication } from '@gomnium/vue'
import type { Translate } from '@gomnium/vue'

export type MonitoringPage = 'settings.dashboard' | 'settings.scheduler'

export function monitoringApplication(t: Translate, icon: string): NavigationApplication {
  return { id: 'settings', icon, title: t('monitor.settings'), items: [
    { id: 'settings.dashboard', title: t('monitor.dashboard') },
    { id: 'settings.scheduler', title: t('monitor.scheduler') }
  ] }
}

interface Pool { name: string; open: number; inUse: number; idle: number; maxOpen: number }
interface Cache { name: string; available: boolean; entries: number; hits: number; misses: number; payloadBytes: number | null }
interface AttentionNotice {
  id: string; titleKey: string; detail?: string; since?: string; path?: string; critical?: boolean; scheduler?: boolean
}
export function attentionBadges(items: AttentionNotice[] = []) {
  const critical = items.some(item => item.critical)
  return {
    'settings.dashboard': {count:items.length, color:critical ? 'error' as const : 'warning' as const},
    'settings.scheduler': {count:items.filter(item => item.scheduler && item.critical).length, color:'error' as const}
  }
}
interface Overview {
  attention?: AttentionNotice[]
  databases: Pool[]
  caches: Cache[]
  scheduler: { status: string; total: number; active: number; nextRun?: string }
}
interface Job {
  id: string; name: string; schedule: string; runs: number; failures: number; running: number
  nextRun?: string; lastCompleted?: string; lastFailedAt?: string; lastError?: string; outcome: string
}
interface JobList { status: string; jobs: Job[] }

export function monitoringSource(client: Client, base = '/api/settings') {
  return {
    overview: (signal: AbortSignal) => client.request<Overview>(base + '/overview', { signal }),
    scheduler: (signal: AbortSignal) => client.request<JobList>(base + '/scheduler', { signal })
  }
}
export type MonitoringSource = ReturnType<typeof monitoringSource>
