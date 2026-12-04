<script setup lang="ts">
import {ref} from 'vue'
import {VBtn,VSelect} from 'vuetify/components'

const props = defineProps<{route:{path:string;methods:string[];allowed:string[]}; busy:boolean}>()
const emit = defineEmits<{save:[methods:string[]]}>()
const draft = ref<string[]>()
function finish(open:boolean) {
  if (open || !draft.value) return
  const next = draft.value
  draft.value = undefined
  const saved = props.route.allowed
  if (saved.length !== next.length || next.some(method => !saved.includes(method))) emit('save',next)
}
</script>
<template>
  <div class="d-flex align-center flex-wrap ga-1 py-1">
    <VSelect multiple chips density="compact" variant="outlined" hide-details style="min-width:10rem"
      :aria-label="'Allowed methods for '+route.path" :items="route.methods" :model-value="draft ?? route.allowed"
      :disabled="busy" @update:model-value="draft = $event" @update:menu="finish" />
    <VBtn size="small" variant="text" :disabled="busy || route.allowed.length===route.methods.length" @click="emit('save',route.methods)">Allow all</VBtn>
    <VBtn size="small" variant="text" :disabled="busy || !route.allowed.length" @click="emit('save',[])">Allow none</VBtn>
  </div>
</template>
