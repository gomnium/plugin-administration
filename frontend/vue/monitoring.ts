import type { Client, NavigationApplication } from '@gomnium/vue'
import type { Translate } from '@gomnium/vue'

export type MonitoringPage = 'settings.dashboard' | 'settings.scheduler'

export function monitoringApplication(t: Translate, icon: string): NavigationApplication {
  return { id: 'settings', icon, title: t('monitor.settings'), items: [
    { id: 'settings.dashboard', title: t('monitor.dashboard') },
    { id: 'settings.scheduler', title: t('monitor.scheduler') },
      { id: 'settings.uptime', title: t('monitor.uptime','Uptime') }
  ] }
}

export interface SlowQuery { at:string; durationMs:number; sql?:string; failed?:boolean }
export interface SlowQueryStats { thresholdMs:number; count:number; recent?:SlowQuery[] }
export interface Pool { slowQueries?: SlowQueryStats; name: string; open: number; inUse: number; idle: number; maxOpen: number }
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
  inspectSql?: boolean
  cors?: {enabled: boolean; origins?: string[]; methods?: string[]; headers?: string[]; exposedHeaders?: string[]; credentials: boolean; maxAgeSeconds: number}
  attention?: AttentionNotice[]
  databases: Pool[]
  caches: Cache[]
  scheduler: { status: string; total: number; active: number; nextRun?: string }
}
interface Job {
  id: string; name: string; schedule: string; runs: number; failures: number; running: number
  nextRun?: string; lastCompleted?: string; lastFailedAt?: string; lastError?: string; outcome: string
}
export interface UptimeResult {
  id:string; since?:string
  history?: {at:string; status:UptimeResult['status']; mode:'live'|'idle'}[]
  lastDowntime?: {started:string; recovered?:string}
  acknowledged?:boolean
  name: string; kind: string; status: 'pending' | 'up' | 'down' | 'retrying' | 'backlog'
  checkedAt?: string; durationMs: number; failures: number
  folders?: {path: string; files: number; maxFiles?: number; oldestMinutes: number; maxAgeMinutes?: number}[]
}
interface JobList { status: string; jobs: Job[] }

export function monitoringSource(client: Client, base = '/api/settings') {
  return {
    async uptimeSummary(signal: AbortSignal) {
      const result = await client.request<UptimeResult[] | {checks: UptimeResult[]; jobStatus: string; readOnly?:boolean}>(base + '/uptime?include=job', {signal})
      return Array.isArray(result) ? {checks: result, jobStatus: 'unavailable', readOnly:false} : result
    },
    uptime: (signal: AbortSignal) => client.request<UptimeResult[]>(base + '/uptime', { signal }),
    slowQueries: (pool:string, signal:AbortSignal) => client.request<SlowQueryStats>(base + '/overview?slowQueries=' + encodeURIComponent(pool), {signal}),
    overview: (signal: AbortSignal) => client.request<Overview>(base + '/overview', { signal }),
    scheduler: (signal: AbortSignal) => client.request<JobList>(base + '/scheduler', { signal })
  }
}
export type MonitoringSource = ReturnType<typeof monitoringSource>
