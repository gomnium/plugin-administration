import assert from 'node:assert/strict'
import test from 'node:test'
import { monitoringApplication, monitoringSource } from '../monitoring.ts'

test('Settings opens on the dashboard and exposes scheduler details', () => {
  const menu = monitoringApplication(key => key ?? '', 'icon')
  assert.equal(menu.id, 'settings')
  assert.deepEqual(menu.items.map(item => item.id), ['settings.dashboard', 'settings.scheduler'])
})

test('both monitoring requests use the host client and forward cancellation', async () => {
  const calls: string[] = []
  const signal = new AbortController().signal
  const client = { async request(path: string, options: {signal: AbortSignal}) {
    assert.equal(options.signal, signal)
    calls.push(path)
    return {}
  } }
  const source = monitoringSource(client as Parameters<typeof monitoringSource>[0])
  await source.overview(signal)
  await source.scheduler(signal)
  assert.deepEqual(calls, ['/api/settings/overview', '/api/settings/scheduler'])
})
