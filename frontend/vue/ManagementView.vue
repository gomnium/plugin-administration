<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {VAlert,VAutocomplete,VBtn,VCard,VCheckboxBtn,VDataTable,VSelect,VTextField} from 'vuetify/components'
import {GomniumDialog,GomniumConfirmDialog,useNavigationEditor,useGomniumNotifications,useTranslate,type Client} from '@gomnium/vue'
const props=defineProps<{client:Client;navigation:boolean}>()
type Role={ID:string;Key:string;Name:string;ParentID:string|null}
type Permission={ID:string;Key:string}
type Mapping={grid:string;field?:string;action?:string;relation?:string;operation:string;permission:string;route?:string}
type Catalog={mappings:Mapping[];roles:Role[];permissions:Permission[];grants:Record<string,string[]>}
type Entry={id?:string;title:string;target:string;permission:string;position:number}
const base='/api/administration'
const t=useTranslate(),toast=useGomniumNotifications(),menu=useNavigationEditor()
const catalog=ref<Catalog>({mappings:[],roles:[],permissions:[],grants:{}})
const entries=ref<Entry[]>([]), routes=ref<{Name:string;Pattern:string;Method:string}[]>([])
const selected=ref(''),filter=ref(''),busy=ref(false),error=ref('')
const dialog=ref(false),remove=ref<Entry>(),key=ref(''),name=ref('')
const blank=():Entry=>({title:'',target:'',permission:'',position:0})
const draft=ref<Entry>(blank())
const title=computed(()=>props.navigation?t('admin.navigation','Navigation'):t('admin.roles','Roles'))
async function load(){
  const data=await props.client.request<Catalog>(base+'/roles')
  catalog.value=data
  if (!selected.value) selected.value=data.roles[0]?.ID || ''
  if (props.navigation){
    const nav=await props.client.request<{entries:Entry[];routes:typeof routes.value}>(base+'/navigation')
    entries.value=nav.entries;routes.value=nav.routes
  }
}
async function run(action?:()=>Promise<unknown>){
  if(busy.value)return
  busy.value=true;error.value=''
  try{
    if(action){await action();dialog.value=false;remove.value=undefined;toast?.success(t('ui.saved','Saved'))}
    await load()
    if(action && props.navigation) await menu?.refresh()
  }catch{error.value=t('admin.change_failed','Request failed');toast?.error(error.value)}
  finally{busy.value=false}
}
onMounted(()=>run())
function edit(e?:Entry){draft.value=e?{...e}:blank();key.value='';name.value='';dialog.value=true}
function save(){
  return run(()=>props.navigation?props.client.request(base+'/navigation',{method:'POST',body:{...draft.value,permission:draft.value.permission || ''}}):props.client.request(base+'/roles',{method:'POST',body:{key:key.value,name:name.value}}))
}
function grant(id:string,enabled:boolean){return run(()=>props.client.request(base+'/roles/'+selected.value+'/grant',{method:'PUT',body:{permission:id,enabled}}))}
const grantsByKey=computed(()=>new Map(catalog.value.permissions.map(p=>[p.Key,p.ID])))
const inherited=computed(()=>{
  const ids=new Set<string>(),seen=new Set<string>()
  let parent=catalog.value.roles.find(r=>r.ID===selected.value)?.ParentID
  while(parent && !seen.has(parent)){
    seen.add(parent);for(const id of catalog.value.grants[parent] || [])ids.add(id)
    parent=catalog.value.roles.find(r=>r.ID===parent)?.ParentID
  }
  return ids
})
</script>
<template>
  <h1 class="mb-6">{{title}}</h1>
  <VAlert v-if="error" type="error">{{error}}</VAlert>
  <VCard variant="outlined" rounded="lg" class="pa-4 bg-surface">
    <div class="d-flex ga-4 align-center flex-wrap mb-4">
      <VSelect v-if="!navigation" v-model="selected" :items="catalog.roles" item-title="Name" item-value="ID" :label="t('keys.role','Role')" hide-details />
      <VTextField v-model="filter" :label="t('ui.search','Search')" clearable hide-details />
      <VBtn color="primary" @click="edit()">{{navigation?t('admin.add_entry','Add navigation entry'):t('admin.add_role','Add role')}}</VBtn>
    </div>
    <VDataTable v-if="!navigation" :search="filter" :items="catalog.permissions" :headers="[{key:'Key',title:t('admin.permission','Permission')},{key:'direct',title:t('admin.direct','Direct grant')},{key:'inherited',title:t('admin.inherited','Inherited')}]">
      <template #item.direct="{item}"><VCheckboxBtn :aria-label="item.Key" :disabled="busy || !selected" :model-value="catalog.grants[selected]?.includes(item.ID) || false" @update:model-value="grant(item.ID,!!$event)" /></template>
      <template #item.inherited="{item}">{{inherited.has(item.ID)?t('ui.yes','Yes'):'—'}}</template>
    </VDataTable>
    <section v-if="!navigation">
      <h2 class="mt-6">{{t('admin.grid_permissions','Grid fields and actions')}}</h2>
      <VDataTable :search="filter" :items="catalog.mappings" :headers="[{key:'grid',title:t('admin.grid','Grid')},{key:'field',title:t('admin.field','Field')},{key:'relation',title:t('admin.relation','Relation')},{key:'route',title:t('admin.route','Route')},{key:'operation',title:t('admin.operation','Operation')},{key:'permission',title:t('admin.permission','Permission')},{key:'direct',title:t('admin.direct','Direct grant')}]">
        <template #item.direct="{item}"><VCheckboxBtn :aria-label="item.permission" :disabled="busy || !selected || !grantsByKey.has(item.permission)" :model-value="(catalog.grants[selected] || []).includes(grantsByKey.get(item.permission) || '')" @update:model-value="grant(grantsByKey.get(item.permission)!,!!$event)" /></template>
      </VDataTable>
    </section>
    <template v-else>
      <VDataTable :search="filter" :items="entries" :headers="[{key:'title',title:t('admin.name','Name')},{key:'target',title:t('admin.page','Page')},{key:'permission',title:t('admin.permission','Permission')},{key:'actions',title:t('ui.actions','Actions')}]">
        <template #item.actions="{item}"><VBtn variant="text" icon="$edit" :aria-label="t('ui.edit','Edit')" @click="edit(item)" /><VBtn variant="text" icon="$delete" :aria-label="t('ui.delete','Delete')" @click="remove=item" /></template>
      </VDataTable>
      <h2 class="mt-6">{{t('admin.routes','Registered backend routes')}}</h2>
      <VDataTable :search="filter" :items="routes" :headers="[{key:'Name',title:t('admin.name','Name')},{key:'Method',title:t('admin.method','Method')},{key:'Pattern',title:t('admin.route','Route')}]" />
    </template>
  </VCard>
  <GomniumDialog v-if="dialog" :model-value="true" :title="title" :busy="busy" @close="dialog=false">
    <form id="management-form" @submit.prevent="save">
      <template v-if="navigation">
        <VTextField v-model="draft.title" :label="t('admin.name','Name')" required maxlength="120"/>
        <VAutocomplete v-model="draft.target" :items="menu?.pages.value || []" :label="t('admin.page','Page')" />
        <VAutocomplete v-model="draft.permission" clearable :items="catalog.permissions.map(p=>p.Key)" :label="t('admin.permission','Permission')" @click:clear="draft.permission=''" />
        <VTextField v-model.number="draft.position" type="number" step="1" :label="t('admin.position','Position')" required />
      </template>
      <template v-else><VTextField v-model="key" :label="t('admin.role_key','Role key')" required /><VTextField v-model="name" :label="t('admin.name','Name')" required /></template>
    </form>
    <template #actions><VBtn @click="dialog=false">{{t('ui.cancel','Cancel')}}</VBtn><VBtn color="primary" form="management-form" type="submit" :disabled="busy || (navigation ? !draft.target : !key || !name)">{{t('ui.save','Save')}}</VBtn></template>
  </GomniumDialog>
  <GomniumConfirmDialog v-if="remove" :model-value="true" :title="t('ui.delete','Delete')" :confirm-label="t('ui.delete','Delete')" destructive :busy="busy" @cancel="remove=undefined" @confirm="run(()=>client.request(base+'/navigation/'+remove!.id,{method:'DELETE'}))">{{remove.title}}</GomniumConfirmDialog>
</template>
