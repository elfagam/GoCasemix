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
              D09 — Cost Gap per Kelompok Kasus &amp; SMF
            </h2>
            <p class="text-xs text-slate-500">
              Selisih Tarif INA-CBG terhadap Biaya Riil RS (<code class="font-mono">BIGINT</code> Rupiah utuh).
            </p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">Gelombang 1</span>
        </div>
        <BaseChart
          :option="null"
          height="260px"
          empty-text="Grafik Cost Gap D09 akan terhubung ke GET /api/v1/dashboard/d09."
          aria-label="Placeholder grafik D09 Cost Gap"
        />
      </div>

      <div class="card-surface p-5">
        <div class="mb-4 flex items-center justify-between">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D11 — ALOS, LOS Panjang (&gt; 10 Hari) &amp; Readmisi ≤ 30 Hari
            </h2>
            <p class="text-xs text-slate-500">
              Flag readmisi dihitung di SIMRS Khanza tanpa menyimpan PII di <code class="font-mono">casemix_hub</code>.
            </p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">Gelombang 1</span>
        </div>
        <BaseChart
          :option="null"
          height="260px"
          empty-text="Grafik ALOS & Readmisi D11 akan terhubung ke GET /api/v1/dashboard/d11."
          aria-label="Placeholder grafik D11 ALOS dan Readmisi"
        />
      </div>
    </section>

    <section class="card-surface p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-bold text-slate-900">
            D10 — Rekonsiliasi &amp; Piutang Klaim (State Machine: DRAFT → VERIFIED_KEU → APPROVED_CMX)
          </h2>
          <p class="text-xs text-slate-500">
            Pemisahan wewenang ketat antara Casemix (<code class="font-mono">KEPALA_PENJAMINAN</code> / <code class="font-mono">VERIFIKATOR</code>) dan Bagian Keuangan (<code class="font-mono">KEUANGAN</code>).
          </p>
        </div>
        <span class="badge-pill bg-purple-50 text-purple-800">Gelombang 3</span>
      </div>
      <div class="mt-4 rounded-lg border border-dashed border-slate-200 bg-slate-50 p-4 text-xs text-slate-600">
        Modul rekonsiliasi bulanan (<code class="font-mono">/api/v1/reconciliations</code>) &amp; ekspor CSV Keuangan/SPI (<code class="font-mono">/api/v1/exports/reconciliations.csv</code>) diimplementasikan pada Phase 3.
      </div>
    </section>
  </div>
</template>
