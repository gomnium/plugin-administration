import type { Client, NavigationApplication, NavigationEntry, Session, Translate } from '@gomnium/vue'

export function administrationApplication(t: Translate, icon: string, session: Session): NavigationApplication {
  const items: NavigationEntry[] = []
  if (session.permissions.includes('accounts:read')) {
    items.push({ id: 'administration.accounts', title: t('admin.users') })
  }
  if (session.permissions.includes('api-keys:read')) {
    items.push({ id: 'administration.service-accounts', title: t('keys.title') })
  }
  if (session.permissions.includes('policy:manage')) {
    items.push({id:'administration.roles',title:t('admin.roles','Roles')}, {id:'administration.routes',title:t('admin.frontend_routes','Routes')}, {id:'administration.navigation',title:t('admin.navigation','Navigation')}, {id:'administration.translations',title:t('admin.translations','Translations')})
  }
  if (session.permissions.includes('settings:read')) {
    items.push(
      { type: 'header', id: 'monitoring', title: t('admin.monitoring') },
      { id: 'settings.dashboard', title: t('monitor.dashboard') },
      { id: 'settings.scheduler', title: t('monitor.scheduler') },
      { id: 'settings.uptime', title: t('monitor.uptime','Uptime') },
    )
  }
  return { id: 'administration', title: t('admin.title'), icon, items }
}

export interface Account {
  id: string
  name: string
  login?: string
  status: 'enabled' | 'disabled'
  createdAt: string
  lastAuthenticatedAt: string | null
  activeSessions: number
}

export interface AccountSummary {
  totals: { all: number; enabled: number; disabled: number }
  unindexedSessions: boolean
}
export interface ContactProfile { name: string; email: string }
export interface AccountDetail {
  account: Account
  profile: ContactProfile
  providers: { provider: string; name?: string; email?: string }[]
  localPassword: boolean
  editableProfile: boolean
  sessions: { browser: string; signedInAt: string; lastSeenAt: string; expiresAt: string }[]
}
export interface InactivityPolicy { days: number; defaultDays:number; overridden:boolean; scheduled: boolean }
export const accountsBase = '/api/administration/accounts'
export function accountsSource(client: Client) {
  const path = (operation: string, id: string) => accountsBase + '/grid/' + operation + '/id/' + encodeURIComponent(id)
  return {
    create: (login: string, password: string) => client.request<null>(accountsBase + '/grid/create', { method: 'POST', body: { login, password } }),
    summary: (signal?: AbortSignal) => client.request<AccountSummary>(accountsBase + '/summary', { signal }),
    detail: (id: string, signal?: AbortSignal) => client.request<AccountDetail>(path('details', id), { signal }),
    revoke: (id: string) => client.request<null>(accountsBase + '/revoke-sessions/' + encodeURIComponent(id), { method: 'POST' }),
    status: (id: string, disabled: boolean) => client.request<null>(accountsBase + '/status/' + encodeURIComponent(id), { method: 'PATCH', body: { disabled } }),
    profile: (id: string, body: ContactProfile) => client.request<null>(path('edit', id), { method: 'PATCH', body }),
    password: (id: string, password: string) => client.request<null>(accountsBase + '/reset-password/' + encodeURIComponent(id), { method: 'POST', body: { password } }),
    policy: (signal?: AbortSignal) => client.request<InactivityPolicy>(accountsBase + '/inactivity', { signal }),
    setPolicy: (days: number | null) => client.request<null>(accountsBase + '/inactivity', { method: 'PUT', body: days === null ? {useDefault:true} : { days } }),
  }
}
