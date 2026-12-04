<script setup lang="ts">
import { computed } from 'vue'
import { VCard, VIcon, VProgressCircular } from 'vuetify/components'
import { useGomniumLocale } from '@gomnium/vue'

const props = defineProps<{
  title: string
  icon: string
  value?: number
  label: string
  ratio?: number
  gaugeLabel?: string
  alternateActive?: boolean
  gaugeColor?: string
}>()
const locale = useGomniumLocale()
const numbers = computed(() => new Intl.NumberFormat(locale?.language.value))
const percentages = computed(() => new Intl.NumberFormat(locale?.language.value, { style: 'percent', maximumFractionDigits: 1 }))
</script>

<template>
  <VCard tag="article" variant="flat" class="metric">
    <div class="metric-heading">
      <span class="icon-tile"><VIcon :icon="icon" size="19" aria-hidden="true" /></span>
      <h2>{{ title }}</h2>
      <slot name="badge" />
    </div>
    <slot name="tabs" />
    <div class="metric-pages">
    <div :class="{'metric-page-hidden': alternateActive}" :inert="alternateActive">
    <slot name="body">
    <div class="metric-body">
      <div>
        <strong v-if="value != null">{{ numbers.format(value) }}</strong>
        <p>{{ label }}</p>
      </div>
      <VProgressCircular v-if="ratio != null" rounded :size="68" :width="6" :model-value="ratio * 100"
        :color="gaugeColor || 'primary'" bg-color="rgba(var(--v-theme-on-surface), .09)"
        :aria-label="gaugeLabel" :aria-valuetext="percentages.format(ratio)" :title="gaugeLabel">
        <span>{{ percentages.format(ratio) }}</span>
      </VProgressCircular>
    </div>
    <dl v-if="$slots.default"><slot /></dl>
    </slot>
    </div>
    <div v-if="alternateActive && $slots.alternate" class="metric-alternate"><slot name="alternate" /></div>
    </div>
    <slot name="footer" />
  </VCard>
</template>

<style scoped>
.metric {
  min-width: 0;
  padding: clamp(1rem, 2vw, 1.4rem);
  border: 1px solid rgba(var(--v-theme-on-surface), .12);
  border-radius: 1rem;
  background: linear-gradient(145deg, rgba(var(--v-theme-primary), .045), transparent 58%), rgb(var(--v-theme-surface));
  box-shadow: 0 2px 6px rgba(0, 0, 0, .045);
  font-variant-numeric: tabular-nums;
}
.metric-pages { position:relative; }
.metric-page-hidden { visibility:hidden; }
.metric-alternate { position:absolute; inset:0; overflow:auto; overscroll-behavior:contain; }
.metric-heading, .metric-body { display: flex; align-items: center; gap: .65rem; }
.metric-heading { flex-wrap: wrap; }
.metric-heading h2 { flex: 1; font-size: 1rem; line-height: 1.25; }
.icon-tile { display: grid; place-items: center; width: 2rem; height: 2rem; border-radius: .65rem; color: rgb(var(--v-theme-primary)); background: rgba(var(--v-theme-primary), .09); }
.metric-body { justify-content: space-between; min-height: 6.75rem; }
.metric-body strong { display: block; font-size: clamp(2rem, 3vw, 2.75rem); line-height: 1.1; letter-spacing: -.045em; overflow-wrap: anywhere; }
.metric-body p, dl :deep(dt) { color: rgba(var(--v-theme-on-surface), .72); font-size: .86rem; }
.metric-body p { margin-top: .2rem; }
.metric-body .v-progress-circular { flex: none; font-weight: 650; font-size: .85rem; }
dl { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, auto); align-items: baseline; gap: .48rem .7rem; border-top: 1px solid rgba(var(--v-theme-on-surface), .1); padding-top: .85rem; }
dl :deep(dd) { margin: 0; text-align: end; overflow-wrap: anywhere; font-size: .88rem; font-weight: 550; }
@media (prefers-reduced-motion: reduce) {
  .metric :deep(.v-progress-circular__overlay) { transition: none; }
}
</style>
