<script setup lang="ts">
import {ref} from 'vue'
import {VBtn} from 'vuetify/components'
import {GomniumDialog, useTranslate, useGomniumNotifications, type Client} from '@gomnium/vue'

const props = defineProps<{client:Client; tag:string; name:string; version:string}>()
const t = useTranslate()
const toast = useGomniumNotifications()
const open = ref(false)
const busy = ref(false)
const expected = ref('')
function confirm() {
  expected.value = props.version
  open.value = true
}
async function remove() {
  if (busy.value) return
  busy.value = true
  try {
    await props.client.request('/api/administration/translations/languages', {
      method:'DELETE', body:{tag:props.tag, version:expected.value},
    })
    open.value = false
    window.location.reload()
  } catch {
    open.value = false
    toast?.error(t('admin.language_delete_failed','Could not delete the language. Bundled languages and languages used as fallbacks are protected. Refresh and try again.'))
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <VBtn variant="flat" color="error" @click="confirm">{{t('admin.delete_language','Delete language')}}</VBtn>
  <GomniumDialog v-if="open" :model-value="true" :title="t('admin.delete_language','Delete language')"
    :busy="busy" @close="open=false">
    <strong>{{ name }} ({{ tag }})</strong>
    <p>{{t('admin.delete_language_warning','This permanently deletes this language and all of its translations.')}}</p>
    <template #actions>
      <VBtn :disabled="busy" @click="open=false">{{t('ui.cancel','Cancel')}}</VBtn>
      <VBtn color="error" :loading="busy" @click="remove">{{t('ui.delete','Delete')}}</VBtn>
    </template>
  </GomniumDialog>
</template>
