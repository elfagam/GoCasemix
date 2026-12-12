<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, CheckCircle2, Plus, RefreshCw, X } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import D04ClaimDetails from '@/components/D04ClaimDetails.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import {
  ApiError,
  createDispute,
  createPending,
  fetchPendingAging,
  listDisputes,
  listPendings,
  updateDispute,
  updatePending,
} from '@/lib/api'
import {
  formatInteger,
  formatRupiah,
  formatRupiahCompact,
  formatSmfLabel,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  AgingBucket,
  ClaimDispute,
  ClaimPending,
  D03Result,
  D04BucketMetric,
  D04Result,
  DisputeStatus,
  DisputeTingkat,
  NarrativePayload,
  PendingHasil,
  PendingKategori,
  RoleCode,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const MUTATE_ROLES: ReadonlySet<RoleCode> = new Set([
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])

const canMutate = computed<boolean>(() =>
  authStore.role ? MUTATE_ROLES.has(authStore.role) : false,
)

const loading = ref(false)
const crudLoading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)
const d03 = ref<D03Result | null>(null)
const d04 = ref<D04Result | null>(null)
const apiNarrative = ref<NarrativePayload | null>(null)
const detailRefreshVersion = ref(0)
let analyticsRequest: AbortController | undefined

const activeRegisterTab = ref<'pending' | 'dispute'>('pending')
const pendings = ref<ClaimPending[]>([])
const disputes = ref<ClaimDispute[]>([])

// Modals state
const showPendingModal = ref(false)
const showDisputeModal = ref(false)
const editingPending = ref<ClaimPending | null>(null)
const editingDispute = ref<ClaimDispute | null>(null)
const submitting = ref(false)
const formError = ref<string | null>(null)

function todayIso(): string {
  return new Date().toISOString().slice(0, 10)
}

const pendingForm = reactive({
  no_sep: '',
  tgl_umpan_balik: todayIso(),
  kategori: 'ADMINISTRASI' as PendingKategori,
  penyebab: '',
  unit_asal: '',
  nilai_klaim: 0,
  pic_name: '',
  catatan: '',
})

const pendingUpdateForm = reactive({
  hasil: 'LAYAK_PENUH' as PendingHasil,
  tgl_selesai: todayIso(),
  catatan: '',
})

const disputeForm = reactive({
  no_sep: '',
  tgl_ajukan: todayIso(),
  pokok_perbedaan: '',
  smf_code: '',
  jumlah_kasus: 1,
  nilai_diajukan: 0,
  tingkat: 'TKMKB_CABANG' as DisputeTingkat,
})

const disputeUpdateForm = reactive({
  status: 'DISETUJUI_PENUH' as DisputeStatus,
  nilai_disetujui: 0,
  tgl_keputusan: todayIso(),
})

const BUCKET_STYLES: Record<
  AgingBucket,
  { color: string; badgeClass: string; defaultLabel: string }
> = {
  HIJAU: {
    color: '#059669',
    badgeClass: 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200',
    defaultLabel: '0–30 hari',
  },
  KUNING: {
    color: '#f59e0b',
    badgeClass: 'bg-amber-50 text-amber-800 ring-1 ring-amber-200',
    defaultLabel: '31–60 hari',
  },
  ORANYE: {
    color: '#ea580c',
    badgeClass: 'bg-orange-50 text-orange-800 ring-1 ring-orange-200',
    defaultLabel: '61–120 hari',
  },
  MERAH: {
    color: '#e11d48',
    badgeClass: 'bg-rose-50 text-rose-800 ring-1 ring-rose-200',
    defaultLabel: '121–180 hari',
  },
  KEDALUWARSA: {
    color: '#1e293b',
    badgeClass: 'bg-slate-800 text-white',
    defaultLabel: '> 180 hari',
  },
}

const BUCKET_ORDER: AgingBucket[] = ['HIJAU', 'KUNING', 'ORANYE', 'MERAH', 'KEDALUWARSA']

async function loadAnalytics(): Promise<void> {
  analyticsRequest?.abort()
  const request = new AbortController()
  analyticsRequest = request
  loading.value = true
  d04.value = null
  errorMessage.value = null
  try {
    const bundle = await fetchPendingAging(appStore.filters, request.signal)
    if (request.signal.aborted) return
    d03.value = bundle.d03
    d04.value = bundle.d04
    apiNarrative.value = bundle.narrative
  } catch (err) {
    if (request.signal.aborted) return
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat data Pending & Umur Klaim (D03–D04) dari server.'
    }
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

async function loadRegisters(): Promise<void> {
  crudLoading.value = true
  try {
    const query = {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      smf_code: appStore.filters.smf_code || undefined,
    }
    const [pendingRes, disputeRes] = await Promise.allSettled([
      listPendings(query),
      listDisputes(query),
    ])
    if (pendingRes.status === 'fulfilled') {
      pendings.value = pendingRes.value
    }
    if (disputeRes.status === 'fulfilled') {
      disputes.value = disputeRes.value
    }
  } finally {
    crudLoading.value = false
  }
}

async function loadAll(): Promise<void> {
  await Promise.all([loadAnalytics(), loadRegisters()])
}

function refreshDashboard() {
  detailRefreshVersion.value++
  void loadAll()
}

watch(
  () => [
    appStore.filters.tahun,
    appStore.filters.bulan,
    appStore.filters.jenis_rawat,
    appStore.filters.smf_code,
  ],
  () => {
    void loadAll()
  },
)

onMounted(() => {
  void loadAll()
})
onUnmounted(() => analyticsRequest?.abort())

const normalizedBuckets = computed<D04BucketMetric[]>(() => {
  const byKey = new Map<AgingBucket, D04BucketMetric>()
  for (const b of d04.value?.buckets ?? []) {
    byKey.set(b.bucket, b)
  }
  return BUCKET_ORDER.map((bucket) => {
    const existing = byKey.get(bucket)
    if (existing) return existing
    return {
      bucket,
      label: BUCKET_STYLES[bucket].defaultLabel,
      min_days: 0,
      max_days: null,
      count: 0,
      nominal: 0,
    }
  })
})

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (apiNarrative.value) return apiNarrative.value
  if (!d03.value && !d04.value) return null
  const overdue = d03.value?.overdue_pending_count ?? 0
  const over60 = d04.value?.over_60d_count ?? 0
  const topCause = d03.value?.top_causes?.[0]
  const severity = overdue > 0 || over60 > 0 ? 'CRITICAL' : (d03.value?.open_pending_count ?? 0) > 0 ? 'WARNING' : 'OK'
  const bullets: string[] = [
    `Pending terbuka: ${formatInteger(d03.value?.open_pending_count ?? 0)} kasus, dengan ${formatInteger(overdue)} kasus melewati tenggat internal.`,
    `SEP dengan tanggal kirim kosong dan umur > 60 hari: ${formatInteger(over60)} berkas (${formatRupiah(d04.value?.over_60d_nominal ?? 0)}).`,
  ]
  if (topCause) {
    bullets.push(
      `Penyebab pending tertinggi (rupiah): "${topCause.penyebab}" sebanyak ${formatInteger(topCause.count)} kasus (${formatRupiah(topCause.nominal)}).`,
    )
  }
  return {
    severity,
    headline: `Tercatat ${formatInteger(d03.value?.total_pending_count ?? 0)} klaim pending (${formatRupiah(d03.value?.total_pending_nominal ?? 0)}) dan ${formatInteger(d04.value?.total_unsent_count ?? 0)} SEP dengan tanggal kirim kosong.`,
    bullets,
  }
})

/** D03 Chart 1: Pending per Kategori (Total vs Lewat Tenggat) */
const d03CategoryChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = d03.value?.by_category ?? []
  if (rows.length === 0) return null

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = rows[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.kategori}</div>`,
          `<div>Total Kasus: <strong>${formatInteger(row.count)}</strong></div>`,
          `<div>Lewat Tenggat: <strong style="color:#be123c">${formatInteger(row.overdue_count)}</strong></div>`,
          `<div>Nominal: <strong>${formatRupiah(row.nominal)}</strong></div>`,
        ].join('')
      },
    },
    legend: { bottom: 0, textStyle: { color: '#475569', fontSize: 11 } },
    grid: { top: 20, left: 48, right: 20, bottom: 44 },
    xAxis: {
      type: 'category',
      data: rows.map((r) => r.kategori),
      axisLabel: { color: '#475569', fontSize: 11 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: '#64748b', fontSize: 11 },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: 'Total Pending',
        type: 'bar',
        barMaxWidth: 32,
        itemStyle: { color: '#f59e0b', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.count),
      },
      {
        name: 'Lewat Tenggat',
        type: 'bar',
        barMaxWidth: 32,
        itemStyle: { color: '#e11d48', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.overdue_count),
      },
    ],
  }
})

/** D03 Chart 2: Top Penyebab Pending berdasarkan Rupiah */
const d03TopCausesChartOption = computed<EChartsCoreOption | null>(() => {
  const causes = [...(d03.value?.top_causes ?? [])].slice(0, 8).reverse()
  if (causes.length === 0) return null

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = causes[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.penyebab}</div>`,
          `<div>Jumlah Kasus: <strong>${formatInteger(row.count)}</strong></div>`,
          `<div>Total Nilai: <strong>${formatRupiah(row.nominal)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 12, left: 150, right: 28, bottom: 28 },
    xAxis: {
      type: 'value',
      axisLabel: {
        color: '#64748b',
        fontSize: 10,
        formatter: (v: number) => formatRupiahCompact(v),
      },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: causes.map((c) =>
        c.penyebab.length > 26 ? `${c.penyebab.slice(0, 26)}…` : c.penyebab,
      ),
      axisLabel: { color: '#334155', fontSize: 11 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    series: [
      {
        name: 'Nominal Pending (Rp)',
        type: 'bar',
        barMaxWidth: 22,
        itemStyle: { color: '#0284c7', borderRadius: [0, 4, 4, 0] },
        data: causes.map((c) => c.nominal),
      },
    ],
  }
})

/** D04 Chart: 5 Bucket Warna Aging Klaim Belum Terkirim */
const d04BucketsChartOption = computed<EChartsCoreOption | null>(() => {
  const buckets = normalizedBuckets.value
  const hasAny = buckets.some((b) => b.count > 0 || b.nominal > 0)
  if (!hasAny) return null

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = buckets[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.bucket} (${row.label})</div>`,
          `<div>Jumlah Berkas: <strong>${formatInteger(row.count)}</strong></div>`,
          `<div>Estimasi Tarif: <strong>${formatRupiah(row.nominal)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 20, left: 50, right: 24, bottom: 38 },
    xAxis: {
      type: 'category',
      data: buckets.map((b) => `${b.bucket}\n${b.label}`),
      axisLabel: { color: '#475569', fontSize: 11 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      name: 'Berkas SEP',
      nameTextStyle: { color: '#64748b', fontSize: 11 },
      axisLabel: { color: '#64748b', fontSize: 11 },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: 'Tanggal Kirim Kosong',
        type: 'bar',
        barMaxWidth: 44,
        data: buckets.map((b) => ({
          value: b.count,
          itemStyle: {
            color: BUCKET_STYLES[b.bucket].color,
            borderRadius: [5, 5, 0, 0],
          },
        })),
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// CRUD Handlers
// ---------------------------------------------------------------------------

function openCreatePending(): void {
  formError.value = null
  pendingForm.no_sep = ''
  pendingForm.tgl_umpan_balik = todayIso()
  pendingForm.kategori = 'ADMINISTRASI'
  pendingForm.penyebab = ''
  pendingForm.unit_asal = ''
  pendingForm.nilai_klaim = 0
  pendingForm.pic_name = authStore.user?.display_name ?? ''
  pendingForm.catatan = ''
  showPendingModal.value = true
}

async function submitCreatePending(): Promise<void> {
  formError.value = null
  if (!pendingForm.no_sep.trim() || !pendingForm.penyebab.trim() || !pendingForm.unit_asal.trim()) {
    formError.value = 'No. SEP, penyebab, dan unit asal wajib diisi.'
    return
  }
  submitting.value = true
  try {
    await createPending({
      no_sep: pendingForm.no_sep.trim(),
      tgl_umpan_balik: pendingForm.tgl_umpan_balik,
      kategori: pendingForm.kategori,
      penyebab: pendingForm.penyebab.trim(),
      unit_asal: pendingForm.unit_asal.trim(),
      nilai_klaim: Math.max(0, Math.round(Number(pendingForm.nilai_klaim) || 0)),
      pic_name: pendingForm.pic_name.trim() || authStore.user?.display_name || 'Casemix',
      catatan: pendingForm.catatan.trim() || undefined,
    })
    showPendingModal.value = false
    feedbackMessage.value = 'Catatan klaim pending berhasil disimpan.'
    await loadAll()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal menyimpan data klaim pending.'
  } finally {
    submitting.value = false
  }
}

function openUpdatePending(row: ClaimPending): void {
  formError.value = null
  editingPending.value = row
  pendingUpdateForm.hasil = row.hasil === 'TERBUKA' ? 'LAYAK_PENUH' : row.hasil
  pendingUpdateForm.tgl_selesai = row.tgl_selesai || todayIso()
  pendingUpdateForm.catatan = row.catatan || ''
}

async function submitUpdatePending(): Promise<void> {
  if (!editingPending.value) return
  formError.value = null
  submitting.value = true
  try {
    await updatePending(editingPending.value.id, {
      hasil: pendingUpdateForm.hasil,
      tgl_selesai:
        pendingUpdateForm.hasil === 'TERBUKA' ? '' : pendingUpdateForm.tgl_selesai || todayIso(),
      catatan: pendingUpdateForm.catatan.trim() || undefined,
    })
    editingPending.value = null
    feedbackMessage.value = 'Status tindak lanjut pending berhasil diperbarui.'
    await loadAll()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal memperbarui status pending.'
  } finally {
    submitting.value = false
  }
}

function openCreateDispute(): void {
  formError.value = null
  disputeForm.no_sep = ''
  disputeForm.tgl_ajukan = todayIso()
  disputeForm.pokok_perbedaan = ''
  disputeForm.smf_code =
    authStore.isSmfLocked
      ? authStore.lockedSmfCode
      : appStore.filters.smf_code || appStore.smfOptions[0]?.value || 'PENYAKIT_DALAM'
  disputeForm.jumlah_kasus = 1
  disputeForm.nilai_diajukan = 0
  disputeForm.tingkat = 'TKMKB_CABANG'
  showDisputeModal.value = true
}

async function submitCreateDispute(): Promise<void> {
  formError.value = null
  if (!disputeForm.pokok_perbedaan.trim() || !disputeForm.smf_code) {
    formError.value = 'Pokok perbedaan dan SMF wajib diisi.'
    return
  }
  submitting.value = true
  try {
    await createDispute({
      no_sep: disputeForm.no_sep.trim() || undefined,
      tgl_ajukan: disputeForm.tgl_ajukan,
      pokok_perbedaan: disputeForm.pokok_perbedaan.trim(),
      smf_code: disputeForm.smf_code,
      jumlah_kasus: Math.max(1, Math.round(Number(disputeForm.jumlah_kasus) || 1)),
      nilai_diajukan: Math.max(0, Math.round(Number(disputeForm.nilai_diajukan) || 0)),
      tingkat: disputeForm.tingkat,
    })
    showDisputeModal.value = false
    feedbackMessage.value = 'Pengajuan klaim dispute berhasil dicatat.'
    await loadAll()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal menyimpan pengajuan dispute.'
  } finally {
    submitting.value = false
  }
}

function openUpdateDispute(row: ClaimDispute): void {
  formError.value = null
  editingDispute.value = row
  disputeUpdateForm.status = row.status === 'PROSES' ? 'DISETUJUI_PENUH' : row.status
  disputeUpdateForm.nilai_disetujui = row.nilai_disetujui || row.nilai_diajukan
  disputeUpdateForm.tgl_keputusan = row.tgl_keputusan || todayIso()
}

async function submitUpdateDispute(): Promise<void> {
  if (!editingDispute.value) return
  formError.value = null
  submitting.value = true
  try {
    await updateDispute(editingDispute.value.id, {
      status: disputeUpdateForm.status,
      nilai_disetujui: Math.max(0, Math.round(Number(disputeUpdateForm.nilai_disetujui) || 0)),
      tgl_keputusan:
        disputeUpdateForm.status === 'PROSES'
          ? ''
          : disputeUpdateForm.tgl_keputusan || todayIso(),
    })
    editingDispute.value = null
    feedbackMessage.value = 'Keputusan klaim dispute berhasil diperbarui.'
    await loadAll()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal memperbarui keputusan dispute.'
  } finally {
    submitting.value = false
  }
}

function pendingHasilBadge(hasil: PendingHasil): string {
  switch (hasil) {
    case 'LAYAK_PENUH':
      return 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200'
    case 'LAYAK_SEBAGIAN':
      return 'bg-sky-50 text-sky-700 ring-1 ring-sky-200'
    case 'DISPUTE':
    case 'TIDAK_LAYAK':
      return 'bg-rose-50 text-rose-700 ring-1 ring-rose-200'
    default:
      return 'bg-amber-50 text-amber-800 ring-1 ring-amber-200'
  }
}

function disputeStatusBadge(status: DisputeStatus): string {
  switch (status) {
    case 'DISETUJUI_PENUH':
      return 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200'
    case 'DISETUJUI_SEBAGIAN':
      return 'bg-sky-50 text-sky-700 ring-1 ring-sky-200'
    case 'DITOLAK':
    case 'DICABUT':
      return 'bg-rose-50 text-rose-700 ring-1 ring-rose-200'
    default:
      return 'bg-amber-50 text-amber-800 ring-1 ring-amber-200'
  }
}
</script>

<template>
  <div class="space-y-6">
    <!-- Global Filter Bar -->
    <FilterBar :loading="loading" @refresh="refreshDashboard" />

    <!-- Error / Feedback Alerts -->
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
        @click="loadAll()"
      >
        <RefreshCw class="h-3 w-3" />
        Coba Lagi
      </button>
    </div>

    <div
      v-if="feedbackMessage"
      class="no-print flex items-center justify-between gap-3 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-xs text-emerald-800"
    >
      <div class="flex items-center gap-2">
        <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-600" />
        <span>{{ feedbackMessage }}</span>
      </div>
      <button type="button" class="text-emerald-700 hover:text-emerald-900" @click="feedbackMessage = null">
        <X class="h-3.5 w-3.5" />
      </button>
    </div>

    <!-- Jawaban Singkat -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Klaim Pending, Dispute & Umur Berkas (D03–D04)"
      subtitle="Penyebab pending, kepatuhan tenggat internal, dan umur SEP dengan tanggal kirim kosong"
      :loading="loading"
    />

    <!-- D03 & D04 KPI Cards -->
    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
      <KpiCard
        code="D03"
        label="Total Klaim Pending"
        :value="d03?.total_pending_count ?? null"
        format="integer"
        target-label="Total kasus tercatat"
        :delta-text="d03 ? formatRupiah(d03.total_pending_nominal) : null"
        :loading="loading"
      />
      <KpiCard
        code="D03"
        label="Pending Lewat Tenggat"
        :value="d03?.overdue_pending_count ?? null"
        format="integer"
        target-label="Target 0 kasus overdue"
        :status="(d03?.overdue_pending_count ?? 0) === 0 ? 'ON_TARGET' : 'BELOW_TARGET'"
        :delta-text="d03 ? `${formatInteger(d03.open_pending_count)} pending terbuka` : null"
        :delta-tone="(d03?.overdue_pending_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
      <KpiCard
        code="D03"
        label="Dispute > 60 Hari"
        :value="d03?.open_dispute_over_60d_count ?? null"
        format="integer"
        target-label="Proses TKMKB / Kemenkes"
        :status="(d03?.open_dispute_over_60d_count ?? 0) === 0 ? 'ON_TARGET' : 'BELOW_TARGET'"
        :delta-text="d03 ? `${formatInteger(d03.total_dispute_count)} total dispute` : null"
        :delta-tone="(d03?.open_dispute_over_60d_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
      <KpiCard
        code="D04"
        label="Tanggal Kirim Kosong > 60 Hari"
        :value="d04?.over_60d_count ?? null"
        format="integer"
        target-label="Oranye + Merah + Kedaluwarsa"
        :status="(d04?.over_60d_count ?? 0) === 0 ? 'ON_TARGET' : 'BELOW_TARGET'"
        :delta-text="d04 ? formatRupiah(d04.over_60d_nominal) : null"
        :delta-tone="(d04?.over_60d_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
    </section>

    <!-- D03 Charts: Kategori & Top Penyebab -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-3 flex items-center justify-between gap-2">
          <div>
            <h2 class="text-sm font-bold text-slate-900">D03 — Pending per Kategori &amp; Overdue</h2>
            <p class="text-xs text-slate-500">
              Tenggat internal: 3 hari kerja (Administrasi/Koding) · 5 hari kerja (Medis + 2 HK telaah DPJP).
            </p>
          </div>
        </div>
        <BaseChart
          :option="d03CategoryChartOption"
          :loading="loading"
          height="260px"
          empty-text="Belum ada data pending per kategori untuk filter yang dipilih."
          aria-label="Grafik D03 Pending per Kategori"
        />
      </div>

      <div class="card-surface print-avoid-break p-5">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D03 — Top Penyebab Pending (Nominal Rupiah)</h2>
          <p class="text-xs text-slate-500">
            Urutan penyebab pending dengan dampak finansial terbesar untuk prioritas perbaikan hulu.
          </p>
        </div>
        <BaseChart
          :option="d03TopCausesChartOption"
          :loading="loading"
          height="260px"
          empty-text="Belum ada data penyebab pending untuk filter yang dipilih."
          aria-label="Grafik D03 Top Penyebab Pending"
        />
      </div>
    </section>

    <!-- D04 Aging Buckets & SMF Breakdown -->
    <section class="card-surface print-avoid-break p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-bold text-slate-900">
            D04 — Umur Klaim dengan Tanggal Kirim Kosong
          </h2>
          <p v-if="d04" class="text-xs text-slate-500">
            <strong>{{ formatInteger(d04.total_unsent_count) }} SEP</strong>
            dengan tanggal kirim kosong · {{ formatRupiah(d04.total_unsent_nominal) }} tarif INA-CBG.
            D04 memakai periode tanggal pulang dan dapat mencakup SEP yang sudah tercatat di BPJS.
          </p>
        </div>
      </div>

      <!-- 5 Color Bucket Summary Cards -->
      <div class="mt-4 grid grid-cols-2 gap-3 sm:grid-cols-5">
        <div
          v-for="item in normalizedBuckets"
          :key="item.bucket"
          class="rounded-lg border border-slate-200 bg-slate-50/70 p-3"
        >
          <div class="flex items-center justify-between gap-1">
            <span class="badge-pill text-[10px] font-bold" :class="BUCKET_STYLES[item.bucket].badgeClass">
              {{ item.bucket }}
            </span>
            <span class="text-[11px] text-slate-500">{{ item.label }}</span>
          </div>
          <p class="mt-2 text-xl font-bold tabular-nums text-slate-900">
            {{ formatInteger(item.count) }}
          </p>
          <p class="text-[11px] font-medium tabular-nums text-slate-600">
            {{ formatRupiahCompact(item.nominal) }}
          </p>
        </div>
      </div>

      <div class="mt-5 grid grid-cols-1 gap-6 lg:grid-cols-5 lg:items-start">
        <div class="lg:col-span-3">
          <BaseChart
            :option="d04BucketsChartOption"
            :loading="loading"
            height="280px"
            empty-text="Tidak ada SEP dengan tanggal kirim kosong pada filter ini."
            aria-label="Grafik D04 umur klaim dengan tanggal kirim kosong"
          />
        </div>

        <div class="lg:col-span-2">
          <div class="overflow-hidden rounded-lg border border-slate-200 bg-white">
            <div class="max-h-[260px] overflow-x-auto overflow-y-auto print:max-h-none print:overflow-visible">
              <table class="min-w-full divide-y divide-slate-200 text-xs">
                <thead class="sticky top-0 z-10 bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500 shadow-[inset_0_-1px_0_#e2e8f0]">
                  <tr>
                    <th class="px-3 py-2">SMF / Poli</th>
                    <th class="px-3 py-2 text-right">Tanggal Kirim Kosong</th>
                    <th class="px-3 py-2 text-right">&gt; 60 Hari</th>
                    <th class="px-3 py-2 text-right">Nominal</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
                  <tr v-if="(!d04 || d04.by_smf.length === 0) && !loading">
                    <td colspan="4" class="px-3 py-6 text-center text-slate-500">
                      Tidak ada SEP dengan tanggal kirim kosong per SMF.
                    </td>
                  </tr>
                  <tr v-for="row in d04?.by_smf ?? []" :key="row.smf_code" class="hover:bg-slate-50/70">
                    <td class="px-3 py-1.5 font-semibold text-slate-900" :title="row.smf_code">
                      {{ formatSmfLabel(row.smf_code) }}
                    </td>
                    <td class="px-3 py-1.5 text-right tabular-nums">{{ formatInteger(row.count) }}</td>
                    <td
                      class="px-3 py-1.5 text-right font-semibold tabular-nums"
                      :class="row.over_60d_count > 0 ? 'text-rose-700' : 'text-slate-500'"
                    >
                      {{ formatInteger(row.over_60d_count) }}
                    </td>
                    <td class="px-3 py-1.5 text-right tabular-nums">{{ formatRupiahCompact(row.nominal) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div
              v-if="d04 && d04.by_smf.length > 6"
              class="no-print border-t border-slate-100 bg-slate-50/70 px-3 py-1.5 text-right text-[11px] text-slate-500"
            >
              Menampilkan {{ formatInteger(d04.by_smf.length) }} SMF · gulir untuk melihat semua
            </div>
          </div>
        </div>
      </div>
      <D04ClaimDetails
        v-if="authStore.user?.permissions?.includes('dashboard:claim_audit')"
        :filters="appStore.filters"
        :refresh-version="detailRefreshVersion"
      />
    </section>

    <!-- Operational Register: Pending & Dispute (Zero PII) -->
    <section class="card-surface overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5">
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="
              activeRegisterTab === 'pending'
                ? 'bg-clinical-600 text-white'
                : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
            "
            @click="activeRegisterTab = 'pending'"
          >
            Register Pending ({{ formatInteger(pendings.length) }})
          </button>
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="
              activeRegisterTab === 'dispute'
                ? 'bg-clinical-600 text-white'
                : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
            "
            @click="activeRegisterTab = 'dispute'"
          >
            Register Dispute ({{ formatInteger(disputes.length) }})
          </button>
        </div>

        <div v-if="canMutate" class="no-print flex items-center gap-2">
          <button
            v-if="activeRegisterTab === 'pending'"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
            @click="openCreatePending()"
          >
            <Plus class="h-3.5 w-3.5" />
            Catat Pending
          </button>
          <button
            v-else
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
            @click="openCreateDispute()"
          >
            <Plus class="h-3.5 w-3.5" />
            Ajukan Dispute
          </button>
        </div>
      </div>

      <!-- Pending Table -->
      <div v-if="activeRegisterTab === 'pending'" class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">No. SEP</th>
              <th class="px-4 py-3">Kategori</th>
              <th class="px-4 py-3">Penyebab &amp; Unit Asal</th>
              <th class="px-4 py-3 text-right">Nilai Klaim</th>
              <th class="px-4 py-3">Tenggat Internal</th>
              <th class="px-4 py-3">PIC</th>
              <th class="px-4 py-3 text-center">Hasil</th>
              <th v-if="canMutate" class="no-print px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="crudLoading && pendings.length === 0">
              <td :colspan="canMutate ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                Memuat register klaim pending...
              </td>
            </tr>
            <tr v-else-if="pendings.length === 0">
              <td :colspan="canMutate ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan pending pada periode ini.
              </td>
            </tr>
            <tr v-for="row in pendings" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5 font-mono text-[11px] font-semibold text-slate-900">
                {{ row.no_sep }}
              </td>
              <td class="px-4 py-2.5">
                <span class="badge-pill bg-slate-100 text-[10px] font-semibold text-slate-700">
                  {{ row.kategori }}
                </span>
              </td>
              <td class="px-4 py-2.5">
                <div class="font-medium text-slate-900">{{ row.penyebab }}</div>
                <div class="text-[11px] text-slate-500">Unit: {{ row.unit_asal }}</div>
              </td>
              <td class="px-4 py-2.5 text-right font-semibold tabular-nums">
                {{ formatRupiah(row.nilai_klaim) }}
              </td>
              <td class="px-4 py-2.5 tabular-nums">
                <div>{{ row.tenggat_internal }}</div>
                <div v-if="row.tenggat_telaah_dpjp" class="text-[10px] text-slate-500">
                  DPJP: {{ row.tenggat_telaah_dpjp }}
                </div>
              </td>
              <td class="px-4 py-2.5">{{ row.pic_name }}</td>
              <td class="px-4 py-2.5 text-center">
                <span class="badge-pill text-[10px] font-semibold" :class="pendingHasilBadge(row.hasil)">
                  {{ row.hasil }}
                </span>
              </td>
              <td v-if="canMutate" class="no-print px-4 py-2.5 text-right">
                <button
                  type="button"
                  class="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                  @click="openUpdatePending(row)"
                >
                  Update
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- Dispute Table -->
      <div v-else class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">Tgl Ajukan</th>
              <th class="px-4 py-3">No. SEP / SMF</th>
              <th class="px-4 py-3">Pokok Perbedaan</th>
              <th class="px-4 py-3">Tingkat</th>
              <th class="px-4 py-3 text-right">Diajukan</th>
              <th class="px-4 py-3 text-right">Disetujui</th>
              <th class="px-4 py-3 text-center">Status</th>
              <th v-if="canMutate" class="no-print px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="crudLoading && disputes.length === 0">
              <td :colspan="canMutate ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                Memuat register klaim dispute...
              </td>
            </tr>
            <tr v-else-if="disputes.length === 0">
              <td :colspan="canMutate ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan dispute pada periode ini.
              </td>
            </tr>
            <tr v-for="row in disputes" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5 tabular-nums">{{ row.tgl_ajukan }}</td>
              <td class="px-4 py-2.5">
                <div class="font-mono text-[11px] font-semibold text-slate-900">
                  {{ row.no_sep || 'Kolektif' }}
                </div>
                <div class="text-[11px] text-slate-500">
                  {{ formatSmfLabel(row.smf_code) }} · {{ formatInteger(row.jumlah_kasus) }} kasus
                </div>
              </td>
              <td class="px-4 py-2.5 font-medium text-slate-900">{{ row.pokok_perbedaan }}</td>
              <td class="px-4 py-2.5">
                <span class="badge-pill bg-slate-100 text-[10px] font-semibold text-slate-700">
                  {{ row.tingkat }}
                </span>
              </td>
              <td class="px-4 py-2.5 text-right tabular-nums">{{ formatRupiah(row.nilai_diajukan) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums text-emerald-700">
                {{ formatRupiah(row.nilai_disetujui) }}
              </td>
              <td class="px-4 py-2.5 text-center">
                <span class="badge-pill text-[10px] font-semibold" :class="disputeStatusBadge(row.status)">
                  {{ row.status }}
                </span>
              </td>
              <td v-if="canMutate" class="no-print px-4 py-2.5 text-right">
                <button
                  type="button"
                  class="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                  @click="openUpdateDispute(row)"
                >
                  Keputusan
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- Modal: Create Pending -->
    <div
      v-if="showPendingModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">Catat Klaim Pending (Zero PII)</h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="showPendingModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreatePending">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="block font-semibold text-slate-700">No. SEP *</label>
              <input
                v-model="pendingForm.no_sep"
                type="text"
                required
                placeholder="1801R001..."
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Tgl Umpan Balik *</label>
              <input
                v-model="pendingForm.tgl_umpan_balik"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Kategori *</label>
              <select
                v-model="pendingForm.kategori"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option value="ADMINISTRASI">ADMINISTRASI (3 HK)</option>
                <option value="KODING">KODING (3 HK)</option>
                <option value="MEDIS">MEDIS (5 HK / 2 HK DPJP)</option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Nilai Klaim (Rp) *</label>
              <input
                v-model.number="pendingForm.nilai_klaim"
                type="number"
                min="0"
                step="1"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Penyebab Pending *</label>
            <input
              v-model="pendingForm.penyebab"
              type="text"
              required
              placeholder="Contoh: Resume medis belum lengkap / Konfirmasi diagnosis sekunder"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="block font-semibold text-slate-700">Unit Asal *</label>
              <input
                v-model="pendingForm.unit_asal"
                type="text"
                required
                placeholder="IGD / Rawat Inap / Poli"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">PIC Tindak Lanjut *</label>
              <input
                v-model="pendingForm.pic_name"
                type="text"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Catatan (Tanpa Data Identitas Pasien)</label>
            <textarea
              v-model="pendingForm.catatan"
              rows="2"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showPendingModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Pending' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Modal: Update Pending -->
    <div
      v-if="editingPending"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">
            Update Pending · <span class="font-mono">{{ editingPending.no_sep }}</span>
          </h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="editingPending = null">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitUpdatePending">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Hasil Tindak Lanjut *</label>
            <select
              v-model="pendingUpdateForm.hasil"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            >
              <option value="TERBUKA">TERBUKA</option>
              <option value="LAYAK_PENUH">LAYAK_PENUH</option>
              <option value="LAYAK_SEBAGIAN">LAYAK_SEBAGIAN</option>
              <option value="DISPUTE">DISPUTE</option>
              <option value="TIDAK_LAYAK">TIDAK_LAYAK</option>
            </select>
          </div>
          <div v-if="pendingUpdateForm.hasil !== 'TERBUKA'">
            <label class="block font-semibold text-slate-700">Tanggal Selesai</label>
            <input
              v-model="pendingUpdateForm.tgl_selesai"
              type="date"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Catatan</label>
            <textarea
              v-model="pendingUpdateForm.catatan"
              rows="2"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="editingPending = null"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Perubahan' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Modal: Create Dispute -->
    <div
      v-if="showDisputeModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">Ajukan Klaim Dispute (REG-013 · Zero PII)</h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="showDisputeModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreateDispute">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="block font-semibold text-slate-700">No. SEP (opsional untuk kolektif)</label>
              <input
                v-model="disputeForm.no_sep"
                type="text"
                placeholder="1801R001..."
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Tgl Pengajuan *</label>
              <input
                v-model="disputeForm.tgl_ajukan"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">SMF *</label>
              <select
                v-model="disputeForm.smf_code"
                required
                :disabled="authStore.isSmfLocked"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                  {{ smf.label }}
                </option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Tingkat Dispute *</label>
              <select
                v-model="disputeForm.tingkat"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option value="TKMKB_CABANG">TKMKB Cabang</option>
                <option value="TKMKB_PROVINSI">TKMKB Provinsi</option>
                <option value="TKMKB_PUSAT">TKMKB Pusat</option>
                <option value="KEMENKES">Kemenkes</option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Jumlah Kasus *</label>
              <input
                v-model.number="disputeForm.jumlah_kasus"
                type="number"
                min="1"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Nilai Diajukan (Rp) *</label>
              <input
                v-model.number="disputeForm.nilai_diajukan"
                type="number"
                min="0"
                step="1"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Pokok Perbedaan *</label>
            <textarea
              v-model="disputeForm.pokok_perbedaan"
              rows="2"
              required
              placeholder="Ringkasan perbedaan penafsiran klinis/koding tanpa identitas pasien"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showDisputeModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Dispute' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Modal: Update Dispute -->
    <div
      v-if="editingDispute"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-md rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">Catat Keputusan Dispute</h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="editingDispute = null">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitUpdateDispute">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Status Keputusan *</label>
            <select
              v-model="disputeUpdateForm.status"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            >
              <option value="PROSES">PROSES</option>
              <option value="DISETUJUI_PENUH">DISETUJUI_PENUH</option>
              <option value="DISETUJUI_SEBAGIAN">DISETUJUI_SEBAGIAN</option>
              <option value="DITOLAK">DITOLAK</option>
              <option value="DICABUT">DICABUT</option>
            </select>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Nilai Disetujui (Rp)</label>
            <input
              v-model.number="disputeUpdateForm.nilai_disetujui"
              type="number"
              min="0"
              step="1"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div v-if="disputeUpdateForm.status !== 'PROSES'">
            <label class="block font-semibold text-slate-700">Tanggal Keputusan</label>
            <input
              v-model="disputeUpdateForm.tgl_keputusan"
              type="date"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="editingDispute = null"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Keputusan' }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>
