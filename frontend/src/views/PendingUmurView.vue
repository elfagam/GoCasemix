<script setup lang="ts">
import BaseChart from '@/components/BaseChart.vue'
import type { AgingBucket } from '@/types/casemix'

interface BucketMeta {
  bucket: AgingBucket
  range: string
  badgeClass: string
}

const agingBuckets: BucketMeta[] = [
  { bucket: 'HIJAU', range: '0–30 hari', badgeClass: 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200' },
  { bucket: 'KUNING', range: '31–60 hari', badgeClass: 'bg-amber-50 text-amber-700 ring-1 ring-amber-200' },
  { bucket: 'ORANYE', range: '61–120 hari', badgeClass: 'bg-orange-50 text-orange-700 ring-1 ring-orange-200' },
  { bucket: 'MERAH', range: '121–180 hari', badgeClass: 'bg-rose-50 text-rose-700 ring-1 ring-rose-200' },
  { bucket: 'KEDALUWARSA', range: '> 180 hari', badgeClass: 'bg-slate-800 text-white' },
]
</script>

<template>
  <div class="space-y-6">
    <!-- Aging Buckets Overview -->
    <section class="card-surface p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-bold text-slate-900">
            D04 — Umur Klaim Belum Terkirim (Hari Kalender)
          </h2>
          <p class="text-xs text-slate-500">
            Ambang batas dapat dikonfigurasi melalui <code class="font-mono">system_settings</code> · Endpoint <code class="font-mono">GET /api/v1/dashboard/d04</code>
          </p>
        </div>
        <span class="badge-pill bg-amber-50 text-amber-800">Gelombang 2</span>
      </div>

      <div class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-5">
        <div
          v-for="item in agingBuckets"
          :key="item.bucket"
          class="rounded-lg border border-slate-200 bg-slate-50/70 p-3"
        >
          <span class="badge-pill" :class="item.badgeClass">{{ item.bucket }}</span>
          <p class="kpi-value mt-2 text-slate-400">—</p>
          <p class="text-xs text-slate-500">{{ item.range }}</p>
        </div>
      </div>
    </section>

    <!-- D03 Pareto Pending & Dispute -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <div class="card-surface p-5">
        <h2 class="text-sm font-bold text-slate-900">
          D03 — Pareto Penyebab Klaim Pending & Dispute
        </h2>
        <p class="mb-4 text-xs text-slate-500">
          Tenggat internal: 3 hari kerja (Admin/Koding) &amp; 5 hari kerja (Medis, selaras telaah DPJP 2 hari kerja).
        </p>
        <BaseChart
          :option="null"
          height="260px"
          empty-text="Grafik Pareto D03 akan terhubung ke GET /api/v1/dashboard/d03 pada Gelombang 2."
          aria-label="Placeholder grafik D03 Pareto Pending"
        />
      </div>

      <div class="card-surface p-5">
        <h2 class="text-sm font-bold text-slate-900">
          Operasional Pending &amp; Dispute (CRUD)
        </h2>
        <p class="mt-1 text-xs text-slate-500">
          Auto-lookup berdasarkan <code class="font-mono">no_sep</code> (Zero PII) untuk pencatatan tindak lanjut pending dan pengajuan dispute (<code class="font-mono">REG-013</code>).
        </p>
        <div class="mt-4 rounded-lg border border-dashed border-slate-200 bg-slate-50 p-4 text-xs text-slate-600">
          Form <code class="font-mono">PendingForm.vue</code> &amp; <code class="font-mono">DisputeForm.vue</code> dijadwalkan pada Phase 2 (Gelombang 2).
        </div>
      </div>
    </section>
  </div>
</template>
