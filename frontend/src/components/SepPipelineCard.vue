<script setup lang="ts">
import { computed } from 'vue'
import { ArrowRight } from 'lucide-vue-next'
import { formatInteger, formatRupiahCompact } from '@/lib/format'

export interface SepPipelineCardProps {
  totalSep: number
  totalSepTerkirim: number
  totalSepLayak: number
  totalSepPending: number
  totalSepBelumKirim: number
  pendingNominal?: number
  pendingNominalCount?: number
  canOpenPending?: boolean
  loading?: boolean
}

const props = withDefaults(defineProps<SepPipelineCardProps>(), {
  pendingNominal: 0,
  pendingNominalCount: 0,
  canOpenPending: false,
  loading: false,
})

const emit = defineEmits<{
  (e: 'open-pending'): void
}>()

const inFlightTerkirim = computed(() =>
  Math.max(0, props.totalSepTerkirim - props.totalSepLayak - props.totalSepPending),
)

const segments = computed(() => {
  const raw = [
    { key: 'layak', label: 'Layak', count: Math.max(0, props.totalSepLayak), colorClass: 'bg-teal-600', dotClass: 'bg-teal-600' },
    { key: 'terkirim', label: 'Terkirim', count: inFlightTerkirim.value, colorClass: 'bg-blue-600', dotClass: 'bg-blue-600' },
    { key: 'pending', label: 'Pending', count: Math.max(0, props.totalSepPending), colorClass: 'bg-amber-500', dotClass: 'bg-amber-500' },
    { key: 'belum_kirim', label: 'Belum Kirim', count: Math.max(0, props.totalSepBelumKirim), colorClass: 'bg-slate-400', dotClass: 'bg-slate-400' },
  ]
  const sum = raw.reduce((acc, s) => acc + s.count, 0)
  return raw.map((s) => ({
    ...s,
    pct: sum > 0 ? (s.count / sum) * 100 : 0,
  }))
})

const hasAnySep = computed(() => segments.value.some((s) => s.count > 0))

const pendingNominalText = computed(() => {
  if (props.totalSepPending <= 0) return null
  if (props.pendingNominalCount > 0) {
    return formatRupiahCompact(props.pendingNominal)
  }
  return null
})

const isPendingInteractive = computed(() => props.canOpenPending && props.totalSepPending > 0)
</script>

<template>
  <article class="card-surface print-avoid-break flex flex-col justify-between p-4 sm:p-5">
    <div>
      <div class="flex items-center justify-between gap-2">
        <span class="font-mono text-[11px] font-semibold uppercase tracking-wider text-clinical-700">
          D01
        </span>
        <span
          v-if="!props.loading"
          class="text-xs font-bold text-slate-900 tabular-nums"
        >
          {{ formatInteger(props.totalSep) }} SEP
        </span>
      </div>

      <p class="mt-2 text-xs font-semibold text-slate-600">
        Pipeline SEP
      </p>

      <div v-if="props.loading" class="mt-3 space-y-2.5 animate-pulse">
        <div class="h-2.5 w-full rounded-full bg-slate-200" />
        <div class="grid grid-cols-2 gap-1.5">
          <div class="h-3.5 rounded bg-slate-100" />
          <div class="h-3.5 rounded bg-slate-100" />
          <div class="h-3.5 rounded bg-slate-100" />
          <div class="h-3.5 rounded bg-slate-100" />
        </div>
      </div>

      <template v-else>
        <!-- 4-segment stacked horizontal progress bar -->
        <div
          class="mt-3 flex h-2.5 w-full overflow-hidden rounded-full bg-slate-100"
          role="img"
          :aria-label="`Distribusi pipeline ${formatInteger(props.totalSep)} SEP`"
        >
          <template v-if="hasAnySep">
            <div
              v-for="seg in segments"
              :key="seg.key"
              v-show="seg.count > 0"
              class="h-full transition-all duration-300"
              :class="seg.colorClass"
              :style="{ width: `${seg.pct}%` }"
              :title="`${seg.label}: ${formatInteger(seg.count)} SEP (${seg.pct.toFixed(1)}%)`"
            />
          </template>
        </div>

        <!-- Compact 2x2 legend -->
        <dl class="mt-3 grid grid-cols-2 gap-x-3 gap-y-1.5 text-[11px]">
          <div
            v-for="seg in segments"
            :key="seg.key"
            class="flex items-center justify-between gap-1"
          >
            <dt class="flex items-center gap-1.5 text-slate-600">
              <span class="h-2 w-2 shrink-0 rounded-full" :class="seg.dotClass" />
              <span class="truncate">{{ seg.label }}</span>
            </dt>
            <dd class="font-semibold text-slate-900 tabular-nums">
              {{ formatInteger(seg.count) }}
            </dd>
          </div>
        </dl>
      </template>
    </div>

    <!-- Bottom Pending Aktif Callout -->
    <div class="mt-3 border-t border-slate-100 pt-2.5">
      <div v-if="props.loading" class="h-7 w-full animate-pulse rounded-lg bg-slate-100" />
      <button
        v-else-if="isPendingInteractive"
        type="button"
        class="group flex w-full items-center justify-between gap-2 rounded-lg border border-amber-200 bg-amber-50/70 px-2.5 py-1.5 text-left text-[11px] transition-colors hover:border-amber-300 hover:bg-amber-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
        @click="emit('open-pending')"
      >
        <div class="min-w-0">
          <span class="font-semibold text-amber-900 tabular-nums">
            {{ formatInteger(props.totalSepPending) }} SEP pending aktif
          </span>
          <span v-if="pendingNominalText" class="ml-1 font-medium text-amber-700 tabular-nums">
            · {{ pendingNominalText }}
          </span>
        </div>
        <ArrowRight
          class="no-print h-3.5 w-3.5 shrink-0 text-amber-700 transition-transform group-hover:translate-x-0.5"
          aria-hidden="true"
        />
      </button>
      <div
        v-else
        class="flex items-center justify-between gap-2 rounded-lg border border-slate-200/80 bg-slate-50 px-2.5 py-1.5 text-[11px] text-slate-600"
      >
        <span class="font-medium tabular-nums">
          {{ formatInteger(props.totalSepPending) }} SEP pending aktif
        </span>
        <span v-if="pendingNominalText" class="font-semibold text-slate-700 tabular-nums">
          {{ pendingNominalText }}
        </span>
      </div>
    </div>
  </article>
</template>
