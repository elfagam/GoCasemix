<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ChevronDown, ChevronUp } from 'lucide-vue-next'
import { ApiError, apiGet, apiPost } from '@/lib/api'
import { formatInteger, MONTH_OPTIONS } from '@/lib/format'

interface HistoricalImport {
  id: number
  status: 'QUEUED' | 'RUNNING' | 'SUCCESS' | 'FAILED'
  error_message?: string
  progress: {
    stage: 'SIMRS' | 'VKLAIM' | 'SAVING' | 'DONE'
    simrs_fetched: number
    days_done: number
    days_total: number
    vklaim_unique: number
    matched: number
    simrs_saved: number
    vklaim_saved: number
  }
}

const props = withDefaults(
  defineProps<{ year: number; month: number | null; collapsible?: boolean }>(),
  { collapsible: false },
)
const emit = defineEmits<{ completed: [] }>()

const dateParts = new Intl.DateTimeFormat('en', {
  timeZone: 'Asia/Makassar', year: 'numeric', month: '2-digit',
}).formatToParts()
const currentYear = Number(dateParts.find((part) => part.type === 'year')?.value)
const currentMonth = Number(dateParts.find((part) => part.type === 'month')?.value)
const currentPeriod = currentYear * 12 + currentMonth
const closedPeriod = computed(() => props.month !== null && props.year * 12 + props.month < currentPeriod)
const monthLabel = computed(() => MONTH_OPTIONS.find((month) => month.value === props.month)?.label)
const lastDay = computed(() => props.month === null ? 0 : new Date(Date.UTC(props.year, props.month, 0)).getUTCDate())
const job = ref<HistoricalImport | null>(null)
const error = ref('')
const unavailable = ref(false)
const reading = ref(false)
const submitting = ref(false)
const active = computed(() => job.value?.status === 'QUEUED' || job.value?.status === 'RUNNING')
const userExpanded = ref(false)
const isExpanded = computed(() => !props.collapsible || userExpanded.value || active.value || Boolean(error.value))
let generation = 0
let poll: ReturnType<typeof setTimeout> | undefined

const compactStatusBadge = computed(() => {
  if (active.value) {
    return { label: 'Berjalan', className: 'border-clinical-200 bg-clinical-50 text-clinical-700' }
  }
  if (job.value?.status === 'SUCCESS') {
    return { label: 'Selesai', className: 'border-emerald-200 bg-emerald-50 text-emerald-700' }
  }
  if (job.value?.status === 'FAILED') {
    return { label: 'Gagal', className: 'border-rose-200 bg-rose-50 text-rose-700' }
  }
  return null
})

const activity = computed(() => {
  if (!job.value) return ''
  if (job.value.status === 'QUEUED') return 'Impor masuk antrean.'
  if (job.value.status === 'FAILED') return job.value.error_message || 'Impor gagal.'
  if (job.value.status === 'SUCCESS') return 'Impor selesai. Ringkasan telah diperbarui.'
  const progress = job.value.progress
  if (progress.stage === 'SAVING') return 'Menyimpan hasil dan memperbarui ringkasan…'
  if (progress.stage === 'VKLAIM') {
    return `V-Klaim: ${progress.days_done} dari ${progress.days_total} hari diperiksa. ${formatInteger(progress.matched)} SEP cocok.`
  }
  return `Menarik dari SIMRS. ${formatInteger(progress.simrs_fetched)} SEP telah dibaca.`
})

function schedule(run: number): void {
  if (active.value) poll = setTimeout(() => { void readLatest(run) }, 2500)
}

async function readLatest(run: number): Promise<void> {
  reading.value = true
  try {
    const result = await apiGet<{ data: HistoricalImport | null }>('/sync/imports', {
      tahun: props.year,
      bulan: props.month,
    })
    if (run !== generation) return
    const completed = active.value && job.value?.id === result.data?.id && result.data?.status === 'SUCCESS'
    job.value = result.data
    unavailable.value = false
    error.value = ''
    if (completed) emit('completed')
  } catch (err) {
    if (run !== generation) return
    unavailable.value = err instanceof ApiError && err.status === 503
    error.value = err instanceof ApiError ? err.message : 'Status impor tidak dapat dimuat.'
  } finally {
    if (run === generation) {
      reading.value = false
      schedule(run)
    }
  }
}

async function startImport(): Promise<void> {
  if (!closedPeriod.value || submitting.value || reading.value || active.value) return
  const run = generation
  submitting.value = true
  error.value = ''
  try {
    const result = await apiPost<{ data: HistoricalImport }>('/sync/imports', { tahun: props.year, bulan: props.month })
    if (run !== generation) return
    job.value = result.data
    schedule(run)
  } catch (err) {
    if (run !== generation) return
    error.value = err instanceof ApiError ? err.message : 'Permintaan impor gagal dikirim.'
  } finally {
    submitting.value = false
  }
}

watch(() => [props.year, props.month], () => {
  clearTimeout(poll)
  generation++
  job.value = null
  error.value = ''
  unavailable.value = false
  reading.value = false
  if (closedPeriod.value) void readLatest(generation)
}, { immediate: true })

onBeforeUnmount(() => {
  generation++
  clearTimeout(poll)
})
</script>

<template>
  <section
    class="no-print card-surface"
    :class="props.collapsible && !isExpanded ? 'px-4 py-2.5 sm:px-5' : 'px-4 py-3.5 sm:px-5'"
    aria-label="Impor Historis"
  >
    <!-- Compact 1-line collapsed bar (when collapsible and idle) -->
    <div
      v-if="props.collapsible && !isExpanded"
      class="flex flex-wrap items-center justify-between gap-2"
    >
      <div class="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1 text-xs">
        <h2 class="font-bold text-slate-900">Impor Historis</h2>
        <span class="text-slate-300" aria-hidden="true">·</span>
        <p v-if="closedPeriod" class="text-slate-600">
          1–{{ lastDay }} {{ monthLabel }} {{ year }} (SIMRS &amp; V-Klaim)
        </p>
        <p v-else class="text-slate-500">Pilih bulan berakhir di filter dashboard</p>
        <span
          v-if="compactStatusBadge"
          class="badge-pill border text-[10px] font-semibold"
          :class="compactStatusBadge.className"
        >
          {{ compactStatusBadge.label }}
        </span>
      </div>
      <button
        type="button"
        class="no-print inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 transition-colors hover:border-clinical-300 hover:bg-clinical-50 hover:text-clinical-700"
        :aria-expanded="isExpanded"
        @click="userExpanded = true"
      >
        <span>Buka Panel</span>
        <ChevronDown class="h-3.5 w-3.5" aria-hidden="true" />
      </button>
    </div>

    <!-- Full expanded view -->
    <template v-else>
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div class="flex items-center gap-2">
            <h2 class="text-sm font-bold text-slate-900">Impor Historis</h2>
            <span
              v-if="compactStatusBadge"
              class="badge-pill border text-[10px] font-semibold"
              :class="compactStatusBadge.className"
            >
              {{ compactStatusBadge.label }}
            </span>
          </div>
          <p v-if="closedPeriod" class="mt-1 text-xs text-slate-600">
            Tanggal pulang 1–{{ lastDay }} {{ monthLabel }} {{ year }} · SIMRS dan V-Klaim
          </p>
          <p v-else class="mt-1 text-xs text-slate-600">Pilih bulan yang sudah berakhir di filter dashboard.</p>
        </div>
        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="!closedPeriod || unavailable || active || submitting || reading"
            class="rounded-lg border border-clinical-300 bg-white px-3 py-2 text-xs font-semibold text-clinical-700 hover:bg-clinical-50 disabled:opacity-60"
            @click="startImport()"
          >
            {{ submitting ? 'Mengantrekan…' : active ? 'Impor sedang berjalan' : job?.status === 'FAILED' ? 'Coba Lagi' : 'Mulai Impor' }}
          </button>
          <button
            v-if="props.collapsible && !active && !error"
            type="button"
            class="no-print inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-2 text-xs font-medium text-slate-600 hover:bg-slate-50"
            :aria-expanded="isExpanded"
            title="Ringkas panel Impor Historis"
            @click="userExpanded = false"
          >
            <ChevronUp class="h-3.5 w-3.5" aria-hidden="true" />
            <span class="sr-only">Ringkas</span>
          </button>
        </div>
      </div>
      <p role="status" aria-atomic="true" :class="activity ? 'mt-2 text-xs font-medium' : 'sr-only'" class="text-slate-700">
        {{ activity }}
      </p>
      <p v-if="error" role="alert" class="mt-2 text-xs font-medium text-rose-700">{{ error }}</p>
      <dl v-if="job?.status === 'SUCCESS'" class="mt-2 grid gap-1 text-xs text-slate-700 sm:grid-cols-3">
        <div><dt class="font-semibold">SEP SIMRS tersimpan</dt><dd class="tabular-nums">{{ formatInteger(job.progress.simrs_saved) }}</dd></div>
        <div><dt class="font-semibold">Padanan V-Klaim tersimpan</dt><dd class="tabular-nums">{{ formatInteger(job.progress.vklaim_saved) }}</dd></div>
        <div><dt class="font-semibold">SEP SIMRS tanpa padanan</dt><dd class="tabular-nums">{{ formatInteger(job.progress.simrs_fetched - job.progress.matched) }}</dd></div>
      </dl>
    </template>
  </section>
</template>
