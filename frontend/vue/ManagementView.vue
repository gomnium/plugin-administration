<script setup lang="ts">
import { usePageTitle } from '@gomnium/vue'
import RouteMethodsCell from './RouteMethodsCell.vue'
import RoleFieldReviews from "./RoleFieldReviews.vue"
import {computed,onMounted,ref} from 'vue'
import {VTabs,VTab,VAutocomplete,VBtn,VChip,VCheckboxBtn,VTable,VDataTable,VSelect,VTextField} from 'vuetify/components'
import {GomniumEditPage,arrayGridSource,GomniumGrid,type ActionContext,type GridRow,GomniumDialog,useGomniumNotifications,useNavigationRequest,useUnsavedChanges,useTranslate,type Client} from '@gomnium/vue'
const showPageTitle = usePageTitle()
const emit = defineEmits<{ reviewSaved: [] }>()
const props=defineProps<{client:Client}>()
type Role={ID:string;Key:string;Name:string;ParentID:string|null}
type Permission={ID:string;Key:string;Description:string}
type Page={grant:string;path:string;id:string;title:string;permission:string;grid?:string}
type Endpoint={Controller?:string;Description?:string;Wildcard?:string;Operation?:string;Key:string;Grid?:string;Field?:string;Method:string;Pattern:string;Name:string;Permissions:string[]|null}
const tab=ref<'backend'|'frontend'|'grids'|'other'>('backend')
type Mapping={export?:boolean;labelKey?:string;grid:string;field?:string;action?:string;relation?:string;operation:string;permission:string;route?:string}
type Catalog={definitions?:Record<string,string>;routes?:Endpoint[];pages?:Record<string,Page[]>;users?:Record<string,number>;pending?:Record<string,number>;mappings:Mapping[];roles:Role[];permissions:Permission[];grants:Record<string,string[]>}
const base='/api/administration'
const t=useTranslate(),toast=useGomniumNotifications()
const catalog=ref<Catalog>({mappings:[],roles:[],permissions:[],grants:{}})
const selected=ref(''),busy=ref(false),error=ref('')
const dialog=ref(false),name=ref('')
const title=computed(()=>t('admin.roles','Roles'))
const roleGrid = ref<InstanceType<typeof GomniumGrid>>()
const backendTable = ref<InstanceType<typeof GomniumGrid>>()
const frontendTable = ref<InstanceType<typeof GomniumGrid>>()
const rolesByID = computed(() => new Map(catalog.value.roles.map(role => [role.ID, role])))
const newParent = ref<string | null>(null)
const editParent = ref<string | null>(null)
const reviewVersion = ref(0)
const fieldReview = ref<InstanceType<typeof RoleFieldReviews>>()
const requestLeave = useNavigationRequest()
const parentChanged = computed(() => !!selected.value && (editParent.value ?? null) !== (rolesByID.value.get(selected.value)?.ParentID ?? null))
useUnsavedChanges(() => parentChanged.value, () => busy.value)
function changeParent() {
  if (fieldReview.value?.busy) return
  if (fieldReview.value?.dirty) requestLeave(() => { void saveParent() })
  else void saveParent()
}
const parentOptions = computed(() => catalog.value.roles.filter(candidate => {
  const seen = new Set([selected.value])
  let node: Role | undefined = candidate
  while (node) {
    if (seen.has(node.ID)) return false
    seen.add(node.ID)
    node = rolesByID.value.get(node.ParentID ?? '')
  }
  return true
}))
async function saveParent() {
  await run(async () => {
    await props.client.request(base+'/roles/'+selected.value+'/parent',{method:'PUT',body:{parentID:editParent.value ?? ''}})
    reviewVersion.value++
    emit('reviewSaved')
  })
}
function backToRoles() { requestLeave(() => { selected.value='';void run() }) }
const rolesGrid = arrayGridSource({
  id:'administration_roles',
  fields:[{id:'name',label:'Role',type:'string'},{id:'parent',label:'Parent role',type:'string'},{id:'users',label:'Assigned accounts',type:'integer'},
    {id:'pending',label:'Field review',type:'integer'}],
  actions:[{id:'create',placement:'toolbar',enabled:true,labelKey:'admin.add_role'},
    {id:'edit',placement:'row',enabled:true},{id:'delete',placement:'row',enabled:true}],
  rows:()=>catalog.value.roles.map(role=>({key:role.ID,values:{name:role.Name,parent:rolesByID.value.get(role.ParentID ?? '')?.Name ?? '—',users:catalog.value.users?.[role.ID] ?? 0,
    pending:catalog.value.pending?.[role.ID] ?? 0},actions:{edit:{enabled:true},delete:{enabled:true}}}))
})
const roleActions = {
  create:()=>edit(),
  edit:({row}:ActionContext)=>{tab.value='backend';selected.value=row!.key!;editParent.value=rolesByID.value.get(selected.value)?.ParentID ?? null},
  delete:async ({row}:ActionContext)=>{
    try {
      await props.client.request(base+'/roles/'+row!.key,{method:'DELETE'})
      emit('reviewSaved')
      toast?.success('Role deleted.')
    } catch(e) {toast?.error(e instanceof Error && 'status' in e && e.status===409
      ? 'Role is in use. Reassign its accounts or child roles first.' : 'Could not delete the role.')}
    await run()
  }
}
function deletionBlock(row:GridRow) {
  if (Number(row.values.users)>0) return 'Reassign or remove this role from its accounts before deleting it.'
  if (catalog.value.roles.some(r=>r.ParentID===row.key)) return 'Change the parent of the roles that inherit this role first.'
  return ''
}
async function load(){
  const data=await props.client.request<Catalog>(base+'/roles?summary=1')
  catalog.value=data
  await Promise.all([roleGrid.value?.refresh(), backendTable.value?.refresh(), frontendTable.value?.refresh()])

}
async function run(action?:()=>Promise<unknown>){
  if(busy.value)return
  busy.value=true;error.value=''
  try{
    if(action){await action();dialog.value=false;toast?.success(t('ui.saved','Saved'))}
    await load()
  }catch{error.value=t('admin.change_failed','Request failed');toast?.error(error.value)}
  finally{busy.value=false}
}
onMounted(()=>run())
function edit(){name.value='';newParent.value=null;dialog.value=true}
function save(){return run(()=>props.client.request(base+'/roles',{method:'POST',body:{name:name.value.trim(),parentID:newParent.value || undefined}}))
}
function grant(id:string,enabled:boolean){return run(()=>props.client.request(base+'/roles/'+selected.value+'/grant',{method:'PUT',body:{permission:id,enabled}}))}
const grantsByKey=computed(()=>new Map(catalog.value.permissions.map(p=>[p.Key,p.ID])))
const inherited = computed(() => {
  const sources = new Map<string,string[]>()
  const seen = new Set([selected.value])
  let parentID = rolesByID.value.get(selected.value)?.ParentID
  while (parentID && !seen.has(parentID)) {
    const parent = rolesByID.value.get(parentID)
    if (!parent) break
    seen.add(parentID)
    for (const permission of catalog.value.grants[parentID] ?? []) {
      const names = sources.get(permission) ?? []
      names.push(parent.Name)
      sources.set(permission, names)
    }
    parentID = parent.ParentID
  }
  return sources
})
const endpoints=computed(()=>catalog.value.routes ?? [])
const visibleEndpoints = computed(() => {
  const groups = new Map<string, Endpoint[]>()
  for (const route of endpoints.value) {
    const path = route.Wildcard || route.Pattern
    const group = groups.get(path) ?? []
    group.push(route)
    groups.set(path, group)
  }
  const direct = new Set(catalog.value.grants[selected.value] ?? [])
  return Array.from(groups, ([path, routes]) => {
    const label = (route: Endpoint) => route.Operation ? route.Method + ' ' + route.Operation : route.Method
    const methods = routes.map(label).sort()
    const allowed = routes.filter(route => direct.has(grantsByKey.value.get(route.Key) ?? '')).map(label)
    const parents = routes.flatMap(route => {
      const names = inherited.value.get(grantsByKey.value.get(route.Key) ?? '')
      return names ? [label(route) + ' · ' + names.join(', ')] : []
    })
    const details = routes.filter(r => r.Description).map(r => label(r) + ' — ' + r.Description).sort()
    return {path, methods, allowed, parents, details}
  }).sort((a,b) => a.path.localeCompare(b.path))
})
const byPath = computed(() => new Map(visibleEndpoints.value.map(route => [route.path, route])))
const backendSource = arrayGridSource({
  id:'role_backend_routes',
  fields:[
    {id:'path',label:'Endpoint',type:'string'},
    {id:'details',label:'Description',type:'string'},
    {id:'allowed',label:'Methods allowed by this role',type:'string'},
    {id:'parents',label:'Inherited from',type:'string'}
  ],
  quickFilters:{path:'text',details:'text',allowed:'text',parents:'text'},
  rows:() => visibleEndpoints.value.map(route => ({
    key:route.path, values:{path:route.path,details:route.details.join('\n'),allowed:route.allowed.join(', '),parents:route.parents.join(' / ')}
  }))
})
function setRouteMethods(path: string, methods: string[]) {
  return run(() => props.client.request(base+'/roles/'+selected.value+'/grant', {
    method: 'PUT', body: {path, methods}
  }))
}
const pages=computed(()=>Object.entries(catalog.value.pages ?? {}).flatMap(([app,entries])=>
  entries.map(page=>({...page,app}))))
const frontendSource = arrayGridSource({
  id:'role_frontend_routes',
  fields:[
    {id:'app',label:'Application',type:'string'}, {id:'title',label:'Page',type:'string'},
    {id:'path',label:'URL',type:'string'}, {id:'permission',label:'Required permission',type:'string'},
    {id:'direct',label:'Grant',type:'boolean'}, {id:'parents',label:'Inherited from',type:'string'}
  ],
  quickFilters:{app:'text',title:'text',path:'text',permission:'text',parents:'text'},
  rows:() => pages.value.map(page => {
    const id = grantsByKey.value.get(page.grant)
    return {key:page.grant, values:{app:page.app === '_frontend' ? 'Standalone' : page.app, title:page.title,
      path:page.path, permission:page.permission || '—', direct:!!id && !!catalog.value.grants[selected.value]?.includes(id),
      parents:inherited.value.get(id ?? '')?.join(', ') || '—'}}
  })
})
function effective(key:string) {
  const id=grantsByKey.value.get(key)
  return !!id && ((catalog.value.grants[selected.value] ?? []).includes(id) || inherited.value.has(id))
}
const allowedGrids = computed(() => {
  const grids = new Set(endpoints.value.filter(r => r.Grid && effective(r.Key)).map(r => r.Grid!))
  // A second role may provide the route grant. Keep every role counted in the
  // review summary editable even if it only grants resource access.
  for (const m of catalog.value.mappings) {
    if (!m.field && !m.action && m.operation === 'read' && effective(m.permission)) grids.add(m.grid)
  }
  return [...grids]
})
const specialPermissions = computed(() => {
  const mapped = new Set(catalog.value.mappings.map(m=>m.permission))
  for (const route of endpoints.value) {
    if(route.Grid && route.Field) for(const key of route.Permissions ?? []) mapped.add(key)
  }
  return catalog.value.permissions.filter(p=>!p.Key.startsWith('page:r') && !p.Key.startsWith('endpoint:r') && !mapped.has(p.Key))
})
const gridGrants = computed(() => {
  type GrantRow = {key:string; labels:Set<string>; actions:boolean; exports:boolean; fields:Set<string>}
  const grids = new Map<string,Map<string,GrantRow>>()
  for (const mapping of catalog.value.mappings) {
    const rows = grids.get(mapping.grid) ?? new Map<string,GrantRow>()
    grids.set(mapping.grid,rows)
    const row = rows.get(mapping.permission) ?? {key:mapping.permission,labels:new Set<string>(),fields:new Set<string>(),actions:false,exports:false}
    rows.set(row.key,row)
    if (mapping.action) {
      row.labels.add(t(mapping.labelKey,mapping.action))
      row.exports ||= !!mapping.export
      row.actions = true
    } else if (mapping.field) {
      row.fields.add(mapping.field+' · '+mapping.operation)
    } else {
      row.labels.add('Access grid')
      row.actions = true
    }
  }
  for(const route of catalog.value.routes ?? []) {
    if(!route.Grid || !route.Field) continue
    const rows=grids.get(route.Grid)
    if(!rows) continue
    for(const key of route.Permissions ?? []) {
      const row=rows.get(key) ?? {key,fields:new Set<string>(),labels:new Set<string>(),actions:false,exports:false}
      row.fields.add(route.Field+' · '+route.Method.toLowerCase())
      rows.set(key,row)
    }
  }
  return grids
})
function reportCount(grid:string) {
  return catalog.value.mappings.filter(m => m.grid===grid && m.action && m.export).length
}
</script>
<template>
  <h1 v-if="showPageTitle" class="mb-6">{{title}}</h1>
  <GomniumGrid v-if="!selected" ref="roleGrid" :source="rolesGrid" :handlers="roleActions" :delete-message="row => 'Delete ' + row.values.name + '?'">
    <template #row-actions="{actions,row,run:perform}">
      <VBtn v-for="action in actions" :key="action.id" :icon="action.id==='edit'?'$edit':'$delete'" size="small" variant="text"
        :aria-label="action.id+' '+row.values.name" :title="action.id==='delete' ? deletionBlock(row) || 'Delete' : 'Edit'"
        @click="action.id==='delete' && deletionBlock(row) ? toast?.error(deletionBlock(row)) : perform(action)" />
    </template>
    <template #cell-pending="{value}"><VChip v-if="Number(value)" color="warning" size="small" variant="tonal">{{value}} {{ Number(value)===1 ? 'field needs' : 'fields need' }} review</VChip><span v-else>—</span></template>
  </GomniumGrid>
  <GomniumEditPage v-else :busy="busy" @back="backToRoles">
    <div class="d-flex ga-4 align-center flex-wrap mb-4">
        <h2>{{rolesByID.get(selected)?.Name}}</h2>
        <VSelect v-model="editParent" label="Inherits from" :items="parentOptions" item-title="Name" item-value="ID" clearable density="compact" hide-details :disabled="busy" />
        <VBtn variant="outlined" :disabled="busy || !parentChanged" @click="changeParent">Save parent</VBtn>
    </div>
    <template v-if="selected">
      <VTabs v-model="tab" color="primary" class="mb-4"><VTab value="backend">Backend routes</VTab><VTab value="frontend">Frontend routes</VTab><VTab value="grids">Grids</VTab><VTab value="other">Other permissions</VTab></VTabs>
      <GomniumGrid v-if="tab==='backend'" ref="backendTable" :source="backendSource">
        <template #cell-details="{value}"><div style="white-space:pre-line">{{ value || '—' }}</div></template>
        <template #cell-allowed="{row}">
          <RouteMethodsCell v-if="row.key && byPath.has(row.key)" :route="byPath.get(row.key)!" :busy="busy" @save="setRouteMethods(row.key!, $event)" />
        </template>
      </GomniumGrid>
      <GomniumGrid v-if="tab==='frontend'" ref="frontendTable" :source="frontendSource">
        <template #cell-direct="{row}">
          <VCheckboxBtn :aria-label="String(row.values.title)" :disabled="busy || !grantsByKey.has(row.key!)" :model-value="!!row.values.direct"
            @update:model-value="grant(grantsByKey.get(row.key!)!,!!$event)" />
        </template>
      </GomniumGrid>
      <RoleFieldReviews ref="fieldReview" v-show="tab==='grids'" :allowed-grids="allowedGrids" @saved="emit('reviewSaved')" :key="selected+reviewVersion" :role="selected" :roles="catalog.roles" :client="client">
        <template #access="{grid}">
          <h2 class="mb-2">Grid access and actions</h2>
          <p class="mb-2">Grants take effect immediately. Actions listed together share a permission.</p>
          <VTable density="compact"><thead><tr><th>Action</th><th>Grant to this role</th><th>Inherited from</th></tr></thead>
            <tbody><tr v-for="row in Array.from(gridGrants.get(grid)?.values() ?? []).filter(r=>r.actions)" :key="row.key">
              <td>{{Array.from(row.labels).join(' · ')}} <small v-if="row.exports">(export)</small></td>
              <td><VCheckboxBtn :aria-label="Array.from(row.labels).join(', ')" :disabled="busy || !grantsByKey.has(row.key)" :model-value="(catalog.grants[selected] ?? []).includes(grantsByKey.get(row.key)!)" @update:model-value="grant(grantsByKey.get(row.key)!,!!$event)" /></td>
              <td>{{ inherited.get(grantsByKey.get(row.key) ?? '')?.join(', ') || '—' }}</td>
            </tr></tbody>
          </VTable>
          <p class="my-2">{{ reportCount(grid) }} registered exports</p>
          <details class="my-3"><summary>Field permissions enforced by the API</summary>
            <VTable density="compact"><thead><tr><th>Permission</th><th>Grant to this role</th><th>Inherited from</th></tr></thead>
              <tbody><tr v-for="row in Array.from(gridGrants.get(grid)?.values() ?? []).filter(r=>r.fields.size && !r.actions)" :key="row.key">
                <td>{{Array.from(row.fields).join(' · ')}}<br><small>{{row.key}}</small></td><td><VCheckboxBtn :aria-label="row.key" :disabled="busy || !grantsByKey.has(row.key)" :model-value="(catalog.grants[selected] ?? []).includes(grantsByKey.get(row.key)!)" @update:model-value="grant(grantsByKey.get(row.key)!,!!$event)" /></td>
                <td>{{ inherited.get(grantsByKey.get(row.key) ?? '')?.join(', ') || '—' }}</td>
              </tr></tbody>
            </VTable>
          </details>
        </template>
      </RoleFieldReviews>
      <section v-show="tab==='other'" class="mt-4">
        <VDataTable :items="specialPermissions" :headers="[{key:'Key',title:'Permission'},{key:'Description',title:'Description'},{key:'direct',title:'Grant to this role'},{key:'inherited',title:'Inherited from'}]">
          <template #item.direct="{item}"><VCheckboxBtn :aria-label="item.Key" :disabled="busy" :model-value="catalog.grants[selected]?.includes(item.ID) || false" @update:model-value="grant(item.ID,!!$event)" /></template>
          <template #item.inherited="{item}">{{inherited.get(item.ID)?.join(', ') || '—'}}</template>
        </VDataTable>
      </section>
    </template>
  </GomniumEditPage>
  <GomniumDialog v-if="dialog" :model-value="true" :title="title" :dirty="!!(name || newParent)" :busy="busy" @close="dialog=false">
    <form id="management-form" @submit.prevent="save">
        <VTextField v-model="name" :label="t('admin.name','Name')" required maxlength="256" />
        <VSelect v-model="newParent" label="Inherits from (optional)" :items="catalog.roles" item-title="Name" item-value="ID" clearable />
    </form>
    <template #actions="{close}"><VBtn @click="close">{{t('ui.cancel','Cancel')}}</VBtn><VBtn color="primary" form="management-form" type="submit" :disabled="busy || !name.trim()">{{t('ui.save','Save')}}</VBtn></template>
  </GomniumDialog>
</template>
