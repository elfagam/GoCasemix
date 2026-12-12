<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, RefreshCw } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import { ApiError, fetchCostAnalysis } from '@/lib/api'
import {
  formatDecimal,
  formatInteger,
  formatPercent,
  formatRupiah,
  formatRupiahCompact,
  formatSmfLabel,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  D09CostGapData,
  D11LosReadmisiData,
  KpiTargetStatus,
  NarrativePayload,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const loading = ref(false)
const errorMessage = ref<string | null>(null)
const d09 = ref<D09CostGapData | null>(null)
const d11 = ref<D11LosReadmisiData | null>(null)
const apiNarrative = ref<NarrativePayload | null>(null)

async function loadData(): Promise<void> {
  loading.value = true
  errorMessage.value = null
  try {
    const bundle = await fetchCostAnalysis(appStore.filters)
    d09.value = bundle.d09
    d11.value = bundle.d11
    apiNarrative.value = bundle.narrative
  } catch (err) {
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat data Analisis Biaya (D09) & LOS/Readmisi (D11).'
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

const coverageStatus = computed<KpiTargetStatus>(() => {
  const ratio = d09.value?.cost_coverage_ratio_pct
  if (ratio === null || ratio === undefined) return 'NEUTRAL'
  return ratio >= 100 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const marginStatus = computed<KpiTargetStatus>(() => {
  const gap = d09.value?.total_cost_gap
  if (gap === null || gap === undefined) return 'NEUTRAL'
  return gap >= 0 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const longLosThreshold = computed(() => d11.value?.long_los_threshold_days ?? 10)

const sortedD09Rows = computed(() => {
  const rows = d09.value?.by_smf ?? []
  return [...rows].sort((a, b) => a.cost_gap - b.cost_gap)
})

const d11Rows = computed(() => d11.value?.by_smf ?? [])

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (apiNarrative.value) return apiNarrative.value
  if (!d09.value && !d11.value) return null

  const gap = d09.value?.total_cost_gap ?? 0
  const isDeficit = gap < 0
  const worstSmf = sortedD09Rows.value[0]

  const bullets: string[] = []
  if (d09.value) {
    bullets.push(
      `Rasio coverage Tarif INA-CBG terhadap Biaya Riil RS sebesar ${formatPercent(d09.value.cost_coverage_ratio_pct)} dengan margin ${isDeficit ? 'defisit' : 'surplus'} ${formatRupiah(gap)}.`,
    )
    if (worstSmf && worstSmf.cost_gap < 0) {
      bullets.push(
        `SMF dengan defisit terdalam: ${worstSmf.smf_label || formatSmfLabel(worstSmf.smf_code)} (${formatRupiah(worstSmf.cost_gap)} dari ${formatInteger(worstSmf.total_sep)} SEP).`,
      )
    }
  }
  if (d11.value) {
    bullets.push(
      `ALOS rawat inap ${formatDecimal(d11.value.alos, 'hari')}, proporsi LOS panjang (> ${longLosThreshold.value} hari) ${formatPercent(d11.value.proporsi_los_panjang_pct)}, dan tingkat readmisi ≤ 30 hari ${formatPercent(d11.value.tingkat_readmisi_30_pct)}.`,
    )
  }

  return {
    severity: isDeficit ? 'WARNING' : 'OK',
    headline: isDeficit
      ? `Total Cost Gap menunjukkan defisit ${formatRupiah(gap)} terhadap biaya riil rumah sakit.`
      : `Total Cost Gap berada pada posisi surplus ${formatRupiah(gap)} terhadap biaya riil rumah sakit.`,
    bullets,
  }
})

/** D09 Horizontal Bar per SMF (Surplus vs Defisit) */
const d09ChartOption = computed<EChartsCoreOption | null>(() => {
  if (sortedD09Rows.value.length === 0) return null

  const labels = sortedD09Rows.value.map(
    (r) => r.smf_label || formatSmfLabel(r.smf_code),
  )

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = sortedD09Rows.value[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.smf_label || formatSmfLabel(row.smf_code)}</div>`,
          `<div>Total SEP: <strong>${formatInteger(row.total_sep)}</strong></div>`,
          `<div>Tarif INA-CBG: <strong>${formatRupiah(row.total_tarif_inacbg)}</strong></div>`,
          `<div>Biaya Riil RS: <strong>${formatRupiah(row.total_biaya_riil_rs)}</strong></div>`,
          `<div>Margin (Cost Gap): <strong style="color:${row.cost_gap >= 0 ? '#0d9488' : '#e11d48'}">${formatRupiah(row.cost_gap)}</strong></div>`,
          `<div>Rasio Coverage: <strong>${formatPercent(row.cost_coverage_ratio_pct)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 16, left: 136, right: 28, bottom: 32 },
    xAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: '#f1f5f9' } },
      axisLabel: {
        color: '#64748b',
        fontSize: 11,
        formatter: (val: number) => formatRupiahCompact(val),
      },
    },
    yAxis: {
      type: 'category',
      data: labels,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#334155', fontSize: 11 },
    },
    series: [
      {
        name: 'Cost Gap (Rp)',
        type: 'bar',
        barMaxWidth: 22,
        data: sortedD09Rows.value.map((r) => ({
          value: r.cost_gap,
          itemStyle: {
            color: r.cost_gap >= 0 ? '#0d9488' : '#e11d48',
            borderRadius: r.cost_gap >= 0 ? [0, 4, 4, 0] : [4, 0, 0, 4],
          },
        })),
      },
    ],
  }
})

/** D11 Bar Chart per SMF: LOS Panjang (%) vs Readmisi <= 30 Hari (%) */
const d11BarOption = computed<EChartsCoreOption | null>(() => {
  if (d11Rows.value.length === 0) return null

  const labels = d11Rows.value.map((r) => r.smf_label || formatSmfLabel(r.smf_code))

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = d11Rows.value[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.smf_label || formatSmfLabel(row.smf_code)}</div>`,
          `<div>Total RI: <strong>${formatInteger(row.total_ri)}</strong> · ALOS: <strong>${formatDecimal(row.alos, 'hari')}</strong></div>`,
          `<div>LOS &gt; ${longLosThreshold.value} hari: <strong>${formatInteger(row.long_los_count)} (${formatPercent(row.proporsi_los_panjang_pct)})</strong></div>`,
          `<div>Readmisi ≤ 30 hari: <strong>${formatInteger(row.readmisi_30_count)} (${formatPercent(row.tingkat_readmisi_30_pct)})</strong></div>`,
        ].join('')
      },
    },
    legend: {
      bottom: 0,
      textStyle: { color: '#475569', fontSize: 11 },
    },
    grid: { top: 20, left: 46, right: 16, bottom: 48 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLabel: { color: '#475569', fontSize: 10, rotate: labels.length > 5 ? 20 : 0 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: `LOS > ${longLosThreshold.value} Hari (%)`,
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: { color: '#0284c7', borderRadius: [4, 4, 0, 0] },
        data: d11Rows.value.map((r) => r.proporsi_los_panjang_pct ?? 0),
      },
      {
        name: 'Readmisi ≤ 30 Hari (%)',
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: { color: '#f59e0b', borderRadius: [4, 4, 0, 0] },
        data: d11Rows.value.map((r) => r.tingkat_readmisi_30_pct ?? 0),
      },
    ],
  }
})

/** D11 Donut Chart: Proporsi LOS Normal vs LOS Panjang (> 10 hari) */
const d11DonutOption = computed<EChartsCoreOption | null>(() => {
  if (!d11.value || d11.value.total_ri <= 0) return null

  const longCount = d11.value.long_los_count
  const normalCount = Math.max(0, d11.value.total_ri - longCount)

  return {
    tooltip: {
      trigger: 'item',
      formatter: '{b}: <strong>{c}</strong> episode ({d}%)',
    },
    legend: {
      bottom: 0,
      textStyle: { color: '#475569', fontSize: 11 },
    },
    series: [
      {
        name: 'Distribusi LOS RI',
        type: 'pie',
        radius: ['52%', '74%'],
        center: ['50%', '44%'],
        label: { show: false },
        data: [
          {
            value: normalCount,
            name: `LOS ≤ ${longLosThreshold.value} Hari`,
            itemStyle: { color: '#0d9488' },
          },
          {
            value: longCount,
            name: `LOS > ${longLosThreshold.value} Hari`,
            itemStyle: { color: '#e11d48' },
          },
        ],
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

    <!-- Jawaban Singkat -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Analisis Biaya (D09) & LOS/Readmisi (D11)"
      subtitle="Ringkasan margin tarif INA-CBG terhadap biaya riil RS, ALOS, dan readmisi 30 hari"
      :loading="loading"
    />

    <!-- D09 Section: Cost Gap -->
    <section class="space-y-4">
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          code="D09"
          label="Rasio Tarif vs Biaya RS"
          :value="d09?.cost_coverage_ratio_pct ?? null"
          format="percent"
          target-label="Target ≥ 100,00% (Surplus)"
          :status="coverageStatus"
          :loading="loading"
        />
        <KpiCard
          code="D09"
          label="Margin Surplus / Defisit"
          :value="d09?.total_cost_gap ?? null"
          format="rupiah"
          target-label="Tarif INA-CBG − Biaya Riil RS"
          :status="marginStatus"
          :delta-text="
            d09?.cost_gap_per_kasus !== null && d09?.cost_gap_per_kasus !== undefined
              ? `${formatRupiah(d09.cost_gap_per_kasus)} / kasus`
              : null
          "
          :delta-tone="marginStatus === 'ON_TARGET' ? 'positive' : 'negative'"
          :loading="loading"
        />
        <KpiCard
          code="D09"
          label="Total Tarif INA-CBG"
          :value="d09?.total_tarif_inacbg ?? null"
          format="rupiah"
          target-label="Rupiah utuh (BIGINT)"
          :delta-text="d09 ? `${formatInteger(d09.total_sep)} SEP` : null"
          :loading="loading"
        />
        <KpiCard
          code="D09"
          label="Total Biaya Riil RS"
          :value="d09?.total_biaya_riil_rs ?? null"
          format="rupiah"
          target-label="Billing agregat SIMRS"
          :loading="loading"
        />
      </div>

      <div class="card-surface print-avoid-break p-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D09 — Margin Surplus / Defisit (Cost Gap) per SMF
            </h2>
            <p class="text-xs text-slate-500">
              Batang hijau menunjukkan surplus tarif INA-CBG; batang merah menunjukkan defisit biaya riil RS.
            </p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">Gelombang 1</span>
        </div>

        <BaseChart
          :option="d09ChartOption"
          :loading="loading"
          height="320px"
          empty-text="Belum ada data Cost Gap per SMF untuk filter yang dipilih."
          aria-label="Grafik batang horizontal D09 Cost Gap per SMF"
        />
      </div>
    </section>

    <!-- D11 Section: ALOS, LOS Panjang & Readmisi <= 30 Hari -->
    <section class="space-y-4">
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          code="D11"
          label="Rata-Rata Lama Rawat (ALOS)"
          :value="d11?.alos ?? null"
          format="decimal"
          unit-suffix="hari"
          target-label="Khusus Rawat Inap (RI)"
          :delta-text="d11 ? `${formatInteger(d11.total_ri)} episode RI` : null"
          :loading="loading"
        />
        <KpiCard
          code="D11"
          :label="`Proporsi LOS Panjang (> ${longLosThreshold} Hari)`"
          :value="d11?.proporsi_los_panjang_pct ?? null"
          format="percent"
          :target-label="`Ambang > ${longLosThreshold} hari rawat`"
          :delta-text="d11 ? `${formatInteger(d11.long_los_count)} kasus` : null"
          :loading="loading"
        />
        <KpiCard
          code="D11"
          label="Tingkat Readmisi ≤ 30 Hari"
          :value="d11?.tingkat_readmisi_30_pct ?? null"
          format="percent"
          target-label="Kalkulasi SIMRS (Zero PII)"
          :delta-text="d11 ? `${formatInteger(d11.readmisi_30_count)} kasus readmisi` : null"
          :loading="loading"
        />
        <KpiCard
          code="D11"
          label="Total Episode Rawat Inap"
          :value="d11?.total_ri ?? null"
          format="integer"
          target-label="Denominator metrik D11"
          :loading="loading"
        />
      </div>

      <div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
        <div class="card-surface print-avoid-break p-5 lg:col-span-2">
          <div class="mb-4 flex items-center justify-between gap-2">
            <div>
              <h2 class="text-sm font-bold text-slate-900">
                D11 — Proporsi LOS Panjang (&gt; {{ longLosThreshold }} Hari) &amp; Readmisi ≤ 30 Hari per SMF
              </h2>
              <p class="text-xs text-slate-500">
                Perbandingan persentase kasus rawat inap berdurasi panjang dan readmisi 30 hari antar SMF.
              </p>
            </div>
          </div>
          <BaseChart
            :option="d11BarOption"
            :loading="loading"
            height="280px"
            empty-text="Belum ada data LOS & Readmisi D11 untuk filter yang dipilih."
            aria-label="Grafik D11 LOS Panjang dan Readmisi per SMF"
          />
        </div>

        <div class="card-surface print-avoid-break p-5">
          <div class="mb-3">
            <h2 class="text-sm font-bold text-slate-900">Komposisi LOS Rawat Inap</h2>
            <p class="text-xs text-slate-500">
              Proporsi episode ≤ {{ longLosThreshold }} hari vs &gt; {{ longLosThreshold }} hari.
            </p>
          </div>
          <BaseChart
            :option="d11DonutOption"
            :loading="loading"
            height="280px"
            empty-text="Belum ada episode Rawat Inap."
            aria-label="Diagram donut proporsi LOS Panjang D11"
          />
        </div>
      </div>

      <!-- Tabel Ringkas D11 per SMF -->
      <div class="card-surface print-avoid-break overflow-hidden">
        <div class="border-b border-slate-200 px-5 py-3.5">
          <h3 class="text-sm font-bold text-slate-900">Ringkasan ALOS &amp; Readmisi per SMF (D11)</h3>
        </div>
        <div class="overflow-x-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-4 py-3">SMF</th>
                <th class="px-4 py-3 text-right">Total RI</th>
                <th class="px-4 py-3 text-right">ALOS (Hari)</th>
                <th class="px-4 py-3 text-right">LOS &gt; {{ longLosThreshold }} Hari</th>
                <th class="px-4 py-3 text-right">% LOS Panjang</th>
                <th class="px-4 py-3 text-right">Readmisi ≤ 30 Hari</th>
                <th class="px-4 py-3 text-right">% Readmisi</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="d11Rows.length === 0">
                <td colspan="7" class="px-4 py-6 text-center text-slate-500">
                  Belum ada data ringkasan LOS &amp; Readmisi untuk filter yang dipilih.
                </td>
              </tr>
              <tr
                v-for="row in d11Rows"
                :key="row.smf_code"
                class="hover:bg-slate-50/70"
              >
                <td class="px-4 py-2.5 font-semibold text-slate-900">
                  {{ row.smf_label || formatSmfLabel(row.smf_code) }}
                </td>
                <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.total_ri) }}</td>
                <td class="px-4 py-2.5 text-right tabular-nums">{{ formatDecimal(row.alos) }}</td>
                <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.long_los_count) }}</td>
                <td class="px-4 py-2.5 text-right font-medium tabular-nums">
                  {{ formatPercent(row.proporsi_los_panjang_pct) }}
                </td>
                <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.readmisi_30_count) }}</td>
                <td class="px-4 py-2.5 text-right font-medium tabular-nums">
                  {{ formatPercent(row.tingkat_readmisi_30_pct) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- D10 Rekonsiliasi & Piutang (Gelombang 3 — RBAC Guarded) -->
    <section v-if="authStore.canAccessD10()" class="card-surface print-avoid-break p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-bold text-slate-900">
            D10 — Rekonsiliasi &amp; Piutang Klaim (State Machine: DRAFT → VERIFIED_KEU → APPROVED_CMX)
          </h2>
          <p class="text-xs text-slate-500">
            Pemisahan wewenang ketat antara Casemix (<code class="font-mono">KEPALA_PENJAMINAN</code> /
            <code class="font-mono">VERIFIKATOR</code>) dan Bagian Keuangan (<code class="font-mono">KEUANGAN</code>).
          </p>
        </div>
        <span class="badge-pill bg-purple-50 text-purple-800">Gelombang 3</span>
      </div>
      <div class="mt-4 rounded-lg border border-dashed border-slate-200 bg-slate-50 p-4 text-xs text-slate-600">
        Modul rekonsiliasi piutang bulanan (<code class="font-mono">/api/v1/reconciliations</code>)
        dan ekspor CSV Keuangan/SPI (<code class="font-mono">/api/v1/exports/reconciliations.csv</code>)
        dijadwalkan pada Phase 3 sesuai Master PRD Blueprint.
      </div>
    </section>
  </div>
</template>
