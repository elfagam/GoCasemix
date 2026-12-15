<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import type { EChartsCoreOption } from 'echarts'
import {
  Activity,
  AlertCircle,
  AlertTriangle,
  ArrowDown,
  ArrowRight,
  BellRing,
  CheckCircle2,
  Clock,
  Download,
  FileCheck2,
  RefreshCw,
  ShieldAlert,
  Wallet,
} from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import EKlaimDispatchCheck from '@/components/EKlaimDispatchCheck.vue'
import FilterBar from '@/components/FilterBar.vue'
import HistoricalImportPanel from '@/components/HistoricalImportPanel.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import SepPipelineCard from '@/components/SepPipelineCard.vue'
import { ApiError, downloadCsvExport, fetchDashboardSummary, fetchEKlaim510xSummary, fetchWatchlist } from '@/lib/api'
import {
  formatDecimal,
  formatInteger,
  formatPercent,
  formatRupiah,
  formatRupiahCompact,
  SHORT_MONTH_LABELS,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  D01SummaryData,
  D02MonthlyPoint,
  EKlaim510xDashboardSummary,
  KpiTargetStatus,
  MetricTargetStatus,
  NarrativePayload,
  TabRouteName,
  WatchlistData,
  WatchlistItem,
} from '@/types/casemix'

type D02ChartMode = 'volume' | 'nilai' | 'gabungan'
type WatchlistFilter = 'ALL' | 'CRITICAL' | 'WARNING'

const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()

const loading = ref(false)
const watchlistLoading = ref(false)
const errorMessage = ref<string | null>(null)
const d01 = ref<D01SummaryData | null>(null)
const d02Points = ref<D02MonthlyPoint[]>([])
const apiNarrative = ref<NarrativePayload | null>(null)
const generatedAt = ref<string | null>(null)
const servicePeriod = ref('')
const reportTime = computed(() =>
  generatedAt.value
    ? new Intl.DateTimeFormat('id-ID', {
        dateStyle: 'medium',
        timeStyle: 'short',
        timeZone: 'Asia/Makassar',
      }).format(new Date(generatedAt.value))
    : '',
)
const watchlist = ref<WatchlistData | null>(null)
const watchlistUnavailable = ref(false)
const eklaim510x = ref<EKlaim510xDashboardSummary | null>(null)
const exportingWatchlist = ref(false)
const watchlistExportError = ref<string | null>(null)
const refreshFeedback = ref<{ state: 'pending' | 'success' | 'partial'; text: string } | null>(null)
const d02Mode = ref<D02ChartMode>('volume')
const watchlistFilter = ref<WatchlistFilter>('ALL')
let latestLoad = 0

async function handleExportWatchlistCsv(): Promise<void> {
  exportingWatchlist.value = true
  watchlistExportError.value = null
  const tahun = appStore.filters.tahun
  const bulanPart = appStore.filters.bulan ? `_b${String(appStore.filters.bulan).padStart(2, '0')}` : ''
  const filename = `watchlist_casemix_${tahun}${bulanPart}.csv`
  try {
    await downloadCsvExport('/exports/watchlist.csv', filename, {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      jenis_rawat:
        appStore.filters.jenis_rawat === 'ALL' ? undefined : appStore.filters.jenis_rawat,
      smf_code: appStore.filters.smf_code || undefined,
    })
  } catch (err) {
    watchlistExportError.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal mengekspor CSV Watchlist. Periksa koneksi atau izin akun Anda.'
  } finally {
    exportingWatchlist.value = false
  }
}

async function loadData(manual = false): Promise<void> {
  const load = ++latestLoad
  const filters = { ...appStore.filters }
  loading.value = true
  watchlistLoading.value = true
  errorMessage.value = null
  refreshFeedback.value = manual ? { state: 'pending', text: 'Sedang memuat ulang data…' } : null
  try {
    const [summaryRes, watchlistRes, summary510xRes] = await Promise.allSettled([
      fetchDashboardSummary(filters),
      fetchWatchlist(filters),
      fetchEKlaim510xSummary(filters),
    ])
    if (load !== latestLoad) return

    if (summaryRes.status === 'fulfilled') {
      const bundle = summaryRes.value
      d01.value = bundle.d01
      d02Points.value = bundle.d02?.points ?? []
      apiNarrative.value = bundle.narrative
      generatedAt.value = bundle.meta?.generated_at ?? null
      const month = filters.bulan ? SHORT_MONTH_LABELS[filters.bulan - 1] : 'Jan–Des'
      servicePeriod.value = `${month} ${filters.tahun}`
      if (bundle.meta?.enable_idrg !== undefined) {
        appStore.enableIdrg = bundle.meta.enable_idrg
      }
    } else {
      const err = summaryRes.reason
      d01.value = null
      d02Points.value = []
      apiNarrative.value = null
      generatedAt.value = null
      servicePeriod.value = ''
      const detail =
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Data Ringkasan Eksekutif (D01–D02) tidak dapat dimuat dari server.'
      errorMessage.value = manual ? `Muat ulang gagal. ${detail}` : detail
    }

    watchlistUnavailable.value = watchlistRes.status === 'rejected'
    watchlist.value = watchlistRes.status === 'fulfilled' ? watchlistRes.value : null
    eklaim510x.value = summary510xRes.status === 'fulfilled' ? summary510xRes.value : null

    if (manual) {
      if (summaryRes.status === 'rejected') {
        refreshFeedback.value = null
      } else if (watchlistUnavailable.value) {
        refreshFeedback.value = {
          state: 'partial',
          text: 'Ringkasan berhasil dimuat ulang. Watchlist gagal dimuat.',
        }
      } else {
        const total = summaryRes.value.d01.total_sep
        const result = total === 0 ? 'Belum ada SEP' : `${formatInteger(total)} SEP tersedia`
        refreshFeedback.value = {
          state: 'success',
          text: `Muat ulang berhasil. ${result} untuk filter ini.`,
        }
      }
    }
  } finally {
    if (load === latestLoad) {
      loading.value = false
      watchlistLoading.value = false
    }
  }
}

const VALID_TABS: ReadonlySet<string> = new Set<TabRouteName>([
  'ringkasan',
  'pending-umur',
  'koding-idrg',
  'query-dpjp',
  'biaya-rekonsiliasi',
  'audit-sdm',
])

const ACTION_TAB_ALIASES: Record<string, TabRouteName> = {
  'pending-aging': 'pending-umur',
  'coding-idrg': 'koding-idrg',
  documentation: 'query-dpjp',
  'dpjp-queries': 'query-dpjp',
  'cost-analysis': 'biaya-rekonsiliasi',
  reconciliation: 'biaya-rekonsiliasi',
  'audit-hr': 'audit-sdm',
}

function resolveActionTab(rawTab: string | undefined): TabRouteName | null {
  if (!rawTab) return null
  const normalized = rawTab.replace(/^\//, '').trim().toLowerCase()
  if (normalized in ACTION_TAB_ALIASES) return ACTION_TAB_ALIASES[normalized] ?? null
  if (VALID_TABS.has(normalized)) return normalized as TabRouteName
  return null
}

function canNavigateToTab(rawTab: string | undefined): boolean {
  const tab = resolveActionTab(rawTab)
  if (!tab) return false
  return authStore.canAccessRoute(tab)
}

function navigateToWatchlistTab(rawTab: string | undefined): void {
  const tab = resolveActionTab(rawTab)
  if (!tab || !authStore.canAccessRoute(tab)) return
  void router.push({ name: tab })
}

function openPendingPipeline(): void {
  if (!canNavigateToTab('pending-umur')) return
  const query = d01.value?.pending_without_register ? { buka: 'register-pending' } : {}
  void router.push({ name: 'pending-umur', query })
}

function scrollToWatchlist(): void {
  document.getElementById('watchlist-prioritas')?.scrollIntoView({
    behavior: 'smooth',
    block: 'start',
  })
}

function formatWatchlistValue(val: number, unit: string): string {
  const u = (unit || '').trim()
  const upper = u.toUpperCase()
  if (u === '%' || upper === 'PCT' || upper === 'PERCENT') {
    return formatPercent(val)
  }
  if (upper === 'RP' || upper === 'IDR') {
    return formatRupiahCompact(val)
  }
  const unitLabels: Record<string, string> = {
    COUNT: 'kasus',
    HOURS: 'jam',
    CALENDAR_DAYS: 'hari',
    BUSINESS_DAYS: 'hari kerja',
  }
  const suffix = unitLabels[upper] ?? u
  if (Number.isInteger(val)) {
    return suffix ? `${formatInteger(val)} ${suffix}` : formatInteger(val)
  }
  return suffix ? `${formatDecimal(val)} ${suffix}` : formatDecimal(val)
}

function watchlistBadgeClass(severity: WatchlistItem['severity']): string {
  if (severity === 'CRITICAL') {
    return 'bg-rose-100 text-rose-800 ring-1 ring-rose-300'
  }
  if (severity === 'WARNING') {
    return 'bg-amber-100 text-amber-800 ring-1 ring-amber-300'
  }
  return 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200'
}

function watchlistCardClass(severity: WatchlistItem['severity']): string {
  if (severity === 'CRITICAL') {
    return 'border-l-4 border-l-rose-500 border-slate-200 bg-white'
  }
  if (severity === 'WARNING') {
    return 'border-l-4 border-l-amber-500 border-slate-200 bg-white'
  }
  return 'border-l-4 border-l-emerald-500 border-slate-200 bg-white'
}

const sortedWatchlistItems = computed<WatchlistItem[]>(() => {
  const items = watchlist.value?.items ?? []
  const rank: Record<WatchlistItem['severity'], number> = {
    CRITICAL: 0,
    WARNING: 1,
    OK: 2,
  }
  return [...items].sort((a, b) => (rank[a.severity] ?? 3) - (rank[b.severity] ?? 3))
})

const filteredWatchlistItems = computed<WatchlistItem[]>(() => {
  if (watchlistFilter.value === 'ALL') return sortedWatchlistItems.value
  return sortedWatchlistItems.value.filter((item) => item.severity === watchlistFilter.value)
})

const totalCritical = computed(() => watchlist.value?.total_critical ?? 0)
const totalWarning = computed(() => watchlist.value?.total_warning ?? 0)
const isWatchlistSafe = computed(
  () => !watchlistLoading.value && !watchlistUnavailable.value && totalCritical.value === 0 && totalWarning.value === 0,
)

watch(
  () => [
    appStore.filters.tahun,
    appStore.filters.bulan,
    appStore.filters.jenis_rawat,
    appStore.filters.smf_code,
  ],
  () => {
    void loadData()
  },
)

onMounted(() => {
  void loadData()
})

function kpiStatus(status?: MetricTargetStatus): KpiTargetStatus {
  if (status === 'ON_TARGET') return 'ON_TARGET'
  if (status === 'OFF_TARGET') return 'BELOW_TARGET'
  return 'NEUTRAL'
}

const approvalStatus = computed<KpiTargetStatus>(() => {
  const value = d01.value?.rasio_persetujuan_pct
  if (value == null) return 'NEUTRAL'
  return value >= 92 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const submissionCoverage = computed(() => {
  const data = d01.value
  if (!data) return null
  if (data.total_sep_terkirim === 0) return 'Belum ada bukti kirim BPJS'
  return `${formatInteger(data.submitted_amount_count)} dari ${formatInteger(data.total_sep_terkirim)} SEP dengan bukti kirim BPJS memiliki nominal`
})

const submissionIsPartial = computed(() => Boolean(
  d01.value && d01.value.submitted_amount_count > 0 && d01.value.submitted_amount_count < d01.value.total_sep_terkirim,
))

const approvalNoDataLabel = computed(() =>
  d01.value?.total_sep_terkirim ? 'Hasil verifikasi belum tersedia' : 'Belum ada bukti kirim BPJS',
)

const approvalRatioLabel = computed(() => {
  const data = d01.value
  if (!data || !data.final_verification_count) return undefined
  const ratio = d01.value?.rasio_persetujuan_pct
  if (ratio != null) return `Rasio ${formatPercent(ratio)} · target ≥ 92%`
  if (data.final_verification_count < data.total_sep_terkirim) return 'Hasil verifikasi parsial'
  return 'Rasio menunggu nominal pengajuan lengkap'
})

const approvalCoverage = computed(() => {
  const data = d01.value
  if (!data?.total_sep_terkirim) return null
  return `Hasil akhir tersedia untuk ${formatInteger(data.final_verification_count)} dari ${formatInteger(data.total_sep_terkirim)} SEP dengan bukti kirim BPJS`
})

const everPendingTarget = computed(() => d01.value?.target_pending_pct || 5)

const everPendingProgress = computed<number | null>(() => {
  const val = d01.value?.ever_pending_pct
  if (val === null || val === undefined) return null
  const target = Math.max(everPendingTarget.value, 1)
  return Math.min(100, (val / target) * 100)
})

const everPendingTone = computed<'positive' | 'negative' | 'neutral'>(() => {
  const val = d01.value?.ever_pending_pct
  if (val === null || val === undefined) return 'neutral'
  return val <= everPendingTarget.value ? 'positive' : 'negative'
})

const codingAccuracyNoData = computed(() => Boolean(!loading.value && d01.value && d01.value.audit_sampel === 0))

const codingAccuracyDelta = computed(() => {
  const data = d01.value
  if (!data) return null
  if (data.audit_sampel === 0) return 'Belum ada audit koding pada periode ini'
  return `${formatInteger(data.audit_benar)} benar dari ${formatInteger(data.audit_sampel)} sampel RI & RJ`
})

const codingAccuracyTone = computed<'positive' | 'negative' | 'neutral'>(() => {
  if (d01.value?.akurasi_koding_status === 'ON_TARGET') return 'positive'
  if (d01.value?.akurasi_koding_status === 'OFF_TARGET') return 'negative'
  return 'neutral'
})

const resumeNoData = computed(() => Boolean(!loading.value && d01.value && d01.value.resume_eligible === 0))

const resumeNoDataLabel = computed(() =>
  d01.value && d01.value.inpatient_count === 0 ? 'Belum ada episode RI' : 'Belum dapat diukur',
)

const resumeCoverage = computed(() => {
  const data = d01.value
  if (!data) return null
  if (!data.inpatient_count) return 'Tidak ada episode rawat inap pada periode ini'
  if (!data.resume_eligible) return `Waktu resume belum terukur untuk ${formatInteger(data.inpatient_count)} episode RI`
  return `${formatInteger(data.resume_on_time)} tepat waktu · ${formatInteger(data.resume_eligible)} dari ${formatInteger(data.inpatient_count)} RI terukur`
})

const resumeTone = computed<'positive' | 'negative' | 'neutral'>(() => {
  if (d01.value?.resume_status === 'ON_TARGET') return 'positive'
  if (d01.value?.resume_status === 'OFF_TARGET') return 'negative'
  return 'neutral'
})

function handleD02ChartClick(params: unknown): void {
  const p = params as { dataIndex?: number } | null
  if (!p || typeof p.dataIndex !== 'number') return
  const clickedMonth = d02Points.value[p.dataIndex]?.bulan
  if (!clickedMonth) return
  appStore.filters.bulan = appStore.filters.bulan === clickedMonth ? null : clickedMonth
}

const d02Subtitle = computed(() => {
  if (d02Mode.value === 'volume') {
    return 'Volume SEP bulanan menurut status klaim. Klik batang bulan untuk memfilter periode.'
  }
  if (d02Mode.value === 'nilai') {
    return 'Perbandingan tren Nilai Diajukan vs Disetujui BPJS (Rp). Klik titik bulan untuk memfilter periode.'
  }
  return 'Perbandingan volume SEP per status bersama tren Nilai Diajukan & Disetujui BPJS.'
})

const d02ChartOption = computed<EChartsCoreOption | null>(() => {
  if (d02Points.value.length === 0) return null

  const labels = d02Points.value.map(
    (p) => p.label || SHORT_MONTH_LABELS[(p.bulan - 1 + 12) % 12] || `Bln ${p.bulan}`,
  )

  const mode = d02Mode.value

  const barSeries = [
    {
      name: 'Layak',
      type: 'bar',
      stack: 'sep',
      yAxisIndex: 0,
      barMaxWidth: 28,
      itemStyle: { color: '#0d9488' },
      data: d02Points.value.map((p) => p.layak_count),
    },
    {
      name: 'Terkirim',
      type: 'bar',
      stack: 'sep',
      yAxisIndex: 0,
      barMaxWidth: 28,
      itemStyle: { color: '#2563eb' },
      data: d02Points.value.map((p) => p.terkirim_count),
    },
    {
      name: 'Pending & Bermasalah',
      type: 'bar',
      stack: 'sep',
      yAxisIndex: 0,
      barMaxWidth: 28,
      itemStyle: { color: '#f59e0b' },
      data: d02Points.value.map((p) => p.pending_count + p.dispute_count + p.tidak_layak_count),
    },
    {
      name: 'Kirim Belum Terkonfirmasi',
      type: 'bar',
      stack: 'sep',
      yAxisIndex: 0,
      barMaxWidth: 28,
      itemStyle: { color: '#fdba74' },
      data: d02Points.value.map((p) => p.unconfirmed_submission_count),
    },
    {
      name: 'Belum Kirim',
      type: 'bar',
      stack: 'sep',
      yAxisIndex: 0,
      barMaxWidth: 28,
      itemStyle: { color: '#94a3b8' },
      data: d02Points.value.map((p) => p.belum_kirim_count),
    },
  ]

  const lineAxisIndex = mode === 'gabungan' ? 1 : 0
  const lineSeries = [
    {
      name: 'Nilai Diajukan (Rp)',
      type: 'line',
      yAxisIndex: lineAxisIndex,
      smooth: true,
      symbolSize: 6,
      lineStyle: { width: 2, type: 'dashed', color: '#0284c7' },
      itemStyle: { color: '#0284c7' },
      data: d02Points.value.map((p) => p.total_tarif_diajukan),
    },
    {
      name: 'Disetujui BPJS (Rp)',
      type: 'line',
      yAxisIndex: lineAxisIndex,
      smooth: true,
      symbolSize: 7,
      lineStyle: { width: 2.5, color: '#0f766e' },
      itemStyle: { color: '#0f766e' },
      data: d02Points.value.map((p) => p.total_nilai_disetujui),
    },
  ]

  const volumeYAxis = {
    type: 'value',
    name: 'Volume SEP',
    nameTextStyle: { color: '#64748b', fontSize: 11 },
    splitLine: { lineStyle: { color: '#f1f5f9' } },
    axisLabel: { color: '#64748b', fontSize: 11 },
  }

  const valueYAxis = {
    type: 'value',
    name: 'Nilai Klaim (Rp)',
    nameTextStyle: { color: '#64748b', fontSize: 11 },
    splitLine: mode === 'nilai' ? { lineStyle: { color: '#f1f5f9' } } : { show: false },
    axisLabel: {
      color: '#64748b',
      fontSize: 11,
      formatter: (val: number) => formatRupiahCompact(val),
    },
  }

  const yAxis =
    mode === 'volume' ? volumeYAxis : mode === 'nilai' ? valueYAxis : [volumeYAxis, valueYAxis]

  const series =
    mode === 'volume' ? barSeries : mode === 'nilai' ? lineSeries : [...barSeries, ...lineSeries]

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: mode === 'nilai' ? 'line' : 'shadow' },
      formatter: (params: unknown) => {
        const items = Array.isArray(params) ? params : []
        if (items.length === 0) return ''
        const first = items[0] as { axisValueLabel?: string; dataIndex?: number }
        const point = d02Points.value[first.dataIndex ?? 0]
        const lines = [
          `<div style="font-weight:700;margin-bottom:4px">${first.axisValueLabel ?? ''}</div>`,
        ]
        for (const raw of items) {
          const item = raw as {
            marker?: string
            seriesName?: string
            value?: number | null
            seriesType?: string
          }
          const formatted =
            item.seriesType === 'line'
              ? formatRupiah(item.value ?? null)
              : `${formatInteger(item.value ?? 0)} SEP`
          lines.push(
            `<div style="display:flex;justify-content:space-between;gap:16px"><span>${item.marker ?? ''}${item.seriesName ?? ''}</span><span style="font-weight:600">${formatted}</span></div>`,
          )
        }
        if (point) {
          if (mode !== 'nilai' && (point.dispute_count > 0 || point.tidak_layak_count > 0)) {
            lines.push(
              `<div style="margin-top:3px;font-size:11px;color:#64748b">Rincian bermasalah: Pending ${formatInteger(point.pending_count)} · Dispute ${formatInteger(point.dispute_count)} · Tidak Layak ${formatInteger(point.tidak_layak_count)}</div>`,
            )
          }
          lines.push(
            `<div style="margin-top:3px;font-size:11px;color:#64748b">Nominal tercatat: ${formatInteger(point.submitted_amount_count)} / ${formatInteger(point.submitted_sep)} SEP dengan bukti kirim BPJS</div>`,
          )
          lines.push(
            `<div style="margin-top:4px;padding-top:4px;border-top:1px solid #e2e8f0;font-size:11px;color:#475569">Total Volume: <strong>${formatInteger(point.total_sep)} SEP</strong></div>`,
          )
        }
        return lines.join('')
      },
    },
    legend: {
      bottom: 0,
      textStyle: { color: '#475569', fontSize: 11 },
    },
    grid: {
      top: 28,
      left: mode === 'nilai' ? 76 : 52,
      right: mode === 'gabungan' ? 74 : 20,
      bottom: 48,
    },
    xAxis: {
      type: 'category',
      data: labels,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#475569', fontSize: 11 },
    },
    yAxis,
    series,
  }
})

interface QuickDrilldownCard {
  code: string
  title: string
  subtitle: string
  route: TabRouteName
  icon: typeof Clock
  accentClass: string
}

const quickDrilldownCards = computed<QuickDrilldownCard[]>(() => {
  const allCards: QuickDrilldownCard[] = [
    {
      code: 'D04',
      title: 'Pending & Aging',
      subtitle: 'Aging buckets, penyebab pending, dan tindak lanjut klaim tertunda.',
      route: 'pending-umur',
      icon: Clock,
      accentClass: 'bg-amber-50 text-amber-700 border-amber-200',
    },
    {
      code: 'D09/D11',
      title: 'Biaya & Klinis',
      subtitle: 'Cost gap INA-CBG vs biaya riil, ALOS, dan rekonsiliasi keuangan.',
      route: 'biaya-rekonsiliasi',
      icon: Wallet,
      accentClass: 'bg-teal-50 text-teal-700 border-teal-200',
    },
    {
      code: 'D05/D12',
      title: 'Koding & Dokumentasi',
      subtitle: appStore.enableIdrg
        ? 'Audit akurasi koding ICD & iDRG serta kelengkapan dokumentasi klinis.'
        : 'Audit akurasi koding ICD-10/9-CM serta kelengkapan dokumentasi klinis.',
      route: 'koding-idrg',
      icon: FileCheck2,
      accentClass: 'bg-clinical-50 text-clinical-700 border-clinical-200',
    },
  ]
  return allCards.filter((card) => authStore.canAccessRoute(card.route))
})
</script>

<template>
  <div class="space-y-5">
    <!-- ZONA 1: Compact Context & Filter Bar -->
    <div class="space-y-3">
      <FilterBar :loading="loading" all-months-label="Semua Bulan" @refresh="loadData(true)">
        <template #refresh-status>
          <p
            role="status"
            aria-atomic="true"
            :class="[
              refreshFeedback ? 'mt-3 text-xs font-medium' : 'sr-only',
              refreshFeedback?.state === 'success'
                ? 'text-emerald-800'
                : refreshFeedback?.state === 'partial'
                  ? 'text-amber-800'
                  : 'text-slate-600',
            ]"
          >
            {{ refreshFeedback?.text }}
          </p>
        </template>
      </FilterBar>

      <HistoricalImportPanel
        v-if="authStore.role === 'ADMIN_IT'"
        :year="appStore.filters.tahun"
        :month="appStore.filters.bulan"
        collapsible
        @completed="loadData()"
      />

      <!-- Error Alert -->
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
          @click="loadData(true)"
        >
          <RefreshCw class="h-3 w-3" />
          Coba Lagi
        </button>
      </div>

      <header v-if="servicePeriod" class="flex flex-wrap items-baseline justify-between gap-2 px-0.5">
        <h2 class="text-sm font-semibold text-slate-900">
          Kinerja Klaim JKN · {{ servicePeriod }}
        </h2>
        <p v-if="reportTime" class="text-xs text-slate-500">
          Dihitung {{ reportTime }} WITA · status terkini
        </p>
      </header>
    </div>

    <!-- ZONA 2: Executive Pulse Banner -->
    <section
      class="card-surface print-avoid-break space-y-3 p-3.5 sm:p-4"
      aria-label="Ringkasan Status dan Narasi Eksekutif"
    >
      <!-- Watchlist Alert Summary Strip -->
      <div class="flex flex-wrap items-center justify-between gap-2.5 border-b border-slate-100 pb-2.5">
        <div class="flex flex-wrap items-center gap-2">
          <div class="flex items-center gap-1.5 text-xs font-semibold text-slate-700">
            <Activity class="h-3.5 w-3.5 text-clinical-600" aria-hidden="true" />
            <span>Status Watchlist:</span>
          </div>

          <div v-if="watchlistLoading && !watchlist" class="h-5 w-36 animate-pulse rounded-full bg-slate-100" />

          <span
            v-else-if="watchlistUnavailable"
            class="badge-pill border border-amber-200 bg-amber-50 text-[11px] font-semibold text-amber-800"
          >
            Watchlist belum termuat
          </span>

          <span
            v-else-if="isWatchlistSafe"
            class="badge-pill inline-flex items-center gap-1 border border-emerald-200 bg-emerald-50 text-[11px] font-semibold text-emerald-700"
          >
            <CheckCircle2 class="h-3 w-3" aria-hidden="true" />
            <span>Aman · 0 Kritis · 0 Peringatan</span>
          </span>

          <div v-else class="flex flex-wrap items-center gap-1.5">
            <span
              class="badge-pill inline-flex items-center gap-1 text-[11px] font-bold tabular-nums"
              :class="
                totalCritical > 0
                  ? 'bg-rose-100 text-rose-800 ring-1 ring-rose-300'
                  : 'bg-slate-100 text-slate-500'
              "
            >
              <ShieldAlert class="h-3 w-3" aria-hidden="true" />
              {{ formatInteger(totalCritical) }} Kritis
            </span>
            <span
              class="badge-pill inline-flex items-center gap-1 text-[11px] font-bold tabular-nums"
              :class="
                totalWarning > 0
                  ? 'bg-amber-100 text-amber-800 ring-1 ring-amber-300'
                  : 'bg-slate-100 text-slate-500'
              "
            >
              <AlertTriangle class="h-3 w-3" aria-hidden="true" />
              {{ formatInteger(totalWarning) }} Peringatan
            </span>
          </div>
        </div>

        <button
          type="button"
          class="no-print inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-700 transition-colors hover:border-clinical-300 hover:bg-clinical-50"
          @click="scrollToWatchlist"
        >
          <span>Lihat Watchlist</span>
          <ArrowDown class="h-3 w-3" aria-hidden="true" />
        </button>
      </div>

      <!-- Compact Executive Narrative -->
      <NarrativeCard
        :narrative="apiNarrative"
        title="Jawaban Singkat — Kinerja Klaim JKN (D01–D02)"
        :loading="loading"
        compact
      />
    </section>

    <!-- ZONA 3: Hero KPI Grid (2 rows x 3 cards on desktop) -->
    <section
      class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3"
      aria-label="Indikator Utama D01 Ringkasan Kinerja Klaim"
    >
      <!-- Row A: Finansial & Pipeline -->
      <KpiCard
        code="D01"
        label="Nilai Diajukan"
        :value="d01 && d01.submitted_amount_count > 0 ? d01.total_tarif_diajukan : null"
        format="rupiah-compact"
        :sub-value="d01 && d01.submitted_amount_count > 0 ? (submissionIsPartial ? 'Subtotal ' : '') + formatRupiah(d01.total_tarif_diajukan) : null"
        :no-data="Boolean(d01 && !d01.submitted_amount_count)"
        no-data-label="Nominal pengajuan belum tersedia"
        :delta-text="submissionCoverage"
        :loading="loading"
      />

      <KpiCard
        code="D01"
        label="Disetujui BPJS"
        :value="d01?.final_verification_count ? d01.total_nilai_disetujui : null"
        format="rupiah-compact"
        :sub-value="d01?.final_verification_count ? formatRupiah(d01.total_nilai_disetujui) : null"
        :no-data="Boolean(d01 && !d01.final_verification_count)"
        :no-data-label="approvalNoDataLabel"
        :target-label="approvalRatioLabel"
        :status="approvalStatus"
        :delta-text="approvalCoverage"
        :loading="loading"
      />

      <SepPipelineCard
        :total-sep="d01?.total_sep ?? 0"
        :confirmed-submissions="d01?.total_sep_terkirim ?? 0"
        :sent-status-count="d01?.total_sep_status_terkirim ?? 0"
        :unconfirmed-submissions="d01?.total_sep_kirim_belum_terkonfirmasi ?? 0"
        :unknown-send-date-source-count="d01?.unknown_send_date_source_count ?? 0"
        :total-sep-layak="d01?.total_sep_layak ?? 0"
        :total-sep-pending="d01?.total_sep_pending ?? 0"
        :total-sep-dispute="d01?.total_sep_dispute ?? 0"
        :total-sep-tidak-layak="d01?.total_sep_tidak_layak ?? 0"
        :total-sep-belum-kirim="d01?.total_sep_belum_kirim ?? 0"
        :pending-nominal="d01?.pending_nominal ?? 0"
        :pending-nominal-count="d01?.pending_nominal_count ?? 0"
        :pending-without-register="d01?.pending_without_register ?? 0"
        :can-open-pending="canNavigateToTab('pending-umur')"
        :loading="loading"
        @open-pending="openPendingPipeline"
      >
        <template #dispatch-check>
          <EKlaimDispatchCheck
            :year="appStore.filters.tahun"
            :month="appStore.filters.bulan"
            :care-type="appStore.filters.jenis_rawat"
            :smf="appStore.filters.smf_code"
            :candidate-count="d01?.total_sep_kirim_belum_terkonfirmasi ?? 0"
            :can-start="authStore.role === 'ADMIN_IT'"
            :summary-loading="loading"
            :refresh-key="generatedAt"
            @completed="loadData()"
          />
        </template>
      </SepPipelineCard>

      <!-- Row B: Mutu & Kepatuhan Klinis (Clickable drill-down) -->
      <KpiCard
        code="D01"
        label="Pernah Pending"
        :value="d01?.ever_pending_pct ?? null"
        format="percent"
        :target-label="d01 ? `Target ≤ ${formatPercent(everPendingTarget)}` : undefined"
        :status="kpiStatus(d01?.ever_pending_status)"
        :progress-pct="everPendingProgress"
        :progress-tone="everPendingTone"
        :delta-text="
          d01
            ? `${formatInteger(d01.ever_pending_sep)} / ${formatInteger(d01.total_sep_terkirim)} SEP dengan bukti kirim BPJS`
            : null
        "
        :clickable="canNavigateToTab('pending-umur')"
        :loading="loading"
        @click="navigateToWatchlistTab('pending-umur')"
      />

      <KpiCard
        code="D01"
        label="Akurasi Koding Tim"
        :value="d01?.akurasi_koding_tim_pct ?? null"
        format="percent"
        :target-label="d01 ? `Target ≥ ${formatPercent(d01.target_akurasi_koding_pct || 95)}` : undefined"
        :status="kpiStatus(d01?.akurasi_koding_status)"
        :no-data="codingAccuracyNoData"
        no-data-label="Belum ada sampel"
        :progress-pct="d01 && d01.audit_sampel > 0 ? d01.akurasi_koding_tim_pct : null"
        :progress-tone="codingAccuracyTone"
        :delta-text="codingAccuracyDelta"
        :clickable="canNavigateToTab('koding-idrg')"
        :loading="loading"
        @click="navigateToWatchlistTab('koding-idrg')"
      />

      <KpiCard
        code="D01"
        label="Resume RI ≤ 24 Jam"
        :value="d01?.resume_pct ?? null"
        format="percent"
        :target-label="d01 ? `Target ≥ ${formatPercent(d01.target_resume_min_pct || 90)}` : undefined"
        :status="kpiStatus(d01?.resume_status)"
        :no-data="resumeNoData"
        :no-data-label="resumeNoDataLabel"
        :progress-pct="d01 && d01.resume_eligible > 0 ? d01.resume_pct : null"
        :progress-tone="resumeTone"
        :delta-text="resumeCoverage"
        :clickable="canNavigateToTab('query-dpjp')"
        :loading="loading"
        @click="navigateToWatchlistTab('query-dpjp')"
      />
    </section>

    <!-- ZONA 4: Analitik D02 (8 cols) & Watchlist Operasional (4 cols) -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-12">
      <!-- Left: D02 Chart -->
      <div class="card-surface print-avoid-break p-5 lg:col-span-8">
        <div class="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D02 — Tren Bulanan Volume SEP &amp; Nilai Klaim ({{ appStore.filters.tahun }})
            </h2>
            <p class="mt-0.5 text-xs text-slate-500">
              {{ d02Subtitle }}
            </p>
          </div>

          <!-- 3-Mode Segmented Toggle -->
          <div
            class="no-print inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-xs font-semibold"
            role="group"
            aria-label="Mode tampilan grafik D02"
          >
            <button
              type="button"
              class="rounded-md px-2.5 py-1 transition-colors"
              :class="
                d02Mode === 'volume'
                  ? 'bg-white text-clinical-700 shadow-sm'
                  : 'text-slate-600 hover:text-slate-900'
              "
              @click="d02Mode = 'volume'"
            >
              Volume SEP
            </button>
            <button
              type="button"
              class="rounded-md px-2.5 py-1 transition-colors"
              :class="
                d02Mode === 'nilai'
                  ? 'bg-white text-clinical-700 shadow-sm'
                  : 'text-slate-600 hover:text-slate-900'
              "
              @click="d02Mode = 'nilai'"
            >
              Nilai (Rp)
            </button>
            <button
              type="button"
              class="rounded-md px-2.5 py-1 transition-colors"
              :class="
                d02Mode === 'gabungan'
                  ? 'bg-white text-clinical-700 shadow-sm'
                  : 'text-slate-600 hover:text-slate-900'
              "
              @click="d02Mode = 'gabungan'"
            >
              Gabungan
            </button>
          </div>
        </div>

        <BaseChart
          :option="d02ChartOption"
          :loading="loading"
          height="330px"
          empty-text="Belum ada data tren bulanan D02 untuk filter yang dipilih."
          aria-label="Grafik D02 Tren Bulanan Volume SEP vs Nilai Klaim"
          @chart-click="handleD02ChartClick"
        />

        <div
          v-if="appStore.filters.bulan !== null"
          class="no-print mt-2 flex items-center justify-between rounded-lg border border-clinical-200 bg-clinical-50/60 px-3 py-1.5 text-[11px] text-clinical-800"
        >
          <span>
            Filter bulan aktif:
            <strong>{{ SHORT_MONTH_LABELS[(appStore.filters.bulan - 1 + 12) % 12] }} {{ appStore.filters.tahun }}</strong>
          </span>
          <button
            type="button"
            class="font-semibold text-clinical-700 underline hover:text-clinical-900"
            @click="appStore.filters.bulan = null"
          >
            Tampilkan Semua Bulan
          </button>
        </div>
      </div>

      <!-- Right: Watchlist Prioritas Panel -->
      <div
        id="watchlist-prioritas"
        class="card-surface print-avoid-break flex flex-col justify-between p-5 lg:col-span-4"
      >
        <div>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <BellRing class="h-4 w-4 text-rose-600" aria-hidden="true" />
              <h2 class="text-sm font-bold text-slate-900">Watchlist Prioritas</h2>
            </div>
            <button
              v-if="authStore.canExportWatchlistCsv()"
              type="button"
              :disabled="exportingWatchlist"
              class="no-print inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 shadow-sm transition-colors hover:bg-slate-50 disabled:opacity-60"
              title="Unduh daftar Watchlist aktif dalam format CSV (Zero PII)"
              @click="handleExportWatchlistCsv()"
            >
              <Download class="h-3 w-3 text-clinical-600" aria-hidden="true" />
              <span>{{ exportingWatchlist ? 'Mengunduh...' : 'CSV' }}</span>
            </button>
          </div>

          <p class="mt-1 text-xs leading-relaxed text-slate-500">
            Deteksi dini otomatis lintas indikator — pilih tindak lanjut untuk menuju tab terkait.
          </p>

          <!-- Filter Pills -->
          <div
            class="no-print mt-3 flex flex-wrap items-center gap-1.5"
            role="group"
            aria-label="Filter tingkat keparahan Watchlist"
          >
            <button
              type="button"
              class="rounded-full border px-2.5 py-0.5 text-[11px] font-semibold transition-colors tabular-nums"
              :class="
                watchlistFilter === 'ALL'
                  ? 'border-clinical-300 bg-clinical-50 text-clinical-800'
                  : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
              "
              @click="watchlistFilter = 'ALL'"
            >
              Semua ({{ formatInteger(sortedWatchlistItems.length) }})
            </button>
            <button
              type="button"
              class="rounded-full border px-2.5 py-0.5 text-[11px] font-semibold transition-colors tabular-nums"
              :class="
                watchlistFilter === 'CRITICAL'
                  ? 'border-rose-300 bg-rose-50 text-rose-800'
                  : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
              "
              @click="watchlistFilter = 'CRITICAL'"
            >
              Kritis ({{ formatInteger(totalCritical) }})
            </button>
            <button
              type="button"
              class="rounded-full border px-2.5 py-0.5 text-[11px] font-semibold transition-colors tabular-nums"
              :class="
                watchlistFilter === 'WARNING'
                  ? 'border-amber-300 bg-amber-50 text-amber-800'
                  : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
              "
              @click="watchlistFilter = 'WARNING'"
            >
              Peringatan ({{ formatInteger(totalWarning) }})
            </button>
          </div>

          <div
            v-if="watchlistExportError"
            role="alert"
            class="no-print mt-2 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-[11px] text-rose-800"
          >
            {{ watchlistExportError }}
          </div>

          <!-- Loading skeleton -->
          <div v-if="watchlistLoading && !watchlist" class="mt-4 space-y-2.5">
            <div v-for="n in 3" :key="n" class="h-16 animate-pulse rounded-lg bg-slate-100" />
          </div>

          <p
            v-else-if="watchlistUnavailable"
            class="mt-4 rounded-lg border border-amber-200 bg-amber-50 p-3.5 text-xs text-amber-800"
          >
            Watchlist tidak tersedia. Klik Muat Ulang untuk mencoba lagi.
          </p>

          <!-- Live Watchlist Items -->
          <div
            v-else-if="filteredWatchlistItems.length > 0"
            class="mt-3.5 max-h-[340px] space-y-2.5 overflow-y-auto pr-1"
          >
            <div
              v-for="item in filteredWatchlistItems"
              :key="item.rule_code"
              class="rounded-lg border p-3 text-xs shadow-sm transition-colors"
              :class="watchlistCardClass(item.severity)"
            >
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="badge-pill text-[10px] font-bold" :class="watchlistBadgeClass(item.severity)">
                      {{ item.severity }}
                    </span>
                    <span class="font-bold text-slate-900">{{ item.title }}</span>
                  </div>
                  <p class="mt-1 text-[11px] leading-snug text-slate-600">
                    {{ item.description }}
                  </p>
                </div>
              </div>

              <div class="mt-2 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-2">
                <div class="text-[11px] tabular-nums text-slate-700">
                  Aktual:
                  <strong class="text-slate-900">{{ formatWatchlistValue(item.metric_value, item.unit) }}</strong>
                  <span class="mx-1 text-slate-400">vs</span>
                  Ambang:
                  <strong class="text-slate-700">{{ formatWatchlistValue(item.threshold_value, item.unit) }}</strong>
                </div>

                <button
                  v-if="canNavigateToTab(item.action_tab)"
                  type="button"
                  class="no-print inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-clinical-700 transition-colors hover:border-clinical-400 hover:bg-clinical-50"
                  @click="navigateToWatchlistTab(item.action_tab)"
                >
                  <span>Buka Tab</span>
                  <ArrowRight class="h-3 w-3" aria-hidden="true" />
                </button>
              </div>
            </div>
          </div>

          <!-- Empty / Filtered Empty State -->
          <div
            v-else-if="sortedWatchlistItems.length > 0"
            class="mt-4 rounded-lg border border-dashed border-slate-200 bg-slate-50/70 p-4 text-center text-xs text-slate-600"
          >
            Tidak ada item Watchlist pada kategori ini.
          </div>

          <div
            v-else
            class="mt-4 flex flex-col items-center justify-center rounded-lg border border-emerald-200 bg-emerald-50/50 p-4 text-center text-xs text-emerald-800"
          >
            <CheckCircle2 class="h-5 w-5 text-emerald-600" aria-hidden="true" />
            <p class="mt-1.5 font-semibold">Tidak ada item Watchlist kritis atau peringatan aktif.</p>
          </div>

          <!-- Sinyal Dini E-Klaim 5.10.x (Additive Watchlist Strip) -->
          <div class="mt-4 border-t border-slate-200 pt-3.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5">
                <ShieldAlert class="h-3.5 w-3.5 text-clinical-700" aria-hidden="true" />
                <h3 class="text-xs font-bold text-slate-900">Sinyal Dini E-Klaim 5.10.x</h3>
              </div>
              <RouterLink
                v-if="canNavigateToTab('koding-idrg')"
                to="/koding-idrg"
                class="no-print inline-flex items-center gap-1 text-[11px] font-semibold text-clinical-700 hover:text-clinical-900 hover:underline"
              >
                <span>Koding &amp; iDRG</span>
                <ArrowRight class="h-3 w-3" aria-hidden="true" />
              </RouterLink>
            </div>

            <p
              v-if="!eklaim510x || eklaim510x.total_synced_claims === 0"
              class="mt-1.5 text-[11px] text-slate-500"
            >
              Belum ada data sinkronisasi E-Klaim 5.10.x pada filter ini.
            </p>
            <div v-else class="mt-2 grid grid-cols-2 gap-2 text-[11px]">
              <RouterLink
                v-if="canNavigateToTab('koding-idrg')"
                :to="{ path: '/koding-idrg', query: { audit: 'AUDIT_IDRG_UNGROUPABLE' } }"
                aria-label="Lihat antrean SEP iDRG Ungroupable di Koding dan iDRG"
                class="group block rounded-lg border px-2.5 py-2 transition-all hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500 focus-visible:ring-offset-1"
                :class="
                  eklaim510x.ungroupable_total > 0
                    ? 'border-rose-200 bg-rose-50/80 text-rose-950 hover:border-rose-400 hover:bg-rose-100/70'
                    : 'border-emerald-200 bg-emerald-50/60 text-emerald-900 hover:border-emerald-400'
                "
              >
                <span class="flex items-center justify-between text-[10px] font-semibold uppercase tracking-wide opacity-80">
                  <span>iDRG Ungroupable</span>
                  <ArrowRight class="h-3 w-3 opacity-60 transition-transform group-hover:translate-x-0.5 group-hover:opacity-100" aria-hidden="true" />
                </span>
                <strong class="mt-0.5 block text-sm font-bold tabular-nums">
                  {{ formatInteger(eklaim510x.ungroupable_total) }}
                  <span class="text-[10px] font-medium">kasus</span>
                </strong>
              </RouterLink>
              <div
                v-else
                class="rounded-lg border px-2.5 py-2"
                :class="
                  eklaim510x.ungroupable_total > 0
                    ? 'border-rose-200 bg-rose-50/80 text-rose-950'
                    : 'border-emerald-200 bg-emerald-50/60 text-emerald-900'
                "
              >
                <span class="block text-[10px] font-semibold uppercase tracking-wide opacity-80">
                  iDRG Ungroupable
                </span>
                <strong class="mt-0.5 block text-sm font-bold tabular-nums">
                  {{ formatInteger(eklaim510x.ungroupable_total) }}
                  <span class="text-[10px] font-medium">kasus</span>
                </strong>
              </div>

              <RouterLink
                v-if="canNavigateToTab('koding-idrg')"
                :to="{ path: '/koding-idrg', query: { audit: 'AUDIT_TB_SITB' } }"
                aria-label="Lihat antrean SEP TB belum validasi SITB di Koding dan iDRG"
                class="group block rounded-lg border px-2.5 py-2 transition-all hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500 focus-visible:ring-offset-1"
                :class="
                  eklaim510x.audit_flag_summary.tb_unvalidated_count > 0
                    ? 'border-amber-200 bg-amber-50/80 text-amber-950 hover:border-amber-400 hover:bg-amber-100/70'
                    : 'border-emerald-200 bg-emerald-50/60 text-emerald-900 hover:border-emerald-400'
                "
              >
                <span class="flex items-center justify-between text-[10px] font-semibold uppercase tracking-wide opacity-80">
                  <span>TB Belum SITB</span>
                  <ArrowRight class="h-3 w-3 opacity-60 transition-transform group-hover:translate-x-0.5 group-hover:opacity-100" aria-hidden="true" />
                </span>
                <strong class="mt-0.5 block text-sm font-bold tabular-nums">
                  {{ formatInteger(eklaim510x.audit_flag_summary.tb_unvalidated_count) }}
                  <span class="text-[10px] font-medium">kasus</span>
                </strong>
              </RouterLink>
              <div
                v-else
                class="rounded-lg border px-2.5 py-2"
                :class="
                  eklaim510x.audit_flag_summary.tb_unvalidated_count > 0
                    ? 'border-amber-200 bg-amber-50/80 text-amber-950'
                    : 'border-emerald-200 bg-emerald-50/60 text-emerald-900'
                "
              >
                <span class="block text-[10px] font-semibold uppercase tracking-wide opacity-80">
                  TB Belum SITB
                </span>
                <strong class="mt-0.5 block text-sm font-bold tabular-nums">
                  {{ formatInteger(eklaim510x.audit_flag_summary.tb_unvalidated_count) }}
                  <span class="text-[10px] font-medium">kasus</span>
                </strong>
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- ZONA 5: Quick Drill-Down Strip (RBAC-aware, hidden in print) -->
    <section
      v-if="quickDrilldownCards.length > 0"
      class="no-print grid grid-cols-1 gap-4 md:grid-cols-3"
      aria-label="Navigasi Cepat Analitik Lanjutan"
    >
      <button
        v-for="card in quickDrilldownCards"
        :key="card.route"
        type="button"
        class="card-surface group flex items-start justify-between gap-3 p-4 text-left transition-all hover:border-clinical-300 hover:shadow-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500 focus-visible:ring-offset-2"
        @click="navigateToWatchlistTab(card.route)"
      >
        <div class="min-w-0 space-y-1.5">
          <div class="flex items-center gap-2">
            <span
              class="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border"
              :class="card.accentClass"
            >
              <component :is="card.icon" class="h-3.5 w-3.5" aria-hidden="true" />
            </span>
            <div>
              <span class="block font-mono text-[10px] font-semibold uppercase tracking-wider text-slate-500">
                {{ card.code }}
              </span>
              <h3 class="text-xs font-bold text-slate-900 group-hover:text-clinical-700">
                {{ card.title }}
              </h3>
            </div>
          </div>
          <p class="text-[11px] leading-relaxed text-slate-600">
            {{ card.subtitle }}
          </p>
        </div>
        <ArrowRight
          class="mt-1 h-4 w-4 shrink-0 text-slate-400 transition-transform group-hover:translate-x-0.5 group-hover:text-clinical-600"
          aria-hidden="true"
        />
      </button>
    </section>
  </div>
</template>
