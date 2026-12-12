<script setup lang="ts">
import BaseChart from '@/components/BaseChart.vue'
import { useAppStore } from '@/stores/app'

const appStore = useAppStore()
</script>

<template>
  <div class="space-y-6">
    <!-- Feature Flag Notice -->
    <section
      class="card-surface flex flex-wrap items-center justify-between gap-3 border-l-4 p-4"
      :class="appStore.enableIdrg ? 'border-l-clinical-600' : 'border-l-amber-500'"
    >
      <div>
        <p class="text-sm font-bold text-slate-900">
          Status Feature Flag iDRG:
          <span :class="appStore.enableIdrg ? 'text-clinical-700' : 'text-amber-700'">
            {{ appStore.enableIdrg ? 'ENABLE_IDRG=true (Aktif)' : 'ENABLE_IDRG=false (Mode Fallback INA-CBG)' }}
          </span>
        </p>
        <p class="mt-0.5 text-xs text-slate-600">
          Saat <code class="font-mono">ENABLE_IDRG=false</code> dan kolom iDRG bernilai <code class="font-mono">NULL</code>, modul D06 &amp; D07 menampilkan fallback terstruktur tanpa error.
        </p>
      </div>
      <span class="badge-pill bg-amber-50 text-amber-800">Gelombang 2</span>
    </section>

    <section class="grid grid-cols-1 gap-6 lg:grid-cols-3">
      <div class="card-surface p-5">
        <h2 class="text-sm font-bold text-slate-900">D05 — Akurasi Koding per Koder</h2>
        <p class="mb-4 text-xs text-slate-500">
          Target akurasi ≥ 95% beserta dampak selisih tarif (<code class="font-mono">FRM-020</code>).
        </p>
        <BaseChart
          :option="null"
          height="240px"
          empty-text="Menunggu GET /api/v1/dashboard/d05 (Gelombang 2)."
          aria-label="Placeholder grafik D05 Akurasi Koding"
        />
      </div>

      <div class="card-surface p-5">
        <h2 class="text-sm font-bold text-slate-900">D06 — Simulasi Tarif iDRG vs INA-CBG</h2>
        <p class="mb-4 text-xs text-slate-500">
          Perbandingan simulasi tarif per SMF dari koding paralel (<code class="font-mono">FRM-006</code>).
        </p>
        <BaseChart
          :option="null"
          height="240px"
          empty-text="Menunggu GET /api/v1/dashboard/d06 (Gelombang 2)."
          aria-label="Placeholder grafik D06 Simulasi Tarif iDRG"
        />
      </div>

      <div class="card-surface p-5">
        <h2 class="text-sm font-bold text-slate-900">D07 — Distribusi Severity &amp; Severity Drop</h2>
        <p class="mb-4 text-xs text-slate-500">
          Deteksi pergeseran Severity I/II/III antara INA-CBG dan iDRG.
        </p>
        <BaseChart
          :option="null"
          height="240px"
          empty-text="Menunggu GET /api/v1/dashboard/d07 (Gelombang 2)."
          aria-label="Placeholder grafik D07 Distribusi Severity"
        />
      </div>
    </section>
  </div>
</template>
