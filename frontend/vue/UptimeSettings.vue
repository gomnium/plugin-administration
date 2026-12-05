<script setup lang="ts">
import {computed,ref} from 'vue'
import {VAlert,VBtn,VCheckbox,VTooltip,VSelect,VTextField,VTextarea} from 'vuetify/components'
import {GomniumDialog,useTranslate,type Client} from '@gomnium/vue'
const props=defineProps<{client:Client}>(),emit=defineEmits<{saved:[]}>(),t=useTranslate()
import { blank, fieldErrors, type Check } from './uptimeForm.js'
type Document={revision:string;check:Check;hasBody?:boolean;hasQuery?:boolean;hasPassword?:boolean}
const savedSecrets=ref<Pick<Document,'hasBody'|'hasQuery'|'hasPassword'>>({})
const clearBody=ref(false),clearQuery=ref(false),clearPassword=ref(false)
const endpoint='/api/settings/uptime/checks/grid',protocols=['ping','http','https','sftp','smtp','postgresql','mysql','mariadb','sqlserver']
const revision=ref(''),original=ref<Check>(),draft=ref(blank()),dialog=ref(false),busy=ref(false),error=ref('')
const duplicate=ref<string>(),ready=ref(false)
const host=ref(''),port=ref<number|null>(null)
const defaultPorts:Record<string,number>={sftp:22,smtp:25,mysql:3306,mariadb:3306,postgresql:5432,sqlserver:1433}
function readAddress(){
 const match=/^(?:\[([^\]]+)\]|([^:]+)):(\d+)$/.exec(draft.value.Target)
 host.value=match?(match[1]??match[2]):''
 port.value=match?Number(match[3]):defaultPorts[draft.value.Kind]??null
}
const database=computed(()=>['postgresql','mysql','mariadb','sqlserver'].includes(draft.value.Kind))
const web=computed(()=>['http','https'].includes(draft.value.Kind))
const errors=computed(()=>{
 const fields=fieldErrors(draft.value,host.value,port.value,original.value?[original.value]:[])
 if(duplicate.value===draft.value.Name)fields.Name=t('monitor.duplicate_name','This name is already in use.')
 if(rejectedHost.value && hostInput.value===rejectedHost.value) fields[draft.value.Kind==='ping'?'Target':'host']=t('monitor.invalid_host','Enter a hostname or IP address.')
 return fields
})
const touched = ref(new Set<string>())
const rejectedHost = ref('')
const hostInput = computed(() => draft.value.Kind === 'ping' ? draft.value.Target : host.value)
const folderIds = new WeakMap<object, number>()
let nextFolderId = 0
function folderId(folder: object) {
 if (!folderIds.has(folder)) folderIds.set(folder, ++nextFolderId)
 return folderIds.get(folder)!
}
function field(key: string, interactionKey = key) {
 return {
  errorMessages: touched.value.has(interactionKey) ? errors.value[key] : undefined,
  'onUpdate:modelValue': () => touched.value.add(interactionKey),
 }
}
const invalid=computed(()=>Object.keys(errors.value).length>0)
async function open(id=''){
 savedSecrets.value={};clearBody.value=clearQuery.value=clearPassword.value=false
 touched.value.clear();rejectedHost.value=''
 dialog.value=true;error.value='';duplicate.value=undefined;revision.value='';original.value=undefined
 draft.value=blank();readAddress();ready.value=!id
 if(!id)return
 busy.value=true
 try{
   const doc=await props.client.request<Document>(endpoint+'/edit/id/'+encodeURIComponent(id))
   savedSecrets.value={hasBody:doc.hasBody,hasQuery:doc.hasQuery,hasPassword:doc.hasPassword}
   revision.value=doc.revision;original.value=doc.check
   draft.value={...doc.check,Folders:(doc.check.Folders??[]).map(f=>({...f}))}
   readAddress();ready.value=true
 }catch{error.value=t('monitor.config_unavailable','Could not load check settings.')}
 finally{busy.value=false}
}
defineExpose({open})
function importConnection(value:string){
  if(!value)return
  try{
    const u=new URL(value)
    const aliases:Record<string,string[]>={mysql:['mysql:'],mariadb:['mysql:','mariadb:'],postgresql:['postgres:','postgresql:'],sqlserver:['sqlserver:']}
    if(!aliases[draft.value.Kind]?.includes(u.protocol) || !u.hostname || u.search || u.hash)throw Error()
    const port=u.port || ({mysql:'3306',mariadb:'3306',postgresql:'5432',sqlserver:'1433'}[draft.value.Kind])
    Object.assign(draft.value,{Target:u.hostname+':'+port,User:decodeURIComponent(u.username),Password:decodeURIComponent(u.password),Database:decodeURIComponent(u.pathname.slice(1))})
    readAddress();error.value=''
  }catch{error.value=t('monitor.invalid_uri','Use scheme://user:password@host:port/database.')}
}
function kindChanged(){
 touched.value=new Set([...touched.value].filter(key=>['Name','Heartbeat','IdleInterval','Timeout','Retries'].includes(key)));rejectedHost.value=''
 Object.assign(draft.value,{Target:'',Password:'',User:'',Database:'',Query:'',HostKey:'',Body:'',Method:'GET',ContentType:'',Folders:[]});readAddress()
}
async function save(){
 if(invalid.value || !ready.value || busy.value)return
 if(draft.value.Kind in defaultPorts){
  const h=host.value.trim().replace(/^\[|\]$/g,'')
  draft.value.Target=(h.includes(':')?'['+h+']':h)+':'+(port.value??'')
 }
 busy.value=true;error.value=''
 try{
  const id=draft.value.ID
  await props.client.request(id?endpoint+'/edit/id/'+encodeURIComponent(id):endpoint+'/create',{method:id?'PATCH':'POST',body:{revision:revision.value,check:draft.value, ...(clearQuery.value ? {clearQuery:true} : {}), ...(clearBody.value ? {clearBody:true} : {}), ...(clearPassword.value ? {clearPassword:true} : {})}})
  dialog.value=false;emit('saved')
 }catch(e){
 if((e as Error).message==='invalid_check_hostname'){rejectedHost.value=hostInput.value;touched.value.add(draft.value.Kind==='ping'?'Target':'host');return}
 if((e as Error).message==='administration_key_required'){error.value=t('monitor.key_required');return}
 if((e as Error).message==='duplicate_check_name'){duplicate.value=draft.value.Name;return}
 error.value=(e as {status?:number}).status===409?t('monitor.config_conflict','Settings changed. Reopen this menu to load the latest version.'):t('monitor.config_invalid','Could not save the check.')}
 finally{busy.value=false}
}
</script>
<template>
 <GomniumDialog v-if="dialog" :model-value="true" :title="draft.ID?t('ui.edit','Edit')+' · '+draft.Name:t('monitor.add_check','Add check')"  :width="660" :busy="busy" @close="dialog=false">
  <VAlert v-if="error" type="error" class="mb-3">{{error}}</VAlert>
  <div v-if="ready" class="d-flex flex-column ga-2">
   <VTextField variant="outlined" v-model="draft.Name" v-bind="field('Name')" :label="t('monitor.name','Name')" />
   <VSelect v-model="draft.Kind" :items="protocols" :label="t('monitor.protocol','Protocol')" @update:model-value="kindChanged"/>
   <VTextField variant="outlined" v-if="database" :model-value="''" type="password" autocomplete="off" :label="t('monitor.import_uri','Paste connection URI (optional)')" @paste.prevent="importConnection($event.clipboardData?.getData('text') || '')"/>
   <VTextField variant="outlined" v-if="web || draft.Kind==='ping'" v-model="draft.Target" v-bind="field('Target')" :label="web?'URL':t('monitor.host','Hostname or IP')" :placeholder="web?draft.Kind+'://…':undefined"/>
   <div v-else class="d-flex flex-wrap ga-2"><VTextField variant="outlined" v-model="host" v-bind="field('host')" :label="t('monitor.host','Hostname or IP')"/><VTextField variant="outlined" v-model.number="port" v-bind="field('port')" type="number" min="1" max="65535" label="Port"/></div>
   <template v-if="database || draft.Kind==='sftp'">
    <VTextField variant="outlined" v-model="draft.User" v-bind="field('User')" autocomplete="off" :label="t('monitor.username','Username')"/>
    <VTextField variant="outlined" v-model="draft.Password" v-bind="field('Password')" autocomplete="new-password" type="password" :label="t('monitor.password','Password')" :hint="draft.ID?t('monitor.keep_password','Leave blank to keep the password for this connection.'):undefined" persistent-hint/>
   </template>
   <template v-if="database">
    <VCheckbox v-if="savedSecrets.hasPassword" v-model="clearPassword" :label="t('monitor.remove_password')" hide-details/>
    <VTextField variant="outlined" v-model="draft.Database" v-bind="field('Database')" :label="t('monitor.database')"/>
    <VTextField variant="outlined" v-model="draft.Query" v-bind="field('Query')" :label="t('monitor.query','Health query')" placeholder="SELECT 1" hint="SELECT 1 / SELECT COUNT(*) FROM schema.table" persistent-hint/>
   </template>
   <template v-if="web">
    <VAlert v-if="savedSecrets.hasBody || savedSecrets.hasQuery" type="info" variant="tonal">{{t('monitor.hidden_http')}}</VAlert>
    <VCheckbox v-if="savedSecrets.hasQuery" v-model="clearQuery" :label="t('monitor.remove_query')" hide-details/>
    <VCheckbox v-if="savedSecrets.hasBody" v-model="clearBody" :label="t('monitor.remove_body')" hide-details/>
    <VSelect v-model="draft.Method" :items="['GET','HEAD','POST','PUT','PATCH']" label="HTTP method" @update:model-value="draft.Body='';draft.ContentType=''"/>
    <template v-if="!['GET','HEAD'].includes(draft.Method)"><VSelect v-model="draft.ContentType" :items="['application/json','application/x-www-form-urlencoded','text/plain']" label="Content-Type"/>
     <VTextarea variant="outlined" v-model="draft.Body" v-bind="field('Body')" :label="t('monitor.body','Request body')"/></template>
   </template>
   <template v-if="draft.Kind==='sftp'">
    <VTextField variant="outlined" v-model="draft.HostKey" v-bind="field('HostKey')" :label="t('monitor.fingerprint','Server host key fingerprint')" placeholder="SHA256:…"/>
    <div v-for="(folder,i) in draft.Folders" :key="folderId(folder)" class="d-flex align-center ga-2">
     <VTextField variant="outlined" v-model="folder.Path" v-bind="field('folder'+i+'Path', 'row'+folderId(folder)+'Path')" :label="t('monitor.folder','Folder')"/>
     <VTextField variant="outlined" :model-value="folder.MaxFiles" v-bind="field('folder'+i+'MaxFiles', 'row'+folderId(folder)+'MaxFiles')" type="number" min="0" :label="t('monitor.max_files','File count limit')" @update:model-value="v=>folder.MaxFiles=v===''||v==null?null:Number(v)"/>
     <VTextField variant="outlined" :model-value="folder.MaxAgeMinutes" v-bind="field('folder'+i+'MaxAgeMinutes', 'row'+folderId(folder)+'MaxAgeMinutes')" type="number" min="1" :label="t('monitor.max_age','Age limit (min)')" @update:model-value="v=>folder.MaxAgeMinutes=v===''||v==null?null:Number(v)"/>
     <VBtn icon="$close" variant="text" :aria-label="t('monitor.remove_folder','Remove folder')" @click="draft.Folders.splice(i,1)"/>
    </div>
    <VBtn variant="outlined" color="primary" class="align-self-start" prepend-icon="$plus" @click="draft.Folders.push({Path:'',MaxFiles:null,MaxAgeMinutes:null})">{{t('monitor.add_folder','Add folder')}}</VBtn>
   </template>
   <VTextField variant="outlined" v-model.number="draft.Heartbeat" v-bind="field('Heartbeat')" type="number" min="5" :label="t('monitor.heartbeat','Heartbeat while viewed (seconds)')"/>
   <VTextField variant="outlined" v-model.number="draft.IdleInterval" v-bind="field('IdleInterval')" type="number" min="0" :label="t('monitor.idle_interval','Heartbeat while idle (seconds, 0 = off)')"/>
   <VTextField variant="outlined" v-model.number="draft.Timeout" v-bind="field('Timeout')" type="number" min="1" max="120" :label="t('monitor.timeout','Timeout (seconds)')"/>
   <VTextField variant="outlined" v-model.number="draft.Retries" v-bind="field('Retries')" type="number" min="0" max="20" :label="t('monitor.retries','Retries before reporting down')"/>
  </div>
  <template #actions>
   <VBtn :disabled="busy" @click="dialog=false">{{t('ui.cancel','Cancel')}}</VBtn>
   <VTooltip :disabled="!invalid" :text="Object.values(errors)[0]">
    <template #activator="{props:tip}"><span v-bind="tip" :tabindex="invalid?0:undefined">
     <VBtn color="primary" :disabled="invalid || !ready || busy" @click="save">{{t('ui.save','Save')}}</VBtn>
    </span></template>
   </VTooltip>
  </template>
 </GomniumDialog>
</template>
