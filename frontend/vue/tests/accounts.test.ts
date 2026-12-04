import assert from 'node:assert/strict'
import test from 'node:test'
import { accountsSource, administrationApplication } from '../accounts.ts'
import type { Client } from '@gomnium/vue'

test('administration sections follow independent permissions', () => {
  const items = (permissions: string[]) => administrationApplication(key => key ?? '', 'icon', { user: { id: 'alice' }, permissions }).items.map(item => item.id)
  assert.deepEqual(items(['settings:read']), ['monitoring', 'settings.dashboard', 'settings.scheduler', 'settings.uptime'])
  assert.deepEqual(items(['accounts:read']), ['administration.accounts'])
  assert.deepEqual(items(['accounts:revoke-sessions']), [])
  assert.deepEqual(items(['api-keys:read']), ['administration.service-accounts'])
})

test('account requests preserve cancellation and target routing', async () => {
  const calls: {path:string; options: {method?:string;body?:unknown;signal?:AbortSignal}}[] = []
  const source = accountsSource({ async request(path, options = {}) { calls.push({path,options}); return null } } as Client)
  const signal = new AbortController().signal
  await source.summary(signal)
  assert.equal(calls[0].path, '/api/administration/accounts/summary')
  assert.equal(calls[0].options.signal,signal)
  await source.detail('account',signal)
  await source.revoke('account')
  await source.status('account',true)
  assert.deepEqual(calls.slice(1).map(c=>[c.path,c.options.method??'GET',c.options.body]),[
    ['/api/administration/accounts/grid/details/id/account','GET',undefined],['/api/administration/accounts/revoke-sessions/account','POST',undefined],
    ['/api/administration/accounts/status/account','PATCH',{disabled:true}],
  ])
})
