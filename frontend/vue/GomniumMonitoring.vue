<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { VAlert, VBtn, VChip, VProgressLinear, VTable } from 'vuetify/components'
import { GomniumRefreshButton, useGomniumDateFormat, useGomniumLocale, useTranslate } from '@gomnium/vue'
import type { MonitoringPage, MonitoringSource } from './monitoring.js'

const props = defineProps<{ page: MonitoringPage; source: MonitoringSource }>()
const emit = defineEmits<{ select: [page: MonitoringPage]; attention: [items: Awaited<ReturnType<MonitoringSource['overview']>>['attention']]; schedulerRefreshed:[signal:AbortSignal] }>()
const t = useTranslate(), locale = useGomniumLocale()
const overview = ref<Awaited<ReturnType<MonitoringSource['overview']>>>()
const detail = ref<Awaited<ReturnType<MonitoringSource['scheduler']>>>()
const revision = ref(0), busy = ref(false), failed = ref(false)
watch(() => [props.source, props.page, revision.value], async (_, __, onCleanup) => {
  const request = new AbortController()
  onCleanup(() => request.abort())
  busy.value = true
  failed.value = false

  try {
    if (props.page === 'settings.dashboard') {
      const result = await props.source.overview(request.signal)
      if (!request.signal.aborted) { overview.value = result; emit('attention',result.attention) }
    } else {
      const result = await props.source.scheduler(request.signal)
      if (!request.signal.aborted) { detail.value = result; emit('schedulerRefreshed',request.signal) }
    }
  } catch { if (!request.signal.aborted) failed.value = true }
  finally { if (!request.signal.aborted) busy.value = false }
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
  <section class="gm-monitor">
    <header><h1>{{ t(page === 'settings.dashboard' ? 'monitor.dashboard' : 'monitor.scheduler') }}</h1>
      <GomniumRefreshButton :busy="busy" :refresh="() => { revision++ }" />
    </header>
    <VProgressLinear v-if="busy" indeterminate :aria-label="t('ui.loading')" />
    <VAlert v-else-if="failed" type="error">{{ t('monitor.unavailable') }}</VAlert>
    <template v-else-if="page === 'settings.dashboard' && overview">
      <section v-if="overview.attention?.length" class="gm-jobs" aria-labelledby="gm-attention-heading">
        <h2 id="gm-attention-heading">{{ t('monitor.attention') }}</h2>
        <ul class="gm-attention-list">
          <li v-for="item in overview.attention" :key="item.id">
            <VAlert :type="item.critical ? 'error' : 'warning'" variant="tonal">
            <div><b>{{ t(item.titleKey) }}</b><p v-if="item.detail">{{ item.detail }}</p>
              <small v-if="item.since">{{ t('monitor.since') }} <time :datetime="item.since">{{ date(item.since) }}</time></small>
            </div>
            <VBtn v-if="item.scheduler" variant="text" size="small" @click="emit('select','settings.scheduler')">{{ t('monitor.open_scheduler') }}</VBtn>
            <VBtn v-else-if="item.path && isLocalPath(item.path)" :href="item.path" variant="text" size="small">{{ t('monitor.open_details') }}</VBtn>
            </VAlert>
          </li>
        </ul>
      </section>
      <div class="gm-metrics">
      <article v-for="pool in overview.databases" :key="'db-'+pool.name">
        <h2>{{ t('monitor.database') }} <small>{{ pool.name }}</small></h2>
        <strong>{{ pool.open }}</strong><p>{{ t('monitor.open') }}</p>
        <dl><dt>{{ t('monitor.in_use') }}</dt><dd>{{ pool.inUse }}</dd>
          <dt>{{ t('monitor.idle') }}</dt><dd>{{ pool.idle }}</dd>
          <dt>{{ t('monitor.limit') }}</dt><dd>{{ pool.maxOpen || t('monitor.unlimited') }}</dd></dl>
      </article>
      <article v-for="cache in overview.caches" :key="'cache-'+cache.name">
        <h2>{{ t('monitor.cache') }} <small>{{ cache.name }}</small></h2>
        <p v-if="!cache.available">{{ t('monitor.unavailable') }}</p>
        <template v-else>
          <strong>{{ cache.entries }}</strong><p>{{ t('monitor.entries') }}</p>
          <dl><dt>{{ t('monitor.payload') }}</dt><dd>{{ cache.payloadBytes == null ? t('monitor.unmeasured') : t('monitor.bytes', undefined, { Count: cache.payloadBytes }) }}</dd>
            <dt>{{ t('monitor.hit_rate') }}</dt><dd>{{ cache.hits + cache.misses ? percent.format(cache.hits / (cache.hits + cache.misses)) : '—' }}</dd>
            <dt>{{ t('monitor.hits_misses') }}</dt><dd>{{ cache.hits }} / {{ cache.misses }}</dd></dl>
        </template>
      </article>
      <article><h2>{{ t('monitor.scheduler') }} <small>{{ t('monitor.' + overview.scheduler.status) }}</small></h2>
        <template v-if="overview.scheduler.status !== 'unavailable'">
          <strong>{{ overview.scheduler.total }}</strong><p>{{ t('monitor.jobs') }}</p>
          <dl><dt>{{ t('monitor.active') }}</dt><dd>{{ overview.scheduler.active }}</dd>
            <dt>{{ t('monitor.next') }}</dt><dd>{{ date(overview.scheduler.nextRun) }}</dd></dl>
        </template>
        <VBtn variant="text" color="primary" @click="emit('select','settings.scheduler')">{{ t('monitor.view_jobs') }}</VBtn>
      </article>
      </div>
    </template>
    <template v-else-if="page === 'settings.scheduler' && detail">
      <section v-if="failures.length" class="gm-jobs"><h2>{{ t('monitor.latest_errors') }}</h2>
        <VAlert v-for="job in failures" :key="job.id" :type="job.outcome === 'failed' ? 'error' : 'info'" variant="tonal" class="mb-2"><b>{{ job.name || job.id }}</b> · {{ date(job.lastFailedAt) }}
          <p>{{ job.lastError || t('monitor.failed') }}</p></VAlert>
      </section>
      <section class="gm-jobs"><h2>{{ t('monitor.jobs') }} <small>{{ t('monitor.' + detail.status) }}</small></h2>
        <p v-if="!detail.jobs.length">{{ t('monitor.no_jobs') }}</p>
        <VTable hover v-else density="comfortable"><thead><tr>
          <th v-for="key in ['job','schedule','outcome','runs','failures','last_run','next']" :key="key">{{ t('monitor.' + key) }}</th>
        </tr></thead><tbody><tr v-for="job in detail.jobs" :key="job.id">
          <td>{{ job.name || job.id }}</td><td>{{ t('monitor.' + job.schedule) }}</td>
          <td><VChip size="small" :color="job.running ? 'primary' : job.outcome === 'failed' ? 'error' : job.outcome === 'success' ? 'success' : undefined">{{ t('monitor.' + (job.running ? 'running' : job.outcome)) }}</VChip></td>
          <td>{{ job.runs }}</td><td>{{ job.failures }}</td><td>{{ date(job.lastCompleted) }}</td><td>{{ date(job.nextRun) }}</td>
        </tr></tbody></VTable>
      </section>

    </template>
  </section>
</template>
<style scoped>
.gm-monitor { max-width:90rem; margin-inline:auto; }
.gm-monitor header,.gm-monitor h2 { display:flex; align-items:center; justify-content:space-between; gap:1rem; }
.gm-monitor header { margin-block:.5rem 1.25rem; }
.gm-monitor h1 { font-size:clamp(1.55rem,3vw,2.15rem); line-height:1.2; }
.gm-monitor h2 { font-size:1.1rem; }
.gm-monitor small { font-weight:500; font-size:.8rem; color:rgba(var(--v-theme-on-surface),.82); }
.gm-metrics { display:grid; grid-template-columns:repeat(auto-fit,minmax(min(17rem,100%),1fr)); gap:1rem; }
.gm-metrics article,.gm-jobs { padding:1.25rem; border:1px solid rgba(var(--v-border-color),.15); border-radius:.75rem; background:rgb(var(--v-theme-surface)); }
.gm-metrics strong { display:block; font-size:2.5rem; color:rgb(var(--v-theme-primary)); line-height:1.15; margin-top:1.25rem; }
.gm-metrics dl { border-top:1px solid rgba(var(--v-border-color),.12); margin-top:1rem; padding-top:.75rem; display:grid; grid-template-columns:1fr auto; gap:.45rem 1rem; font-size:.9rem; }
.gm-metrics dd { text-align:end; font-variant-numeric:tabular-nums; }
.gm-metrics .v-btn,.gm-jobs p { margin-top:.6rem; }
.gm-jobs { margin-bottom:1rem; }.gm-jobs h2 { margin-bottom:.75rem; }
.gm-job-error { padding:.7rem 0; overflow-wrap:anywhere; }
.gm-attention-list { list-style:none; padding:0; }
.gm-attention-list li { display:flex; align-items:flex-start; flex-wrap:wrap; gap:.6rem 1rem; padding:.8rem 0; }
.gm-attention-list li + li { border-top:1px solid rgba(var(--v-border-color),.15); }
.gm-attention-list li > div { flex:1 1 14rem; overflow-wrap:anywhere; }
.gm-attention-list li p { margin:.15rem 0; }
</style>
