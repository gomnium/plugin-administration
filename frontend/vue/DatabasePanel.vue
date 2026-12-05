<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { VBtn, VCard, VCardActions, VCardText, VChip, VDialog, VProgressLinear } from 'vuetify/components'
import { useTranslate, useGomniumDateFormat } from '@gomnium/vue'
import MonitoringMetric from './MonitoringMetric.vue'
import type { MonitoringSource, Pool, SlowQuery } from './monitoring.js'

const props = defineProps<{ pool: Pool; source: MonitoringSource; inspectSql?: boolean }>()
const t = useTranslate(), date = useGomniumDateFormat()
const history = ref(false), loading = ref(false), failed = ref(false), copied = ref(false)
const retry = ref(0), rows = ref<SlowQuery[]>([]), selected = ref<SlowQuery>()
const showHistory = computed(() => !!(history.value && props.inspectSql && props.pool.slowQueries))

watch([showHistory, () => props.pool, retry], async ([open], _, cleanup) => {
  if (!open) {
    rows.value = []
    selected.value = undefined
    return
  }
  const request = new AbortController()
  cleanup(() => request.abort())
  loading.value = true
  failed.value = false
  try {
    const result = await props.source.slowQueries(props.pool.name, request.signal)
    if (!request.signal.aborted) rows.value = result.recent ?? []
  } catch {
    if (!request.signal.aborted) {
      failed.value = true
      selected.value = undefined
      rows.value = []
    }
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
})
function duration(ms: number) { return ms.toLocaleString(undefined, {maximumFractionDigits: 2}) + ' ms' }
function title(query: SlowQuery) {
  if (!query.sql) return t('monitor.sql_hidden')
  const sql = query.sql.trim()
  const table = /\b(?:from|into|update)\s+([\w."]+)/i.exec(sql)?.[1]
  return table ? sql.split(/\s/)[0].toUpperCase() + ' · ' + table.replaceAll('"','') : sql.slice(0,100)
}
const canCopy = !!navigator.clipboard
async function copySQL() {
  if (!selected.value?.sql) return
  try {
    await navigator.clipboard.writeText(selected.value.sql)
    copied.value = true
  } catch { copied.value = false }
}
</script>

<template>
      <MonitoringMetric class="database-card" :alternate-active="showHistory" :title="t('monitor.database')"
        icon="svg:M12 3C7 3 4 4.5 4 7v10c0 2.5 3 4 8 4s8-1.5 8-4V7c0-2.5-3-4-8-4m0 2c4 0 6 1.2 6 2s-2 2-6 2-6-1.2-6-2 2-2 6-2m-6 5c1.5.7 3.5 1 6 1s4.5-.3 6-1v2c0 .8-2 2-6 2s-6-1.2-6-2zm0 5c1.5.7 3.5 1 6 1s4.5-.3 6-1v2c0 .8-2 2-6 2s-6-1.2-6-2z"
        :value="pool.open" :label="t('monitor.open')"
        :ratio="pool.maxOpen > 0 ? pool.open / pool.maxOpen : undefined"
        :gauge-label="t('monitor.open') + ' / ' + t('monitor.limit')">
        <template #badge><VChip variant="tonal" size="small">{{ pool.name }}</VChip></template>
        <dt>{{ t('monitor.in_use') }}</dt><dd>{{ pool.inUse }}</dd>
        <dt>{{ t('monitor.idle') }}</dt><dd>{{ pool.idle }}</dd>
        <dt>{{ t('monitor.limit') }}</dt><dd>{{ pool.maxOpen || t('monitor.unlimited') }}</dd>
        <template v-if="pool.slowQueries">
    <dt :title="t('monitor.since_start')">{{ t('monitor.slow_queries') }} &gt; {{ duration(pool.slowQueries.thresholdMs) }}</dt>
    <dd>{{ pool.slowQueries.count.toLocaleString() }}</dd>
  </template>
  <template #alternate>
    <div class="history-title"><b>{{ t('monitor.slow_queries') }}</b><small>{{ t('monitor.latest_queries') }}</small></div>
    <VProgressLinear v-if="loading" indeterminate color="primary" />
    <p v-if="failed">{{ t('monitor.sql_unavailable') }} <VBtn size="small" variant="text" @click="retry++">{{ t('monitor.sql_retry') }}</VBtn></p>
    <p v-else-if="!loading && !rows.length">{{ t('monitor.no_slow_queries') }}</p>
    <button v-for="(q,i) in rows" :key="q.at+i" class="query" type="button" @click="selected=q; copied=false">
      <span>{{ title(q) }}</span><b>{{ duration(q.durationMs) }}</b>
      <small>{{ date(q.at,'datetime') }}<template v-if="q.failed"> · {{ t('monitor.query_failed') }}</template></small>
    </button>
  </template>
  <template v-if="pool.slowQueries && inspectSql" #footer>
    <div class="dots" role="group" :aria-label="t('monitor.database')+' · '+pool.name">
      <VBtn v-for="(page,i) in ['statistics','slow_queries']" :key="page" icon variant="text" size="32"
        :aria-label="t('monitor.'+page)" :title="t('monitor.'+page)" :aria-pressed="history===!!i" @click="history=!!i">
        <span class="dot" aria-hidden="true" />
      </VBtn>
    </div>
  </template>
 </MonitoringMetric>
 <VDialog :model-value="!!selected && showHistory" @update:model-value="selected=undefined" max-width="800" scrollable :aria-label="t('monitor.slow_queries')">
   <VCard v-if="selected" :title="pool.name+' · '+duration(selected.durationMs)" :subtitle="date(selected.at,'datetime')">
     <VCardText>
       <p v-if="selected.failed">{{ t('monitor.query_failed') }}</p>
       <template v-if="selected.sql"><pre>{{ selected.sql }}</pre><small>{{ t('monitor.sql_hint') }}</small></template>
       <p v-else>{{ t('monitor.sql_hidden') }}</p>
     </VCardText>
     <VCardActions class="justify-end">
       <VBtn @click="selected=undefined">{{ t('monitor.sql_close') }}</VBtn>
       <VBtn v-if="selected.sql && canCopy" variant="flat" color="primary" @click="copySQL">{{ t(copied?'monitor.sql_copied':'monitor.copy_sql') }}</VBtn>
     </VCardActions>
   </VCard>
 </VDialog>
</template>
<style scoped>
.database-card { display:flex; flex-direction:column; }
.dots,.history-title { display:flex; align-items:center; }
.dots { justify-content:center; margin-top:auto; padding-top:.35rem; }
.dot { width:8px; height:8px; border-radius:50%; background:rgba(var(--v-theme-on-surface),.35); }
[aria-pressed=true] .dot { background:rgb(var(--v-theme-primary)); }
.history-title { justify-content:space-between; padding-block:.8rem; }
.query { display:grid; grid-template-columns:minmax(0,1fr) auto; gap:.15rem .5rem; width:100%; text-align:start; padding:.5rem; border-bottom:1px solid rgba(var(--v-theme-on-surface),.12); font-size:.85rem; }
.query:hover,.query:focus-visible { background:rgba(var(--v-theme-primary),.09); }
.query span { overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
.query small { grid-column:1/-1; }
small { opacity:.75; }
pre { white-space:pre-wrap; overflow-wrap:anywhere; user-select:text; padding:1rem; margin-bottom:.65rem; background:rgba(var(--v-theme-on-surface),.06); border-radius:.5rem; }
</style>
