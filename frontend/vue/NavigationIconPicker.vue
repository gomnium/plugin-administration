<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { VBtn, VCard, VCardActions, VCardText, VCardTitle, VDialog, VIcon, VTextField } from 'vuetify/components'

const props = defineProps<{ icons: Readonly<Record<string, string>>; label: string }>()
const value = defineModel<string>()
const open = ref(false)
const query = ref('')
const page = ref(0)
const size = 72
const names = computed(() => Object.keys(props.icons).sort())
const synonyms: Record<string, string[]> = {
  user: ['account', 'person'], users: ['account', 'people'], people: ['account', 'human'],
  mail: ['email'], settings: ['cog'], search: ['magnify'], delete: ['trash'],
}
const matches = computed(() => {
  const tokens = (query.value || '').toLowerCase().trim().split(/\s+/).filter(Boolean)
  return names.value.filter(name => tokens.every(token =>
    [token, ...(synonyms[token] ?? [])].some(word => name.includes(word))))
})
watch(query, () => { page.value = 0 })
function show() { query.value = ''; page.value = 0; open.value = true }
function pick(name: string) { value.value = name; open.value = false }
</script>

<template>
  <VBtn variant="outlined" :prepend-icon="icons[value || '']" @click="show">{{ label }}</VBtn>
  <VDialog v-model="open" max-width="720" scrollable :aria-label="label">
    <VCard>
      <VCardTitle>{{ label }}</VCardTitle>
      <VCardText>
        <VTextField v-model="query" autofocus clearable label="Search icons" variant="outlined" density="compact" />
        <div class="pictograms">
          <VBtn v-for="name in matches.slice(page * size, (page + 1) * size)" :key="name"
            :icon="icons[name]" :aria-label="name" :title="name" :aria-pressed="name === value"
            :variant="name === value ? 'tonal' : 'text'" @click="pick(name)" />
        </div>
        <p v-if="!matches.length">No matching icons.</p>
      </VCardText>
      <VCardActions class="picker-actions">
        <VBtn @click="pick('')">Clear icon</VBtn>
        <VBtn v-if="matches.length > size" aria-label="Previous icons" :disabled="page === 0" @click="page--">‹</VBtn>
        <span v-if="matches.length > size">{{ page + 1 }} / {{ Math.ceil(matches.length / size) }}</span>
        <VBtn v-if="matches.length > size" aria-label="Next icons" :disabled="(page + 1) * size >= matches.length" @click="page++">›</VBtn>
        <VBtn @click="open = false">Cancel</VBtn>
      </VCardActions>
    </VCard>
  </VDialog>
</template>
<style scoped>
.pictograms { display: grid; grid-template-columns: repeat(auto-fill, minmax(44px, 1fr)); gap: .25rem; }
.picker-actions { flex-wrap: wrap; }
</style>
