<script setup lang="ts">
import {computed,onMounted,ref} from 'vue'
import {VBtn,VSelect,VTextField,VIcon,VAutocomplete} from 'vuetify/components'
import {arrayGridSource,GomniumGrid,GomniumDialog,GomniumConfirmDialog,GomniumNavigationItems,useNavigationEditor,useUnsavedChanges,useGomniumNotifications,useTranslate,type Client,type NavigationEntry} from '@gomnium/vue'
import {flatten,move,ordered,type Kind,type Node} from './drawerTree.js'
import NavigationIconPicker from './NavigationIconPicker.vue'
const props=defineProps<{client:Client;permissions:string[]}>()
const host=useNavigationEditor(),toast=useGomniumNotifications(),t=useTranslate()
const base='/api/administration'
const entries=ref<Node[]>([]),draft=ref<Node[]>([]),owner=ref(''),selected=ref('')
const modules=ref<string[]>([]),catalog=ref<Record<string,{id:string;title:string;path:string}[]>>({})
const search=ref(''),busy=ref(false),preview=ref(false),collapsed=ref<string[]>([]),drag=ref(''),hover=ref('')
const snapshot=computed(()=>entries.value.filter(n=>n.owner===owner.value))
type DrawerSettings = {title:string;icon:string;position:number}
const settings=ref<Record<string,DrawerSettings>>({})
const meta=ref<DrawerSettings>({title:'',icon:'',position:100})
const newDrawer=ref(false), editDrawer=ref(false), unusedOnly=ref(false)
const defaultMeta=(id:string):DrawerSettings=>({title:id==='_frontend'?'Pages':id.charAt(0).toUpperCase()+id.slice(1),icon:'',position:100})
const metaChanged=computed(()=>newDrawer.value || JSON.stringify(meta.value)!==JSON.stringify(settings.value[owner.value] || defaultMeta(owner.value)))
const dirty=computed(()=>metaChanged.value || JSON.stringify(ordered(draft.value))!==JSON.stringify(ordered(snapshot.value)))
const active=computed(()=>draft.value.find(n=>n.id===selected.value))
const icons=computed(()=>host?.icons ?? {})

const owners=computed(()=>{
  const ids=Object.keys(catalog.value).filter(k=>k!=='_frontend').sort()
  const item=(value:string)=>({value,title:settings.value[value]?.title || defaultMeta(value).title})
  const plugins=ids.filter(id=>!modules.value.includes(id))
  return [{type:'subheader',title:'Application'},...ids.filter(id=>modules.value.includes(id)).map(item),item('_frontend'),
    ...Object.keys(settings.value).filter(k=>k.startsWith('_drawer-')).map(item),
    ...(newDrawer.value?[{value:owner.value,title:meta.value.title || 'New drawer'}]:[]),
    ...(plugins.length?[{type:'divider'},{type:'subheader',title:'Plugins'},...plugins.map(item)]:[])]
})
const routes=computed(()=>Object.entries(catalog.value).flatMap(([app,list])=>list.map(p=>({...p,key:app+'/'+p.id}))))
const usage = computed(() => {
  const byRoute = new Map<string, Set<string>>()
  for (const entry of [...entries.value.filter(n => n.owner !== owner.value), ...draft.value]) {
    if (!entry.target) continue
    const drawers = byRoute.get(entry.target) ?? new Set<string>()
    drawers.add(settings.value[entry.owner]?.title || (entry.owner===owner.value ? meta.value.title : defaultMeta(entry.owner).title))
    byRoute.set(entry.target, drawers)
  }
  return byRoute
})
function origin(key:string) {
  const app=key.split('/')[0]
  return app==='_frontend' ? 'Application' : (modules.value.includes(app) ? 'Application · ' : 'Plugin · ') + defaultMeta(app).title
}
const matches=computed(()=>routes.value.filter(r=>(!unusedOnly.value || !usage.value.has(r.key)) && (r.title+' '+r.path).toLowerCase().includes((search.value || '').trim().toLowerCase())))
const rows=computed(()=>flatten(draft.value))
const visible=computed(()=>rows.value.filter(({node})=>{
  for(let id=node.parent;id;id=draft.value.find(n=>n.id===id)?.parent)if(collapsed.value.includes(id))return false
  return true
}))
const editingPoints = ref(false)
useUnsavedChanges(() => (editingPoints.value || editDrawer.value) && dirty.value, () => busy.value)
const confirmLeave = ref(false)
const canManage = computed(() => props.permissions.includes('navigation:manage-drawers'))
const confirmReset = ref(false)
const inventoryVersion = ref(0)
function drawerType(id:string) {
  if (id.startsWith('_drawer-')) return 'Custom'
  return id === '_frontend' || modules.value.includes(id) ? 'Application' : 'Plugin'
}
const drawerGrid = computed(() => {
  const rows = owners.value.flatMap(item => {
    if (!('value' in item) || !item.value) return []
    const key = item.value
    const details = settings.value[key] || defaultMeta(key)
    return [{key,values:{name:details.title,icon:details.icon,provider:drawerType(key),entries:entries.value.filter(e=>e.owner===key).length,position:settings.value[key]?.position ?? 'Default'},actions:{
      edit:{enabled:true}, points:{enabled:true},
      ...(drawerType(key)==='Custom' ? {removeDrawer:{enabled:true}} : {}),
      ...(drawerType(key)==='Plugin' ? {restoreDrawer:{enabled:true}} : {})
    }}]
  })
  return arrayGridSource({id:'navigation_drawers',fields:[
    {id:'name',label:'Drawer',type:'string'},{id:'provider',label:'Origin',type:'string'},
    {id:'entries',label:'Navigation entries',type:'integer'},{id:'position',label:'Rail position',type:'string'}
  ],quickFilters:{name:'text',provider:['Application','Plugin','Custom']},permissions:props.permissions, actions:[
    {id:'edit',label:'Drawer settings',placement:'row',enabled:true,permission:'navigation:manage-drawers'},
    {id:'points',label:'Edit navigation points',icon:'svg:M3 5h14v2H3zm0 5h10v2H3zm0 5h8v2H3zm14-3h2v3h3v2h-3v3h-2v-3h-3v-2h3z',placement:'row',enabled:true,permission:'navigation:edit-points'},
    {id:'removeDrawer',label:'Delete drawer',icon:'$close',placement:'row',enabled:true,permission:'navigation:manage-drawers'},
    {id:'restoreDrawer',label:'Restore plugin defaults',icon:'svg:M13 3a9 9 0 1 1-8.5 12h2.2A7 7 0 1 0 8 7.1L11 10H3V2l3.5 3.5A9 9 0 0 1 13 3Z',placement:'row',enabled:true,permission:'navigation:manage-drawers'}
  ],rows:()=>rows})
})
function openSettings(id:string) { selectOwner(id); editDrawer.value=true }
function openPoints(id:string) { selectOwner(id); editingPoints.value=true }
function cancelSettings() {
  selectOwner(newDrawer.value ? modules.value[0] || '_frontend' : owner.value)
}
async function resetDrawer(){
  if (busy.value || drawerType(owner.value)!=='Plugin') return
  busy.value=true
  try {
    await props.client.request(base+'/navigation',{method:'POST',body:{drawer:owner.value,reset:true,base:snapshot.value,entries:[],before:settings.value[owner.value] || null}})
    await load()
    await host?.refresh()
    toast?.success('Plugin defaults restored.')
  } catch(e) {
    toast?.error(e instanceof Error && 'status' in e && e.status===409 ? 'This drawer changed. Reload it before restoring defaults.' : 'Could not restore plugin defaults.')
  } finally {busy.value=false}
}
function createDrawer(){
  selectOwner('_drawer-'+crypto.randomUUID())
  meta.value={title:'',icon:'folder',position:100}
  newDrawer.value=true
  editDrawer.value=true
}
function selectOwner(id:string){newDrawer.value=false;editDrawer.value=false;preview.value=false;owner.value=id;meta.value={...(settings.value[id] || defaultMeta(id))};draft.value=snapshot.value.map(n=>({...n}));selected.value='';collapsed.value=[]}
async function load(){
  const menu=await props.client.request<{pages:typeof catalog.value;entries:Node[];drawers?:Record<string,DrawerSettings>;applicationModules?:string[]}>(base+'/navigation')
  inventoryVersion.value++
  settings.value=menu.drawers || {};catalog.value=menu.pages;entries.value=menu.entries;modules.value=menu.applicationModules || []
  selectOwner((owner.value && (!newDrawer.value || settings.value[owner.value]) ? owner.value : undefined) || modules.value[0] || Object.keys(menu.pages)[0] || '_frontend')
}
onMounted(() => host?.loadIcons?.().catch(() => toast?.error('Could not load the icon catalog.')))
onMounted(()=>load().catch(()=>toast?.error('Could not load navigation.')))
const invalid=computed(()=>!meta.value.title.trim() || !Number.isInteger(meta.value.position) || meta.value.position<0 || meta.value.position>2147483647 || draft.value.some(n=>n.kind!=='divider' && !n.title.trim() || n.kind==='link' && !n.target))
async function save(){
  if(!dirty.value || invalid.value || busy.value)return
  busy.value=true
  try{
    const next=ordered(draft.value)
    await props.client.request(base+'/navigation',{method:'POST',body:{drawer:owner.value,base:snapshot.value,entries:metaChanged.value ? undefined : next, settings:metaChanged.value ? {before:settings.value[owner.value] || null,after:meta.value}:undefined}})
    // List ordering in the store is position, title, id. Reload the server snapshot for the next comparison.
    await load()
    await host?.refresh()
    toast?.success('Drawer saved.')
  }catch(e){toast?.error(e instanceof Error && 'status' in e && e.status===409 ? 'Another editor saved this drawer. Reload it before applying your changes.' : 'Could not save the drawer.')}
  finally{busy.value=false}
}
const confirmDelete = ref(false)
const canDelete = computed(() => owner.value.startsWith('_drawer-') && !!settings.value[owner.value])
async function deleteDrawer() {
  if (!canDelete.value || busy.value) return
  busy.value = true
  try {
    await props.client.request(base+'/navigation', {method:'POST', body:{
      drawer:owner.value, base:snapshot.value, entries:[], settings:{before:settings.value[owner.value], delete:true}
    }})
    selectOwner('')
    await load()
    await host?.refresh()
    toast?.success('Drawer deleted.')
  } catch (e) {
    toast?.error(e instanceof Error && 'status' in e && e.status === 409
      ? 'This drawer changed. Reload it before deleting.' : 'Could not delete the drawer.')
  } finally { busy.value = false }
}
function toggle(id:string){collapsed.value=collapsed.value.includes(id)?collapsed.value.filter(x=>x!==id):[...collapsed.value,id]}
function parentForAdd(){return active.value?.kind==='group' ? active.value.id : active.value?.parent || null}
function add(kind:Kind,target='',parent=parentForAdd(),before?:string){
  const route=routes.value.find(r=>r.key===target)
  const node:Node={id:crypto.randomUUID(),owner:owner.value,kind,parent,title:route?.title || ({group:'New group',heading:'New heading',divider:'',link:'New link'})[kind],target,position:0}
  draft.value=move([...draft.value,node],node.id,parent,before)
  selected.value=node.id;collapsed.value=collapsed.value.filter(id=>id!==parent)
}
function dragStart(event:DragEvent,key:string){
  drag.value=key
  event.dataTransfer?.setData('text/plain',key)
  if(event.dataTransfer)event.dataTransfer.effectAllowed=key.startsWith('route:')?'copy':'move'
}
function stop(){drag.value='';hover.value=''}
function drop(parent:string|null,before?:string){
  if(drag.value.startsWith('route:'))add('link',drag.value.slice(6),parent,before)
  else if(drag.value){draft.value=move(draft.value,drag.value,parent,before);collapsed.value=collapsed.value.filter(id=>id!==parent)}
  stop()
}
function zone(e:DragEvent,n:Node){
  const box=(e.currentTarget as HTMLElement).getBoundingClientRect()
  const y=(e.clientY-box.top)/box.height
  return n.kind==='group' && y>.25 && y<.75 ? 'inside' : y<.5?'before':'after'
}
function rowDrop(e:DragEvent,n:Node){
  const where=zone(e,n)
  if(where==='inside'){drop(n.id);return}
  const siblings=draft.value.filter(x=>(x.parent||null)===(n.parent||null))
  drop(n.parent||null,where==='before'?n.id:siblings[siblings.indexOf(n)+1]?.id)
}
const siblings=computed(()=>draft.value.filter(n=>(n.parent||null)===(active.value?.parent||null)))
const index=computed(()=>siblings.value.findIndex(n=>n.id===selected.value))
function step(offset:number){
  const node=active.value
  if(node)draft.value=move(draft.value,node.id,node.parent||null,siblings.value[index.value+(offset<0?-1:2)]?.id)
}
const parents=computed(()=>rows.value.filter(({node})=>node.kind==='group' && active.value && move(draft.value,active.value.id,node.id)!==draft.value)
  .map(({node,depth})=>({value:node.id,title:'　'.repeat(depth)+node.title})))
function removeActive(){draft.value=draft.value.filter(n=>n.id!==selected.value);selected.value=''}
function tree(parent:string|null):NavigationEntry[]{
  return draft.value.filter(n=>(n.parent||null)===parent).map(n=>{
    const title=t(n.titleKey,n.title)
    if(n.kind==='divider')return {id:n.id,type:'divider'}
    if(n.kind==='heading')return {id:n.id,type:'header',title}
    return {id:n.id,title,icon:icons.value[n.icon || ''],children:n.kind==='group'?tree(n.id):undefined,initiallyCollapsed:true,linkedGroup:!!n.target}
  })
}
</script>
<template>
  <section class="builder">
    <GomniumGrid v-if="!editingPoints && inventoryVersion" :key="inventoryVersion + permissions.join(',')" :source="drawerGrid" :handlers="{
      edit:({row})=>{ if(row?.key) openSettings(row.key) },
      points:({row})=>{ if(row?.key) openPoints(row.key) },
      removeDrawer:({row})=>{ if(row?.key){ selectOwner(row.key); confirmDelete=true } },
      restoreDrawer:({row})=>{ if(row?.key){ selectOwner(row.key); confirmReset=true } }
    }">
      <template #cell-name="{row,value}">
        <VIcon v-if="icons[String(row.values.icon)]" :icon="icons[String(row.values.icon)]" size="18" class="me-2" aria-hidden="true" />{{ value }}
      </template>
      <template #primary-actions><VBtn v-if="canManage" color="primary" variant="flat" @click="createDrawer">Add drawer</VBtn></template>
    </GomniumGrid>
    <GomniumDialog v-if="editDrawer" :model-value="true" :title="newDrawer?'Add drawer':'Drawer settings'" :busy="busy" :dirty="dirty" @close="cancelSettings">
      <div class="drawer-settings">
        <VTextField v-model="meta.title" label="Drawer name" maxlength="120" variant="outlined" />
        <VTextField v-model.number="meta.position" type="number" min="0" label="Rail position" variant="outlined" />
        <NavigationIconPicker v-model="meta.icon" :icons="icons" label="Drawer icon" />
      </div>
      <template #actions="{close: requestClose}">
        <VBtn v-if="canDelete" color="error" variant="flat" :disabled="busy" @click="confirmDelete=true">Delete drawer</VBtn>
        <VBtn v-if="drawerType(owner)==='Plugin'" color="warning" variant="outlined" :disabled="busy" @click="confirmReset=true">Restore plugin defaults</VBtn>
        <VBtn class="ms-auto" :disabled="busy" @click="requestClose">Cancel</VBtn>
        <VBtn color="primary" variant="flat" :disabled="!dirty || invalid || busy" @click="save">Save</VBtn>
      </template>
    </GomniumDialog>
    <GomniumConfirmDialog v-if="confirmReset" v-model="confirmReset" title="Restore plugin defaults?" confirm-label="Restore defaults" destructive @confirm="resetDrawer">
      Restore the original name, icon, rail position and navigation entries for {{ settings[owner]?.title || defaultMeta(owner).title }}? This replaces your customizations to this drawer.
    </GomniumConfirmDialog>
    <GomniumConfirmDialog v-if="confirmDelete" v-model="confirmDelete" title="Delete drawer?" confirm-label="Delete drawer" destructive @confirm="deleteDrawer">
      Delete the {{ settings[owner]?.title }} drawer and all its navigation entries?
    </GomniumConfirmDialog>
    <div v-if="editingPoints" class="workspace" :inert="busy || !owner">
      <aside><h2>Frontend routes</h2><VTextField v-model="search" label="Find a route" density="compact" hide-details clearable @click:clear="search=''"/>
        <VBtn size="small" :variant="unusedOnly?'flat':'outlined'" :color="unusedOnly?'primary':undefined" :aria-pressed="unusedOnly" @click="unusedOnly=!unusedOnly">Unused only</VBtn>
        <div class="palette"><button v-for="r in matches" class="route-option" :class="{used:usage.has(r.key)}" :key="r.key" draggable="true" :disabled="preview" :title="'Add '+r.title" @dragstart="dragStart($event,'route:'+r.key)" @dragend="stop" @click="add('link',r.key)">
          <span>{{r.title}}<small>{{r.path}}</small><small>{{origin(r.key)}}<template v-if="usage.has(r.key)"> · Used in {{ [...usage.get(r.key)!].join(', ') }}</template></small></span><b aria-hidden="true">＋</b></button><p v-if="!matches.length">No matching routes.</p></div>
      </aside>
      <main><div class="bar"><h2>{{meta.title.trim() || 'New drawer'}} {{preview?'preview':'layout'}}</h2><VBtn variant="outlined" size="small" @click="preview=!preview">{{preview?'Edit layout':'Preview'}}</VBtn></div>
        <GomniumNavigationItems v-if="preview" :items="tree(null)" :rail="false" :active="selected" @select="selected=$event"/>
        <template v-else>
          <div class="tools"><VBtn v-for="kind in (['group','heading','divider'] as const)" :key="kind" size="small" variant="tonal" @click="add(kind)">＋ {{kind}}</VBtn></div>
          <div v-for="{node,depth} in visible" :key="node.id" class="entry" :class="{selected:selected===node.id,before:hover===node.id+'before',after:hover===node.id+'after',inside:hover===node.id+'inside'}" :style="{marginInlineStart:depth*16+'px'}" draggable="true" @dragstart="dragStart($event,node.id)" @dragend="stop" @dragover.prevent="hover=node.id+zone($event,node)" @drop.prevent.stop="rowDrop($event,node)">
            <span class="grip" aria-hidden="true">⠿</span><button v-if="node.kind==='group'" :aria-label="'Toggle '+node.title" :aria-expanded="!collapsed.includes(node.id)" @click="toggle(node.id)">{{collapsed.includes(node.id)?'▸':'▾'}}</button>
            <button class="choose" @click="selected=node.id"><VIcon v-if="node.icon && icons[node.icon]" :icon="icons[node.icon]" size="18"/><strong v-if="node.kind==='heading'">{{node.title}}</strong><span v-else-if="node.kind==='divider'" class="line" aria-label="Divider"/><span v-else>{{node.title}}</span></button>
          </div>
          <div class="drop" :class="{inside:hover==='root'}" @dragover.prevent="hover='root'" @drop.prevent="drop(null)">{{drag?'Drop at the end of the drawer':!rows.length?'Choose a route or add a group to start.':''}}</div>
        </template>
      </main>
      <aside v-if="!preview && active" class="properties"><h2>{{active.kind}} settings</h2>
        <VTextField v-if="active.kind!=='divider'" v-model="active.title" label="Navigation label" maxlength="120" density="compact" @update:model-value="active.titleKey=undefined"/>
        <VAutocomplete v-if="active.kind==='link' || active.kind==='group'" v-model="active.target" :items="routes" item-title="path" item-value="key" label="Frontend route" :clearable="active.kind==='group'" density="compact" @click:clear="active.target=''"/>
        <VSelect :model-value="active.parent || ''" :items="[{title:'None',value:''},...parents]" label="Parent group" density="compact" @update:model-value="draft=move(draft,active.id,$event||null)"/>
        <NavigationIconPicker v-if="active.kind==='link' || active.kind==='group'" v-model="active.icon" :icons="icons" label="Entry icon" />
        <div class="tools"><VBtn size="small" variant="outlined" :disabled="index<=0" @click="step(-1)">Move up</VBtn><VBtn size="small" variant="outlined" :disabled="index===siblings.length-1" @click="step(1)">Move down</VBtn></div>
        <VBtn color="error" variant="text" :disabled="draft.some(n=>n.parent===active?.id)" @click="removeActive">Remove entry</VBtn>
      </aside>
    </div>
    <footer v-if="editingPoints" class="editor-footer">
      <VBtn variant="outlined" :disabled="busy" @click="dirty ? confirmLeave=true : editingPoints=false">Back</VBtn>
      <div class="save-actions">
        <VBtn variant="text" :disabled="busy || !dirty" @click="load().catch(()=>toast?.error('Could not reload navigation.'))">Discard changes</VBtn>
        <VBtn color="primary" variant="flat" :disabled="busy || !dirty || invalid" :loading="busy" @click="save">Save</VBtn>
      </div>
    </footer>
    <GomniumConfirmDialog v-if="confirmLeave" v-model="confirmLeave" title="Discard navigation changes?" confirm-label="Discard changes" @confirm="selectOwner(owner); editingPoints=false">
      Your unsaved changes to this drawer will be lost.
    </GomniumConfirmDialog>
  </section>
</template>
<style scoped>
.bar,.tools,.entry,.choose{display:flex;align-items:center;gap:.5rem}.drawer-select{flex:1 1 14rem;max-width:22rem;margin-inline-end:auto}.workspace{display:grid;grid-template-columns:minmax(13rem,1fr) minmax(18rem,2fr) minmax(14rem,1fr);gap:1rem;align-items:start}.workspace>aside,.workspace>main{border:1px solid rgba(var(--v-border-color),var(--v-border-opacity));background:rgb(var(--v-theme-surface));border-radius:12px;padding:1rem;min-width:0}.workspace h2{font-size:1rem;margin:0 0 .75rem}.bar{justify-content:space-between;margin-bottom:1rem}.bar h2{margin:0}.tools{flex-wrap:wrap;margin-bottom:.75rem}.palette{max-height:60vh;overflow:auto;margin-top:.75rem}.palette button{display:flex;align-items:center;justify-content:space-between;width:100%;text-align:start;padding:.55rem;border-radius:6px}.palette small{display:block;opacity:.72;overflow-wrap:anywhere}.palette button:hover,.entry:hover{background:rgba(var(--v-theme-on-surface),.05)}.entry{min-height:40px;border:2px solid transparent;border-radius:5px;padding-inline:.35rem}.entry.selected{background:rgba(var(--v-theme-primary),.12);color:rgb(var(--v-theme-primary))}.choose{flex:1;align-self:stretch;text-align:start;min-width:0;overflow-wrap:anywhere}.grip{cursor:grab;opacity:.55}.line{height:1px;background:currentColor;opacity:.3;width:100%}.before{border-top-color:rgb(var(--v-theme-primary))}.after{border-bottom-color:rgb(var(--v-theme-primary))}.inside{outline:2px dashed rgb(var(--v-theme-primary));outline-offset:-2px}.drop{min-height:26px;font-size:.85rem;padding:.3rem}.properties h2{text-transform:capitalize}@media(max-width:1100px){.workspace{grid-template-columns:1fr 1.6fr}.properties{grid-column:1/-1}}@media(max-width:650px){.workspace{grid-template-columns:1fr}.palette{max-height:14rem}}
.editor-footer { position:sticky; bottom:0; z-index:1; display:flex; flex-wrap:wrap; align-items:center; gap:.5rem; margin-top:1rem; padding-block:.75rem; background:rgb(var(--v-theme-background)); }
.save-actions { margin-inline-start:auto; display:flex; gap:.5rem; align-items:center; }
.builder { contain:paint; padding:2px; }
.drawer-select label,.drawer-settings label { display:block; font-size:.8rem; margin-bottom:.25rem; }
.drawer-settings { display:grid; gap:.75rem; }
.drawer-settings > .v-btn { justify-self:start; }
.palette .route-option { background:rgb(var(--v-theme-surface)); color:rgb(var(--v-theme-on-surface)); cursor:grab; }
.palette .route-option.used { color:rgba(var(--v-theme-on-surface),.62); }
.palette .route-option:hover { background:rgba(var(--v-theme-primary),.08); }
.palette small { opacity:1; }
.palette + p,.builder aside > .v-btn { margin-top:.5rem; }
</style>
