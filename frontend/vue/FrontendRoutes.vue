<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {VBtn,VSelect,VTextField} from 'vuetify/components'
import {arrayGridSource,GomniumGrid,GomniumDialog,useGomniumNotifications,useNavigationEditor,type Client,type ActionContext} from '@gomnium/vue'

type Page = {id:string;title:string;path:string;component:string;grid?:string;builtin?:boolean}
type Route = Page & {app:string}
type Endpoint = {Provider?:string;Method:string;Pattern:string;Name:string;Controller:string;Description:string;Access:number;Operation?:string}
type Catalog = {routes:Endpoint[];pages:Record<string,Page[]>;components:Record<string,Page[]>}
const props = defineProps<{client:Client}>()
const menu = useNavigationEditor()
const notify = useGomniumNotifications()
const catalog = ref<Catalog>({pages:{},components:{},routes:[]})
const grid = ref<InstanceType<typeof GomniumGrid>>()
const rows = computed(()=>Object.entries(catalog.value.pages).flatMap(([app,items])=>items.map(p=>({...p,app}))))
const providerLabel = (app:string) => app === '_frontend' ? '—' : app.charAt(0).toUpperCase()+app.slice(1)
const standalone = '_frontend'
const fileMode = computed(() => draft.value?.app === standalone)
const renderer = ref<'Grid'|'Component file'>('Grid')
const overrideFile = ref('')
const gridChoices = computed(() => (catalog.value.components[standalone] || []).filter(page => page.grid && page.id === 'grid:'+page.grid))
const componentValid = computed(() => renderer.value === 'Grid' ? gridChoices.value.some(p=>p.id === draft.value?.component) && (!overrideFile.value || menu?.componentFiles?.includes(overrideFile.value)) : fileAvailable.value)
const fileTouched = ref(false)
const fileAvailable = computed(() => !!draft.value && !!menu?.componentFiles?.includes(draft.value.component))
const fields = ['type','title','path','method','access','origin','provider','description']
const labels = ['Type','Name','URL','Method','Access','Origin','Provider','Description']
const source = arrayGridSource({
  id:'frontend_routes', fields:fields.map((id,i)=>({id,label:labels[i],type:'string'})),
  quickFilters:{type:['Frontend','Backend'], title:'text', path:'text', method:'text', access:['Public','Secure','Role grant'], origin:['Built-in','Custom'], provider:'text', description:'text'},
  actions:[{id:'edit',placement:'row',enabled:true}],
  rows:() => [
    ...rows.value.map(r=>({
      key:r.app+'/'+r.id, values:{...r, type:'Frontend',origin:r.builtin?'Built-in':'Custom',provider:providerLabel(r.app),method:'—',access:'Role grant',description:'—'},
      actions:{edit:{enabled:true}}
    })),
    ...catalog.value.routes.map(r=>({
      key:['backend',r.Method,r.Pattern,r.Operation].join(':'),values:{type:'Backend',title:r.Name || r.Controller || '—',
        path:r.Pattern,method:r.Method,access:r.Access===2?'Secure':'Public',origin:'Built-in',provider:r.Provider ? providerLabel(r.Provider) : '—',description:r.Description || '—'},
      actions:{edit:{enabled:false}}
    }))
  ]
})
const draft=ref<Route>(), busy=ref(false)
const valid=computed(()=>draft.value && (!fileMode.value || componentValid.value) && draft.value.title.trim() && draft.value.component && /^\/[a-z0-9_-]+(?:\/[a-z0-9_-]+)+$/.test(draft.value.path) && draft.value.path.startsWith(pathPrefix(draft.value.app)))
function pathPrefix(app:string){return '/' + (app === '_frontend' ? 'pages' : app) + '/'}
async function load(){catalog.value=await props.client.request<Catalog>('/api/administration/roles?inventory=1');await grid.value?.refresh()}
onMounted(()=>load().catch(()=>notify?.error('Could not load frontend routes.')))
function open(route?:Route){const [component, override] = (route?.component || '').split('|'); overrideFile.value = override || '';renderer.value = route && !route.component.startsWith('grid:') ? 'Component file' : 'Grid';fileTouched.value=false;draft.value=route?{...route,component}:{app:standalone,id:'',title:'',path:'/pages/',component:''}}
const actions={edit:({row}:ActionContext)=>open(rows.value.find(r=>r.app+'/'+r.id===row?.key))}
async function save(){
 if (!valid.value || !draft.value || busy.value) return
 busy.value=true
 try{
  const {app,id,title,path,component}=draft.value
  await props.client.request('/api/administration/frontend-routes',{method:'PUT',body:{app,id,title,path,component:fileMode.value && renderer.value === 'Grid' && overrideFile.value ? component+'|'+overrideFile.value : component}})
  draft.value=undefined
  await load()
  await menu?.refresh()
  notify?.success('Route saved.')
 }catch(e){notify?.error(e instanceof Error && 'status' in e && e.status===409 ? 'This URL is already assigned to another route.' : 'Could not save the frontend route.')}
 finally{busy.value=false}
}
</script>
<template>
  <GomniumGrid ref="grid" :source="source" :handlers="actions">
    <template #primary-actions><VBtn color="primary" variant="flat" @click="open()">Add frontend route</VBtn></template>
  </GomniumGrid>
  <GomniumDialog :model-value="!!draft" :title="draft?.id?'Edit frontend route':'Add frontend route'" :busy="busy" @close="draft=undefined">
    <form v-if="draft" id="frontend-route" class="d-grid" @submit.prevent="save">
      <VTextField v-model="draft.title" label="Name" required maxlength="120"/>
      <VSelect v-if="fileMode" v-model="renderer" label="Page type" :items="['Grid','Component file']" @update:model-value="draft.component=''"/>
      <VSelect v-if="fileMode && renderer==='Grid'" v-model="draft.component" :items="gridChoices" item-title="grid" item-value="id" label="Grid data source" hint="The selected backend grid supplies the fields, records and actions." persistent-hint no-data-text="No standard grid sources were reported by this server." />
      <VTextField v-else-if="fileMode" v-model.trim="draft.component" label="Component file" placeholder="pages/About.vue"
        hint="Path relative to frontend/" persistent-hint maxlength="256" required
        :error-messages="fileTouched && draft.component && !fileAvailable ? ['This file is unavailable in the current frontend build.'] : []"
        @blur="fileTouched=true" />
      <VSelect v-if="fileMode && renderer==='Grid'" v-model="overrideFile" clearable :items="menu?.componentFiles || []" label="Custom grid view (optional)"/>
      <VSelect v-else-if="!fileMode && !draft.builtin" v-model="draft.component" :items="catalog.components[draft.app] || []"
        item-title="id" item-value="id" label="Component" />
      <VTextField v-model="draft.path" label="URL" :hint="'Example: '+pathPrefix(draft.app || '_frontend')+'overview'" persistent-hint maxlength="256"/>
    </form>
    <template #actions><VBtn variant="text" :disabled="busy" @click="draft=undefined">Cancel</VBtn><VBtn color="primary" variant="flat" type="submit" form="frontend-route" :loading="busy" :disabled="!valid">Save</VBtn></template>
  </GomniumDialog>
</template>
