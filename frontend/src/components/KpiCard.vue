<script setup lang="ts">
import { computed } from 'vue'
import { ChevronRight } from 'lucide-vue-next'
import {
  formatDecimal,
  formatInteger,
  formatPercent,
  formatRupiah,
  formatRupiahCompact,
} from '@/lib/format'
import type { KpiTargetStatus } from '@/types/casemix'

export interface KpiCardProps {
  code?: string
  label: string
  value: number | string | null | undefined
  format?: 'rupiah' | 'rupiah-compact' | 'percent' | 'integer' | 'decimal' | 'text'
  unitSuffix?: string
  subValue?: string | null
  targetLabel?: string
  status?: KpiTargetStatus
  deltaText?: string | null
  deltaTone?: 'positive' | 'negative' | 'neutral'
  loading?: boolean
  clickable?: boolean
  progressPct?: number | null
  progressTone?: 'positive' | 'negative' | 'neutral'
  noData?: boolean
  noDataLabel?: string
}

const props = withDefaults(defineProps<KpiCardProps>(), {
  code: undefined,
  format: 'text',
  unitSuffix: '',
  subValue: null,
  targetLabel: undefined,
  status: 'NEUTRAL',
  deltaText: null,
  deltaTone: 'neutral',
  loading: false,
  clickable: false,
  progressPct: null,
  progressTone: 'neutral',
  noData: false,
  noDataLabel: 'Belum ada sampel',
})

const emit = defineEmits<{
  (e: 'click'): void
}>()

function handleClick(): void {
  if (!props.clickable) return
  emit('click')
}

const formattedValue = computed<string>(() => {
  if (props.value === null || props.value === undefined) return '—'
  if (typeof props.value === 'string') return props.value || '—'
  switch (props.format) {
    case 'rupiah':
      return formatRupiah(props.value)
    case 'rupiah-compact':
      return formatRupiahCompact(props.value)
    case 'percent':
      return formatPercent(props.value)
    case 'integer':
      return formatInteger(props.value)
    case 'decimal':
      return formatDecimal(props.value, props.unitSuffix)
    default:
      return String(props.value)
  }
})

const isEmptyValue = computed(() => formattedValue.value === '—')

const clampedProgress = computed<number | null>(() => {
  if (props.progressPct === null || props.progressPct === undefined || Number.isNaN(props.progressPct)) {
    return null
  }
  return Math.max(0, Math.min(100, props.progressPct))
})

const progressBarClass = computed(() => {
  if (props.progressTone === 'positive') return 'bg-emerald-500'
  if (props.progressTone === 'negative') return 'bg-rose-500'
  return 'bg-clinical-500'
})

const statusBadge = computed(() => {
  if (props.noData) return null
  if (props.status === 'ON_TARGET') {
    return {
      label: 'SESUAI TARGET',
      className: 'border-emerald-200 bg-emerald-50 text-emerald-700',
    }
  }
  if (props.status === 'BELOW_TARGET') {
    return {
      label: 'PERLU PERHATIAN',
      className: 'border-rose-200 bg-rose-50 text-rose-700',
    }
  }
  return null
})

const deltaClass = computed(() => {
  if (props.deltaTone === 'positive') return 'text-emerald-700'
  if (props.deltaTone === 'negative') return 'text-rose-700'
  return 'text-slate-500'
})
</script>

<template>
  <article
    class="print-avoid-break flex flex-col justify-between rounded-xl border p-4 sm:p-5"
    :class="[
      !props.loading && props.noData
        ? 'border-dashed border-slate-300 bg-slate-50/70 shadow-none'
        : 'card-surface',
      props.clickable
        ? 'group cursor-pointer transition-all duration-150 hover:-translate-y-0.5 hover:border-clinical-300 hover:shadow-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500 focus-visible:ring-offset-2'
        : 'transition-colors duration-150',
    ]"
    :role="props.clickable ? 'button' : undefined"
    :tabindex="props.clickable ? 0 : undefined"
    @click="handleClick"
    @keydown.enter.prevent="handleClick"
    @keydown.space.prevent="handleClick"
  >
    <div>
      <div class="flex items-center justify-between gap-2">
        <span
          v-if="props.code"
          class="rounded bg-clinical-50/90 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase tracking-wider text-clinical-700"
        >
          {{ props.code }}
        </span>
        <span v-else />
        <div class="flex items-center gap-1.5">
          <span
            v-if="statusBadge && !props.loading"
            class="badge-pill border text-[10px] font-semibold"
            :class="statusBadge.className"
          >
            {{ statusBadge.label }}
          </span>
          <ChevronRight
            v-if="props.clickable"
            class="no-print h-4 w-4 text-slate-400 transition-transform group-hover:translate-x-0.5 group-hover:text-clinical-600"
            aria-hidden="true"
          />
        </div>
      </div>

      <p class="mt-2.5 text-xs font-medium leading-snug text-slate-600">
        {{ props.label }}
      </p>

      <div v-if="props.loading" class="mt-2.5 h-7 w-2/3 animate-pulse rounded bg-slate-200" />
      <div v-else-if="props.noData" class="mt-2">
        <span
          class="inline-flex items-center rounded-md border border-dashed border-slate-300 bg-white/80 px-2.5 py-1 text-xs font-semibold text-slate-500"
        >
          {{ props.noDataLabel }}
        </span>
      </div>
      <template v-else>
        <p
          class="mt-1.5 text-xl font-bold tracking-tight tabular-nums sm:text-2xl"
          :class="isEmptyValue ? 'text-slate-400' : 'text-slate-900'"
        >
          {{ formattedValue }}
        </p>
        <p v-if="props.subValue" class="mt-0.5 text-xs font-medium text-slate-500 tabular-nums">
          {{ props.subValue }}
        </p>
      </template>

      <div
        v-if="!props.loading && !props.noData && clampedProgress !== null"
        class="mt-3 h-1.5 w-full overflow-hidden rounded-full bg-slate-100"
        role="progressbar"
        :aria-valuenow="Math.round(clampedProgress)"
        aria-valuemin="0"
        aria-valuemax="100"
      >
        <div
          class="h-full rounded-full transition-all duration-300"
          :class="progressBarClass"
          :style="{ width: `${clampedProgress}%` }"
        />
      </div>
    </div>

    <div class="mt-3 flex flex-wrap items-center justify-between gap-1.5 border-t border-slate-100 pt-2.5 text-[11px]">
      <span v-if="props.targetLabel" class="text-slate-500">
        {{ props.targetLabel }}
      </span>
      <span v-if="props.deltaText" class="font-medium tabular-nums" :class="deltaClass">
        {{ props.deltaText }}
      </span>
    </div>
  </article>
</template>
