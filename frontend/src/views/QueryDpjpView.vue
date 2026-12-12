<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, RefreshCw } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import { ApiError, fetchDocumentation } from '@/lib/api'
import { formatInteger, formatPercent, formatSmfLabel } from '@/lib/format'
import { useAppStore } from '@/stores/app'
import type {
  D12DocumentationData,
  KpiTargetStatus,
  NarrativePayload,
} from '@/types/casemix'

const appStore = useAppStore()

const loading = ref(false)
const errorMessage = ref<string | null>(null)
const d12 = ref<D12DocumentationData | null>(null)

async function loadData(): Promise<void> {
  loading.value = true
  errorMessage.value = null
  try {
    d12.value = await fetchDocumentation(appStore.filters)
  } catch (err) {
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat data Kelengkapan Resume Medis (D12) dari server.'
    }
  } finally {
    loading.value = false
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
</script>

<template>
  <div class="space-y-6">
    <!-- Filter Bar (RI-only for D12) -->
    <FilterBar :show-jenis-rawat="false" :loading="loading" @refresh="loadData()" />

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
          <span class="badge-pill bg-clinical-50 text-clinical-700">Gelombang 1</span>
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

    <!-- D08 Query DPJP Panel (Gelombang 2) -->
    <section class="card-surface print-avoid-break p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-bold text-slate-900">
            D08 — Ketepatan Respons Query DPJP (≤ 48 Jam · FRM-003 / REG-003)
          </h2>
          <p class="text-xs text-slate-500">
            Hanya menampilkan <code class="font-mono">no_sep</code>, <code class="font-mono">smf_code</code>,
            <code class="font-mono">kode_dpjp</code>, waktu kirim, dan durasi respons (Zero PII).
          </p>
        </div>
        <span class="badge-pill bg-amber-50 text-amber-800">Gelombang 2</span>
      </div>
      <div class="mt-4 rounded-lg border border-dashed border-slate-200 bg-slate-50 p-4 text-xs text-slate-600">
        Grafik SLA respons Query DPJP (<code class="font-mono">GET /api/v1/dashboard/d08</code>)
        beserta tabel operasional &amp; <code class="font-mono">QueryDPJPForm.vue</code>
        (<code class="font-mono">/api/v1/dpjp-queries</code>) dijadwalkan pada Phase 2.
      </div>
    </section>
  </div>
</template>
