<script setup lang="ts">
import {computed,onMounted,onScopeDispose,ref} from 'vue'
import {VAlert,VAutocomplete,VBtn,VCard,VCheckbox,VCombobox,VDataTable,VTextField,VTextarea} from 'vuetify/components'
import {GomniumDialog,useGomniumLocale,useGomniumNotifications,useTranslate,type Client} from '@gomnium/vue'
const props=defineProps<{client:Client}>()
type Language={tag:string;name:string;default:boolean;total:number;translated:number}
type Forms=Record<string,string>
type Entry={key:string;owner:string;source:Forms;value:Forms;missing:boolean}
type Data={languages:Language[];entries:Entry[];options:{name:string;tag:string}[];version:string}
const path='/api/administration/translations',t=useTranslate(),toast=useGomniumNotifications(),locale=useGomniumLocale()
const data=ref<Data>(),tag=ref(''),search=ref(''),missing=ref(false),busy=ref(false),error=ref('')
const dialog=ref<'language'|'edit'>(),entry=ref<Entry>(),forms=ref<Forms>({}),choice=ref(''),editVersion=ref('')
const lifetime=new AbortController()
onScopeDispose(()=>lifetime.abort())
async function refresh(){
  const result=await props.client.request<Data>(path+'?language='+encodeURIComponent(tag.value),{signal:lifetime.signal})
  data.value=result
  if(!tag.value) tag.value=result.languages.find(l=>l.default)?.tag || ''
}
async function run(action?:()=>Promise<unknown>){
  if(busy.value)return
  busy.value=true;error.value=''
  try{
    if(action){await action();dialog.value=undefined;toast?.success(t('ui.saved','Saved'));await locale?.select(locale.language.value,false)}
    await refresh()
  }catch{
    if(!lifetime.signal.aborted){error.value=t('admin.translation_error','Request failed. Refresh to see the saved catalog. If publication failed, retry Publish.');toast?.error(error.value)}
  }finally{busy.value=false}
}
onMounted(()=>run())
function post(suffix:string,body?:unknown){return props.client.request(path+suffix,{method:'POST',body,signal:lifetime.signal})}
const languages=computed(()=>data.value?.languages.map(l=>({tag:l.tag,label:l.name+' ('+l.tag+') · '+(l.total?Math.round(100*l.translated/l.total):0)+'%'})) || [])
const available=computed(()=>data.value?.options.filter(l=>!languages.value.some(x=>x.tag===l.tag)).map(l=>({title:l.name+' ('+l.tag+')',value:l.tag})) || [])
const visible=computed(()=>data.value?.entries.filter(row=>!missing.value || row.missing) || [])
function edit(row:Entry){entry.value=row;editVersion.value=data.value!.version;forms.value={...row.source,...row.value};dialog.value='edit'}
async function save(){
  if(dialog.value==='language'){
    const language=choice.value.trim()
    let name:string
    try{name=new Intl.DisplayNames([locale?.language.value || 'en'],{type:'language'}).of(language) || language}catch{error.value=t('admin.invalid_language','Enter a valid language tag.');return}
    await run(async()=>{await post('/languages',{tag:language,name});tag.value=language})
  }else if(entry.value){
    await run(()=>props.client.request(path,{method:'PUT',body:{language:tag.value,key:entry.value!.key,value:forms.value,version:editVersion.value},signal:lifetime.signal}))
  }
}
</script>
<template>
  <h1 class="mb-6">{{t('admin.translations','Translations')}}</h1>
  <VAlert v-if="error" type="error" class="mb-3">{{error}}</VAlert>
  <VCard variant="outlined" rounded="lg" class="bg-surface pa-4">
    <div class="d-flex align-center flex-wrap ga-3 mb-4">
      <VAutocomplete v-if="languages.length" v-model="tag" :disabled="busy" :items="languages" item-title="label" item-value="tag" :label="t('admin.language','Language')" hide-details @update:model-value="run()" />
      <VBtn color="primary" :disabled="busy" @click="run(()=>post('/sync'))">{{t('admin.sync','Sync sources')}}</VBtn>
      <VBtn v-if="languages.length" :disabled="busy" @click="choice='';dialog='language'">{{t('admin.add_language','Add language')}}</VBtn>
      <VBtn v-if="languages.length" :disabled="busy" @click="run(()=>post('/publish'))">{{t('admin.publish','Publish')}}</VBtn>
    </div>
    <template v-if="languages.length">
      <VTextField v-model="search" :label="t('ui.search','Search')" clearable hide-details />
      <VCheckbox v-model="missing" :label="t('admin.missing_only','Missing translations only')" hide-details />
      <VDataTable :items="visible" :search="search" :headers="[{key:'owner',title:t('admin.owner','Source group')},{key:'key',title:t('admin.message_key','Message key')},{key:'source.other',title:t('admin.source','Source')},{key:'value.other',title:t('admin.translation','Translation')},{key:'actions',title:t('ui.actions','Actions')}]">
        <template #item.actions="{item}"><VBtn :disabled="busy" variant="text" icon="$edit" :aria-label="t('ui.edit','Edit')+' '+item.key" @click="edit(item)" /></template>
      </VDataTable>
    </template>
    <p v-else-if="data">{{t('admin.sync_first','Sync sources to import the installed languages and messages.')}}</p>
  </VCard>
  <GomniumDialog v-if="dialog" :title="dialog==='language'?t('admin.add_language','Add language'):entry!.key" :model-value="true" :busy="busy" @close="dialog=undefined">
    <VCombobox v-if="dialog==='language'" v-model="choice" :items="available" :return-object="false" :label="t('admin.language_tag','Language or BCP 47 tag')" />
    <template v-else-if="entry"><div v-for="(_,form) in forms" :key="form"><p>{{entry.source[form]}}</p><VTextarea v-model="forms[form]" :label="String(form)" /></div></template>
    <template #actions><VBtn @click="dialog=undefined">{{t('ui.cancel','Cancel')}}</VBtn><VBtn color="primary" :disabled="busy || (dialog==='language' && !choice)" @click="save">{{t('ui.save','Save')}}</VBtn></template>
  </GomniumDialog>
</template>
