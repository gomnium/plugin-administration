<script setup lang="ts">
import { usePageTitle } from '@gomnium/vue'
import { computed, onMounted, onScopeDispose, ref } from 'vue'
import { VAlert, VBtn, VIcon, VMenu, VList, VListItem, VCheckbox, VChip, VProgressLinear, VTable, VTextField } from 'vuetify/components'
import { GomniumWidgetLayout, GomniumConfirmDialog, GomniumDialog, GomniumGrid, gridSource, useGomniumNotifications, useGomniumDateFormat, useTranslate } from '@gomnium/vue'
import type { ActionContext, Client, Session } from '@gomnium/vue'
import { accountsBase, accountsSource } from './accounts.js'
import type { AccountDetail, AccountSummary, InactivityPolicy } from './accounts.js'

const showPageTitle = usePageTitle()
const props = defineProps<{ client: Client; session: Session }>()
const t = useTranslate(), toast = useGomniumNotifications(), formatDate = useGomniumDateFormat()
const editingWidgets = ref(false)
const widgets = computed(() => (['all','enabled','disabled'] as const).map(id => ({ id, label: t('admin.' + id) })))
const api = accountsSource(props.client)
const source = gridSource(props.client, { id: 'accounts', base: accountsBase + '/grid', routes: {} })
const grid = ref<InstanceType<typeof GomniumGrid>>()
const summary = ref<AccountSummary>(), detail = ref<AccountDetail>(), policy = ref<InactivityPolicy>()
type Panel = 'create' | 'details' | 'profile' | 'password' | 'inactivity'
type Action = 'disable' | 'enable' | 'revoke'
const panel = ref<Panel>(), confirm = ref<Action>(), name = ref(''), email = ref('')
const password = ref(''), repeat = ref(''), days = ref('0'), working = ref(false), error = ref('')
const effectivePolicy = ref<InactivityPolicy>(), inherit = ref(true)
let request: AbortController | undefined
let summaryRequest: AbortController | undefined
onScopeDispose(() => { request?.abort(); summaryRequest?.abort() })
const permitted = (key: string) => props.session.permissions.includes('accounts:' + key)
const dirty = computed(() => {
  if (panel.value === 'create') return !!(name.value || password.value || repeat.value)
  if (panel.value === 'profile' && detail.value) return name.value !== detail.value.profile.name || email.value !== detail.value.profile.email
  if (panel.value === 'password') return !!(password.value || repeat.value)
  return panel.value === 'inactivity' && !!policy.value && (inherit.value === policy.value.overridden || (!inherit.value && Number(days.value) !== policy.value.days))
})
async function loadSummary() {
  summaryRequest?.abort()
  const current = summaryRequest = new AbortController()
  try { const data = await api.summary(current.signal); if (!current.signal.aborted) summary.value = data
    if (permitted('inactivity')) {const result=await api.policy(current.signal); if (!current.signal.aborted) effectivePolicy.value=result}
  }
  catch { if (!current.signal.aborted) toast?.error(t('admin.list_failed')) }
}
onMounted(loadSummary)
function close() {
  request?.abort()
  panel.value = undefined; confirm.value = undefined; detail.value = undefined
  password.value = ''; repeat.value = ''; error.value = ''
}
async function open(mode: Panel, id?: string) {
  close()
  name.value = ''; email.value = ''
  panel.value = mode; policy.value = undefined
  const current = request = new AbortController()
  try {
    if (mode === 'inactivity') {
      const result = await api.policy(current.signal)
      if (!current.signal.aborted) { policy.value = result; inherit.value = !result.overridden; days.value = String(result.days) }
    } else if (id) {
      const result = await api.detail(id, current.signal)
      if (!current.signal.aborted) { detail.value = result; name.value = result.profile.name; email.value = result.profile.email }
    }
  } catch {
    if (!current.signal.aborted) { error.value = t('admin.list_failed'); toast?.error(error.value) }
  }
}
const handlers = {
  create: () => { void open('create') },
  details: ({row}: ActionContext) => { if (row?.key) void open('details', row.key) },
  edit: ({row}: ActionContext) => { if (row?.key) void open('profile', row.key) },
}
const title = computed(() => panel.value === 'details' ? detail.value?.account.name || t('admin.account') : t('admin.' + panel.value))
async function save(action?: Action) {
  if (working.value) return
  const id = detail.value?.account.id
  working.value = true; error.value = ''
  let done = 'ui.saved'
  try {
    if (panel.value === 'inactivity') await api.setPolicy(inherit.value ? null : Number(days.value))
    else if (panel.value === 'create') {
      if (password.value !== repeat.value) { error.value = t('admin.password_mismatch'); return }
      await api.create(name.value.trim(), password.value)
    } else if (!id) return
    else if (action) {
      if (action === 'revoke') await api.revoke(id)
      else await api.status(id, action === 'disable')
      done = 'admin.done_' + action
    } else if (panel.value === 'profile') await api.profile(id, { name: name.value, email: email.value })
    else if (panel.value === 'password') {
      if (password.value !== repeat.value) { error.value = t('admin.password_mismatch'); return }
      await api.password(id, password.value); done = 'admin.password_done'
    }
    confirm.value = undefined
    if (action && id) await open('details', id)
    else close()
    toast?.success(t(done, 'Changes saved.'))
    await grid.value?.refresh()
  } catch {
    confirm.value = undefined
    error.value = t('admin.change_failed')
    toast?.error(error.value)
  } finally { working.value = false }
}
</script>
<template>
  <section class="account-admin">
    <GomniumGrid ref="grid" show-refresh :source="source" :handlers="handlers" :pause-refresh="!!panel" @refreshed="loadSummary">
      <template v-if="showPageTitle" #heading>
        <h1>{{ t('admin.users') }}</h1>
      </template>
      <template #heading-actions>
        <VMenu location="bottom end"><template #activator="{props}">
          <VBtn v-bind="props" icon variant="text" :size="48" :aria-label="t('admin.page_settings')" :title="t('admin.page_settings')">
            <VIcon :size="30" icon="svg:M12,16A2,2 0 0,1 14,18A2,2 0 0,1 12,20A2,2 0 0,1 10,18A2,2 0 0,1 12,16M12,10A2,2 0 0,1 14,12A2,2 0 0,1 12,14A2,2 0 0,1 10,12A2,2 0 0,1 12,10M12,4A2,2 0 0,1 14,6A2,2 0 0,1 12,8A2,2 0 0,1 10,6A2,2 0 0,1 12,4Z" />
          </VBtn>
        </template><VList density="compact"><VListItem :title="t('ui.widgets','Widgets')" @click="editingWidgets = true" />
          <VListItem v-if="permitted('inactivity')" :title="t('admin.inactivity')" @click="open('inactivity')" /></VList></VMenu>
      </template>
      <template #summary>
        <div v-if="summary" class="totals">
          <GomniumWidgetLayout v-model:editing="editingWidgets" :widgets="widgets" :user-id="session.user.id" view-id="administration.accounts">
            <template #default="{ widget }"><div class="total-card"><span>{{ widget.label }}</span><strong>{{ summary.totals[widget.id] }}</strong></div></template>
          </GomniumWidgetLayout>
        </div>
        <p v-if="effectivePolicy" class="mt-2 text-body-2">{{ t('admin.inactivity') }} ({{ effectivePolicy.days ? effectivePolicy.days + 'd' : t('admin.off') }})</p>
        <VAlert v-if="summary?.unindexedSessions" type="info" density="compact">{{ t('admin.legacy_sessions') }}</VAlert>
      </template>
      <template #cell-status="{value}"><VChip size="small" :color="value === 'enabled' ? 'success' : undefined">{{ t('admin.' + value) }}</VChip></template>
    </GomniumGrid>
    <GomniumDialog v-if="panel" :model-value="true" :title="title" :width="panel === 'details' ? 800 : 540"
      :busy="working" :dirty="dirty" :close-icon="panel === 'details'" @close="close">
      <VAlert v-if="error" type="error" density="compact" class="mb-3">{{ error }}</VAlert>
      <VProgressLinear v-if="panel !== 'create' && !error && !detail && !policy" indeterminate :aria-label="t('ui.loading')" />
      <template v-if="panel === 'details' && detail">
        <dl class="facts">
          <dt>{{ t('admin.status') }}</dt><dd>{{ t('admin.' + detail.account.status) }}</dd>
          <dt>{{ t('admin.email') }}</dt><dd>{{ detail.profile.email || detail.providers.find(p => p.email)?.email || '—' }}</dd>
          <dt>{{ t('admin.providers') }}</dt><dd>{{ detail.providers.map(p => p.provider).join(', ') || '—' }}</dd>
          <dt>{{ t('admin.created') }}</dt><dd>{{ formatDate(detail.account.createdAt, 'datetime') }}</dd>
          <dt>{{ t('admin.authenticated') }}</dt><dd>{{ detail.account.lastAuthenticatedAt ? formatDate(detail.account.lastAuthenticatedAt, 'datetime') : t('admin.no_record') }}</dd>
        </dl>
        <p v-if="!detail.editableProfile" class="mt-3">{{ t('admin.directory_profile') }}</p>
        <h3 class="mt-5 mb-2">{{ t('admin.sessions') }} ({{ detail.account.activeSessions }})</h3>
        <p v-if="!detail.sessions.length">{{ t('admin.no_sessions') }}</p>
        <VTable v-else density="compact"><thead><tr><th v-for="key in ['browser','signed_in','last_seen','expires']" :key="key">{{ t('admin.' + key) }}</th></tr></thead>
          <tbody><tr v-for="(row,i) in detail.sessions" :key="i"><td>{{ row.browser || t('admin.browser') }}</td>
            <td>{{ formatDate(row.signedInAt, 'datetime') }}</td><td>{{ formatDate(row.lastSeenAt, 'datetime') }}</td><td>{{ formatDate(row.expiresAt, 'datetime') }}</td></tr></tbody></VTable>
        <small v-if="detail.account.activeSessions > detail.sessions.length">{{ t('admin.recent_sessions') }}</small>
      </template>
      <form v-else-if="panel === 'create' || (panel === 'inactivity' && policy) || detail" id="gm-account-form" @submit.prevent="save()">
        <template v-if="panel === 'profile' && detail?.editableProfile">
          <VTextField v-model="name" :label="t('admin.name')" maxlength="256" autocomplete="off" />
          <VTextField v-model="email" type="email" :label="t('admin.email')" maxlength="254" autocomplete="off" />
        </template>
        <VTextField v-if="panel === 'create'" v-model="name" :label="t('admin.login')" required maxlength="512" autocomplete="off" />
        <template v-if="panel === 'password' || panel === 'create'">
          <p v-if="panel === 'password'" class="mb-4">{{ t('admin.password_help') }}</p>
          <VTextField v-model="password" type="password" autocomplete="new-password" :label="t('admin.new_password')" required minlength="15" />
          <VTextField v-model="repeat" type="password" autocomplete="new-password" :label="t('admin.repeat_password')" required />
        </template>
        <template v-if="panel === 'inactivity' && policy">
          <p class="mb-4">{{ t('admin.inactivity_help') }}</p>
          <VCheckbox v-model="inherit" :label="t('admin.config_default') + ' (' + policy.defaultDays + ')'" hide-details />
          <VTextField v-if="!inherit" v-model="days"  type="number" min="0" max="3650" step="1" required :disabled="!policy.scheduled" :label="t('admin.inactivity_days')" />
          <p v-if="!policy.scheduled">{{ t('admin.scheduler_required') }}</p>
        </template>
      </form>
      <template #actions="{close: requestClose}">
        <template v-if="panel === 'details' && detail">
          <VBtn v-if="detail.localPassword && permitted('reset-password')" variant="text" @click="panel = 'password'">{{ t('admin.password') }}</VBtn>
          <VBtn v-if="permitted('revoke-sessions')" variant="text" @click="confirm = 'revoke'">{{ t('admin.revoke') }}</VBtn>
          <VBtn v-if="permitted('status') && detail.account.id !== session.user.id" variant="tonal" @click="confirm = detail.account.status === 'enabled' ? 'disable' : 'enable'">{{ t('admin.' + (detail.account.status === 'enabled' ? 'disable' : 'enable')) }}</VBtn>
        </template>
        <template v-if="panel !== 'details'">
          <VBtn variant="text" :disabled="working" @click="requestClose">{{ t('ui.cancel') }}</VBtn>
          <VBtn type="submit" form="gm-account-form" variant="flat" color="primary" :loading="working" :disabled="!dirty">{{ t('ui.save') }}</VBtn>
        </template>
      </template>
    </GomniumDialog>
    <GomniumConfirmDialog v-if="confirm && detail" :model-value="true" :title="t('admin.' + confirm)" :confirm-label="t('admin.' + confirm)"
      :destructive="confirm !== 'enable'" :busy="working" @cancel="confirm = undefined" @confirm="save(confirm)">
      {{ t('admin.confirm_' + confirm, undefined, { Name: detail.account.name }) }}
    </GomniumConfirmDialog>
  </section>
</template>
<style scoped>
.totals {display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:.75rem;margin-top:1rem}
.total-card {padding:.8rem 1rem;border:1px solid rgba(var(--v-border-color),.18);border-radius:.5rem}
.totals strong {display:block;color:rgb(var(--v-theme-primary));font-size:1.55rem;font-variant-numeric:tabular-nums}
.facts {display:grid;grid-template-columns:auto 1fr;gap:.45rem 1rem}.facts dd {overflow-wrap:anywhere}
@media(max-width:600px){.totals{gap:.35rem}.total-card{padding:.55rem}}
</style>
