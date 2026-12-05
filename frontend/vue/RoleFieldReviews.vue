<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { VAlert, VBtn, VCheckboxBtn, VChip, VTooltip, VSelect, VTable } from 'vuetify/components'
import { GomniumConfirmDialog, useGomniumNotifications, useNavigationRequest, useUnsavedChanges, useTranslate, type Client } from '@gomnium/vue'

type Operation = 'view' | 'create' | 'update'
type Settings = Record<Operation, string>
type WriteOp = 'create' | 'update'
type Required = Partial<Record<WriteOp, boolean>>
type Field = Record<Operation, boolean> & { id: string; label: string; revision: string; modelRequired?: boolean; configurableRequired?: boolean; relationKind?: string; relationTarget?: string }
type Rules = { defaults: Settings; fields: Record<string, Settings & { revision: string; required?: Required }> }
type Saved = { inactive?: boolean; role: string; grid: string; revision: number; rules: Rules }
type Catalog = { schemas: Record<string, Field[]>; reviews: Saved[] }
const props = defineProps<{ client: Client; role: string; allowedGrids:string[]; roles: { ID: string; Name: string; ParentID?: string|null }[] }>()
const emit = defineEmits<{ saved: [] }>()
const t = useTranslate()
const toast = useGomniumNotifications()
const base = '/api/administration/roles'
const ops: Operation[] = ['view', 'create', 'update']
const labels = { view: 'View', create: 'Set on create', update: 'Change on edit' }
const relationLabel = (kind: string) => ({ belongsTo: 'Belongs to', hasOne: 'Has one', hasMany: 'Has many', manyToMany: 'Many to many' })[kind] ?? kind
const choices = [{title:'Inherit',value:'inherit'},{title:'Use grid default',value:'default'},{title:'Allow',value:'allow'},{title:'Deny',value:'deny'}]
const settings = (v: string): Settings => ({ view: v, create: v, update: v })
const catalog = ref<Catalog>({ schemas: {}, reviews: [] })
const grid = ref('')
const saved = computed(() => catalog.value.reviews.find(r => r.role === props.role && r.grid === grid.value))
const fields = computed(() => catalog.value.schemas[grid.value] ?? [])
const draft = ref<Rules>({ defaults: settings('deny'), fields: {} })
const busy = ref(false)
const loaded = ref(false)
const pending = computed(() => fields.value.filter(f => !draft.value.fields[f.id]).length)


const baseline = computed(() => {
  const prior = saved.value?.revision ? saved.value.rules : undefined
  const next: Rules = { defaults: { ...(prior?.defaults ?? settings('deny')) }, fields: {} }
  for (const f of fields.value) {
    const rule = prior?.fields?.[f.id]
    if (rule?.revision === f.revision) next.fields[f.id] = { ...rule }
  }
  return next
})
const dirty = computed(() => {
  const differs = (a: Settings, b: Settings) => ops.some(op => a[op] !== b[op])
  if (differs(draft.value.defaults, baseline.value.defaults)) return true
  return fields.value.some(f => {
    const a = draft.value.fields[f.id], b = baseline.value.fields[f.id]
    return a && b ? differs(a, b) || !!a.required?.create !== !!b.required?.create || !!a.required?.update !== !!b.required?.update : Boolean(a) !== Boolean(b)
  })
})
useUnsavedChanges(() => dirty.value, () => busy.value)
// A grant changed in another tab can remove the selected grid. Keep the
// current draft reachable until the administrator saves or discards it.
const available = computed(() => Object.keys(catalog.value.schemas)
  .filter(id => props.allowedGrids.includes(id) || (id === grid.value && (busy.value || dirty.value))).sort())
const requestLeave = useNavigationRequest()
defineExpose({ dirty, busy })
function chooseGrid(id:string) {
  if (id === grid.value || busy.value) return
  if (dirty.value) requestLeave(() => { grid.value = id })
  else grid.value = id
}
const roleByID = computed(() => new Map(props.roles.map(r => [r.ID,r])))
const gridRules = computed(() => new Map(catalog.value.reviews.filter(r=>r.grid===grid.value && r.revision).map(r=>[r.role,r.rules])))
function resolveField(roleID:string, field:Field, op:Operation, local?:Rules) {
  const seen = new Set<string>()
  let id:string|null|undefined = roleID
  let fallback: {value:string; source:string} | undefined
  while (id && !seen.has(id)) {
    seen.add(id)
    const role = roleByID.value.get(id)
    const rules = id===roleID && local ? local : gridRules.value.get(id)
    const item = rules?.fields?.[field.id]
    if (item?.revision===field.revision && rules) {
      const source = role?.Name || id
      if (item[op]==='allow' || item[op]==='deny') return {value:item[op],source}
      fallback = {value:rules.defaults[op],source:source+' grid default'}
      if (item[op]==='default') return fallback
    }
    id = role?.ParentID
  }
  return fallback
}
function requiredByParent(field: Field, op: WriteOp) {
  const seen = new Set([props.role])
  let parent = roleByID.value.get(props.role)?.ParentID
  while (parent && !seen.has(parent)) {
    seen.add(parent)
    const row = gridRules.value.get(parent)?.fields[field.id]
    if (row?.revision === field.revision && row.required?.[op]) return roleByID.value.get(parent)?.Name || parent
    parent = roleByID.value.get(parent)?.ParentID
  }
  return ''
}
function setRequired(field: Field, op: WriteOp, value: boolean) {
  const row = draft.value.fields[field.id]
  if (row) row.required = { ...row.required, [op]: value }
}
function decisionLabel(field:Field,op:Operation) {
  const result = resolveField(props.role,field,op,draft.value)
  if (!result) return 'Awaiting review'
  const format = (r:typeof result) => (r.value==='allow'?'Allowed':'Denied') + ' · ' + r.source
  const parent = roleByID.value.get(props.role)?.ParentID
  const choice = draft.value.fields[field.id]?.[op]
  const inherited = parent && choice && choice!=='inherit' ? resolveField(parent,field,op) : undefined
  return inherited ? format(result) + ' (overrides ' + format(inherited) + ')' : format(result)
}
const confirmBulk = ref(false)
// Reuse the revision-checked save endpoint. Each role keeps its defaults and any current field decisions.
const transfers = computed(() => catalog.value.reviews.flatMap(row => {
  if (row.inactive || row.role === props.role || row.grid !== grid.value) return []
  const defaults = row.revision ? row.rules.defaults : settings('deny')
  const rules: Rules = { defaults, fields: {} }
  let added = 0
  for (const field of fields.value) {
    const existing = row.rules?.fields?.[field.id]
    if (existing?.revision === field.revision) {
      rules.fields[field.id] = existing
      continue
    }
    const source = draft.value.fields[field.id]
    if (!source || baseline.value.fields[field.id]) continue
    const copy = { ...source }
    for (const op of ops) {
      copy[op] = resolveField(props.role,field,op,draft.value)?.value ?? 'deny'
    }
    rules.fields[field.id] = copy
    added++
  }
  return added ? [{ row, rules }] : []
}))
const conflict = ref(false)
function reset() {
  const { defaults, fields } = baseline.value
  draft.value = { defaults: { ...defaults }, fields: Object.fromEntries(
    Object.entries(fields).map(([id, rule]) => [id, { ...rule }])
  ) }
  conflict.value = false
}
watch(available, ids => {
 if (!ids.includes(grid.value)) grid.value=ids[0] ?? ''
})
function selectReviews(enabled:boolean) {
 for (const f of fields.value) {
   if (!baseline.value.fields[f.id] && !!draft.value.fields[f.id] !== enabled) approve(f,enabled)
 }
}
function applyDefaults(op:Operation) {
  for (const field of fields.value) {
    if (!field[op]) continue
    const rule = draft.value.fields[field.id] ?? { revision:field.revision, ...settings('inherit') }
    rule[op] = 'default'
    draft.value.fields[field.id] = rule
  }
}
function approve(f: Field, enabled: boolean) {
  if (enabled) draft.value.fields[f.id] = { revision: f.revision, ...settings('inherit') }
  else delete draft.value.fields[f.id]
}
watch([saved, fields, () => props.role], reset)
async function load() {
  const data = await props.client.request<Catalog>(base + '/field-reviews')
  catalog.value = data
  if (!available.value.includes(grid.value)) grid.value = available.value[0] ?? ''
  loaded.value = true
}
async function fetchCatalog() {
  try { await load() } catch { toast?.error('Could not load field reviews.') }
}
onMounted(fetchCatalog)
async function save() {
  if (busy.value || !dirty.value || conflict.value) return
  busy.value = true
  try {
    const row = saved.value
    const role = props.role, gridID = grid.value
    await props.client.request(base + '/' + props.role + '/field-review', { method: 'PUT',
      body: { grid: grid.value, revision: saved.value?.revision ?? 0, rules: draft.value } })
    const updated = { role, grid:gridID, revision:(row?.revision ?? 0)+1, rules:draft.value }
    catalog.value.reviews = row ? catalog.value.reviews.map(r => r === row ? updated : r) : [...catalog.value.reviews,updated]
    emit('saved')
    toast?.success('Field review saved.')
    return true
  } catch (error) {
    conflict.value = error instanceof Error && 'status' in error && error.status === 409
    toast?.error(conflict.value ? 'Someone else saved this review. Load their changes before editing again.' : 'Could not save this review. Your changes are still here.')
  }
  finally { busy.value = false }
}
async function applyToOpenRoles() {
  if (busy.value || conflict.value) return
  const targets = transfers.value
  confirmBulk.value = false
  if (dirty.value && !(await save())) return
  busy.value = true
  let completed = 0
  try {
    for (const {row, rules} of targets) {
      await props.client.request(base + '/' + row.role + '/field-review', {
        method:'PUT', body:{grid:row.grid, revision:row.revision, rules}
      })
      completed++
    }
    toast?.success('Applied review to ' + completed + ' other roles.')
  } catch {
    toast?.error('Applied to ' + completed + ' of ' + targets.length + ' roles. Check the remaining reviews and retry.')
  } finally {
    if (completed) emit('saved')
    await fetchCatalog()
    busy.value = false
  }
}
</script>
<template>
  <section class="my-5">

    <VBtn v-if="!loaded" variant="text" @click="fetchCatalog">Reload field reviews</VBtn>
    <p v-else-if="!available.length">Grant access to a grid in Backend routes to configure its fields.</p>
    <template v-else>
      <VSelect :model-value="grid" @update:model-value="chooseGrid" :items="available" label="Grid" density="compact" :disabled="busy" />
      <slot name="access" :grid="grid" />
      <div class="d-flex align-center justify-space-between flex-wrap ga-2 my-3">
        <h2>Field review</h2>

      </div>
      <p class="mb-3">Allow and Deny are for review and preview only. To change access, edit the API grants above. Required checkboxes affect validation on supported writes.</p>
      <VAlert v-if="pending" type="warning" variant="tonal" class="mb-3">{{ pending }} fields need review in this grid.</VAlert>
      <p v-else class="mb-3">{{ dirty ? 'Review complete. Save your changes.' : 'All fields reviewed for this role and grid.' }}</p>
      <VTable density="compact">
        <thead><tr><th>Field</th><th v-for="op in ops" :key="op">{{ labels[op] }}<div><VBtn size="x-small" variant="text" :disabled="busy || conflict" @click="applyDefaults(op)">Use grid default</VBtn></div></th><th>Reviewed
          <div v-if="fields.some(f=>!baseline.fields[f.id])"><VBtn size="x-small" variant="text" :disabled="busy || conflict" @click="selectReviews(true)">All</VBtn><VBtn size="x-small" variant="text" :disabled="busy || conflict" @click="selectReviews(false)">None</VBtn></div></th></tr></thead>
        <tbody>
          <tr><th>Default for all fields</th><td v-for="op in ops" :key="op"><VSelect :disabled="busy || conflict" v-model="draft.defaults[op]" :aria-label="'Default '+labels[op]" :items="['allow','deny']" density="compact" hide-details /></td><td /></tr>
          <tr v-for="f in fields" :key="f.id"><th>{{ f.label || f.id }}
            <VTooltip v-if="f.relationKind" location="top">
              <template #activator="{ props: tip }"><VChip v-bind="tip" tabindex="0" size="x-small" variant="outlined" class="ms-2">{{ relationLabel(f.relationKind) }}</VChip></template>
              Relation to {{ f.relationTarget }}. Create and edit control the assignment on this record.
            </VTooltip></th>
            <td v-for="op in ops" :key="op">
              <VSelect v-if="f[op] && draft.fields[f.id]" :disabled="busy || conflict" v-model="draft.fields[f.id]![op]" :items="choices" :aria-label="f.id+' '+labels[op]" hide-details density="compact" />
              <span v-else :title="!f[op] ? 'The grid does not expose this field for this operation.' : undefined">{{ f[op] ? 'Pending' : '—' }}</span>
              <small v-if="f[op]" class="text-medium-emphasis">{{ decisionLabel(f,op) }}</small>
              <VCheckboxBtn v-if="op !== 'view' && f[op] && (f.modelRequired || f.configurableRequired)"
                :model-value="!!(f.modelRequired || requiredByParent(f,op) || draft.fields[f.id]?.required?.[op])"
                :label="f.modelRequired ? 'Required by model' : requiredByParent(f,op) ? 'Required by ' + requiredByParent(f,op) : 'Required'"
                :aria-label="f.id + ' required on ' + op"
                :disabled="busy || conflict || !!f.modelRequired || !!requiredByParent(f,op) || !draft.fields[f.id]"
                density="compact" @update:model-value="setRequired(f,op,!!$event)" />
            </td>
            <td><span v-if="baseline.fields[f.id]">Reviewed</span><VCheckboxBtn v-else :disabled="busy || conflict" :aria-label="'Reviewed '+f.id" :model-value="!!draft.fields[f.id]" @update:model-value="approve(f,!!$event)" /></td>
          </tr>
        </tbody>
      </VTable>
      <div class="d-flex flex-wrap ga-2 my-3">
        <VBtn v-if="transfers.length" variant="outlined" :disabled="busy || conflict" @click="confirmBulk=true">Apply to other pending roles</VBtn>
        <VBtn v-if="conflict" variant="text" @click="fetchCatalog">Discard edits and load latest review</VBtn>
        <VBtn v-else-if="dirty" variant="text" :disabled="busy" @click="reset">Discard changes</VBtn>
        <VBtn class="ms-auto" :loading="busy" :disabled="!dirty || conflict || busy" color="primary" @click="save">{{ t('ui.save', 'Save') }}</VBtn>
      </div>
      <GomniumConfirmDialog v-if="confirmBulk" :model-value="true" title="Apply field review" confirm-label="Apply" @cancel="confirmBulk=false" @confirm="applyToOpenRoles">
        Save these decisions for {{ grid }} and copy them to pending fields in {{ transfers.length }} other roles? Previously reviewed fields keep their settings.
      </GomniumConfirmDialog>
    </template>
  </section>
</template>
