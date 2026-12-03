import type { Client } from '@gomnium/vue'

export const serviceAccountsBase = '/api/administration/service-accounts'
export interface ServiceAccount {
  id: string
  name: string
  role: string
  status: 'active' | 'disabled' | 'expired' | 'revoked'
  expiresAt: string | null
  lastUsedAt: string | null
  perMinute: number
  used: number
}
export interface Usage {
  account: ServiceAccount
  endpoints: {method: string; pattern: string; name: string; requests: number; limited: number; lastCalledAt: string}[]
}
export function serviceAccountsSource(client: Client) {
  const path = (id: string) => serviceAccountsBase + '/' + encodeURIComponent(id)
  return {
    capabilities: (signal?: AbortSignal) => client.request<{manage: boolean}>(serviceAccountsBase + '/capabilities', {signal}),
    roles: (signal?: AbortSignal) => client.request<{id:string; name:string}[]>(serviceAccountsBase + '/roles', {signal}),
    report: (id:string, signal?:AbortSignal) => client.request<Usage>(path(id), {signal}),
    create: (body: {name:string;roleId:string;perMinute:number;lifetimeDays:number;neverExpires:boolean}) => client.request<{token:string}>(serviceAccountsBase, {method:'POST',body}),
    limit: (id:string, perMinute:number) => client.request<void>(path(id) + '/limits', {method:'PATCH',body:{perMinute}}),
    rotate: (id:string,lifetimeDays:number,neverExpires:boolean) => client.request<{token:string}>(path(id) + '/rotate', {method:'POST',body:{lifetimeDays,neverExpires}}),
    revoke: (id:string) => client.request<void>(path(id) + '/revoke', {method:'POST'}),
  }
}
