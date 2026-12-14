<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { Filter, Lock, RefreshCw, RotateCcw } from 'lucide-vue-next'
import { formatSmfLabel, MONTH_OPTIONS } from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { JenisRawatFilter } from '@/types/casemix'

export interface FilterBarProps {
  showJenisRawat?: boolean
  loading?: boolean
}

const props = withDefaults(defineProps<FilterBarProps>(), {
  showJenisRawat: true,
  loading: false,
})

const emit = defineEmits<{
  (e: 'refresh'): void
}>()

const appStore = useAppStore()
const authStore = useAuthStore()

const yearOptions = computed<number[]>(() => {
  const current = new Date().getFullYear()
  const maxYear = Math.max(current + 1, 2027)
  const years: number[] = []
  for (let y = maxYear; y >= Math.min(current - 2, 2024); y -= 1) {
    years.push(y)
  }
  return years
})

const jenisRawatOptions: { value: JenisRawatFilter; label: string }[] = [
  { value: 'ALL', label: 'Semua (RI + RJ)' },
  { value: 'RI', label: 'Rawat Inap (RI)' },
  { value: 'RJ', label: 'Rawat Jalan (RJ)' },
]

// Pastikan KETUA_SMF selalu terkunci pada smf_code miliknya.
watch(
  () => [authStore.isSmfLocked, authStore.lockedSmfCode] as const,
  ([locked, smfCode]) => {
    if (locked && smfCode && appStore.filters.smf_code !== smfCode) {
      appStore.filters.smf_code = smfCode
    }
  },
  { immediate: true },
)

const activeMonthLabel = computed(() => {
  const found = MONTH_OPTIONS.find((m) => m.value === appStore.filters.bulan)
  return found ? found.label : 'Semua Bulan (YTD)'
})

const activeJenisLabel = computed(() => {
  if (!props.showJenisRawat) return 'Rawat Inap (RI)'
  const found = jenisRawatOptions.find((j) => j.value === appStore.filters.jenis_rawat)
  return found ? found.label : 'Semua (RI + RJ)'
})

onMounted(() => {
  if (!appStore.settingsLoaded) {
    void appStore.loadReferenceData()
  }
})

function resolveSmfLabel(code: string | null | undefined): string {
  if (!code) return 'Semua SMF'
  const found = appStore.smfOptions.find((opt) => opt.value === code)
  return found ? found.label : formatSmfLabel(code)
}

const activeSmfLabel = computed(() => {
  if (authStore.isSmfLocked) {
    return `${resolveSmfLabel(authStore.lockedSmfCode)} (Terkunci)`
  }
  return appStore.filters.smf_code ? resolveSmfLabel(appStore.filters.smf_code) : 'Semua SMF'
})

function handleReset(): void {
  appStore.resetFilters(authStore.isSmfLocked ? authStore.lockedSmfCode : '')
}
</script>

<template>
  <div>
    <!-- Interactive Filter Bar (hidden when printing) -->
    <section
      class="no-print card-surface px-4 py-3.5 sm:px-5"
      aria-label="Filter Global Dashboard Casemix"
    >
      <div class="flex flex-col gap-3 xl:flex-row xl:items-end xl:justify-between">
        <div class="grid flex-1 grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <!-- Tahun -->
          <div>
            <label for="filter-tahun" class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500">
              Tahun Pelayanan
            </label>
            <select
              id="filter-tahun"
              v-model.number="appStore.filters.tahun"
              class="mt-1.5 block w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-800 shadow-sm transition-colors hover:border-slate-300 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
            >
              <option v-for="year in yearOptions" :key="year" :value="year">
                {{ year }}
              </option>
            </select>
          </div>

          <!-- Bulan -->
          <div>
            <label for="filter-bulan" class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500">
              Bulan
            </label>
            <select
              id="filter-bulan"
              v-model="appStore.filters.bulan"
              class="mt-1.5 block w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-800 shadow-sm transition-colors hover:border-slate-300 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
            >
              <option v-for="month in MONTH_OPTIONS" :key="String(month.value)" :value="month.value">
                {{ month.label }}
              </option>
            </select>
          </div>

          <!-- Jenis Rawat -->
          <div v-if="props.showJenisRawat">
            <label for="filter-jenis" class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500">
              Jenis Rawat
            </label>
            <select
              id="filter-jenis"
              v-model="appStore.filters.jenis_rawat"
              class="mt-1.5 block w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-800 shadow-sm transition-colors hover:border-slate-300 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
            >
              <option v-for="opt in jenisRawatOptions" :key="opt.value" :value="opt.value">
                {{ opt.label }}
              </option>
            </select>
          </div>

          <!-- SMF (otomatis terkunci untuk KETUA_SMF) -->
          <div>
            <div class="flex items-center justify-between gap-2">
              <label for="filter-smf" class="block text-[11px] font-semibold uppercase tracking-wide text-slate-500">
                SMF / KSM
              </label>
              <span
                v-if="authStore.isSmfLocked"
                class="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2 py-0.5 text-[10px] font-semibold text-amber-800 ring-1 ring-amber-200"
              >
                <Lock class="h-2.5 w-2.5" />
                SMF Terkunci
              </span>
            </div>
            <select
              id="filter-smf"
              v-model="appStore.filters.smf_code"
              :disabled="authStore.isSmfLocked"
              class="mt-1.5 block w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-800 shadow-sm transition-colors hover:border-slate-300 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20 disabled:cursor-not-allowed disabled:bg-amber-50/50 disabled:text-slate-700"
            >
              <option v-if="!authStore.isSmfLocked" value="">Semua SMF</option>
              <option
                v-for="smf in appStore.smfOptions"
                :key="smf.value"
                :value="smf.value"
              >
                {{ smf.label }}
              </option>
              <option
                v-if="
                  authStore.isSmfLocked &&
                  !appStore.smfOptions.some((s) => s.value === authStore.lockedSmfCode)
                "
                :value="authStore.lockedSmfCode"
              >
                {{ formatSmfLabel(authStore.lockedSmfCode) }}
              </option>
            </select>
          </div>
        </div>

        <!-- Actions -->
        <div class="flex shrink-0 items-center gap-2">
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-700 shadow-sm transition-colors hover:border-slate-300 hover:bg-slate-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500 focus-visible:ring-offset-1"
            title="Kembalikan filter ke default"
            @click="handleReset()"
          >
            <RotateCcw class="h-3.5 w-3.5 text-slate-500" />
            <span>Reset</span>
          </button>
          <button
            type="button"
            :disabled="props.loading"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500 focus-visible:ring-offset-1 disabled:cursor-not-allowed disabled:opacity-60"
            @click="emit('refresh')"
          >
            <RefreshCw class="h-3.5 w-3.5" :class="props.loading ? 'animate-spin' : ''" />
            <span>{{ props.loading ? 'Memuat…' : 'Muat Ulang' }}</span>
          </button>
        </div>
      </div>
      <slot name="refresh-status" />
    </section>

    <!-- Print-Only Filter Context Strip -->
    <div class="print-only hidden mb-3 rounded border border-slate-300 bg-slate-50 px-3 py-2 text-[11px] text-slate-700">
      <span class="inline-flex items-center gap-1 font-semibold text-slate-900">
        <Filter class="h-3 w-3" />
        Cakupan Filter:
      </span>
      Tahun {{ appStore.filters.tahun }} · {{ activeMonthLabel }} · {{ activeJenisLabel }} ·
      {{ activeSmfLabel }}
    </div>
  </div>
</template>
