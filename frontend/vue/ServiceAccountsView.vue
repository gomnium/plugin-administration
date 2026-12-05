<script setup lang="ts">
import { usePageTitle } from '@gomnium/vue'
import { computed, onMounted, onScopeDispose, ref } from 'vue'
import { VAlert, VBtn, VCheckbox, VProgressLinear, VSelect, VTable, VTextField } from 'vuetify/components'
import { GomniumConfirmDialog, GomniumDialog, GomniumGrid, gridSource, useGomniumDateFormat, useGomniumNotifications, useTranslate } from '@gomnium/vue'
import type { ActionContext, Client } from '@gomnium/vue'
import { serviceAccountsBase, serviceAccountsSource } from './serviceAccounts.js'
import type { Usage } from './serviceAccounts.js'

const showPageTitle = usePageTitle()
const props = defineProps<{client:Client}>()
const api = serviceAccountsSource(props.client)
const source = gridSource(props.client, {id:'service_accounts',base:serviceAccountsBase+'/grid',routes:{
  'service_accounts.delete': { method: 'DELETE', path: row => serviceAccountsBase + '/grid/delete/id/' + encodeURIComponent(row.key!) },
}})
const t = useTranslate(), toast = useGomniumNotifications(), formatDate = useGomniumDateFormat()
const grid = ref<InstanceType<typeof GomniumGrid>>()
type Panel = 'create' | 'details' | 'edit' | 'rotate' | 'issued'
const panel = ref<Panel>(), manage = ref(false), busy = ref(false), load = ref(false), confirm = ref(false)
const report = ref<Usage>(), roles = ref<{id:string;name:string}[]>([]), name = ref(''), role = ref('')
const neverExpires = ref(false)
const limit = ref(60), days = ref(90), token = ref(''), error = ref('')
const dirty = computed(() => panel.value === 'create' ? !!name.value || !!role.value || limit.value !== 60 || (neverExpires.value || days.value !== 90)
  : panel.value === 'edit' ? limit.value !== report.value?.account.perMinute : panel.value === 'rotate' && (neverExpires.value || days.value !== 90))
const valid = computed(() => {
  const validLimit = Number.isInteger(limit.value) && limit.value >= 1 && limit.value <= 10000
  const validDays = Number.isInteger(days.value) && days.value >= 1 && days.value <= 365
  if (panel.value === 'edit') return validLimit && dirty.value
  return (neverExpires.value || validDays) && (panel.value === 'rotate' || (validLimit && !!role.value && !!name.value.trim()))
})
const lifetime = new AbortController()
let request: AbortController | undefined
const handlers = {
  create: () => { void open('create') },
  details: ({row}:ActionContext) => {if (row?.key) void open('details',row.key)},
  edit: ({row}:ActionContext) => {if (row?.key) void open('edit',row.key)},
}
function fail() {error.value=t('keys.failed');toast?.error(error.value)}
onMounted(async () => {
  try {manage.value=(await api.capabilities(lifetime.signal)).manage}
  catch {if (!lifetime.signal.aborted) fail()}
})
onScopeDispose(() => {lifetime.abort();request?.abort();token.value=''})
function close() {
  request?.abort()
  panel.value=undefined;report.value=undefined;confirm.value=false;token.value='';error.value='';load.value=false
}
async function open(mode:'create'|'details'|'edit',id?:string) {
  close();panel.value=mode;neverExpires.value=false
  const current=request=new AbortController()
  load.value=true;name.value='';role.value='';days.value=90;limit.value=60
  try {
    if (mode==='create') {
      const result=await api.roles(current.signal)
      if (!current.signal.aborted) roles.value=result
    } else if (id) {
      const result=await api.report(id,current.signal)
      if (!current.signal.aborted) {report.value=result;limit.value=result.account.perMinute}
    }
  } catch {if (!current.signal.aborted) fail()}
  finally {if (!current.signal.aborted) load.value=false}
}
async function save() {
  if (!valid.value || busy.value) return
  const id=report.value?.account.id
  busy.value=true;error.value=''
  try {
    if (panel.value==='edit' && id) {
      await api.limit(id,limit.value);close();toast?.success(t('ui.saved'))
    } else {
      const result = panel.value==='create'
        ? await api.create({name:name.value.trim(),roleId:role.value,perMinute:limit.value,neverExpires:neverExpires.value,lifetimeDays:neverExpires.value ? 0 : days.value})
        : await api.rotate(id!,neverExpires.value ? 0 : days.value,neverExpires.value)
      if (lifetime.signal.aborted) return
      token.value=result.token;panel.value='issued';toast?.success(t('keys.issued'))
    }
    await grid.value?.refresh()
  } catch {if (!lifetime.signal.aborted) fail()}
  finally {busy.value=false}
}
async function revoke() {
  if (!report.value || busy.value) return
  busy.value=true;error.value=''
  try {await api.revoke(report.value.account.id);close();toast?.success(t('keys.done_revoke'));await grid.value?.refresh()}
  catch {confirm.value=false;fail()} finally {busy.value=false}
}
async function copy() {
  try {await navigator.clipboard.writeText(token.value);toast?.success(t('keys.copied'))}
  catch {error.value=t('keys.copy_manually')}
}
</script>
<template>
  <GomniumGrid ref="grid" :source="source" :handlers="handlers">
    <template v-if="showPageTitle" #heading><h1>{{ t('keys.title') }}</h1></template>
    <template #cell-expires="{value}">{{ value ? formatDate(String(value),'datetime') : t('keys.never_expires') }}</template>
    <template #cell-status="{value}">{{ t('keys.'+value) }}</template>
  </GomniumGrid>
  <GomniumDialog v-if="panel" :model-value="true" :title="t('keys.'+panel)" :width="panel==='details'?820:520"
    :dirty="dirty" :busy="busy" :close-icon="panel==='details'" @close="close">
    <VAlert v-if="error" type="error" density="compact" class="mb-3">{{ error }}</VAlert>
    <VProgressLinear v-if="load" indeterminate :aria-label="t('ui.loading')" />
    <template v-else-if="panel==='issued'">
      <p class="mb-4">{{ t('keys.copy_once') }}</p>
      <VTextField :model-value="token" :label="t('keys.key')" readonly autocomplete="off" hide-details />
    </template>
    <template v-else-if="panel==='details' && report">
      <h3>{{ report.account.name }}</h3>
      <p class="mb-4">{{ t('keys.role') }} · {{ report.account.role }} · {{ t('keys.'+report.account.status) }}</p>
      <strong>{{ t('keys.minute_usage', undefined, {Used:report.account.used,Limit:report.account.perMinute}) }}</strong>
      <VProgressLinear class="mt-2 mb-4" :model-value="Math.min(100,100*report.account.used/report.account.perMinute)" color="primary" />
      <h3>{{ t('keys.usage_period') }}</h3>
      <p v-if="!report.endpoints.length" class="py-2">{{ t('keys.no_usage') }}</p>
      <VTable v-else density="compact">
        <thead><tr><th>{{ t('keys.endpoint') }}</th><th>{{ t('keys.requests') }}</th><th>{{ t('keys.limited') }}</th><th>{{ t('keys.last_used') }}</th></tr></thead>
        <tbody><tr v-for="e in report.endpoints" :key="e.method+' '+e.pattern">
          <td><code>{{ e.method }} {{ e.pattern }}</code><small v-if="e.name" class="d-block">{{ e.name }}</small></td>
          <td>{{ e.requests }}</td><td>{{ e.limited }}</td><td>{{ formatDate(e.lastCalledAt,'datetime') }}</td>
        </tr></tbody>
      </VTable>
    </template>
    <form v-else-if="panel==='create' || panel==='edit' || panel==='rotate'" id="gm-service-account" @submit.prevent="save">
      <template v-if="panel==='create'">
        <VTextField v-model="name" required maxlength="128" :label="t('admin.name')" />
        <VSelect v-model="role" required :items="roles" item-title="name" item-value="id" :label="t('keys.role')" />
      </template>
      <VAlert v-if="panel==='rotate'" type="warning" density="compact" class="mb-4">{{ t('keys.rotate_warning') }}</VAlert>
      <VTextField v-if="panel!=='rotate'" v-model.number="limit" type="number" step="1" min="1" max="10000" required :label="t('keys.limit')" />
      <VCheckbox v-if="panel!=='edit'" v-model="neverExpires" :label="t('keys.never_expires')" hide-details />
      <VTextField v-if="panel!=='edit'" v-model.number="days" :disabled="neverExpires" type="number" step="1" min="1" max="365" :required="!neverExpires" :label="t('keys.days')" />
    </form>
    <template #actions="{close:requestClose}">
      <template v-if="panel==='details' && report && manage">
        <VBtn variant="text" color="error" :disabled="report.account.status==='revoked'" @click="confirm=true">{{ t('keys.revoke') }}</VBtn>
        <VBtn variant="outlined" @click="days=90;panel='rotate'">{{ t('keys.rotate') }}</VBtn>
      </template>
      <template v-else-if="panel==='issued'">
        <VBtn variant="outlined" @click="copy">{{ t('keys.copy') }}</VBtn><VBtn color="primary" variant="flat" @click="close">{{ t('ui.close') }}</VBtn>
      </template>
      <template v-else-if="panel!=='details'">
        <VBtn variant="text" :disabled="busy" @click="requestClose">{{ t('ui.cancel') }}</VBtn>
        <VBtn color="primary" variant="flat" type="submit" form="gm-service-account" :loading="busy" :disabled="load || !valid">{{ t(panel==='rotate'?'keys.rotate':'ui.save') }}</VBtn>
      </template>
    </template>
  </GomniumDialog>
  <GomniumConfirmDialog v-if="confirm" :model-value="true" :title="t('keys.revoke')" :confirm-label="t('keys.revoke')" destructive :busy="busy" @confirm="revoke" @cancel="confirm=false">
    {{ t('keys.revoke_warning',undefined,{Name:report?.account.name || ''}) }}
  </GomniumConfirmDialog>
</template>
