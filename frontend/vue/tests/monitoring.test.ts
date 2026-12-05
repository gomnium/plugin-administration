import assert from 'node:assert/strict'
import test from 'node:test'
import { attentionBadges, monitoringApplication, monitoringSource } from '../monitoring.ts'

test('Settings opens on the dashboard and exposes scheduler details', () => {
  const menu = monitoringApplication(key => key ?? '', 'icon')
  assert.equal(menu.id, 'settings')
  assert.deepEqual(menu.items.map(item => item.id), ['settings.dashboard', 'settings.scheduler', 'settings.uptime'])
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
  await source.uptime(signal)
  assert.deepEqual(calls, ['/api/settings/overview', '/api/settings/scheduler', '/api/settings/uptime'])
})

test('dashboard counts all findings and scheduler counts only current job errors', () => {
  const values=attentionBadges([{id:'app/one',titleKey:'one',critical:true},{id:'scheduler/status',titleKey:'paused',scheduler:true},{id:'scheduler/job/a',titleKey:'failed',scheduler:true,critical:true}])
  assert.deepEqual(values['settings.dashboard'],{count:3,color:'error'})
  assert.deepEqual(values['settings.scheduler'],{count:1,color:'error'})
  assert.equal(attentionBadges([])['settings.scheduler'].count,0)
})

test('uptime exposes the read-only mode without calling any grid endpoint', async () => {
  const signal = new AbortController().signal
  const payload = {checks: [], readOnly: true, jobStatus: 'disabled'}
  const client = { async request(path: string) {
    assert.equal(path, '/api/settings/uptime?include=job')
    return payload
  } }
  const source = monitoringSource(client as Parameters<typeof monitoringSource>[0])
  assert.deepEqual(await source.uptimeSummary(signal), payload)
})
