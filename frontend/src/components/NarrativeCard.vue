<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle, CheckCircle2, Info, ShieldAlert } from 'lucide-vue-next'
import type { NarrativePayload } from '@/types/casemix'

export interface NarrativeCardProps {
  narrative: NarrativePayload | null
  title?: string
  subtitle?: string
  loading?: boolean
  fallbackText?: string
  compact?: boolean
}

const props = withDefaults(defineProps<NarrativeCardProps>(), {
  title: 'Jawaban Singkat',
  subtitle: 'Ringkasan eksekutif deterministik berdasarkan ambang target RSAS',
  loading: false,
  fallbackText: 'Narasi otomatis belum tersedia untuk kombinasi filter yang dipilih.',
  compact: false,
})

const severityMeta = computed(() => {
  const sev = props.narrative?.severity
  if (sev === 'OK') {
    return {
      label: 'KONDISI TERKENDALI',
      wrapperClass: 'border-emerald-200 bg-emerald-50/45',
      accentClass: 'bg-emerald-500',
      badgeClass: 'border-emerald-200 bg-emerald-100 text-emerald-800',
      iconClass: 'text-emerald-600',
      icon: CheckCircle2,
    }
  }
  if (sev === 'WARNING') {
    return {
      label: 'PERLU PERHATIAN',
      wrapperClass: 'border-amber-200 bg-amber-50/50',
      accentClass: 'bg-amber-500',
      badgeClass: 'border-amber-200 bg-amber-100 text-amber-800',
      iconClass: 'text-amber-600',
      icon: AlertTriangle,
    }
  }
  if (sev === 'CRITICAL') {
    return {
      label: 'PRIORITAS TINDAK LANJUT',
      wrapperClass: 'border-rose-200 bg-rose-50/50',
      accentClass: 'bg-rose-500',
      badgeClass: 'border-rose-200 bg-rose-100 text-rose-800',
      iconClass: 'text-rose-600',
      icon: ShieldAlert,
    }
  }
  return {
    label: 'RINGKASAN',
    wrapperClass: 'border-slate-200 bg-white',
    accentClass: 'bg-clinical-500',
    badgeClass: 'border-slate-200 bg-slate-100 text-slate-700',
    iconClass: 'text-clinical-600',
    icon: Info,
  }
})
</script>

<template>
  <section
    class="print-avoid-break relative overflow-hidden rounded-xl border shadow-[0_1px_2px_rgba(15,23,42,0.04)]"
    :class="[
      severityMeta.wrapperClass,
      props.compact ? 'px-3.5 py-3 sm:px-4 sm:py-3.5' : 'p-4 sm:p-5',
    ]"
    aria-label="Narasi Eksekutif Jawaban Singkat"
  >
    <div class="absolute inset-y-0 left-0 w-1.5" :class="severityMeta.accentClass" />

    <div class="pl-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <component :is="severityMeta.icon" class="h-4 w-4 shrink-0" :class="severityMeta.iconClass" />
          <h2 class="font-bold text-slate-900" :class="props.compact ? 'text-xs sm:text-sm' : 'text-sm'">
            {{ props.title }}
          </h2>
        </div>
        <span
          class="badge-pill border"
          :class="[severityMeta.badgeClass, props.compact ? 'text-[10px]' : 'text-[11px]']"
        >
          {{ severityMeta.label }}
        </span>
      </div>

      <p v-if="!props.compact" class="mt-0.5 text-xs text-slate-500">{{ props.subtitle }}</p>

      <div
        v-if="props.loading"
        class="animate-pulse"
        :class="props.compact ? 'mt-2 space-y-1.5' : 'mt-3 space-y-2'"
      >
        <div class="h-4 w-3/4 rounded bg-slate-200/80" />
        <div class="h-3 w-full rounded bg-slate-200/60" />
        <div v-if="!props.compact" class="h-3 w-5/6 rounded bg-slate-200/60" />
      </div>

      <div
        v-else-if="props.narrative"
        :class="props.compact ? 'mt-1.5 space-y-1' : 'mt-3 space-y-2'"
      >
        <p
          class="font-semibold leading-snug tracking-tight text-slate-900"
          :class="props.compact ? 'text-xs sm:text-sm' : 'text-sm'"
        >
          {{ props.narrative.headline }}
        </p>
        <ul
          v-if="props.narrative.bullets && props.narrative.bullets.length > 0"
          class="text-xs leading-relaxed text-slate-700"
          :class="props.compact ? 'space-y-1' : 'space-y-1.5'"
        >
          <li
            v-for="(bullet, index) in props.narrative.bullets"
            :key="index"
            class="flex items-start gap-2"
          >
            <span class="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full bg-slate-400" />
            <span>{{ bullet }}</span>
          </li>
        </ul>
      </div>

      <p v-else class="text-xs text-slate-600" :class="props.compact ? 'mt-1.5' : 'mt-3'">
        {{ props.fallbackText }}
      </p>
    </div>
  </section>
</template>
