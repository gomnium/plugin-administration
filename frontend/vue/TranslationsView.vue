<script setup lang="ts">
import DeleteLanguage from './DeleteLanguage.vue'
import {computed,onMounted,onScopeDispose,ref} from 'vue'
import {VMenu,VList,VListItem,VIcon,VSelect,VExpansionPanels,VExpansionPanel,VExpansionPanelTitle,VExpansionPanelText,VProgressCircular,VTabs,VTab,VChip,VBtn,VCheckbox,VCombobox,VDataTable,VTextField,VTextarea} from 'vuetify/components'
import {GomniumNotice,GomniumDialog,useGomniumLocale,useGomniumNotifications,useTranslate,type Client} from '@gomnium/vue'
const props=defineProps<{client:Client}>()
type Language={tag:string;name:string;default:boolean;total:number;translated:number}
type Forms=Record<string,string>
type Entry={canSuggest:boolean;key:string;owner:string;origin:string;source:Forms;value:Forms;missing:boolean}
type ProviderSettings={provider:string;endpoint:string;username:string}
type Data={providerSettings:ProviderSettings;providers:string[];machineEnabled:boolean;languages:Language[];entries:Entry[];options:{name:string;tag:string}[];version:string}
const path='/api/administration/translations',t=useTranslate(),toast=useGomniumNotifications(),locale=useGomniumLocale()
const data=ref<Data>(),tag=ref(''),search=ref(''),missing=ref(false),tab=ref('common'),busy=ref(false)
const dialog=ref<'language'|'edit'>(),entry=ref<Entry>(),forms=ref<Forms>({}),choice=ref(''),editVersion=ref('')
const providerDialog=ref(false)
const config=ref({provider:'libretranslate',endpoint:'',username:'',password:'',apiKey:''})
const validEndpoint=computed(()=>{
  try {const u=new URL(config.value.endpoint);return ['http:','https:'].includes(u.protocol) && !!u.hostname && !u.username && !u.password && !u.search && !u.hash}
  catch{return false}
})
function configure(){
  const cfg=data.value?.providerSettings
  config.value={provider:cfg?.provider || 'libretranslate',endpoint:cfg?.endpoint || '',username:cfg?.username || '',password:'',apiKey:''}
  providerDialog.value=true
}
async function setProvider(remove=false){
  if(busy.value) return
  busy.value=true
  try{
    await props.client.request(path+'/provider',{method:'PUT',body:remove?{provider:''}:config.value,signal:lifetime.signal})
    providerDialog.value=false
    config.value.password='';config.value.apiKey=''
    await refresh()
    toast?.success(t('ui.saved','Saved'))
  }catch{if(!lifetime.signal.aborted)toast?.error(t('admin.provider_error','Could not save translation provider settings.'))}
  finally{busy.value=false}
}
const lifetime=new AbortController()
onScopeDispose(()=>lifetime.abort())
async function refresh(){
  const result=await props.client.request<Data>(path+'?language='+encodeURIComponent(tag.value),{signal:lifetime.signal})
  data.value=result

}
async function run(action?:()=>Promise<unknown>){
  if(busy.value)return
  busy.value=true
  try{
    if(action){await action();dialog.value=undefined;toast?.success(t('ui.saved','Saved'));await locale?.select(locale.language.value,false)}
    await refresh()
  }catch{
    if(!lifetime.signal.aborted) toast?.error(t('admin.translation_error','Could not update the translation editor. Reload and try again.'))
  }finally{busy.value=false}
}
onMounted(()=>run())
function post(suffix:string,body?:unknown){return props.client.request(path+suffix,{method:'POST',body,signal:lifetime.signal})}
const available=computed(()=>data.value?.options.filter(l=>!data.value?.languages.some(x=>x.tag===l.tag)).map(l=>({title:l.name+' ('+l.tag+')',value:l.tag})) || [])
const categoryNames=computed(()=>({
  common:t('admin.origin_common','Common'),application:t('admin.origin_application','Application'),
  plugin:t('admin.origin_plugin','Plugin'),model:'ORM',controller:t('admin.origin_controller','Controller'),
  system:t('admin.origin_system','Framework'),
}))
function category(row:Entry){return row.owner==='common'?'common':row.origin}
function owner(row:Entry){
  const [prefix,resource]=row.key.split('.')
  if(row.origin==='application') return prefix==='grids' && resource ? resource : prefix
  return row.owner
}
const filtered=computed(()=>{
  const query=(search.value || '').trim().toLocaleLowerCase()
  return (data.value?.entries || []).filter(row=>(!missing.value || row.missing) && (!query ||
    [row.key,row.owner,...Object.values(row.source),...Object.values(row.value)].some(text=>text.toLocaleLowerCase().includes(query))))
})
const tabs=computed(()=>Object.entries(categoryNames.value).filter(([id])=>filtered.value.some(row=>category(row)===id)))
const activeTab=computed(()=>tabs.value.some(([id])=>id===tab.value)?tab.value:tabs.value[0]?.[0])
const groups=computed(()=>{
  const grouped=new Map<string,Entry[]>()
  for(const row of filtered.value){
    if(category(row)!==activeTab.value) continue
    const name=owner(row)
    if(!grouped.has(name)) grouped.set(name,[])
    grouped.get(name)!.push(row)
  }
  return Array.from(grouped).sort(([a],[b])=>a.localeCompare(b))
})
function percent(l:Language){return l.total?Math.round(100*l.translated/l.total):0}
async function openLanguage(value:unknown){
  if(busy.value) return
  tag.value=typeof value==='string'?value:''
  search.value='';tab.value='common'
  if(tag.value){data.value={...data.value!,entries:[]};await run()}
}
const bulkSaved=ref<number|null>(null)
async function fillLanguage(){
  if(!tag.value || busy.value) return
  busy.value=true
  bulkSaved.value=0
  let next='',failed=0
  try{
    do{
      const result=await props.client.request<{next:string;saved:number;failed:number}>(path+'/fill',{
        method:'POST',body:{language:tag.value,after:next},signal:lifetime.signal,
      })
      bulkSaved.value+=result.saved;failed+=result.failed;next=result.next
    }while(next && !lifetime.signal.aborted)
    await locale?.select(locale.language.value,false)
    if(failed) toast?.error(t('admin.auto_failed','Messages needing manual translation')+' · '+failed)
    else toast?.success(t('admin.auto_saved','Translations saved')+' · '+bulkSaved.value)
  }catch{
    if(!lifetime.signal.aborted) toast?.error(t('admin.auto_interrupted','Auto-translation stopped. Saved translations are kept. Check the provider and try again.'))
  }finally{
    try{if(!lifetime.signal.aborted) await refresh()}catch{if(!lifetime.signal.aborted) toast?.error(t('admin.translation_error','Could not refresh the translations.'))}
    bulkSaved.value=null;busy.value=false
  }
}
function edit(row:Entry){entry.value=row;editVersion.value=data.value!.version;forms.value=Object.fromEntries(Object.keys({...row.source,...row.value}).map(key=>[key,row.value[key] || '']));dialog.value='edit'}
async function suggest(){
  if(!entry.value || busy.value) return
  busy.value=true
  try {
    forms.value=await props.client.request<Forms>(path+'/suggest',{method:'POST',body:{key:entry.value.key,language:tag.value,version:editVersion.value},signal:lifetime.signal})
  } catch {
    if(!lifetime.signal.aborted) toast?.error(t('admin.suggestion_failed','Could not translate this message. Check the provider and language pair.'))
  } finally {busy.value=false}
}
async function save(){
  if(dialog.value==='language'){
    const language=(choice.value || '').trim()
    let name:string
    try{name=new Intl.DisplayNames([locale?.language.value || 'en'],{type:'language'}).of(language) || language}catch{toast?.error(t('admin.invalid_language','Enter a valid language tag.'));return}
    await run(async()=>{await post('/languages',{tag:language,name});tag.value=language})
  }else if(entry.value){
    await run(()=>props.client.request(path,{method:'PUT',body:{language:tag.value,key:entry.value!.key,value:forms.value,version:editVersion.value},signal:lifetime.signal}))
  }
}
</script>
<template>
  <div class="gm-translations">
    <div class="d-flex align-center justify-space-between">
    <VBtn color="primary" :disabled="busy || !data" @click="choice='';dialog='language'">{{t('admin.add_language','Add language')}}</VBtn>
      <VMenu location="bottom end"><template #activator="{props}">
        <VBtn v-bind="props" icon variant="text" :disabled="busy || !data" :aria-label="t('admin.page_settings')"><VIcon size="30" icon="svg:M12,16A2,2 0 1,1 12,20A2,2 0 1,1 12,16M12,10A2,2 0 1,1 12,14A2,2 0 1,1 12,10M12,4A2,2 0 1,1 12,8A2,2 0 1,1 12,4Z" /></VBtn>
      </template><VList density="compact"><VListItem :title="t('admin.provider','Translation provider')" @click="configure" /></VList></VMenu>
    </div>
    <GomniumNotice v-if="data && !data.machineEnabled">{{t('admin.manual_translation','Manual translation is available. Add a translation provider in settings to enable auto-translation.')}}</GomniumNotice>
    <VExpansionPanels :model-value="tag" variant="accordion" flat @update:model-value="openLanguage">
      <VExpansionPanel v-for="l in data?.languages" :key="l.tag" :value="l.tag" class="language-panel">
        <VExpansionPanelTitle :disabled="busy">
          <span class="language-summary">
            <span class="language-name">{{l.name}}</span>
            <VChip size="small" variant="tonal">{{l.tag}}</VChip>
          </span>
          <VProgressCircular class="completion" color="primary" :model-value="percent(l)" :size="44" :width="3"
            :title="l.translated+' / '+l.total" :aria-label="l.translated+' / '+l.total">{{percent(l)}}%</VProgressCircular>
        </VExpansionPanelTitle>
        <VExpansionPanelText v-if="tag===l.tag">
          <div class="editor-tools">
            <VTextField v-model="search" class="message-search" density="compact" variant="outlined" :label="t('ui.search','Search')" clearable hide-details />
            <VCheckbox v-model="missing" density="compact" :label="t('admin.missing_only','Missing translations only')" hide-details />
            <VBtn v-if="data?.machineEnabled && !l.default" variant="tonal" color="primary" class="bulk-button"
              :disabled="busy || !data.entries.some(row=>row.missing && row.canSuggest)" @click="fillLanguage">
              {{t('admin.auto_language','Auto-translate language')}}<span v-if="bulkSaved!==null">&nbsp;· {{bulkSaved}}</span>
            </VBtn>
          </div>
          <VTabs v-if="tabs.length" :model-value="activeTab" color="primary" show-arrows @update:model-value="tab=String($event)">
            <VTab v-for="[id,label] in tabs" :key="id" :value="id">{{label}}</VTab>
          </VTabs>
          <VExpansionPanels :key="l.tag+'-'+activeTab" variant="accordion" flat>
            <VExpansionPanel v-for="[name,rows] in groups" :key="name" :value="name" class="owner-panel">
              <VExpansionPanelTitle><strong>{{name}}</strong><span class="group-count">{{rows.length}}</span></VExpansionPanelTitle>
              <VExpansionPanelText>
                <VDataTable :items="rows" density="compact" :hide-default-footer="rows.length<=10"
                  :headers="[{key:'key',title:'ID'},{key:'source.other',title:t('admin.source','Source')},{key:'value.other',title:t('admin.translation','Translation')}]">
                  <template #item.key="{item}"><span class="message-key">{{item.key}}</span></template>
                  <template #item.value.other="{item}">
                    <div class="translation-cell">
                      <span>{{item.value.other || '—'}}</span>
                      <VBtn :disabled="busy" variant="text" icon size="small"
                        :aria-label="t('ui.edit','Edit')+' '+item.key" @click="edit(item)">
                        <VIcon icon="$edit" size="16" />
                      </VBtn>
                    </div>
                  </template>
                </VDataTable>
              </VExpansionPanelText>
            </VExpansionPanel>
          </VExpansionPanels>
          <p v-if="!busy && !groups.length" class="py-4">{{t('admin.no_messages','No matching messages.')}}</p>
          <div v-if="!l.default" class="d-flex justify-end mt-4">
            <DeleteLanguage :client="props.client" :name="l.name" :tag="l.tag" :version="data!.version" />
          </div>
        </VExpansionPanelText>
      </VExpansionPanel>
    </VExpansionPanels>
  </div>
  <GomniumDialog v-if="providerDialog" :model-value="true" :title="t('admin.provider','Translation provider')" :busy="busy" @close="providerDialog=false">
    <VSelect v-model="config.provider" :items="data?.providers" :label="t('admin.provider','Translation provider')" />
    <VTextField v-model.trim="config.endpoint" :label="t('admin.provider_endpoint','API endpoint')" placeholder="https://translate.example.org/translate" :error="!!config.endpoint && !validEndpoint" />
    <VTextField v-model.trim="config.username" :label="t('monitor.username','Username')" autocomplete="off" />
    <VTextField v-model="config.password" type="password" :label="t('monitor.password','Password')" autocomplete="new-password" />
    <VTextField v-model="config.apiKey" type="password" :label="t('keys.key','API key')" autocomplete="new-password" />
    <p class="text-body-small">{{t('admin.provider_credentials','Credentials are optional. Leave secrets blank to keep them for the same endpoint and username.')}}</p>
    <template #actions>
      <VBtn v-if="data?.machineEnabled" color="error" :disabled="busy" @click="setProvider(true)">{{t('ui.remove','Remove')}}</VBtn>
      <VBtn :disabled="busy" @click="providerDialog=false">{{t('ui.cancel','Cancel')}}</VBtn>
      <VBtn color="primary" :disabled="busy || !validEndpoint || (!config.username && !!config.password)" @click="setProvider()">{{t('ui.save','Save')}}</VBtn>
    </template>
  </GomniumDialog>
  <GomniumDialog v-if="dialog" :title="dialog==='language'?t('admin.add_language','Add language'):entry!.key" :model-value="true" :busy="busy" @close="dialog=undefined">
    <VCombobox v-if="dialog==='language'" v-model="choice" :items="available" :return-object="false" :label="t('admin.language_tag','Language or BCP 47 tag')" />
    <template v-else-if="entry"><div v-for="(_,form) in forms" :key="form"><p>{{entry.source[form]}}</p><VTextarea :readonly="busy" v-model="forms[form]" :label="String(form)" /></div></template>
    <template #actions><VBtn v-if="dialog==='edit' && data?.machineEnabled && entry?.canSuggest" :disabled="busy" @click="suggest">{{t('admin.auto_translate','Auto-translate')}}</VBtn><VBtn :disabled="busy" @click="dialog=undefined">{{t('ui.cancel','Cancel')}}</VBtn><VBtn color="primary" :disabled="busy || (dialog==='language' && !choice)" @click="save">{{t('ui.save','Save')}}</VBtn></template>
  </GomniumDialog>
</template>

<style scoped>
.gm-translations { display:grid; gap:1rem; }
.gm-translations > .v-btn { justify-self:start; }
.language-panel { background:rgb(var(--v-theme-surface)); border:1px solid rgba(var(--v-border-color),.15); border-radius:.75rem !important; }
.language-panel + .language-panel { margin-top:.65rem; }
.language-summary { flex:1 1 0; min-width:0; display:flex; align-items:center; }
.language-name { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; font-size:1rem; font-weight:650; margin-inline-end:.65rem; }
.completion { flex:none; margin-inline:.75rem 1rem; font-size:.72rem; font-weight:650; }
.editor-tools { display:flex; flex-wrap:wrap; align-items:center; gap:.75rem; margin-block:1rem .5rem; }
.message-search { flex:1 1 14rem; max-width:24rem; }
.bulk-button { margin-inline-start:auto; }
.owner-panel { border-block-start:1px solid rgba(var(--v-border-color),.15); }
.group-count { color:rgba(var(--v-theme-on-surface),.72); }
.group-count { margin-inline-start:.6rem; }
.message-key, .translation-cell span { overflow-wrap:anywhere; }
.translation-cell { display:flex; align-items:center; justify-content:space-between; gap:.5rem; }
</style>
