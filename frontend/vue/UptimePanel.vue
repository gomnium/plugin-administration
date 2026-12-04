<script setup lang="ts">
import {computed,onMounted,onBeforeUnmount,ref} from 'vue'
import {VAlert,VChip,VBtn,VTooltip} from 'vuetify/components'
import {GomniumGrid,gridSource,useGomniumNotifications,useGomniumDateFormat,useTranslate,type GridSchema,type Client,type ActionContext} from '@gomnium/vue'
import MonitoringMetric from './MonitoringMetric.vue'
import RunningDot from './RunningDot.vue'
import UptimeSettings from './UptimeSettings.vue'
import {monitoringSource,type UptimeResult} from './monitoring.js'

const props=defineProps<{client:Client;compact?:boolean}>()
const emit=defineEmits<{openUptime:[]}>()
const jobStatus=ref('unavailable')
const rows=ref<UptimeResult[]>([]),failed=ref(false)
const t=useTranslate(),date=useGomniumDateFormat(),source=monitoringSource(props.client)
const editor=ref<InstanceType<typeof UptimeSettings>>(),grid=ref<InstanceType<typeof GomniumGrid>>()
const base='/api/settings/uptime/checks'
const gridPath=base+'/grid'
const table={...gridSource(props.client,{id:'uptime_checks',base:gridPath,routes:{
 'uptime_checks.delete':{method:'DELETE',path:row=>gridPath+'/delete/id/'+encodeURIComponent(row.key!)}
}}),schema:(signal?:AbortSignal)=>props.client.request<GridSchema>(gridPath+'/table',{signal})}
const handlers={create:()=>editor.value?.open(),edit:({row}:ActionContext)=>editor.value?.open(row!.key!)}
const byID=computed(()=>new Map(rows.value.map(row=>[row.id,row])))
const up=computed(()=>rows.value.filter(row=>row.status==='up').length)
const down=computed(()=>rows.value.filter(row=>row.status==='down').length)
const latest=computed(()=>rows.value.reduce((max,row)=>row.checkedAt && row.checkedAt>max?row.checkedAt:max,''))
const colors={up:'success',down:'error',retrying:'warning',backlog:'warning',pending:undefined}
const tab=ref('statistics')
const toast=useGomniumNotifications()
const saving=ref(false)
const incident=computed(()=>rows.value.filter(r=>r.lastDowntime && !r.acknowledged)
 .sort((a,b)=>Date.parse(b.lastDowntime!.started)-Date.parse(a.lastDowntime!.started))[0])
async function acknowledge(row:UptimeResult){
 if(saving.value || !row.lastDowntime)return
 saving.value=true
 try{
  await props.client.request('/api/settings/uptime/'+encodeURIComponent(row.id)+'/acknowledge',{method:'POST',body:{started:row.lastDowntime.started}})
  await poll()
 }catch{toast?.error(t('monitor.ack_failed','Could not acknowledge downtime.'));await poll()}
 finally{saving.value=false}
}
let timer:ReturnType<typeof setInterval>, current:AbortController|undefined
async function poll(){
 if(document.hidden)return
 current?.abort()
 const req=new AbortController();current=req
 try{
  if(props.compact){
   const summary=await source.uptimeSummary(req.signal)
   if(!req.signal.aborted){rows.value=summary.checks;jobStatus.value=summary.jobStatus}
  }else{
   const checks=await source.uptime(req.signal)
   if(!req.signal.aborted)rows.value=checks
  }
  if(!req.signal.aborted)failed.value=false
 }catch{if(!req.signal.aborted){failed.value=true;jobStatus.value='unavailable'}}
 finally{if(current===req)current=undefined}
}
async function saved(){await Promise.all([grid.value?.refresh(),poll()])}
onMounted(()=>{void poll();timer=setInterval(()=>{if(!current)void poll()},10000);document.addEventListener('visibilitychange',poll)})
onBeforeUnmount(()=>{clearInterval(timer);current?.abort();document.removeEventListener('visibilitychange',poll)})
</script>
<template>
 <VAlert v-if="failed" type="error" variant="tonal">{{t('monitor.unavailable')}}</VAlert>
 <MonitoringMetric v-if="compact && rows.length" :title="t('monitor.uptime','Uptime')"
  icon="svg:M2 11h4l3-7 5 14 2-7h6v2h-4.5L14 23 9 9l-1.7 4H2z"
  :value="rows.length" :label="t('monitor.checks','Configured checks')" :ratio="up / rows.length"
  :gauge-label="t('monitor.uptime_up','Up') + ' / ' + t('monitor.checks','Configured checks')"
  class="gm-uptime-card" :alternate-active="tab==='heartbeats'">
  <template #badge>
   <VChip tag="button" type="button" variant="tonal" size="small"
     :color="jobStatus==='running'?'success':jobStatus==='unavailable'?'warning':'error'"
     :title="t('monitor.uptime','Uptime')" :aria-label="t('monitor.uptime','Uptime')+' · '+t('monitor.'+jobStatus)"
     @click="emit('openUptime')">
     <RunningDot v-if="jobStatus === 'running'" />{{t('monitor.'+jobStatus)}}
   </VChip>
  </template>
  <template #alternate>
   <div class="gm-history" v-for="row in rows" :key="row.id">
    <div class="gm-history-label"><b>{{row.name}}</b><small>{{row.kind.toUpperCase()}}</small></div>
    <div v-if="row.history?.length" class="gm-beats">
     <VTooltip v-for="beat in row.history" :key="beat.at" open-on-click
       :text="[date(beat.at,'datetime'),t(beat.mode==='idle'?'monitor.idle_mode':'monitor.live',beat.mode),t('monitor.uptime_'+beat.status,beat.status)].join(' · ')">
      <template #activator="{props:tip}"><button v-bind="tip" type="button" class="gm-beat" :class="'gm-beat-'+beat.status"
       :aria-label="[row.name,date(beat.at,'datetime'),t(beat.mode==='idle'?'monitor.idle_mode':'monitor.live',beat.mode),t('monitor.uptime_'+beat.status,beat.status)].join(' · ')" /></template>
     </VTooltip>
    </div>
    <small v-else>{{t('monitor.awaiting_heartbeat','Awaiting first heartbeat')}}</small>
    <small v-if="row.lastDowntime">{{t('monitor.last_downtime','Last downtime')}} · {{date(row.lastDowntime.started,'datetime')}}</small>
   </div>
  </template>
  <dt>{{t('monitor.uptime_up','Up')}}</dt><dd>{{up}}</dd>
  <dt>{{t('monitor.uptime_down','Down')}}</dt><dd :class="{'text-error':down}">{{down}}</dd>
  <template v-for="status in (['pending','retrying','backlog'] as const)" :key="status"><template v-if="rows.some(r=>r.status===status)">
   <dt>{{t('monitor.uptime_'+status,status)}}</dt><dd>{{rows.filter(r=>r.status===status).length}}</dd>
  </template></template>
  <template #footer>
  <aside v-if="incident?.lastDowntime" class="gm-incident">
   <div class="gm-history-label"><b>{{t('monitor.last_downtime','Last downtime')}}</b>
    <VChip size="x-small" :color="incident.lastDowntime.recovered?'success':'error'">{{incident.lastDowntime.recovered?t('monitor.recovered','Recovered'):t('monitor.uptime_down','Down')}}</VChip></div>
   <b>{{incident.name}}</b>
   <time :datetime="incident.lastDowntime.started">{{date(incident.lastDowntime.started,'datetime')}}</time>
   <small v-if="incident.lastDowntime.recovered">{{t('monitor.recovered','Recovered')}} · {{date(incident.lastDowntime.recovered,'datetime')}}</small>
   <VBtn size="small" variant="text" :loading="saving" @click="acknowledge(incident)">{{t('monitor.acknowledge','Acknowledge')}}</VBtn>
  </aside>
  <time v-if="latest" class="checked" :datetime="latest">{{t('monitor.checked','Last checked')}} · {{date(latest,'datetime')}}</time>
  <div class="gm-page-dots" role="group" :aria-label="t('monitor.uptime')">
   <VBtn v-for="page in (['statistics','heartbeats'] as const)" :key="page" icon variant="text" size="32"
     :aria-label="t('monitor.'+page)" :title="t('monitor.'+page)" :aria-pressed="tab===page" @click="tab=page">
    <span class="gm-page-dot" aria-hidden="true" />
   </VBtn>
  </div>
  </template>
 </MonitoringMetric>
 <template v-if="!compact">
  <GomniumGrid ref="grid" :source="table" :handlers="handlers" :delete-message="row=>String(row.values.name)" @deleted="poll">
   <template #cell-status="{row}"><VChip v-if="byID.get(row.key!)" size="small" variant="tonal" :color="colors[byID.get(row.key!)!.status]">{{t('monitor.uptime_'+byID.get(row.key!)!.status,byID.get(row.key!)!.status)}}</VChip><span v-else>—</span></template>
   <template #cell-checked="{row}">{{date(byID.get(row.key!)?.checkedAt,'datetime')}}</template>
   <template #cell-duration="{row}">{{byID.get(row.key!)?.checkedAt ? byID.get(row.key!)!.durationMs+' ms':'—'}}</template>
   <template #cell-folders="{row}"><div v-for="f in byID.get(row.key!)?.folders" :key="f.path">{{f.path}} · {{f.files}}<span v-if="f.maxFiles!=null"> / {{f.maxFiles}}</span><span v-if="f.files"> · {{t('monitor.oldest','Oldest')}} {{f.oldestMinutes}} min</span></div></template>
   <template #empty>{{t('monitor.no_checks','No uptime checks configured.')}}</template>
  </GomniumGrid>
  <UptimeSettings ref="editor" :client="client" @saved="saved"/>
 </template>
</template>
<style scoped>
.gm-uptime-card { display:flex; flex-direction:column; }
.gm-page-dots { display:flex; justify-content:center; margin-top:auto; padding-top:.35rem; }
.gm-page-dot { width:8px; height:8px; border-radius:50%; background:rgba(var(--v-theme-on-surface),.35); }
[aria-pressed="true"] .gm-page-dot { background:rgb(var(--v-theme-primary)); }
.checked { display: inline-block; margin-top: .8rem; font-size: .76rem; color: rgba(var(--v-theme-on-surface), .72); }
.gm-history {display:grid;gap:.3rem;margin-block:1rem;}
.gm-history-label {display:flex;align-items:center;justify-content:space-between;gap:.5rem;}
.gm-history small,.gm-incident small {color:rgba(var(--v-theme-on-surface),.72);}
.gm-beats {
  display: grid;
  grid-template-columns: repeat(10, minmax(0, 27px));
  justify-content: space-between;
  column-gap: 3px;
  margin-top: 2px;
}
.gm-beats .gm-beat {
  appearance: none;
  display: grid;
  place-items: center;
  width: 100%;
  min-width: 0;
  height: 28px;
  padding: 0;
  border: 0;
  background: transparent;
  box-shadow: none;
  cursor: pointer;
}
.gm-beat::before {
  content: "";
  width: 100%;
  height: 15px;
  border-radius: 5px;
  background: rgb(var(--v-theme-warning));
}
.gm-beat-up::before { background: #38855f; }
.gm-beat-down::before { background: #c64e54; }
.gm-beat:focus-visible { outline: 2px solid currentColor; outline-offset: 1px; }
.gm-incident {display:grid;gap:.25rem;margin-top:.85rem;padding:.75rem;border-radius:.65rem;background:rgba(var(--v-theme-warning),.08);}
.gm-incident .v-btn {justify-self:end;}
</style>
