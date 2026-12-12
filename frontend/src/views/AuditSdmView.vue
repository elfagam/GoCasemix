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
              D13 — Temuan Audit &amp; Sinyal Potensi Kecurangan
            </h2>
            <p class="text-xs text-slate-500">
              Endpoint: <code class="font-mono">GET /api/v1/dashboard/d13</code> · Pelacakan tenggat tindak lanjut SPI/Internal.
            </p>
          </div>
          <span class="badge-pill bg-purple-50 text-purple-800">Gelombang 3</span>
        </div>
        <BaseChart
          :option="null"
          height="260px"
          empty-text="Grafik status temuan audit D13 akan terhubung pada Gelombang 3."
          aria-label="Placeholder grafik D13 Temuan Audit"
        />
      </div>

      <div class="card-surface p-5">
        <div class="mb-4 flex items-center justify-between">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              D14 — Produktivitas &amp; Beban Kerja Koder
            </h2>
            <p class="text-xs text-slate-500">
              Endpoint: <code class="font-mono">GET /api/v1/dashboard/d14</code> · Berkas RI/RJ per hari kerja &amp; jam lembur.
            </p>
          </div>
          <span class="badge-pill bg-purple-50 text-purple-800">Gelombang 3</span>
        </div>
        <BaseChart
          :option="null"
          height="260px"
          empty-text="Grafik produktivitas koder D14 akan terhubung pada Gelombang 3."
          aria-label="Placeholder grafik D14 Produktivitas Koder"
        />
      </div>
    </section>

    <section class="card-surface p-5">
      <h2 class="text-sm font-bold text-slate-900">Tata Kelola &amp; Isolasi Peran</h2>
      <p class="mt-1 text-xs text-slate-500">
        Sesuai matriks RBAC 7 peran: peran <code class="font-mono">KODER</code> hanya dapat melihat metrik D14 miliknya sendiri, sedangkan <code class="font-mono">ADMIN_IT</code>, <code class="font-mono">DIREKSI</code>, <code class="font-mono">KEPALA_PENJAMINAN</code>, dan <code class="font-mono">VERIFIKATOR</code> mengakses rekap penuh lintas koder.
      </p>
    </section>
  </div>
</template>
