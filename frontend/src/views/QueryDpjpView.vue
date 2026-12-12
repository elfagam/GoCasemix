<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, CheckCircle2, MessageSquarePlus, RefreshCw, X } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import {
  ApiError,
  createDpjpQuery,
  fetchDocumentation,
  fetchDpjpQueriesDashboard,
  listDpjpQueries,
  updateDpjpQuery,
} from '@/lib/api'
import { formatDecimal, formatInteger, formatPercent, formatSmfLabel } from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  D08Result,
  D12DocumentationData,
  DPJPQuery,
  KpiTargetStatus,
  NarrativePayload,
  RoleCode,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const MUTATE_ROLES: ReadonlySet<RoleCode> = new Set([
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])

const canMutateQuery = computed<boolean>(() =>
  authStore.role ? MUTATE_ROLES.has(authStore.role) : false,
)

const loading = ref(false)
const d08Loading = ref(false)
const listLoading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)

const d12 = ref<D12DocumentationData | null>(null)
const d08 = ref<D08Result | null>(null)
const d08Narrative = ref<NarrativePayload | null>(null)
const dpjpQueries = ref<DPJPQuery[]>([])

// Modals state
const showCreateModal = ref(false)
const answeringQuery = ref<DPJPQuery | null>(null)
const submitting = ref(false)
const formError = ref<string | null>(null)

function nowLocalDateTime(): string {
  const d = new Date()
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function toIsoTimestamp(localDateTime: string): string {
  const parsed = new Date(localDateTime)
  return Number.isNaN(parsed.getTime()) ? new Date().toISOString() : parsed.toISOString()
}

function formatDateTimeId(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

const createForm = reactive({
  no_sep: '',
  smf_code: '',
  kode_dpjp: '',
  waktu_query: nowLocalDateTime(),
  isu: '',
})

const answerForm = reactive({
  waktu_jawab: nowLocalDateTime(),
  kode_berubah: false,
})

async function loadData(): Promise<void> {
  loading.value = true
  d08Loading.value = true
  listLoading.value = true
  errorMessage.value = null

  try {
    const listQuery = {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      smf_code: appStore.filters.smf_code || undefined,
    }

    const [d12Res, d08Res, listRes] = await Promise.allSettled([
      fetchDocumentation(appStore.filters),
      fetchDpjpQueriesDashboard(appStore.filters),
      listDpjpQueries(listQuery),
    ])

    if (d12Res.status === 'fulfilled') {
      d12.value = d12Res.value
    } else {
      const err = d12Res.reason
      errorMessage.value =
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal memuat data Kelengkapan Resume Medis (D12) dari server.'
    }

    if (d08Res.status === 'fulfilled') {
      d08.value = d08Res.value.d08
      d08Narrative.value = d08Res.value.narrative
    } else if (!errorMessage.value) {
      const err = d08Res.reason
      errorMessage.value =
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal memuat data Respons Query DPJP (D08) dari server.'
    }

    if (listRes.status === 'fulfilled') {
      dpjpQueries.value = listRes.value
    }
  } finally {
    loading.value = false
    d08Loading.value = false
    listLoading.value = false
  }
}

watch(
  () => [
    appStore.filters.tahun,
    appStore.filters.bulan,
    appStore.filters.smf_code,
  ],
  () => {
    void loadData()
  },
)

onMounted(() => {
  void loadData()
})

// ---------------------------------------------------------------------------
// D12 Computed (Preserved from Phase 1)
// ---------------------------------------------------------------------------

const targetPct = computed(() => d12.value?.target_kepatuhan_pct ?? 90)

const complianceStatus = computed<KpiTargetStatus>(() => {
  const pct = d12.value?.kepatuhan_resume_24_jam_pct
  if (pct === null || pct === undefined) return 'NEUTRAL'
  return pct >= targetPct.value ? 'ON_TARGET' : 'BELOW_TARGET'
})

const sortedSmfRows = computed(() => {
  const rows = d12.value?.by_smf ?? []
  return [...rows].sort((a, b) => (a.kepatuhan_pct ?? -1) - (b.kepatuhan_pct ?? -1))
})

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (d12.value?.narrative) return d12.value.narrative
  if (!d12.value) return null

  const pct = d12.value.kepatuhan_resume_24_jam_pct
  const belowCount = sortedSmfRows.value.filter(
    (r) => r.kepatuhan_pct !== null && r.kepatuhan_pct < targetPct.value,
  ).length
  const lowestSmf = sortedSmfRows.value.find((r) => r.kepatuhan_pct !== null)

  const severity =
    pct === null
      ? 'OK'
      : pct >= targetPct.value
        ? 'OK'
        : pct < 75
          ? 'CRITICAL'
          : 'WARNING'

  const bullets: string[] = [
    `Sebanyak ${formatInteger(d12.value.resume_tepat_24_jam)} dari ${formatInteger(d12.value.total_ri)} episode Rawat Inap menyelesaikan resume medis ≤ 24 jam (${formatInteger(d12.value.resume_terlambat)} terlambat).`,
  ]
  if (lowestSmf) {
    bullets.push(
      `SMF dengan kepatuhan terendah: ${lowestSmf.smf_label || formatSmfLabel(lowestSmf.smf_code)} (${formatPercent(lowestSmf.kepatuhan_pct)}).`,
    )
  }
  bullets.push(
    `${formatInteger(belowCount)} SMF berada di bawah target minimal ${formatPercent(targetPct.value)}.`,
  )

  return {
    severity,
    headline: `Kepatuhan Resume Medis RI ≤ 24 jam mencapai ${formatPercent(pct)} dibandingkan target ${formatPercent(targetPct.value)}.`,
    bullets,
  }
})

/** D12 Gauge Chart: Overall Resume <= 24 Jam Compliance */
const d12GaugeOption = computed<EChartsCoreOption | null>(() => {
  const pct = d12.value?.kepatuhan_resume_24_jam_pct
  if (pct === null || pct === undefined) return null

  const targetRatio = Math.min(1, Math.max(0, targetPct.value / 100))

  return {
    series: [
      {
        type: 'gauge',
        startAngle: 200,
        endAngle: -20,
        min: 0,
        max: 100,
        center: ['50%', '58%'],
        radius: '92%',
        axisLine: {
          lineStyle: {
            width: 14,
            color: [
              [0.75, '#e11d48'],
              [targetRatio, '#f59e0b'],
              [1, '#0d9488'],
            ],
          },
        },
        pointer: {
          length: '58%',
          width: 5,
          itemStyle: { color: '#0f172a' },
        },
        axisTick: { show: false },
        splitLine: { length: 8, lineStyle: { color: '#ffffff', width: 2 } },
        axisLabel: {
          distance: 18,
          color: '#64748b',
          fontSize: 10,
          formatter: '{value}%',
        },
        title: {
          offsetCenter: [0, '36%'],
          color: '#64748b',
          fontSize: 11,
        },
        detail: {
          valueAnimation: true,
          fontSize: 24,
          fontWeight: 700,
          color: pct >= targetPct.value ? '#0f766e' : '#be123c',
          offsetCenter: [0, '14%'],
          formatter: (val: number) => `${val.toFixed(2).replace('.', ',')}%`,
        },
        data: [
          {
            value: Number(pct.toFixed(2)),
            name: `Target ≥ ${targetPct.value}%`,
          },
        ],
      },
    ],
  }
})

/** D12 Bar Chart per SMF with Target 90% MarkLine */
const d12BarOption = computed<EChartsCoreOption | null>(() => {
  if (sortedSmfRows.value.length === 0) return null

  const labels = sortedSmfRows.value.map(
    (r) => r.smf_label || formatSmfLabel(r.smf_code),
  )

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = sortedSmfRows.value[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.smf_label || formatSmfLabel(row.smf_code)}</div>`,
          `<div>Total RI: <strong>${formatInteger(row.total_ri)}</strong></div>`,
          `<div>Tepat ≤ 24 Jam: <strong>${formatInteger(row.resume_tepat_24_jam)}</strong></div>`,
          `<div>Terlambat: <strong>${formatInteger(row.resume_terlambat)}</strong></div>`,
          `<div>Kepatuhan: <strong>${formatPercent(row.kepatuhan_pct)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 24, left: 48, right: 24, bottom: 48 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLabel: { color: '#475569', fontSize: 10, rotate: labels.length > 5 ? 20 : 0 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: 100,
      axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: 'Kepatuhan ≤ 24 Jam (%)',
        type: 'bar',
        barMaxWidth: 28,
        data: sortedSmfRows.value.map((r) => {
          const val = r.kepatuhan_pct ?? 0
          const color = val >= targetPct.value ? '#0d9488' : val >= 75 ? '#f59e0b' : '#e11d48'
          return {
            value: val,
            itemStyle: { color, borderRadius: [4, 4, 0, 0] },
          }
        }),
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: '#0284c7', type: 'dashed', width: 1.5 },
          label: {
            formatter: `Target ${targetPct.value}%`,
            color: '#0369a1',
            fontSize: 11,
          },
          data: [{ yAxis: targetPct.value }],
        },
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// D08 Computed & Chart (Wave 2)
// ---------------------------------------------------------------------------

const slaHours = computed<number>(() => d08.value?.sla_hours ?? 48)

const d08SlaStatus = computed<KpiTargetStatus>(() => {
  const val = d08.value?.kepatuhan_sla_pct
  if (val === null || val === undefined) return 'NEUTRAL'
  return val >= 85 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const effectiveD08Narrative = computed<NarrativePayload | null>(() => {
  if (d08Narrative.value) return d08Narrative.value
  if (!d08.value) return null
  const overdue = d08.value.terbuka_lewat_48j_count
  const pct = d08.value.kepatuhan_sla_pct
  const severity = overdue > 0 ? 'CRITICAL' : pct !== null && pct < 85 ? 'WARNING' : 'OK'
  return {
    severity,
    headline: `Kepatuhan respons Query DPJP ≤ ${slaHours.value} jam mencapai ${formatPercent(pct)} dengan rata-rata durasi ${formatDecimal(d08.value.rata_durasi_jam, 'jam')}.`,
    bullets: [
      `Total ${formatInteger(d08.value.total_query)} query tercatat, ${formatInteger(d08.value.terjawab_count)} telah dijawab (${formatInteger(d08.value.tepat_waktu_sla_count)} tepat waktu SLA).`,
      `Terdapat ${formatInteger(overdue)} query terbuka yang telah melewati batas ${slaHours.value} jam dan memerlukan eskalasi.`,
      `Sebanyak ${formatInteger(d08.value.kode_berubah_count)} query menghasilkan pembaruan kode diagnosis/prosedur.`,
    ],
  }
})

const sortedDpjpRows = computed(() => {
  const rows = d08.value?.by_dpjp ?? []
  return [...rows].sort((a, b) => (a.kepatuhan_sla_pct ?? -1) - (b.kepatuhan_sla_pct ?? -1))
})

const d08BarOption = computed<EChartsCoreOption | null>(() => {
  if (sortedDpjpRows.value.length === 0) return null

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = sortedDpjpRows.value[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.kode_dpjp} (${formatSmfLabel(row.smf_code)})</div>`,
          `<div>Total Query: <strong>${formatInteger(row.total_query)}</strong> · Terjawab: <strong>${formatInteger(row.terjawab_count)}</strong></div>`,
          `<div>Kepatuhan SLA ≤ ${slaHours.value}j: <strong>${formatPercent(row.kepatuhan_sla_pct)}</strong></div>`,
          `<div>Rata Durasi: <strong>${formatDecimal(row.rata_durasi_jam, 'jam')}</strong></div>`,
          `<div>Terbuka &gt; 48j: <strong style="color:#be123c">${formatInteger(row.terbuka_lewat_48j_count)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 24, left: 48, right: 24, bottom: 48 },
    xAxis: {
      type: 'category',
      data: sortedDpjpRows.value.map((r) => r.kode_dpjp),
      axisLabel: { color: '#475569', fontSize: 10, rotate: sortedDpjpRows.value.length > 6 ? 20 : 0 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: 100,
      axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: `Kepatuhan SLA ≤ ${slaHours.value}j (%)`,
        type: 'bar',
        barMaxWidth: 30,
        data: sortedDpjpRows.value.map((r) => {
          const val = r.kepatuhan_sla_pct ?? 0
          const color = val >= 85 ? '#0d9488' : val >= 70 ? '#f59e0b' : '#e11d48'
          return {
            value: val,
            itemStyle: { color, borderRadius: [4, 4, 0, 0] },
          }
        }),
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: '#0284c7', type: 'dashed', width: 1.5 },
          label: { formatter: 'Target 85%', color: '#0369a1', fontSize: 11 },
          data: [{ yAxis: 85 }],
        },
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// CRUD Handlers: Create & Answer DPJP Query
// ---------------------------------------------------------------------------

function openCreateModal(): void {
  formError.value = null
  createForm.no_sep = ''
  createForm.smf_code = authStore.isSmfLocked
    ? authStore.lockedSmfCode
    : appStore.filters.smf_code || appStore.smfOptions[0]?.value || 'PENYAKIT_DALAM'
  createForm.kode_dpjp = ''
  createForm.waktu_query = nowLocalDateTime()
  createForm.isu = ''
  showCreateModal.value = true
}

async function submitCreateQuery(): Promise<void> {
  formError.value = null
  if (
    !createForm.no_sep.trim() ||
    !createForm.smf_code ||
    !createForm.kode_dpjp.trim() ||
    !createForm.isu.trim()
  ) {
    formError.value = 'No. SEP, SMF, Kode DPJP, dan isu klarifikasi wajib diisi.'
    return
  }
  submitting.value = true
  try {
    await createDpjpQuery({
      no_sep: createForm.no_sep.trim(),
      smf_code: createForm.smf_code,
      kode_dpjp: createForm.kode_dpjp.trim().toUpperCase(),
      waktu_query: toIsoTimestamp(createForm.waktu_query),
      isu: createForm.isu.trim(),
    })
    showCreateModal.value = false
    feedbackMessage.value = 'Query klarifikasi DPJP berhasil dicatat.'
    await loadData()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal menyimpan Query DPJP.'
  } finally {
    submitting.value = false
  }
}

function openAnswerModal(row: DPJPQuery): void {
  formError.value = null
  answeringQuery.value = row
  answerForm.waktu_jawab = nowLocalDateTime()
  answerForm.kode_berubah = Boolean(row.kode_berubah)
}

async function submitAnswerQuery(): Promise<void> {
  if (!answeringQuery.value) return
  formError.value = null
  submitting.value = true
  try {
    await updateDpjpQuery(answeringQuery.value.id, {
      waktu_jawab: toIsoTimestamp(answerForm.waktu_jawab),
      kode_berubah: answerForm.kode_berubah,
    })
    answeringQuery.value = null
    feedbackMessage.value = 'Respons DPJP berhasil dicatat dan durasi SLA diperbarui.'
    await loadData()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal mencatat jawaban Query DPJP.'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <!-- Filter Bar (RI-only for D12) -->
    <FilterBar :show-jenis-rawat="false" :loading="loading || d08Loading" @refresh="loadData()" />

    <!-- Error / Feedback Alerts -->
    <div
      v-if="errorMessage"
      role="alert"
      class="no-print flex flex-wrap items-center justify-between gap-3 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-800"
    >
      <div class="flex items-center gap-2">
        <AlertCircle class="h-4 w-4 shrink-0 text-rose-600" />
        <span>{{ errorMessage }}</span>
      </div>
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded-md border border-rose-300 bg-white px-2.5 py-1 font-semibold text-rose-700 hover:bg-rose-100"
        @click="loadData()"
      >
        <RefreshCw class="h-3 w-3" />
        Coba Lagi
      </button>
    </div>

    <div
      v-if="feedbackMessage"
      class="no-print flex items-center justify-between gap-3 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-xs text-emerald-800"
    >
      <div class="flex items-center gap-2">
        <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-600" />
        <span>{{ feedbackMessage }}</span>
      </div>
      <button type="button" class="text-emerald-700 hover:text-emerald-900" @click="feedbackMessage = null">
        <X class="h-3.5 w-3.5" />
      </button>
    </div>

    <!-- =================================================================== -->
    <!-- BAGIAN 1: D08 — QUERY KODER & RESPONS DPJP (<= 48 JAM · WAVE 2)     -->
    <!-- =================================================================== -->
    <NarrativeCard
      :narrative="effectiveD08Narrative"
      title="Jawaban Singkat — Ketepatan Respons Query DPJP (D08)"
      :subtitle="`Monitoring SLA respons klarifikasi klinis DPJP ≤ ${slaHours} jam (FRM-003 / REG-003 · Zero PII)`"
      :loading="d08Loading"
    />

    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <KpiCard
        code="D08"
        :label="`Kepatuhan SLA ≤ ${slaHours} Jam`"
        :value="d08?.kepatuhan_sla_pct ?? null"
        format="percent"
        target-label="Target ≥ 85,00%"
        :status="d08SlaStatus"
        :delta-text="
          d08 ? `${formatInteger(d08.tepat_waktu_sla_count)} / ${formatInteger(d08.terjawab_count)} terjawab` : null
        "
        :loading="d08Loading"
      />
      <KpiCard
        code="D08"
        label="Rata-Rata Durasi Respons"
        :value="d08?.rata_durasi_jam ?? null"
        format="decimal"
        unit-suffix="jam"
        :target-label="`Batas SLA ${slaHours} jam kontinu`"
        :loading="d08Loading"
      />
      <KpiCard
        code="D08"
        label="Query Terbuka > 48 Jam"
        :value="d08?.terbuka_lewat_48j_count ?? null"
        format="integer"
        target-label="Target 0 query overdue"
        :status="(d08?.terbuka_lewat_48j_count ?? 0) === 0 ? 'ON_TARGET' : 'BELOW_TARGET'"
        :delta-tone="(d08?.terbuka_lewat_48j_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="d08Loading"
      />
      <KpiCard
        code="D08"
        label="Query Mengubah Kode"
        :value="d08?.kode_berubah_count ?? null"
        format="integer"
        target-label="Dampak akurasi koding"
        :delta-text="d08 ? `Dari ${formatInteger(d08.total_query)} total query` : null"
        delta-tone="positive"
        :loading="d08Loading"
      />
    </section>

    <!-- D08 Bar Chart & Summary Table per DPJP -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-5">
      <div class="card-surface print-avoid-break p-5 lg:col-span-3">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">
            D08 — Kepatuhan SLA Respons Query per DPJP (≤ {{ slaHours }} Jam)
          </h2>
          <p class="text-xs text-slate-500">
            Diurutkan dari kepatuhan terendah untuk koordinasi Komite Medik &amp; Ketua SMF.
          </p>
        </div>
        <BaseChart
          :option="d08BarOption"
          :loading="d08Loading"
          height="260px"
          empty-text="Belum ada data respons Query DPJP (D08) untuk filter yang dipilih."
          aria-label="Grafik batang D08 Kepatuhan SLA per DPJP"
        />
      </div>

      <div class="card-surface print-avoid-break overflow-hidden lg:col-span-2">
        <div class="border-b border-slate-200 px-4 py-3">
          <h3 class="text-sm font-bold text-slate-900">Ringkasan per DPJP</h3>
        </div>
        <div class="max-h-[300px] overflow-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-3 py-2.5">DPJP / SMF</th>
                <th class="px-3 py-2.5 text-right">Jawab/Total</th>
                <th class="px-3 py-2.5 text-right">SLA %</th>
                <th class="px-3 py-2.5 text-right">&gt; 48j</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="sortedDpjpRows.length === 0">
                <td colspan="4" class="px-3 py-6 text-center text-slate-500">
                  Belum ada data agregat per DPJP.
                </td>
              </tr>
              <tr
                v-for="row in sortedDpjpRows"
                :key="`${row.kode_dpjp}-${row.smf_code}`"
                class="hover:bg-slate-50/70"
              >
                <td class="px-3 py-2">
                  <div class="font-mono text-[11px] font-bold text-slate-900">{{ row.kode_dpjp }}</div>
                  <div class="text-[10px] text-slate-500">
                    {{ formatSmfLabel(row.smf_code) }} · {{ formatDecimal(row.rata_durasi_jam, 'jam') }}
                  </div>
                </td>
                <td class="px-3 py-2 text-right tabular-nums">
                  {{ formatInteger(row.terjawab_count) }}/{{ formatInteger(row.total_query) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-bold tabular-nums"
                  :class="
                    row.kepatuhan_sla_pct !== null && row.kepatuhan_sla_pct >= 85
                      ? 'text-emerald-700'
                      : 'text-rose-700'
                  "
                >
                  {{ formatPercent(row.kepatuhan_sla_pct) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-semibold tabular-nums"
                  :class="row.terbuka_lewat_48j_count > 0 ? 'text-rose-700' : 'text-slate-500'"
                >
                  {{ formatInteger(row.terbuka_lewat_48j_count) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- D08 Operational Register & CRUD -->
    <section class="card-surface overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5">
        <div>
          <h3 class="text-sm font-bold text-slate-900">
            Register Query DPJP (FRM-003 / REG-003 · Zero PII)
          </h3>
          <p class="text-xs text-slate-500">
            Menampilkan <code class="font-mono">no_sep</code>, SMF, kode DPJP, isu klarifikasi, dan durasi respons.
          </p>
        </div>
        <button
          v-if="canMutateQuery"
          type="button"
          class="no-print inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
          @click="openCreateModal()"
        >
          <MessageSquarePlus class="h-3.5 w-3.5" />
          Buat Query DPJP
        </button>
      </div>

      <div class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">No. SEP</th>
              <th class="px-4 py-3">DPJP / SMF</th>
              <th class="px-4 py-3">Isu Klarifikasi</th>
              <th class="px-4 py-3">Waktu Query</th>
              <th class="px-4 py-3">Waktu Jawab</th>
              <th class="px-4 py-3 text-right">Durasi (Jam)</th>
              <th class="px-4 py-3 text-center">Kode Berubah</th>
              <th v-if="canMutateQuery" class="no-print px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="listLoading && dpjpQueries.length === 0">
              <td :colspan="canMutateQuery ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                Memuat register Query DPJP...
              </td>
            </tr>
            <tr v-else-if="dpjpQueries.length === 0">
              <td :colspan="canMutateQuery ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan Query DPJP untuk filter ini.
              </td>
            </tr>
            <tr v-for="row in dpjpQueries" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5 font-mono text-[11px] font-semibold text-slate-900">
                {{ row.no_sep }}
              </td>
              <td class="px-4 py-2.5">
                <div class="font-mono text-[11px] font-bold text-slate-900">{{ row.kode_dpjp }}</div>
                <div class="text-[10px] text-slate-500">{{ formatSmfLabel(row.smf_code) }}</div>
              </td>
              <td class="px-4 py-2.5 font-medium text-slate-800">{{ row.isu }}</td>
              <td class="px-4 py-2.5 tabular-nums text-[11px]">{{ formatDateTimeId(row.waktu_query) }}</td>
              <td class="px-4 py-2.5 tabular-nums text-[11px]">
                <span v-if="row.waktu_jawab">{{ formatDateTimeId(row.waktu_jawab) }}</span>
                <span v-else class="badge-pill bg-amber-50 text-[10px] font-semibold text-amber-800">
                  MENUNGGU
                </span>
              </td>
              <td
                class="px-4 py-2.5 text-right font-semibold tabular-nums"
                :class="
                  row.durasi_jam !== null && row.durasi_jam !== undefined
                    ? row.durasi_jam <= slaHours
                      ? 'text-emerald-700'
                      : 'text-rose-700'
                    : 'text-slate-400'
                "
              >
                {{ formatDecimal(row.durasi_jam) }}
              </td>
              <td class="px-4 py-2.5 text-center">
                <span
                  v-if="row.kode_berubah === true"
                  class="badge-pill bg-clinical-50 text-[10px] font-semibold text-clinical-700"
                >
                  YA
                </span>
                <span
                  v-else-if="row.kode_berubah === false"
                  class="badge-pill bg-slate-100 text-[10px] font-semibold text-slate-600"
                >
                  TIDAK
                </span>
                <span v-else class="text-slate-400">—</span>
              </td>
              <td v-if="canMutateQuery" class="no-print px-4 py-2.5 text-right">
                <button
                  type="button"
                  class="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                  @click="openAnswerModal(row)"
                >
                  {{ row.waktu_jawab ? 'Ubah Jawab' : 'Catat Jawab' }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- =================================================================== -->
    <!-- BAGIAN 2: D12 — KELENGKAPAN RESUME MEDIS RI <= 24 JAM (PHASE 1)     -->
    <!-- =================================================================== -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Dokumentasi Klinis & Resume Medis (D12)"
      subtitle="Capaian ketepatan penyelesaian Resume Medis Rawat Inap ≤ 24 jam per SMF"
      :loading="loading"
    />

    <!-- D12 KPI Cards -->
    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <KpiCard
        code="D12"
        label="Kepatuhan Resume ≤ 24 Jam"
        :value="d12?.kepatuhan_resume_24_jam_pct ?? null"
        format="percent"
        :target-label="`Target ≥ ${formatPercent(targetPct)}`"
        :status="complianceStatus"
        :loading="loading"
      />
      <KpiCard
        code="D12"
        label="Total Episode Rawat Inap"
        :value="d12?.total_ri ?? null"
        format="integer"
        target-label="Episode RI dengan data resume"
        :loading="loading"
      />
      <KpiCard
        code="D12"
        label="Resume Tepat Waktu (≤ 24 Jam)"
        :value="d12?.resume_tepat_24_jam ?? null"
        format="integer"
        target-label="Ditandatangani ≤ 24 jam pulang"
        delta-tone="positive"
        :loading="loading"
      />
      <KpiCard
        code="D12"
        label="Resume Terlambat (> 24 Jam)"
        :value="d12?.resume_terlambat ?? null"
        format="integer"
        target-label="Perlu tindak lanjut SMF/DPJP"
        :delta-tone="(d12?.resume_terlambat ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
    </section>

    <!-- D12 Gauge & Bar Charts -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-3">
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-2 flex items-center justify-between gap-2">
          <div>
            <h2 class="text-sm font-bold text-slate-900">D12 — Capaian Kepatuhan</h2>
            <p class="text-xs text-slate-500">Gauge keseluruhan vs target {{ targetPct }}%.</p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">RI ≤ 24 Jam</span>
        </div>
        <BaseChart
          :option="d12GaugeOption"
          :loading="loading"
          height="260px"
          empty-text="Belum ada data kepatuhan Resume Medis RI."
          aria-label="Gauge D12 Kepatuhan Resume Medis 24 Jam"
        />
      </div>

      <div class="card-surface print-avoid-break p-5 lg:col-span-2">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">
            D12 — Kepatuhan Resume Medis ≤ 24 Jam per SMF
          </h2>
          <p class="text-xs text-slate-500">
            Garis putus-putus menandai target minimal {{ targetPct }}%. Diurutkan dari kepatuhan terendah untuk prioritas pembinaan.
          </p>
        </div>
        <BaseChart
          :option="d12BarOption"
          :loading="loading"
          height="260px"
          empty-text="Belum ada data per SMF untuk filter yang dipilih."
          aria-label="Grafik batang D12 Kepatuhan Resume Medis per SMF"
        />
      </div>
    </section>

    <!-- D12 Summary Table per SMF -->
    <section class="card-surface print-avoid-break overflow-hidden">
      <div class="border-b border-slate-200 px-5 py-3.5">
        <h3 class="text-sm font-bold text-slate-900">
          Tabel Ringkas Kelengkapan &amp; Ketepatan Resume Medis per SMF (D12)
        </h3>
      </div>
      <div class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">SMF</th>
              <th class="px-4 py-3 text-right">Total RI</th>
              <th class="px-4 py-3 text-right">Tepat ≤ 24 Jam</th>
              <th class="px-4 py-3 text-right">Terlambat &gt; 24 Jam</th>
              <th class="px-4 py-3 text-right">Kepatuhan %</th>
              <th class="px-4 py-3 text-center">Status Target</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="sortedSmfRows.length === 0">
              <td colspan="6" class="px-4 py-6 text-center text-slate-500">
                Belum ada data Resume Medis per SMF untuk filter yang dipilih.
              </td>
            </tr>
            <tr
              v-for="row in sortedSmfRows"
              :key="row.smf_code"
              class="hover:bg-slate-50/70"
            >
              <td class="px-4 py-2.5 font-semibold text-slate-900">
                {{ row.smf_label || formatSmfLabel(row.smf_code) }}
              </td>
              <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.total_ri) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums text-emerald-700">
                {{ formatInteger(row.resume_tepat_24_jam) }}
              </td>
              <td class="px-4 py-2.5 text-right tabular-nums text-rose-700">
                {{ formatInteger(row.resume_terlambat) }}
              </td>
              <td class="px-4 py-2.5 text-right font-bold tabular-nums">
                {{ formatPercent(row.kepatuhan_pct) }}
              </td>
              <td class="px-4 py-2.5 text-center">
                <span
                  v-if="row.kepatuhan_pct !== null"
                  class="badge-pill border text-[10px] font-semibold"
                  :class="
                    row.kepatuhan_pct >= targetPct
                      ? 'border-emerald-200 bg-emerald-50 text-emerald-700'
                      : 'border-rose-200 bg-rose-50 text-rose-700'
                  "
                >
                  {{ row.kepatuhan_pct >= targetPct ? 'SESUAI TARGET' : 'PERLU PERHATIAN' }}
                </span>
                <span v-else class="text-slate-400">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- Modal: Create DPJP Query -->
    <div
      v-if="showCreateModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">Buat Query Klarifikasi DPJP (FRM-003 · Zero PII)</h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="showCreateModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreateQuery">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="block font-semibold text-slate-700">No. SEP *</label>
              <input
                v-model="createForm.no_sep"
                type="text"
                required
                placeholder="1801R001..."
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">SMF *</label>
              <select
                v-model="createForm.smf_code"
                required
                :disabled="authStore.isSmfLocked"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                  {{ smf.label }}
                </option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Kode DPJP *</label>
              <input
                v-model="createForm.kode_dpjp"
                type="text"
                required
                placeholder="DPJP-PD-01"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Waktu Kirim Query *</label>
              <input
                v-model="createForm.waktu_query"
                type="datetime-local"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Isu Klarifikasi (Tanpa Data Identitas Pasien) *</label>
            <textarea
              v-model="createForm.isu"
              rows="3"
              required
              placeholder="Contoh: Konfirmasi spesifikasi sepsis / komorbid gagal ginjal akut pada resume"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showCreateModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Query' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Modal: Answer DPJP Query -->
    <div
      v-if="answeringQuery"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">
            Catat Jawaban DPJP · <span class="font-mono">{{ answeringQuery.no_sep }}</span>
          </h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="answeringQuery = null">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitAnswerQuery">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div class="rounded-lg border border-slate-200 bg-slate-50 p-3 text-[11px] text-slate-700">
            <div><strong>DPJP:</strong> {{ answeringQuery.kode_dpjp }} ({{ formatSmfLabel(answeringQuery.smf_code) }})</div>
            <div class="mt-1"><strong>Isu:</strong> {{ answeringQuery.isu }}</div>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Waktu Jawab DPJP *</label>
            <input
              v-model="answerForm.waktu_jawab"
              type="datetime-local"
              required
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <label class="flex items-center gap-2 rounded-lg border border-slate-200 px-3 py-2.5 font-medium text-slate-700">
            <input
              v-model="answerForm.kode_berubah"
              type="checkbox"
              class="h-4 w-4 rounded border-slate-300 text-clinical-600 focus:ring-clinical-500"
            />
            <span>Jawaban DPJP mengubah kode diagnosis / prosedur INA-CBG / iDRG</span>
          </label>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="answeringQuery = null"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Jawaban' }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>
