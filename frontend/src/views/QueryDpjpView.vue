<script setup lang="ts">
import BaseChart from '@/components/BaseChart.vue'
</script>

<template>
  <div class="space-y-6">
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <div class="card-surface p-5">
        <div class="mb-4 flex items-center justify-between">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D08 — Ketepatan Respons Query DPJP (≤ 48 Jam)
            </h2>
            <p class="text-xs text-slate-500">
              Endpoint: <code class="font-mono">GET /api/v1/dashboard/d08</code> · SLA 48 jam kerja (<code class="font-mono">FRM-003</code>).
            </p>
          </div>
          <span class="badge-pill bg-amber-50 text-amber-800">Gelombang 2</span>
        </div>
        <BaseChart
          :option="null"
          height="260px"
          empty-text="Grafik respons Query DPJP (D08) akan dihubungkan pada Gelombang 2."
          aria-label="Placeholder grafik D08 Respons Query DPJP"
        />
      </div>

      <div class="card-surface p-5">
        <div class="mb-4 flex items-center justify-between">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D12 — Kepatuhan Resume Medis RI (≤ 24 Jam)
            </h2>
            <p class="text-xs text-slate-500">
              Endpoint: <code class="font-mono">GET /api/v1/dashboard/d12</code> · Target kepatuhan ≥ 90% per SMF.
            </p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">Gelombang 1</span>
        </div>
        <BaseChart
          :option="null"
          height="260px"
          empty-text="Grafik kepatuhan Resume Medis RI (D12) akan dihubungkan pada Gelombang 1."
          aria-label="Placeholder grafik D12 Kepatuhan Resume Medis"
        />
      </div>
    </section>

    <section class="card-surface p-5">
      <h2 class="text-sm font-bold text-slate-900">Daftar Query DPJP Terbuka (Zero PII)</h2>
      <p class="mt-1 text-xs text-slate-500">
        Hanya menampilkan <code class="font-mono">no_sep</code>, <code class="font-mono">smf_code</code>, <code class="font-mono">kode_dpjp</code>, waktu kirim, dan durasi respons.
      </p>
      <div class="mt-4 rounded-lg border border-dashed border-slate-200 bg-slate-50 p-4 text-xs text-slate-600">
        Tabel operasional &amp; <code class="font-mono">QueryDPJPForm.vue</code> siap diintegrasikan dengan <code class="font-mono">/api/v1/dpjp-queries</code>.
      </div>
    </section>
  </div>
</template>
