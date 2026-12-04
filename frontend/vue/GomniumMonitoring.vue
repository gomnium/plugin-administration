<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { VIcon, VMenu, VList, VListItem, VBtn, VChip, VProgressLinear } from 'vuetify/components'
import { GomniumNotice, arrayGridSource, GomniumGrid, GomniumWidgetLayout, GomniumPageActions, useGomniumDateFormat, useGomniumLocale, useTranslate } from '@gomnium/vue'
import MonitoringMetric from './MonitoringMetric.vue'
import RunningDot from './RunningDot.vue'
import type { MonitoringPage, MonitoringSource } from './monitoring.js'

import type { InactivityPolicy } from './accounts.js'

const props = defineProps<{ userId: string; page: MonitoringPage; source: MonitoringSource; readPolicy?: (signal: AbortSignal) => Promise<InactivityPolicy> }>()
const emit = defineEmits<{ select: [page: MonitoringPage]; attention: [items: Awaited<ReturnType<MonitoringSource['overview']>>['attention']]; schedulerRefreshed:[signal:AbortSignal] }>()
const t = useTranslate(), locale = useGomniumLocale()
const overview = ref<Awaited<ReturnType<MonitoringSource['overview']>>>()
const corsLists = ['origins', 'methods', 'headers', 'exposedHeaders'] as const
const policy = ref<InactivityPolicy>()
const editingWidgets = ref(false)
const widgets = computed(() => [
  { id: 'attention', label: t('monitor.attention') },
  ...(overview.value?.databases ?? []).map(pool => ({ id: 'database/'+pool.name, label: t('monitor.database')+' · '+pool.name, pool })),
  ...(overview.value?.caches ?? []).map(cache => ({ id: 'cache/'+cache.name, label: t('monitor.cache')+' · '+cache.name, cache })),
  { id: 'scheduler', label: t('monitor.scheduler') },
  { id: 'security', label: t('monitor.security') },
  { id: 'uptime', label: t('monitor.uptime','Uptime') },
])
const detail = ref<Awaited<ReturnType<MonitoringSource['scheduler']>>>()
const jobsGrid = ref<InstanceType<typeof GomniumGrid>>()
const jobs = arrayGridSource({
  id: 'scheduler_jobs',
  fields: ['job','schedule','outcome','runs','failures','last_run','next'].map(id => ({
    id, labelKey: 'monitor.' + id, type: id === 'runs' || id === 'failures' ? 'integer' : 'string'
  })),
  rows: () => (detail.value?.jobs ?? []).map(job => ({ key: job.id, values: {
    job: job.name || job.id, schedule: job.schedule, outcome: job.running ? 'running' : job.outcome,
    runs: job.runs, failures: job.failures, last_run: job.lastCompleted, next: job.nextRun
  } }))
})
const revision = ref(0), busy = ref(false), failed = ref(false)
const hasData = computed(() => !!(props.page === 'settings.dashboard' ? overview.value : detail.value))
watch([() => props.source, () => props.page, revision], async ([source, page], previous, onCleanup) => {
  if (source !== previous[0] || page !== previous[1]) {
    overview.value = undefined
    detail.value = undefined
    failed.value = false
  }
  const request = new AbortController()
  onCleanup(() => request.abort())
  busy.value = true

  try {
    if (page === 'settings.dashboard') {
      const result = await source.overview(request.signal)
      if (!request.signal.aborted) { overview.value = result; emit('attention',result.attention) }
    } else {
      const result = await source.scheduler(request.signal)
      if (!request.signal.aborted) { detail.value = result; void jobsGrid.value?.refresh(); emit('schedulerRefreshed',request.signal) }
    }
    if (!request.signal.aborted) failed.value = false
  } catch { if (!request.signal.aborted) failed.value = true }
  finally { if (!request.signal.aborted) busy.value = false }
}, { immediate: true })
watch([() => props.page, () => props.readPolicy, revision], async ([page, read], previous, onCleanup) => {
  if (page !== previous[0] || read !== previous[1]) policy.value = undefined
  if (page !== 'settings.dashboard' || !read) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  try {
    const result = await read(request.signal)
    if (!request.signal.aborted) policy.value = result
  } catch {
    if (!request.signal.aborted) policy.value = undefined
  }
}, { immediate: true })
const formatDate = useGomniumDateFormat()
const percent = computed(() => new Intl.NumberFormat(locale?.language.value, { style: 'percent', maximumFractionDigits: 1 }))
const date = (value?: string) => formatDate(value, 'datetime')
function isLocalPath(path: string) {
  return path.startsWith('/') && !path.startsWith('//') && !/[\\\r\n\t]/.test(path)
}
const failures = computed(() => (detail.value?.jobs ?? []).filter(job => job.lastFailedAt)
  .sort((a,b) => Date.parse(b.lastFailedAt!) - Date.parse(a.lastFailedAt!)))
</script>
<template>
  <section class="gm-monitor" :aria-busy="busy">
    <header><h1>{{ t(page.replace('settings.', 'monitor.')) }}</h1>
      <VChip v-if="page === 'settings.scheduler' && detail" variant="outlined" size="small"
        :color="detail.status === 'running' ? 'primary' : undefined">
        <RunningDot v-if="detail.status === 'running'" />
        {{ t('monitor.' + detail.status) }}</VChip>
      <GomniumPageActions :busy="busy" :refresh="() => { revision++ }">
        <VMenu v-if="page === 'settings.dashboard' && overview" location="bottom end"><template #activator="{props}">
          <VBtn v-bind="props" icon variant="text" :size="48" :aria-label="t('admin.page_settings')" :title="t('admin.page_settings')">
            <VIcon :size="30" icon="svg:M12,16A2,2 0 0,1 14,18A2,2 0 0,1 12,20A2,2 0 0,1 10,18A2,2 0 0,1 12,16M12,10A2,2 0 0,1 14,12A2,2 0 0,1 12,14A2,2 0 0,1 10,12A2,2 0 0,1 12,10M12,4A2,2 0 0,1 14,6A2,2 0 0,1 12,8A2,2 0 0,1 10,6A2,2 0 0,1 12,4Z" />
          </VBtn>
        </template><VList density="compact"><VListItem :title="t('ui.widgets','Widgets')" @click="editingWidgets = true" /></VList></VMenu>
      </GomniumPageActions>
    </header>
    <VProgressLinear v-if="busy && !hasData && !failed" indeterminate :aria-label="t('ui.loading')" />
    <GomniumNotice v-if="failed" type="error">{{ t('monitor.unavailable') }}</GomniumNotice>
    <template v-if="page === 'settings.dashboard' && overview">
      <div class="gm-metrics">
      <GomniumWidgetLayout v-model:editing="editingWidgets" :widgets="widgets" :user-id="userId" view-id="administration.dashboard">
      <template #default="{ widget }">
      <section v-if="widget.id === 'attention' && overview.attention?.length" class="gm-notices" aria-labelledby="gm-attention-heading">
        <h2 id="gm-attention-heading" class="d-sr-only">{{ t('monitor.attention') }}</h2>
        <ul class="gm-attention-list">
          <li v-for="item in overview.attention" :key="item.id">
            <GomniumNotice :type="item.critical ? 'error' : 'warning'">
                <b>{{ t(item.titleKey) }}</b>
                <span v-if="item.detail">{{ item.detail }}</span>
                <small v-if="item.since">{{ t('monitor.since') }} <time :datetime="item.since">{{ date(item.since) }}</time></small>
              <template v-if="item.scheduler || (item.path && isLocalPath(item.path))" #append>
                <VBtn v-if="item.scheduler" variant="text" size="small" @click="emit('select','settings.scheduler')">{{ t('monitor.open_scheduler') }}</VBtn>
                <VBtn v-else :href="item.path" variant="text" size="small">{{ t('monitor.open_details') }}</VBtn>
              </template>
            </GomniumNotice>
          </li>
        </ul>
      </section>
      <MonitoringMetric v-else-if="'pool' in widget" :title="t('monitor.database')"
        icon="svg:M12 3C7 3 4 4.5 4 7v10c0 2.5 3 4 8 4s8-1.5 8-4V7c0-2.5-3-4-8-4m0 2c4 0 6 1.2 6 2s-2 2-6 2-6-1.2-6-2 2-2 6-2m-6 5c1.5.7 3.5 1 6 1s4.5-.3 6-1v2c0 .8-2 2-6 2s-6-1.2-6-2zm0 5c1.5.7 3.5 1 6 1s4.5-.3 6-1v2c0 .8-2 2-6 2s-6-1.2-6-2z"
        :value="widget.pool.open" :label="t('monitor.open')"
        :ratio="widget.pool.maxOpen > 0 ? widget.pool.open / widget.pool.maxOpen : undefined"
        :gauge-label="t('monitor.open') + ' / ' + t('monitor.limit')">
        <template #badge><VChip variant="tonal" size="small">{{ widget.pool.name }}</VChip></template>
        <dt>{{ t('monitor.in_use') }}</dt><dd>{{ widget.pool.inUse }}</dd>
        <dt>{{ t('monitor.idle') }}</dt><dd>{{ widget.pool.idle }}</dd>
        <dt>{{ t('monitor.limit') }}</dt><dd>{{ widget.pool.maxOpen || t('monitor.unlimited') }}</dd>
      </MonitoringMetric>
      <MonitoringMetric v-else-if="'cache' in widget" :title="t('monitor.cache')"
        icon="svg:M12 2 1 8l11 6 11-6zm-8 9-2 1 10 5.5L22 12l-2-1-8 4.4zm0 5-2 1 10 5.5L22 17l-2-1-8 4.4z"
        :value="widget.cache.available ? widget.cache.entries : undefined"
        :label="t(widget.cache.available ? 'monitor.entries' : 'monitor.unavailable')">
        <template #badge><VChip variant="tonal" size="small">{{ widget.cache.name }}</VChip></template>
        <template v-if="widget.cache.available" #default>
          <dt>{{ t('monitor.payload') }}</dt><dd>{{ widget.cache.payloadBytes == null ? t('monitor.unmeasured') : t('monitor.bytes', undefined, { Count: widget.cache.payloadBytes }) }}</dd>
          <dt>{{ t('monitor.hit_rate') }}</dt><dd>{{ widget.cache.hits + widget.cache.misses ? percent.format(widget.cache.hits / (widget.cache.hits + widget.cache.misses)) : '—' }}</dd>
          <dt>{{ t('monitor.hits_misses') }}</dt><dd>{{ widget.cache.hits }} / {{ widget.cache.misses }}</dd>
        </template>
      </MonitoringMetric>
      <MonitoringMetric v-else-if="widget.id === 'scheduler'" :title="t('monitor.scheduler')"
        icon="svg:M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20m0 2a8 8 0 1 1 0 16 8 8 0 0 1 0-16m-1 3v6l5 3 1-1.7-4-2.3V7z"
        :value="overview.scheduler.status !== 'unavailable' ? overview.scheduler.total : undefined"
        :label="t(overview.scheduler.status !== 'unavailable' ? 'monitor.jobs' : 'monitor.unavailable')">
        <template #badge><VChip tag="button" type="button" variant="tonal" size="small"
          :title="t('monitor.open_scheduler')" :aria-label="t('monitor.open_scheduler')+' · '+t('monitor.'+overview.scheduler.status)"
          @click="emit('select','settings.scheduler')" :color="overview.scheduler.status === 'running' ? 'success' : undefined">
          <RunningDot v-if="overview.scheduler.status === 'running'" />
          {{ t('monitor.' + overview.scheduler.status) }}
        </VChip></template>
        <template v-if="overview.scheduler.status !== 'unavailable'" #default>
          <dt>{{ t('monitor.active') }}</dt><dd>{{ overview.scheduler.active }}</dd>
          <dt>{{ t('monitor.next') }}</dt><dd>{{ date(overview.scheduler.nextRun) }}</dd>
        </template>
        <template #footer><VBtn class="mt-2" size="small" variant="text" color="primary" @click="emit('select','settings.scheduler')">{{ t('monitor.view_jobs') }} →</VBtn></template>
      </MonitoringMetric>
      <MonitoringMetric v-else-if="widget.id === 'security'" :title="t('monitor.security')" label=""
        icon="svg:M12 2 3 6v6c0 5 4 9 9 11 5-2 9-6 9-11V6zm0 2.2 7 3.1V12c0 3.7-2.8 7.1-7 9-4.2-1.9-7-5.3-7-9V7.3z">
        <template #body><dl class="security-settings">
          <dt>{{ t('admin.inactivity') }}</dt>
          <dd>{{ !readPolicy ? t('monitor.restricted') : !policy ? t('monitor.unavailable') : policy.days ? t('admin.days_value', undefined, {Days:policy.days}) : t('admin.off') }}
            <small v-if="policy?.days && !policy.scheduled">{{ t('monitor.enforcement_unscheduled') }}</small>
          </dd>
          <dt>CORS</dt><dd>{{ t(!overview.cors ? 'monitor.unavailable' : overview.cors.enabled ? 'admin.enabled' : 'admin.disabled') }}</dd>
          <template v-if="overview.cors?.enabled">
            <template v-for="field in corsLists" :key="field">
              <dt>{{ t(field === 'exposedHeaders' ? 'monitor.cors_exposed_headers' : 'monitor.cors_' + field) }}</dt><dd>{{ overview.cors[field]?.join(', ') || t('monitor.none') }}</dd>
            </template>
            <dt>{{ t('monitor.cors_credentials') }}</dt><dd>{{ t(overview.cors.credentials ? 'admin.enabled' : 'admin.disabled') }}</dd>
            <dt>{{ t('monitor.cors_max_age') }}</dt><dd>{{ overview.cors.maxAgeSeconds }} s</dd>
          </template>
        </dl></template>
      </MonitoringMetric>
      <slot v-else-if="widget.id === 'uptime'" name="uptime" />
      </template>
      </GomniumWidgetLayout>
      </div>
    </template>
    <template v-else-if="page === 'settings.scheduler' && detail">
      <section v-if="failures.length" class="gm-jobs"><h2>{{ t('monitor.latest_errors') }}</h2>
        <GomniumNotice v-for="job in failures" :key="job.id" :type="job.outcome === 'failed' ? 'error' : 'info'" class="mb-2"><b>{{ job.name || job.id }}</b> · {{ date(job.lastFailedAt) }}
          <p>{{ job.lastError || t('monitor.failed') }}</p></GomniumNotice>
      </section>
      <section><h2 class="mb-3">{{ t('monitor.jobs') }}</h2>
        <GomniumGrid ref="jobsGrid" :source="jobs">
          <template #cell-schedule="{value}">{{ t('monitor.' + value) }}</template>
          <template #cell-outcome="{value}"><VChip size="small" :color="value === 'running' ? 'primary' : value === 'failed' ? 'error' : value === 'success' ? 'success' : undefined">{{ t('monitor.' + value) }}</VChip></template>
          <template #cell-last_run="{value}">{{ date(value as string) }}</template>
          <template #cell-next="{value}">{{ date(value as string) }}</template>
          <template #empty>{{ t('monitor.no_jobs') }}</template>
        </GomniumGrid>
      </section>

    </template>
  </section>
</template>
<style scoped>
.gm-monitor { width:100%; min-width:0; }
.gm-monitor header,.gm-monitor h2 { display:flex; align-items:center; justify-content:space-between; gap:1rem; }
.gm-monitor header { margin-block:.5rem 1.25rem; }
.gm-monitor h1 { font-size:clamp(1.55rem,3vw,2.15rem); line-height:1.2; }
.gm-monitor h2 { font-size:1.1rem; }
.gm-monitor small { font-weight:500; font-size:.8rem; color:rgba(var(--v-theme-on-surface),.82); }
.gm-metrics { display:flex; flex-wrap:wrap; gap:1rem; }
.gm-metrics > :deep(*) { flex:1 1 17rem; min-width:0; }
.gm-metrics > .gm-notices, .gm-metrics > :deep(.gm-widget-tools) { flex-basis:100%; }
.gm-jobs { padding:1.25rem; border:1px solid rgba(var(--v-border-color),.15); border-radius:.75rem; background:rgb(var(--v-theme-surface)); }
.gm-jobs { margin-bottom:1rem; }.gm-jobs h2 { margin-bottom:.75rem; }
.gm-job-error { padding:.7rem 0; overflow-wrap:anywhere; }
.gm-attention-list { display:grid; gap:.375rem; list-style:none; margin:0; padding:0; }
.gm-attention-list .v-btn { margin:0; }
.security-settings { display:grid; grid-template-columns:auto minmax(0,1fr); gap:.5rem .75rem; margin-top:1rem; }
.security-settings dd { text-align:end; overflow-wrap:anywhere; }
.security-settings small { display:block; }
.gm-notices { order:-1; }
</style>
