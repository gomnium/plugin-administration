<script setup lang="ts">
import { computed } from 'vue'
import type { ApplicationViewProps } from '@gomnium/vue'
import { monitoringSource } from './monitoring.js'
import GomniumMonitoring from './GomniumMonitoring.vue'

const props = defineProps<ApplicationViewProps>()
const emit = defineEmits<{ select: [page: string] }>()
const source = computed(() => monitoringSource(props.client))
</script>
<template>
  <GomniumMonitoring v-if="page === 'settings.dashboard' || page === 'settings.scheduler'" :page="page" :source="source" @select="emit('select', $event)" />
</template>
