<script setup lang="ts">
import { computed } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import BaseChart from '@/components/BaseChart.vue'

interface KpiPlaceholder {
  code: string
  label: string
  target: string
  wave: string
}

const kpis: KpiPlaceholder[] = [
  { code: 'D01', label: 'Tingkat Klaim Layak', target: 'Target ≥ 92%', wave: 'Gelombang 1' },
  { code: 'D01', label: 'Rasio Klaim Pending', target: 'Target ≤ 5%', wave: 'Gelombang 1' },
  { code: 'D01', label: 'Total Nilai Klaim Disetujui', target: 'Rupiah Utuh (BIGINT)', wave: 'Gelombang 1' },
  { code: 'WL', label: 'Item Watchlist Aktif', target: '0 Kritis', wave: 'Gelombang 2' },
]

const sampleTrendOption = computed<EChartsCoreOption>(() => ({
  tooltip: { trigger: 'axis' },
  legend: { bottom: 0, textStyle: { color: '#475569', fontSize: 12 } },
  grid: { top: 20, left: 48, right: 20, bottom: 44 },
  xAxis: {
    type: 'category',
    data: ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun'],
    axisLine: { lineStyle: { color: '#cbd5e1' } },
  },
  yAxis: {
    type: 'value',
    splitLine: { lineStyle: { color: '#f1f5f9' } },
  },
  series: [
    {
      name: 'Layak (Scaffold)',
      type: 'bar',
      stack: 'klaim',
      itemStyle: { color: '#0d9488' },
      data: [0, 0, 0, 0, 0, 0],
    },
    {
      name: 'Pending (Scaffold)',
      type: 'bar',
      stack: 'klaim',
      itemStyle: { color: '#f59e0b' },
      data: [0, 0, 0, 0, 0, 0],
    },
    {
      name: 'Dispute (Scaffold)',
      type: 'bar',
      stack: 'klaim',
      itemStyle: { color: '#e11d48' },
      data: [0, 0, 0, 0, 0, 0],
    },
  ],
}))
</script>

<template>
  <div class="space-y-6">
    <!-- KPI Grid -->
    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <div
        v-for="kpi in kpis"
        :key="kpi.label"
        class="card-surface p-5"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-semibold uppercase tracking-wider text-slate-500">
            {{ kpi.code }}
          </span>
          <span class="badge-pill bg-clinical-50 text-clinical-700">
            {{ kpi.wave }}
          </span>
        </div>
        <p class="mt-2 text-sm font-medium text-slate-700">{{ kpi.label }}</p>
        <p class="kpi-value mt-2 text-slate-400">—</p>
        <p class="mt-1 text-xs text-slate-500">{{ kpi.target }}</p>
      </div>
    </section>

    <!-- D02 Chart & Watchlist Section -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-3">
      <div class="card-surface p-5 lg:col-span-2">
        <div class="mb-4 flex items-center justify-between">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D02 — Tren Status Klaim Bulanan
            </h2>
            <p class="text-xs text-slate-500">
              Endpoint: <code class="font-mono">GET /api/v1/dashboard/d02</code> (menunggu integrasi Worker A–C Gelombang 1)
            </p>
          </div>
          <span class="badge-pill bg-slate-100 text-slate-600">ECharts Ready</span>
        </div>
        <BaseChart
          :option="sampleTrendOption"
          height="280px"
          aria-label="Placeholder grafik D02 Tren Status Klaim Bulanan"
        />
      </div>

      <div class="card-surface flex flex-col justify-between p-5">
        <div>
          <h2 class="text-sm font-bold text-slate-900">
            Watchlist Peringatan Dini & Jawaban Singkat
          </h2>
          <p class="mt-1 text-xs text-slate-500">
            Menampilkan pending lewat tenggat, umur klaim &gt; 60 hari, dispute &gt; 60 hari, query DPJP &gt; 48 jam, dan piutang jatuh tempo (Zero PII).
          </p>
          <div class="mt-4 space-y-2.5">
            <div class="rounded-lg border border-dashed border-slate-200 bg-slate-50 p-3 text-xs text-slate-600">
              Narasi otomatis <strong>"Jawaban Singkat"</strong> D01–D02 akan dirender di panel ini pada Gelombang 1–3.
            </div>
            <div class="rounded-lg border border-dashed border-slate-200 bg-slate-50 p-3 text-xs text-slate-600">
              Endpoint: <code class="font-mono">GET /api/v1/dashboard/watchlist</code>
            </div>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>
