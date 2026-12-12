<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, ArrowRight, BellRing, CheckCircle2, Download, RefreshCw } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import { ApiError, downloadCsvExport, fetchDashboardSummary, fetchWatchlist } from '@/lib/api'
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
  KpiTargetStatus,
  NarrativePayload,
  TabRouteName,
  WatchlistData,
  WatchlistItem,
} from '@/types/casemix'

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
const watchlist = ref<WatchlistData | null>(null)
const exportingWatchlist = ref(false)
const watchlistExportError = ref<string | null>(null)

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

async function loadData(): Promise<void> {
  loading.value = true
  watchlistLoading.value = true
  errorMessage.value = null
  try {
    const [summaryRes, watchlistRes] = await Promise.allSettled([
      fetchDashboardSummary(appStore.filters),
      fetchWatchlist(appStore.filters),
    ])

    if (summaryRes.status === 'fulfilled') {
      const bundle = summaryRes.value
      d01.value = bundle.d01
      d02Points.value = bundle.d02?.points ?? []
      apiNarrative.value = bundle.narrative
      generatedAt.value = bundle.meta?.generated_at ?? null
      if (bundle.meta?.enable_idrg !== undefined) {
        appStore.enableIdrg = bundle.meta.enable_idrg
      }
    } else {
      const err = summaryRes.reason
      if (err instanceof ApiError) {
        errorMessage.value = `${err.message} (${err.code})`
      } else {
        errorMessage.value = 'Gagal memuat data Ringkasan Eksekutif (D01–D02) dari server.'
      }
    }

    if (watchlistRes.status === 'fulfilled') {
      watchlist.value = watchlistRes.value
    } else {
      watchlist.value = null
    }
  } finally {
    loading.value = false
    watchlistLoading.value = false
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

const sortedWatchlistItems = computed<WatchlistItem[]>(() => {
  const items = watchlist.value?.items ?? []
  const rank: Record<WatchlistItem['severity'], number> = {
    CRITICAL: 0,
    WARNING: 1,
    OK: 2,
  }
  return [...items].sort((a, b) => (rank[a.severity] ?? 3) - (rank[b.severity] ?? 3))
})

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

const pendingTarget = computed(() => d01.value?.target_pending_pct ?? 5)

const rasioBayarStatus = computed<KpiTargetStatus>(() => {
  const val = d01.value?.rasio_persetujuan_pct
  if (val === null || val === undefined) return 'NEUTRAL'
  return val >= 92 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const rasioPendingStatus = computed<KpiTargetStatus>(() => {
  const val = d01.value?.rasio_pending_pct
  if (val === null || val === undefined) return 'NEUTRAL'
  return val <= pendingTarget.value ? 'ON_TARGET' : 'BELOW_TARGET'
})

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (apiNarrative.value) return apiNarrative.value
  if (!d01.value) return null

  const summary = d01.value
  const pendingPct = summary.rasio_pending_pct
  const approvalPct = summary.rasio_persetujuan_pct
  const isCritical = pendingPct !== null && pendingPct > pendingTarget.value * 1.5
  const isWarning =
    (pendingPct !== null && pendingPct > pendingTarget.value) ||
    (approvalPct !== null && approvalPct < 92)

  return {
    severity: isCritical ? 'CRITICAL' : isWarning ? 'WARNING' : 'OK',
    headline: `Total ${formatInteger(summary.total_sep)} SEP tercatat dengan nilai diajukan ${formatRupiah(summary.total_tarif_diajukan)} dan disetujui BPJS ${formatRupiah(summary.total_nilai_disetujui)}.`,
    bullets: [
      `Rasio persetujuan bayar BPJS saat ini ${formatPercent(approvalPct)} (target ≥ 92,00%).`,
      `Rasio klaim pending sebesar ${formatPercent(pendingPct)} terhadap target maksimal ${formatPercent(pendingTarget.value)} (${formatInteger(summary.total_sep_pending)} kasus pending).`,
      `Sebanyak ${formatInteger(summary.total_sep_belum_kirim)} SEP masih berstatus belum kirim dan perlu dipantau pada tab Pending & Umur.`,
    ],
  }
})

const d02ChartOption = computed<EChartsCoreOption | null>(() => {
  if (d02Points.value.length === 0) return null

  const labels = d02Points.value.map(
    (p) => p.label || SHORT_MONTH_LABELS[(p.bulan - 1 + 12) % 12] || `Bln ${p.bulan}`,
  )

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'cross' },
      formatter: (params: unknown) => {
        const items = Array.isArray(params) ? params : []
        if (items.length === 0) return ''
        const first = items[0] as { axisValueLabel?: string; dataIndex?: number }
        const point = d02Points.value[first.dataIndex ?? 0]
        const lines = [`<div style="font-weight:700;margin-bottom:4px">${first.axisValueLabel ?? ''}</div>`]
        for (const raw of items) {
          const item = raw as {
            marker?: string
            seriesName?: string
            value?: number
            seriesType?: string
          }
          const formatted =
            item.seriesType === 'line'
              ? formatRupiah(item.value ?? 0)
              : `${formatInteger(item.value ?? 0)} SEP`
          lines.push(
            `<div style="display:flex;justify-content:space-between;gap:16px"><span>${item.marker ?? ''}${item.seriesName ?? ''}</span><span style="font-weight:600">${formatted}</span></div>`,
          )
        }
        if (point) {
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
    grid: { top: 28, left: 52, right: 74, bottom: 52 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#475569', fontSize: 11 },
    },
    yAxis: [
      {
        type: 'value',
        name: 'Volume SEP',
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { lineStyle: { color: '#f1f5f9' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
      },
      {
        type: 'value',
        name: 'Nilai Klaim (Rp)',
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { show: false },
        axisLabel: {
          color: '#64748b',
          fontSize: 11,
          formatter: (val: number) => formatRupiahCompact(val),
        },
      },
    ],
    series: [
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
        name: 'Pending',
        type: 'bar',
        stack: 'sep',
        yAxisIndex: 0,
        barMaxWidth: 28,
        itemStyle: { color: '#f59e0b' },
        data: d02Points.value.map((p) => p.pending_count),
      },
      {
        name: 'Dispute',
        type: 'bar',
        stack: 'sep',
        yAxisIndex: 0,
        barMaxWidth: 28,
        itemStyle: { color: '#e11d48' },
        data: d02Points.value.map((p) => p.dispute_count),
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
      {
        name: 'Tarif Diajukan (Rp)',
        type: 'line',
        yAxisIndex: 1,
        smooth: true,
        symbolSize: 6,
        lineStyle: { width: 2, type: 'dashed', color: '#0284c7' },
        itemStyle: { color: '#0284c7' },
        data: d02Points.value.map((p) => p.total_tarif_diajukan),
      },
      {
        name: 'Disetujui BPJS (Rp)',
        type: 'line',
        yAxisIndex: 1,
        smooth: true,
        symbolSize: 7,
        lineStyle: { width: 2.5, color: '#0f766e' },
        itemStyle: { color: '#0f766e' },
        data: d02Points.value.map((p) => p.total_nilai_disetujui),
      },
    ],
  }
})
</script>

<template>
  <div class="space-y-6">
    <!-- Global Filter Bar -->
    <FilterBar :loading="loading" @refresh="loadData()" />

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
        @click="loadData()"
      >
        <RefreshCw class="h-3 w-3" />
        Coba Lagi
      </button>
    </div>

    <!-- Jawaban Singkat (NarrativeCard) -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Kinerja Klaim JKN (D01–D02)"
      subtitle="Ringkasan deterministik status klaim, rasio persetujuan bayar, dan pending"
      :loading="loading"
    />

    <!-- D01 KPI Cards -->
    <section
      class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5"
      aria-label="Indikator Utama D01 Ringkasan Kinerja Klaim"
    >
      <KpiCard
        code="D01"
        label="Total SEP"
        :value="d01?.total_sep ?? null"
        format="integer"
        target-label="Volume episode klaim"
        :delta-text="
          d01 ? `${formatInteger(d01.total_sep_terkirim)} terkirim` : null
        "
        :loading="loading"
      />

      <KpiCard
        code="D01"
        label="Tarif Diajukan"
        :value="d01?.total_tarif_diajukan ?? null"
        format="rupiah"
        target-label="Total INA-CBG terkirim"
        :delta-text="
          d01 ? `${formatInteger(d01.total_sep_belum_kirim)} belum kirim` : null
        "
        :loading="loading"
      />

      <KpiCard
        code="D01"
        label="Dibayar / Disetujui BPJS"
        :value="d01?.total_nilai_disetujui ?? null"
        format="rupiah"
        target-label="Rupiah utuh (BIGINT)"
        :delta-text="
          d01 ? `${formatInteger(d01.total_sep_layak)} SEP layak` : null
        "
        delta-tone="positive"
        :loading="loading"
      />

      <KpiCard
        code="D01"
        label="Rasio Bayar / Persetujuan"
        :value="d01?.rasio_persetujuan_pct ?? null"
        format="percent"
        target-label="Target ≥ 92,00%"
        :status="rasioBayarStatus"
        :loading="loading"
      />

      <KpiCard
        code="D01"
        label="Rasio Klaim Pending"
        :value="d01?.rasio_pending_pct ?? null"
        format="percent"
        :target-label="`Target ≤ ${formatPercent(pendingTarget)}`"
        :status="rasioPendingStatus"
        :delta-text="
          d01 ? `${formatInteger(d01.total_sep_pending)} SEP pending` : null
        "
        :delta-tone="rasioPendingStatus === 'BELOW_TARGET' ? 'negative' : 'neutral'"
        :loading="loading"
      />
    </section>

    <!-- D02 Dual-Axis Chart & Watchlist Panel -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-3">
      <div class="card-surface print-avoid-break p-5 lg:col-span-2">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D02 — Tren Bulanan Volume SEP &amp; Nilai Klaim ({{ appStore.filters.tahun }})
            </h2>
            <p class="text-xs text-slate-500">
              Dual-axis: batang bertumpuk volume SEP per status vs garis Tarif Diajukan &amp; Disetujui BPJS.
            </p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">
            Dual-Axis ECharts
          </span>
        </div>

        <BaseChart
          :option="d02ChartOption"
          :loading="loading"
          height="320px"
          empty-text="Belum ada data tren bulanan D02 untuk filter yang dipilih."
          aria-label="Grafik D02 Tren Bulanan Volume SEP vs Nilai Klaim"
        />
      </div>

      <!-- Watchlist Prioritas Panel (Live Wave 2) -->
      <div class="card-surface print-avoid-break flex flex-col justify-between p-5">
        <div>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <BellRing class="h-4 w-4 text-rose-600" />
              <h2 class="text-sm font-bold text-slate-900">Watchlist Prioritas</h2>
            </div>
            <div class="flex items-center gap-1.5">
              <span
                class="badge-pill text-[10px] font-bold"
                :class="
                  (watchlist?.total_critical ?? 0) > 0
                    ? 'bg-rose-100 text-rose-800 ring-1 ring-rose-300'
                    : 'bg-slate-100 text-slate-600'
                "
              >
                {{ formatInteger(watchlist?.total_critical ?? 0) }} Kritis
              </span>
              <span
                class="badge-pill text-[10px] font-bold"
                :class="
                  (watchlist?.total_warning ?? 0) > 0
                    ? 'bg-amber-100 text-amber-800 ring-1 ring-amber-300'
                    : 'bg-slate-100 text-slate-600'
                "
              >
                {{ formatInteger(watchlist?.total_warning ?? 0) }} Peringatan
              </span>
            </div>
          </div>
          <div class="mt-1 flex flex-wrap items-center justify-between gap-2">
            <p class="text-xs leading-relaxed text-slate-500">
              Deteksi dini otomatis lintas indikator (Zero PII) — klik tindak lanjut untuk menuju tab terkait.
            </p>
            <button
              v-if="authStore.canExportWatchlistCsv()"
              type="button"
              :disabled="exportingWatchlist"
              class="no-print inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 shadow-sm transition-colors hover:bg-slate-50 disabled:opacity-60"
              title="Unduh daftar Watchlist aktif dalam format CSV (Zero PII)"
              @click="handleExportWatchlistCsv()"
            >
              <Download class="h-3 w-3 text-clinical-600" />
              <span>{{ exportingWatchlist ? 'Mengunduh...' : 'Export CSV Watchlist' }}</span>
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

          <!-- Live Watchlist Items -->
          <div v-else-if="sortedWatchlistItems.length > 0" class="mt-3.5 max-h-[300px] space-y-2.5 overflow-y-auto pr-1">
            <div
              v-for="item in sortedWatchlistItems"
              :key="item.rule_code"
              class="rounded-lg border p-3 text-xs transition-colors"
              :class="
                item.severity === 'CRITICAL'
                  ? 'border-rose-200 bg-rose-50/60'
                  : item.severity === 'WARNING'
                    ? 'border-amber-200 bg-amber-50/60'
                    : 'border-emerald-200 bg-emerald-50/40'
              "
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

              <div class="mt-2 flex flex-wrap items-center justify-between gap-2 border-t border-slate-200/70 pt-2">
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
                  <ArrowRight class="h-3 w-3" />
                </button>
              </div>
            </div>
          </div>

          <!-- Empty / Safe State -->
          <div
            v-else
            class="mt-4 flex flex-col items-center justify-center rounded-lg border border-emerald-200 bg-emerald-50/50 p-4 text-center text-xs text-emerald-800"
          >
            <CheckCircle2 class="h-5 w-5 text-emerald-600" />
            <p class="mt-1.5 font-semibold">Tidak ada item Watchlist kritis atau peringatan aktif.</p>
            <p class="mt-0.5 text-[11px] text-emerald-700">
              SEP Belum Kirim: {{ formatInteger(d01?.total_sep_belum_kirim ?? 0) }} · Pending:
              {{ formatInteger(d01?.total_sep_pending ?? 0) }} · Akurasi Tim:
              {{ formatPercent(d01?.akurasi_koding_tim_pct ?? null) }}
            </p>
          </div>
        </div>

        <p v-if="generatedAt" class="mt-4 border-t border-slate-100 pt-3 text-[11px] text-slate-400">
          Pembaruan data: {{ new Date(generatedAt).toLocaleString('id-ID') }}
        </p>
      </div>
    </section>
  </div>
</template>
