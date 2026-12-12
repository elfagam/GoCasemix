<script setup lang="ts">
import { computed } from 'vue'
import {
  formatDecimal,
  formatInteger,
  formatPercent,
  formatRupiah,
} from '@/lib/format'
import type { KpiTargetStatus } from '@/types/casemix'

export interface KpiCardProps {
  code?: string
  label: string
  value: number | string | null | undefined
  format?: 'rupiah' | 'percent' | 'integer' | 'decimal' | 'text'
  unitSuffix?: string
  targetLabel?: string
  status?: KpiTargetStatus
  deltaText?: string | null
  deltaTone?: 'positive' | 'negative' | 'neutral'
  loading?: boolean
}

const props = withDefaults(defineProps<KpiCardProps>(), {
  code: undefined,
  format: 'text',
  unitSuffix: '',
  targetLabel: undefined,
  status: 'NEUTRAL',
  deltaText: null,
  deltaTone: 'neutral',
  loading: false,
})

const formattedValue = computed<string>(() => {
  if (props.value === null || props.value === undefined) return '—'
  if (typeof props.value === 'string') return props.value || '—'
  switch (props.format) {
    case 'rupiah':
      return formatRupiah(props.value)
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

const statusBadge = computed(() => {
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
  <article class="card-surface print-avoid-break flex flex-col justify-between p-4 sm:p-5">
    <div>
      <div class="flex items-center justify-between gap-2">
        <span
          v-if="props.code"
          class="font-mono text-[11px] font-semibold uppercase tracking-wider text-clinical-700"
        >
          {{ props.code }}
        </span>
        <span v-else />
        <span
          v-if="statusBadge && !props.loading"
          class="badge-pill border text-[10px] font-semibold"
          :class="statusBadge.className"
        >
          {{ statusBadge.label }}
        </span>
      </div>

      <p class="mt-2 text-xs font-semibold text-slate-600">
        {{ props.label }}
      </p>

      <div v-if="props.loading" class="mt-2.5 h-7 w-2/3 animate-pulse rounded bg-slate-200" />
      <p
        v-else
        class="mt-2 text-xl font-bold tracking-tight tabular-nums sm:text-2xl"
        :class="isEmptyValue ? 'text-slate-400' : 'text-slate-900'"
      >
        {{ formattedValue }}
      </p>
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
