<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, BellRing, RefreshCw } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import { ApiError, fetchDashboardSummary } from '@/lib/api'
import {
  formatInteger,
  formatPercent,
  formatRupiah,
  formatRupiahCompact,
  SHORT_MONTH_LABELS,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import type {
  D01SummaryData,
  D02MonthlyPoint,
  KpiTargetStatus,
  NarrativePayload,
} from '@/types/casemix'

const appStore = useAppStore()

const loading = ref(false)
const errorMessage = ref<string | null>(null)
const d01 = ref<D01SummaryData | null>(null)
const d02Points = ref<D02MonthlyPoint[]>([])
const apiNarrative = ref<NarrativePayload | null>(null)
const generatedAt = ref<string | null>(null)

async function loadData(): Promise<void> {
  loading.value = true
  errorMessage.value = null
  try {
    const bundle = await fetchDashboardSummary(appStore.filters)
    d01.value = bundle.d01
    d02Points.value = bundle.d02?.points ?? []
    apiNarrative.value = bundle.narrative
    generatedAt.value = bundle.meta?.generated_at ?? null
    if (bundle.meta?.enable_idrg !== undefined) {
      appStore.enableIdrg = bundle.meta.enable_idrg
    }
  } catch (err) {
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat data Ringkasan Eksekutif (D01–D02) dari server.'
    }
  } finally {
    loading.value = false
  }
}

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

      <!-- Watchlist Summary Panel (Wave 2 Integration Slot) -->
      <div class="card-surface print-avoid-break flex flex-col justify-between p-5">
        <div>
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <BellRing class="h-4 w-4 text-amber-600" />
              <h2 class="text-sm font-bold text-slate-900">Watchlist Peringatan Dini</h2>
            </div>
            <span class="badge-pill bg-amber-50 text-amber-800">Gelombang 2</span>
          </div>
          <p class="mt-1.5 text-xs leading-relaxed text-slate-500">
            Agregasi sinyal merah otomatis dari Pending lewat tenggat, Umur Klaim &gt; 60 hari,
            Dispute &gt; 60 hari, Query DPJP &gt; 48 jam, dan Piutang jatuh tempo (100% Zero PII).
          </p>

          <div class="mt-4 space-y-2.5 text-xs">
            <div class="flex items-center justify-between rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-2.5">
              <span class="text-slate-600">SEP Belum Kirim</span>
              <span class="font-bold tabular-nums text-slate-900">
                {{ formatInteger(d01?.total_sep_belum_kirim ?? null) }}
              </span>
            </div>
            <div class="flex items-center justify-between rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-2.5">
              <span class="text-slate-600">SEP Pending Aktif</span>
              <span class="font-bold tabular-nums text-amber-700">
                {{ formatInteger(d01?.total_sep_pending ?? null) }}
              </span>
            </div>
            <div class="flex items-center justify-between rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-2.5">
              <span class="text-slate-600">SEP Dispute</span>
              <span class="font-bold tabular-nums text-rose-700">
                {{ formatInteger(d01?.total_sep_dispute ?? null) }}
              </span>
            </div>
            <div class="flex items-center justify-between rounded-lg border border-slate-200 bg-slate-50/70 px-3 py-2.5">
              <span class="text-slate-600">Akurasi Koding Tim</span>
              <span class="font-bold tabular-nums text-clinical-700">
                {{ formatPercent(d01?.akurasi_koding_tim_pct ?? null) }}
              </span>
            </div>
          </div>
        </div>

        <p v-if="generatedAt" class="mt-4 border-t border-slate-100 pt-3 text-[11px] text-slate-400">
          Pembaruan data: {{ new Date(generatedAt).toLocaleString('id-ID') }}
        </p>
      </div>
    </section>
  </div>
</template>
