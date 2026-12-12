<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import {
  AlertCircle,
  CheckCircle2,
  Clock,
  Download,
  FileSpreadsheet,
  Plus,
  RefreshCw,
  ShieldCheck,
  Upload,
  X,
} from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import D04ClaimDetails from '@/components/D04ClaimDetails.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import XlsxImportModal from '@/components/XlsxImportModal.vue'
import {
  ApiError,
  createDispute,
  createPending,
  downloadPendingsTemplateXlsx,
  exportPendingsXlsx,
  fetchMasterLists,
  fetchPendingAging,
  fetchD04Snapshot,
  importPendingsXlsx,
  saveD04Snapshot,
  savePublicHoliday,
  listDisputes,
  listPendings,
  searchPendingClaims,
  updateDispute,
  updatePending,
} from '@/lib/api'
import {
  formatInteger,
  formatWitaDateTime,
  SHORT_MONTH_LABELS,
  witaInputDateTime,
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
  D03RegistrationCoverage,
  D03Result,
  D04BucketMetric,
  D04Result,
  D04Snapshot,
  PendingCalendar,
  DisputeStatus,
  DisputeTingkat,
  NarrativePayload,
  MasterListItem,
  PendingClaimOption,
  PendingHasil,
  PendingJenis,
  PendingKategori,
  PendingSumberPenyebab,
  PendingTitikPencegahan,
  RoleCode,
  XlsxImportResult,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const MUTATE_ROLES: ReadonlySet<RoleCode> = new Set([
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])

const EXPORT_XLSX_ROLES: ReadonlySet<RoleCode> = new Set([
  'DIREKSI',
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])

const canMutate = computed<boolean>(() =>
  authStore.role ? MUTATE_ROLES.has(authStore.role) : false,
)

const canExportXlsx = computed<boolean>(() =>
  authStore.role ? EXPORT_XLSX_ROLES.has(authStore.role) : false,
)

const DEFAULT_JENIS_PENDING_OPTIONS: MasterListItem[] = [
  { code: 'KEKURANGAN_DOKUMEN', label: 'Kekurangan Dokumen / Berkas' },
  { code: 'DIAGNOSIS', label: 'Ketidaksesuaian Diagnosis (DU/DS)' },
  { code: 'PROSEDUR', label: 'Ketidaksesuaian Prosedur / Tindakan' },
  { code: 'ADMINISTRASI', label: 'Administrasi / SEP / Eligibilitas' },
  { code: 'BEDA_TAFSIR', label: 'Beda Tafsir Klinis / Aturan Koding' },
]

const DEFAULT_SUMBER_PENYEBAB_OPTIONS: MasterListItem[] = [
  { code: 'INTERNAL', label: 'Internal Rumah Sakit' },
  { code: 'EKSTERNAL', label: 'Eksternal (BPJS / Regulasi / Pasien)' },
]

const DEFAULT_TITIK_PENCEGAHAN_OPTIONS: MasterListItem[] = [
  { code: 'CEK_KELENGKAPAN_BERKAS', label: 'Cek Kelengkapan Berkas Pre-Koding' },
  { code: 'PEMILIHAN_DIAGNOSIS', label: 'Pemilihan Diagnosis Utama & Sekunder' },
  { code: 'QUERY_DPJP', label: 'Klarifikasi / Query DPJP Netral' },
  { code: 'KESEPAKATAN_TIM', label: 'Kesepakatan Tim Casemix & Komite Medik' },
  { code: 'INPUT_SISTEM', label: 'Ketelitian Input Sistem / E-Klaim' },
  { code: 'LAINNYA', label: 'Titik Pencegahan Lainnya' },
]

const jenisPendingOptions = ref<MasterListItem[]>([...DEFAULT_JENIS_PENDING_OPTIONS])
const sumberPenyebabOptions = ref<MasterListItem[]>([...DEFAULT_SUMBER_PENYEBAB_OPTIONS])
const titikPencegahanOptions = ref<MasterListItem[]>([...DEFAULT_TITIK_PENCEGAHAN_OPTIONS])

// Excel Import/Export state
const showImportModal = ref(false)
const downloadingTemplate = ref(false)
const exportingXlsx = ref(false)

const loading = ref(false)
const crudLoading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)
const d03 = ref<D03Result | null>(null)
const registrationCoverage = ref<D03RegistrationCoverage | null>(null)
const liveD04 = ref<D04Result | null>(null)
const d04Snapshot = ref<D04Snapshot | null>(null)
const showSnapshot = ref(false)
const snapshotError = ref<string | null>(null)
const savingSnapshot = ref(false)
const pendingCalendar = ref<PendingCalendar | null>(null)
const holidayForm = reactive({ date: '', description: '' })
const savingHoliday = ref(false)
const holidayFeedback = ref<{ text: string; error: boolean } | null>(null)
const d04 = computed(() => showSnapshot.value ? d04Snapshot.value?.d04 ?? null : liveD04.value)
const d04RiskDays = computed(() => d04.value?.risk_after_days ?? 60)
const filterPeriod = computed(() => {
  const { tahun, bulan } = appStore.filters
  return `${bulan ? SHORT_MONTH_LABELS[bulan - 1] : 'Jan–Des'} ${tahun}`
})
const snapshotScope = computed(() => {
  const { tahun, bulan, jenis_rawat, smf_code } = appStore.filters
  return JSON.stringify([tahun, bulan, jenis_rawat, smf_code])
})
const periodClosed = computed(() => {
  const selected = appStore.filters.bulan
  if (!selected) return false
  const today = todayIso()
  return `${appStore.filters.tahun}-${String(selected).padStart(2, '0')}` < today.slice(0, 7)
})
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
  return witaInputDateTime().slice(0, 10)
}

const pendingForm = reactive({
  tgl_umpan_balik: '',
  kategori: '' as PendingKategori | '',
  jenis_pending: '' as PendingJenis | '',
  sumber_penyebab: '' as PendingSumberPenyebab | '',
  titik_pencegahan: '' as PendingTitikPencegahan | '',
  penyebab: '',
  unit_asal: '',
  nilai_klaim: '' as number | '',
  pic_name: '',
  pelajaran_untuk_tim: '',
  catatan: '',
})

const sepQuery = ref('')
const sepSearchInput = ref<HTMLInputElement | null>(null)
const feedbackDateInput = ref<HTMLInputElement | null>(null)
const pendingClaims = ref<PendingClaimOption[]>([])
const selectedClaim = ref<PendingClaimOption | null>(null)
const searchingClaims = ref(false)
const claimSearchError = ref('')
const unitOptions = ref<MasterListItem[]>([])
const unitOptionsError = ref('')
let claimSearchRequest: AbortController | undefined

const suggestedUnit = computed(() => {
  const claim = selectedClaim.value
  if (!claim) return undefined
  return unitOptions.value.find((unit) => unit.code === claim.smf_code) ??
    unitOptions.value.find((unit) => unit.code === (claim.jenis_rawat === 'RI' ? 'RAWAT_INAP' : 'RAWAT_JALAN'))
})

const pendingNominalSummary = computed(() => {
  const summary = d03.value
  if (!summary?.total_pending_count) return null
  const missing = summary.pending_without_nominal_count ?? 0
  if (!missing) return formatRupiah(summary.total_pending_nominal)
  if (missing === summary.total_pending_count) return 'Nominal belum tersedia'
  return `${formatRupiah(summary.total_pending_nominal)} · ${formatInteger(missing)} tanpa nominal`
})

const pendingUpdateForm = reactive({
  hasil: 'LAYAK_PENUH' as PendingHasil,
  tgl_selesai: todayIso(),
  jenis_pending: '' as PendingJenis | '',
  sumber_penyebab: '' as PendingSumberPenyebab | '',
  titik_pencegahan: '' as PendingTitikPencegahan | '',
  pelajaran_untuk_tim: '',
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
  liveD04.value = null
  d03.value = null
  registrationCoverage.value = null
  apiNarrative.value = null
  pendingCalendar.value = null
  showSnapshot.value = false
  d04Snapshot.value = null
  snapshotError.value = null
  errorMessage.value = null
  try {
    const filters = { ...appStore.filters }
    const [result, archive] = await Promise.allSettled([
      fetchPendingAging(filters, request.signal),
      filters.bulan ? fetchD04Snapshot(filters, request.signal) : Promise.resolve(null),
    ])
    if (request.signal.aborted) return
    if (archive.status === 'fulfilled') {
      d04Snapshot.value = archive.value
    } else {
      snapshotError.value = 'Snapshot D04 tidak dapat dimuat.'
    }
    if (result.status === 'rejected') throw result.reason
    d03.value = result.value.d03
    registrationCoverage.value = result.value.d03_registration_coverage
    liveD04.value = result.value.d04
    pendingCalendar.value = result.value.pending_calendar
    apiNarrative.value = result.value.narrative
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

async function captureSnapshot(): Promise<void> {
  const scope = snapshotScope.value
  savingSnapshot.value = true
  snapshotError.value = null
  try {
    const snapshot = await saveD04Snapshot({ ...appStore.filters })
    if (scope !== snapshotScope.value) return
    d04Snapshot.value = snapshot
    showSnapshot.value = true
  } catch (err) {
    if (scope !== snapshotScope.value) return
    snapshotError.value = err instanceof ApiError ? err.message : 'Gagal menyimpan snapshot D04.'
  } finally {
    savingSnapshot.value = false
  }
}

async function submitHoliday(): Promise<void> {
  savingHoliday.value = true
  holidayFeedback.value = null
  try {
    await savePublicHoliday(holidayForm.date, holidayForm.description.trim())
    holidayFeedback.value = { text: `Hari libur ${holidayForm.date} tersimpan.`, error: false }
    holidayForm.date = ''
    holidayForm.description = ''
    await loadAnalytics()
  } catch (err) {
    holidayFeedback.value = {
      text: err instanceof ApiError ? err.message : 'Gagal menyimpan hari libur.',
      error: true,
    }
  } finally {
    savingHoliday.value = false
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
  void loadToolkitMasterLists()
})
onUnmounted(() => {
  analyticsRequest?.abort()
  claimSearchRequest?.abort()
})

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
  if (apiNarrative.value && !showSnapshot.value) return apiNarrative.value
  if (!d03.value && !d04.value) return null
  const overdue = d03.value?.overdue_pending_count ?? 0
  const over60 = d04.value?.over_60d_count ?? 0
  const topCause = d03.value?.top_causes?.[0]
  const severity = overdue > 0 || over60 > 0 ? 'CRITICAL' : (d03.value?.open_pending_count ?? 0) > 0 ? 'WARNING' : 'OK'
  const bullets: string[] = [
    `Pending terbuka: ${formatInteger(d03.value?.open_pending_count ?? 0)} kasus, dengan ${formatInteger(overdue)} kasus melewati tenggat internal.`,
    `SEP dengan tanggal kirim kosong dan umur > ${d04RiskDays.value} hari: ${formatInteger(over60)} berkas (${formatRupiah(d04.value?.over_60d_nominal ?? 0)}).`,
  ]
  if (topCause) {
    bullets.push(
      `Penyebab pending tertinggi (rupiah): "${topCause.penyebab}" sebanyak ${formatInteger(topCause.count)} kasus (${formatRupiah(topCause.nominal)}).`,
    )
  }
  return {
    severity,
    headline: `Tercatat ${formatInteger(d03.value?.total_pending_count ?? 0)} klaim pending${pendingNominalSummary.value ? ` (${pendingNominalSummary.value})` : ''} dan ${formatInteger(d04.value?.total_unsent_count ?? 0)} SEP dengan tanggal kirim kosong.`,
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

/** D03 Chart 3: Distribusi Titik Pencegahan Hulu & Rasio Internal vs Eksternal */
async function loadToolkitMasterLists(): Promise<void> {
  const [jenisRes, sumberRes, titikRes] = await Promise.allSettled([
    fetchMasterLists('JENIS_PENDING'),
    fetchMasterLists('SUMBER_PENYEBAB'),
    fetchMasterLists('TITIK_PENCEGAHAN'),
  ])
  if (jenisRes.status === 'fulfilled' && jenisRes.value.length > 0) {
    jenisPendingOptions.value = jenisRes.value
  }
  if (sumberRes.status === 'fulfilled' && sumberRes.value.length > 0) {
    sumberPenyebabOptions.value = sumberRes.value
  }
  if (titikRes.status === 'fulfilled' && titikRes.value.length > 0) {
    titikPencegahanOptions.value = titikRes.value
  }
}

function formatJenisPendingLabel(code: string | null | undefined): string {
  if (!code) return '—'
  const match = jenisPendingOptions.value.find((item) => item.code === code)
  return match ? match.label : code.replace(/_/g, ' ')
}

function formatSumberPenyebabLabel(code: string | null | undefined): string {
  if (!code) return '—'
  if (code === 'INTERNAL') return 'Internal'
  if (code === 'EKSTERNAL') return 'Eksternal'
  const match = sumberPenyebabOptions.value.find((item) => item.code === code)
  return match ? match.label : code
}

function formatTitikPencegahanLabel(code: string | null | undefined): string {
  if (!code) return '—'
  const match = titikPencegahanOptions.value.find((item) => item.code === code)
  return match ? match.label : code.replace(/_/g, ' ')
}

function sumberPenyebabBadge(code: string | null | undefined): string {
  if (code === 'INTERNAL') return 'bg-sky-50 text-sky-700 ring-1 ring-sky-200'
  if (code === 'EKSTERNAL') return 'bg-amber-50 text-amber-800 ring-1 ring-amber-200'
  return 'bg-slate-100 text-slate-600'
}

function computePendingResolutionDays(row: ClaimPending): number | null {
  if (typeof row.lama_penyelesaian_hari === 'number' && Number.isFinite(row.lama_penyelesaian_hari)) {
    return row.lama_penyelesaian_hari
  }
  if (!row.tgl_selesai || !row.tgl_umpan_balik) return null
  const start = Date.parse(`${row.tgl_umpan_balik}T00:00:00Z`)
  const end = Date.parse(`${row.tgl_selesai}T00:00:00Z`)
  if (Number.isNaN(start) || Number.isNaN(end)) return null
  return Math.max(0, Math.round((end - start) / 86400000))
}

const preventionBreakdown = computed(() => {
  const fromApi = d03.value?.by_titik_pencegahan ?? []
  if (fromApi.length > 0) {
    return [...fromApi].sort((a, b) => b.count - a.count || b.nominal - a.nominal)
  }
  const map = new Map<string, { titik_pencegahan: string; count: number; nominal: number }>()
  for (const row of pendings.value) {
    if (!row.titik_pencegahan) continue
    const existing = map.get(row.titik_pencegahan) ?? {
      titik_pencegahan: row.titik_pencegahan,
      count: 0,
      nominal: 0,
    }
    existing.count += 1
    existing.nominal += row.nilai_klaim ?? 0
    map.set(row.titik_pencegahan, existing)
  }
  return Array.from(map.values()).sort((a, b) => b.count - a.count || b.nominal - a.nominal)
})

const sumberBreakdown = computed(() => {
  const fromApi = d03.value?.by_sumber_penyebab ?? []
  let internalCount = 0
  let internalNominal = 0
  let eksternalCount = 0
  let eksternalNominal = 0

  if (fromApi.length > 0) {
    for (const item of fromApi) {
      if (item.sumber_penyebab === 'INTERNAL') {
        internalCount += item.count
        internalNominal += item.nominal
      } else if (item.sumber_penyebab === 'EKSTERNAL') {
        eksternalCount += item.count
        eksternalNominal += item.nominal
      }
    }
  } else {
    for (const row of pendings.value) {
      if (row.sumber_penyebab === 'INTERNAL') {
        internalCount += 1
        internalNominal += row.nilai_klaim ?? 0
      } else if (row.sumber_penyebab === 'EKSTERNAL') {
        eksternalCount += 1
        eksternalNominal += row.nilai_klaim ?? 0
      }
    }
  }

  const taggedTotal = internalCount + eksternalCount
  const internalPct = taggedTotal > 0 ? Math.round((internalCount / taggedTotal) * 100) : 0
  const eksternalPct = taggedTotal > 0 ? 100 - internalPct : 0

  return {
    internalCount,
    internalNominal,
    eksternalCount,
    eksternalNominal,
    taggedTotal,
    internalPct,
    eksternalPct,
  }
})

const avgResolutionDays = computed<number | null>(() => {
  const apiVal = d03.value?.avg_lama_penyelesaian_hari
  if (typeof apiVal === 'number' && Number.isFinite(apiVal)) {
    return apiVal
  }
  const days = pendings.value
    .map((row) => computePendingResolutionDays(row))
    .filter((v): v is number => v !== null)
  if (days.length === 0) return null
  return days.reduce((acc, v) => acc + v, 0) / days.length
})

const resolvedPendingCount = computed<number>(() =>
  pendings.value.filter((row) => Boolean(row.tgl_selesai)).length,
)

const d03PreventionChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = [...preventionBreakdown.value].reverse()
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
          `<div style="font-weight:700;margin-bottom:4px">${formatTitikPencegahanLabel(row.titik_pencegahan)}</div>`,
          `<div>Jumlah Kasus: <strong>${formatInteger(row.count)}</strong></div>`,
          `<div>Total Nominal: <strong>${formatRupiah(row.nominal)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 10, left: 176, right: 28, bottom: 24 },
    xAxis: {
      type: 'value',
      minInterval: 1,
      axisLabel: { color: '#64748b', fontSize: 10 },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: rows.map((r) => {
        const label = formatTitikPencegahanLabel(r.titik_pencegahan)
        return label.length > 28 ? `${label.slice(0, 28)}…` : label
      }),
      axisLabel: { color: '#334155', fontSize: 11 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    series: [
      {
        name: 'Jumlah Kasus',
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: { color: '#0d9488', borderRadius: [0, 4, 4, 0] },
        data: rows.map((r) => r.count),
      },
    ],
  }
})

async function handleDownloadTemplate(): Promise<void> {
  downloadingTemplate.value = true
  errorMessage.value = null
  try {
    await downloadPendingsTemplateXlsx()
    feedbackMessage.value = 'Template Tracker Pending (.xlsx) berhasil diunduh.'
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal mengunduh template Tracker Pending (.xlsx).'
  } finally {
    downloadingTemplate.value = false
  }
}

async function handleExportXlsx(): Promise<void> {
  exportingXlsx.value = true
  errorMessage.value = null
  try {
    await exportPendingsXlsx({ ...appStore.filters })
    feedbackMessage.value = 'Ekspor Tracker Pending (.xlsx) berhasil diunduh.'
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal mengekspor Tracker Pending (.xlsx).'
  } finally {
    exportingXlsx.value = false
  }
}

async function handlePendingsImported(result: XlsxImportResult): Promise<void> {
  if (result.imported > 0) {
    const piiNote =
      result.pii_columns_stripped.length > 0
        ? ` (${result.pii_columns_stripped.length} kolom PII otomatis diabaikan)`
        : ''
    feedbackMessage.value = `Impor selesai: ${formatInteger(result.imported)} catatan pending tersimpan${piiNote}.`
    await loadAll()
  }
}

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
  sepQuery.value = ''
  selectedClaim.value = null
  Object.assign(pendingForm, {
    tgl_umpan_balik: '',
    kategori: '',
    jenis_pending: '',
    sumber_penyebab: '',
    titik_pencegahan: '',
    penyebab: '',
    unit_asal: '',
    nilai_klaim: '',
    pic_name: '',
    pelajaran_untuk_tim: '',
    catatan: '',
  })
  showPendingModal.value = true
  void nextTick(() => sepSearchInput.value?.focus())
  void loadPendingClaimOptions()
  if (!unitOptions.value.length) void loadUnitOptions()
}

function closeCreatePending(): void {
  claimSearchRequest?.abort()
  showPendingModal.value = false
}

async function loadUnitOptions(): Promise<void> {
  unitOptionsError.value = ''
  try {
    unitOptions.value = await fetchMasterLists('UNIT_ASAL')
    if (!unitOptions.value.length) unitOptionsError.value = 'Daftar Unit Asal belum tersedia.'
  } catch {
    unitOptionsError.value = 'Gagal memuat daftar Unit Asal.'
  }
}

async function loadPendingClaimOptions(): Promise<void> {
  claimSearchRequest?.abort()
  const request = new AbortController()
  claimSearchRequest = request
  const query = sepQuery.value.trim()
  pendingClaims.value = []
  claimSearchError.value = ''
  searchingClaims.value = true
  try {
    const items = await searchPendingClaims(appStore.filters, query, request.signal)
    if (request.signal.aborted) return
    pendingClaims.value = items
    const exact = items.find((item) => item.no_sep === query)
    if (exact) selectPendingClaim(exact)
  } catch (err) {
    if (request.signal.aborted) return
    claimSearchError.value = err instanceof ApiError ? err.message : 'Gagal memuat daftar SEP.'
  } finally {
    if (!request.signal.aborted) searchingClaims.value = false
  }
}

function selectPendingClaim(claim: PendingClaimOption): void {
  selectedClaim.value = claim
  pendingForm.nilai_klaim = claim.nilai_diajukan ?? ''
  pendingForm.unit_asal = ''
  void nextTick(() => feedbackDateInput.value?.focus())
}

function clearPendingClaim(): void {
  selectedClaim.value = null
  pendingForm.nilai_klaim = ''
  pendingForm.unit_asal = ''
  Object.assign(pendingForm, {
    tgl_umpan_balik: '',
    kategori: '',
    jenis_pending: '',
    sumber_penyebab: '',
    titik_pencegahan: '',
    penyebab: '',
    pic_name: '',
    pelajaran_untuk_tim: '',
    catatan: '',
  })
  void nextTick(() => sepSearchInput.value?.focus())
}

async function submitCreatePending(): Promise<void> {
  formError.value = null
  const claim = selectedClaim.value
  if (!claim || !pendingForm.tgl_umpan_balik || !pendingForm.kategori || !pendingForm.penyebab.trim() ||
      !pendingForm.unit_asal || !pendingForm.pic_name.trim()) {
    formError.value = 'Pilih SEP dan lengkapi tanggal umpan balik, kategori, penyebab, unit asal, serta PIC.'
    return
  }
  const nominal = pendingForm.nilai_klaim
  if (nominal !== '' && (!Number.isSafeInteger(nominal) || nominal < 0)) {
    formError.value = 'Isi nominal dengan rupiah bulat atau kosongkan jika belum tersedia.'
    return
  }
  submitting.value = true
  try {
    await createPending({
      no_sep: claim.no_sep,
      tgl_umpan_balik: pendingForm.tgl_umpan_balik,
      kategori: pendingForm.kategori,
      penyebab: pendingForm.penyebab.trim(),
      unit_asal: pendingForm.unit_asal,
      nilai_klaim: claim.nilai_diajukan === null && nominal !== '' ? nominal : undefined,
      pic_name: pendingForm.pic_name.trim(),
      pic_user_id: pendingForm.pic_name.trim() === authStore.user?.display_name ? Number(authStore.user.id) || undefined : undefined,
      jenis_pending: pendingForm.jenis_pending || undefined,
      sumber_penyebab: pendingForm.sumber_penyebab || undefined,
      titik_pencegahan: pendingForm.titik_pencegahan || undefined,
      pelajaran_untuk_tim: pendingForm.pelajaran_untuk_tim.trim() || undefined,
      catatan: pendingForm.catatan.trim() || undefined,
    })
    closeCreatePending()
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
  pendingUpdateForm.jenis_pending = row.jenis_pending || ''
  pendingUpdateForm.sumber_penyebab = row.sumber_penyebab || ''
  pendingUpdateForm.titik_pencegahan = row.titik_pencegahan || ''
  pendingUpdateForm.pelajaran_untuk_tim = row.pelajaran_untuk_tim || ''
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
      jenis_pending: pendingUpdateForm.jenis_pending || null,
      sumber_penyebab: pendingUpdateForm.sumber_penyebab || null,
      titik_pencegahan: pendingUpdateForm.titik_pencegahan || null,
      pelajaran_untuk_tim: pendingUpdateForm.pelajaran_untuk_tim.trim() || null,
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
    <FilterBar :loading="loading" all-months-label="Semua Bulan" year-label="Tahun" @refresh="refreshDashboard" />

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
        label="Pending Tercatat di Register"
        :value="d03?.total_pending_count ?? null"
        format="integer"
        target-label="Total kasus tercatat"
        :delta-text="pendingNominalSummary"
        :loading="loading"
      />
      <KpiCard
        code="D03"
        label="Pending Lewat Tenggat"
        :value="d03?.total_pending_count ? d03.overdue_pending_count : null"
        format="integer"
        target-label="Target 0 kasus overdue"
        :status="!d03?.total_pending_count ? 'NEUTRAL' : d03.overdue_pending_count === 0 ? 'ON_TARGET' : 'BELOW_TARGET'"
        :delta-text="d03 ? `${formatInteger(d03.open_pending_count)} pending terbuka` : null"
        :delta-tone="(d03?.overdue_pending_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
      <KpiCard
        code="D03"
        label="Dispute > 60 Hari"
        :value="d03?.total_dispute_count ? d03.open_dispute_over_60d_count : null"
        format="integer"
        target-label="Hari kalender sejak pengajuan"
        :status="!d03?.total_dispute_count ? 'NEUTRAL' : d03.open_dispute_over_60d_count === 0 ? 'ON_TARGET' : 'BELOW_TARGET'"
        :delta-text="d03 ? `${formatInteger(d03.total_dispute_count)} total dispute` : null"
        :delta-tone="(d03?.open_dispute_over_60d_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
      <KpiCard
        code="D04"
        :label="`Belum Kirim > ${d04RiskDays} Hari`"
        :value="d04?.over_60d_count ?? null"
        format="integer"
        :target-label="d04?.as_of_date ? `Acuan ${d04.as_of_date} WITA` : undefined"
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
            <p v-if="d03?.as_of_date" class="text-xs text-slate-600">
              Periode tanggal umpan balik {{ filterPeriod }} · Acuan {{ d03.as_of_date }} WITA
            </p>
            <p v-if="pendingCalendar" class="mt-1 text-xs text-slate-600">
              Administrasi/Koding {{ pendingCalendar.administration_days }} hari kerja.
              Medis {{ pendingCalendar.medical_days }} hari kerja dengan telaah DPJP maksimal hari kerja ke-{{ pendingCalendar.review_days }}.
              Pending terbuka lewat tenggat mulai hari berikutnya pukul 00.00 WITA.
            </p>
            <p v-if="pendingCalendar?.holiday_count === 0" class="mt-1 text-xs text-amber-800">
              Kalender libur {{ appStore.filters.tahun }} belum terisi. Perhitungan melewati Sabtu dan Minggu.
            </p>
            <p v-else-if="pendingCalendar && pendingCalendar.holiday_count === null" class="mt-1 text-xs text-amber-800">
              Cakupan kalender libur tidak dapat dimuat.
            </p>
          </div>
        </div>
        <div v-if="!loading && d03 && (!d03.total_pending_count || registrationCoverage?.without_register_sep)"
          class="mb-3 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs leading-relaxed text-slate-700"
        >
          <p v-if="!d03.total_pending_count" class="font-semibold">
            Belum ada entri register untuk periode umpan balik {{ filterPeriod }}.
          </p>
          <p v-if="registrationCoverage?.pending_sep" class="mt-1">
            Pada periode pulang {{ filterPeriod }}, <strong>{{ formatInteger(registrationCoverage.pending_sep) }} SEP</strong>
            berstatus Pending di BPJS. <strong>{{ formatInteger(registrationCoverage.without_register_sep) }} SEP</strong>
            belum pernah dicatat di register.
          </p>
          <p v-if="!d03.total_pending_count" class="mt-1">
            Grafik kategori dan penyebab terisi setelah umpan balik dicatat di register.
          </p>
          <button v-if="canMutate && (!d03.total_pending_count || registrationCoverage?.without_register_sep)"
            type="button"
            class="no-print mt-2 rounded-md border border-slate-300 bg-white px-2.5 py-1.5 font-semibold text-clinical-700 hover:bg-clinical-50"
            @click="openCreatePending()"
          >
            Catat Pending
          </button>
        </div>
        <BaseChart v-if="loading || d03CategoryChartOption"
          :option="d03CategoryChartOption"
          :loading="loading"
          height="260px"
          aria-label="Grafik D03 Pending per Kategori"
        />
      </div>

      <div v-if="loading || d03TopCausesChartOption || d03?.pending_without_nominal_count" class="card-surface print-avoid-break p-5">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D03 — Top Penyebab Pending (Nominal Rupiah)</h2>
          <p class="text-xs text-slate-500">
            Urutan penyebab pending dengan dampak finansial terbesar untuk prioritas perbaikan hulu.
          </p>
          <p v-if="d03?.pending_without_nominal_count" class="mt-1 text-xs text-amber-800">
            {{ formatInteger(d03.pending_without_nominal_count) }} catatan belum memiliki nominal pengajuan.
          </p>
        </div>
        <BaseChart
          :option="d03TopCausesChartOption"
          :loading="loading"
          height="260px"
          empty-text="Nominal pengajuan belum tersedia untuk filter yang dipilih."
          aria-label="Grafik D03 Top Penyebab Pending"
        />
      </div>
    </section>

    <!-- D03 Toolkit iDRG: Analisis Titik Pencegahan, Sumber Penyebab & Lama Penyelesaian -->
    <section class="card-surface print-avoid-break p-5">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div class="flex items-center gap-2">
            <ShieldCheck class="h-4 w-4 text-teal-600" />
            <h2 class="text-sm font-bold text-slate-900">
              Analisis Titik Pencegahan &amp; Sumber Penyebab
            </h2>
          </div>
          <p class="mt-0.5 text-xs text-slate-500">
            Pemetaan hulu (Internal vs Eksternal &amp; 6 titik pencegahan) untuk mencegah pending berulang.
          </p>
        </div>

        <!-- Rata-rata Lama Penyelesaian Pill -->
        <div class="flex items-center gap-2.5 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs">
          <Clock class="h-4 w-4 shrink-0 text-clinical-600" />
          <div>
            <p class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">
              Rata-rata Lama Penyelesaian
            </p>
            <p class="font-bold tabular-nums text-slate-900">
              <template v-if="avgResolutionDays !== null">
                {{ avgResolutionDays.toFixed(1).replace('.', ',') }} hari
                <span class="font-normal text-slate-500">
                  ({{ formatInteger(resolvedPendingCount) }} selesai)
                </span>
              </template>
              <template v-else>Belum ada pending selesai</template>
            </p>
          </div>
        </div>
      </div>

      <div class="mt-4 grid grid-cols-1 gap-5 lg:grid-cols-5 lg:items-center">
        <!-- Internal vs Eksternal Summary -->
        <div class="space-y-3 lg:col-span-2">
          <div class="rounded-lg border border-slate-200 bg-slate-50/70 p-3.5 text-xs">
            <div class="flex items-center justify-between">
              <span class="font-semibold text-slate-800">Rasio Sumber Penyebab</span>
              <span class="text-[11px] tabular-nums text-slate-500">
                {{ formatInteger(sumberBreakdown.taggedTotal) }} terklasifikasi
              </span>
            </div>

            <div
              v-if="sumberBreakdown.taggedTotal > 0"
              class="mt-2.5 flex h-2.5 w-full overflow-hidden rounded-full bg-slate-200"
              role="img"
              :aria-label="`Internal ${sumberBreakdown.internalPct}%, Eksternal ${sumberBreakdown.eksternalPct}%`"
            >
              <div
                class="bg-sky-600 transition-all"
                :style="{ width: `${sumberBreakdown.internalPct}%` }"
              />
              <div
                class="bg-amber-500 transition-all"
                :style="{ width: `${sumberBreakdown.eksternalPct}%` }"
              />
            </div>
            <p v-else class="mt-2 text-[11px] text-slate-500">
              Belum ada catatan pending yang diklasifikasikan sumber penyebabnya.
            </p>

            <div class="mt-3 grid grid-cols-2 gap-2.5">
              <div class="rounded-md border border-sky-200/80 bg-sky-50/70 p-2.5">
                <div class="flex items-center justify-between gap-1">
                  <span class="text-[10px] font-bold uppercase text-sky-800">Internal RS</span>
                  <span class="text-[11px] font-bold tabular-nums text-sky-700">
                    {{ sumberBreakdown.internalPct }}%
                  </span>
                </div>
                <p class="mt-1 text-lg font-bold tabular-nums text-slate-900">
                  {{ formatInteger(sumberBreakdown.internalCount) }}
                </p>
                <p class="text-[10px] tabular-nums text-slate-600">
                  {{ formatRupiahCompact(sumberBreakdown.internalNominal) }}
                </p>
              </div>
              <div class="rounded-md border border-amber-200/80 bg-amber-50/70 p-2.5">
                <div class="flex items-center justify-between gap-1">
                  <span class="text-[10px] font-bold uppercase text-amber-900">Eksternal</span>
                  <span class="text-[11px] font-bold tabular-nums text-amber-800">
                    {{ sumberBreakdown.eksternalPct }}%
                  </span>
                </div>
                <p class="mt-1 text-lg font-bold tabular-nums text-slate-900">
                  {{ formatInteger(sumberBreakdown.eksternalCount) }}
                </p>
                <p class="text-[10px] tabular-nums text-slate-600">
                  {{ formatRupiahCompact(sumberBreakdown.eksternalNominal) }}
                </p>
              </div>
            </div>
          </div>
        </div>

        <!-- Horizontal Bar Chart: Titik Pencegahan Hulu -->
        <div class="lg:col-span-3">
          <BaseChart
            :option="d03PreventionChartOption"
            :loading="loading"
            height="210px"
            empty-text="Belum ada data titik pencegahan. Lengkapi kolom Titik Pencegahan saat mencatat atau memperbarui pending."
            aria-label="Grafik Distribusi Titik Pencegahan Pending"
          />
        </div>
      </div>
    </section>

    <details v-if="authStore.role === 'ADMIN_IT'" class="no-print card-surface px-4 py-3">
      <summary class="cursor-pointer text-sm font-semibold text-slate-800">Kalender Kerja RSAS</summary>
      <form class="mt-3 flex flex-wrap items-end gap-3" @submit.prevent="submitHoliday()">
        <label class="text-xs font-medium">
          Tanggal Libur
          <input v-model="holidayForm.date" type="date" required class="mt-1 block rounded border border-slate-300 px-2 py-1.5" />
        </label>
        <label class="min-w-56 flex-1 text-xs font-medium">
          Keterangan Libur
          <input v-model="holidayForm.description" type="text" maxlength="150" required class="mt-1 block w-full rounded border border-slate-300 px-2 py-1.5" />
        </label>
        <button type="submit" :disabled="savingHoliday" class="rounded bg-clinical-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-60">
          Simpan Hari Libur
        </button>
      </form>
      <p class="mt-2 text-xs text-slate-600">Kalender digunakan saat tenggat pending baru dibuat.</p>
      <p v-if="holidayFeedback" role="status" class="mt-1 text-xs" :class="holidayFeedback.error ? 'text-rose-800' : 'text-emerald-800'">
        {{ holidayFeedback.text }}
      </p>
    </details>

    <!-- D04 Aging Buckets & SMF Breakdown -->
    <section class="card-surface print-avoid-break p-5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-bold text-slate-900">
            D04 — Umur Klaim Belum Kirim
          </h2>
          <p v-if="d04" class="text-xs text-slate-500">
            <strong>{{ formatInteger(d04.total_unsent_count) }} SEP</strong>
            berstatus belum kirim dengan tanggal kirim kosong · {{ formatRupiah(d04.total_unsent_nominal) }} tarif INA-CBG.
          </p>
          <p v-if="d04?.as_of_date" class="mt-1 text-xs font-medium text-slate-700">
            Periode tanggal pulang {{ filterPeriod }} · Umur per {{ d04.as_of_date }} WITA, dalam hari kalender.
          </p>
          <p v-if="d04 && d04.future_discharge_count > 0" class="mt-1 text-xs text-amber-800">
            {{ formatInteger(d04.future_discharge_count) }} SEP bertanggal pulang setelah tanggal acuan dikeluarkan dari aging.
          </p>
        </div>
      </div>

      <div v-if="appStore.filters.bulan" class="mt-3 flex flex-wrap items-center gap-2 text-xs">
        <button
          v-if="d04Snapshot"
          type="button"
          class="no-print rounded border border-slate-300 px-2.5 py-1.5 font-medium hover:bg-slate-50"
          @click="showSnapshot = !showSnapshot"
        >
          {{ showSnapshot ? 'Lihat Data Terkini' : 'Lihat Snapshot Tersimpan' }}
        </button>
        <button
          v-else-if="periodClosed && liveD04 && !snapshotError && (authStore.role === 'ADMIN_IT' || authStore.role === 'KEPALA_PENJAMINAN')"
          type="button"
          :disabled="savingSnapshot || loading"
          class="no-print rounded border border-slate-300 px-2.5 py-1.5 font-medium hover:bg-slate-50 disabled:opacity-60"
          @click="captureSnapshot()"
        >
          {{ savingSnapshot ? 'Menyimpan…' : 'Simpan Snapshot Periode' }}
        </button>
        <p v-if="showSnapshot && d04Snapshot" class="font-medium text-slate-700">
          Snapshot agregat diambil {{ formatWitaDateTime(d04Snapshot.captured_at) }} WITA.
        </p>
        <p v-if="snapshotError" role="alert" class="text-rose-800">{{ snapshotError }}</p>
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
                    <th class="px-3 py-2 text-right">&gt; {{ d04RiskDays }} Hari</th>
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
        v-if="!showSnapshot && authStore.user?.permissions?.includes('dashboard:claim_audit')"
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

        <div class="no-print flex flex-wrap items-center gap-2">
          <template v-if="activeRegisterTab === 'pending'">
            <button
              v-if="canMutate"
              type="button"
              :disabled="downloadingTemplate"
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 shadow-sm hover:bg-slate-50 disabled:opacity-60"
              @click="handleDownloadTemplate()"
            >
              <Download class="h-3.5 w-3.5 text-clinical-600" />
              {{ downloadingTemplate ? 'Mengunduh…' : 'Unduh Template .xlsx' }}
            </button>
            <button
              v-if="canMutate"
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 shadow-sm hover:bg-slate-50"
              @click="showImportModal = true"
            >
              <Upload class="h-3.5 w-3.5 text-emerald-600" />
              Impor .xlsx
            </button>
            <button
              v-if="canExportXlsx"
              type="button"
              :disabled="exportingXlsx"
              class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 shadow-sm hover:bg-slate-50 disabled:opacity-60"
              @click="handleExportXlsx()"
            >
              <FileSpreadsheet class="h-3.5 w-3.5 text-emerald-700" />
              {{ exportingXlsx ? 'Mengekspor…' : 'Ekspor .xlsx' }}
            </button>
            <button
              v-if="canMutate"
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
              @click="openCreatePending()"
            >
              <Plus class="h-3.5 w-3.5" />
              Catat Pending
            </button>
          </template>
          <button
            v-else-if="canMutate"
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
              <th class="px-4 py-3">Kategori &amp; Jenis</th>
              <th class="px-4 py-3">Penyebab &amp; Unit Asal</th>
              <th class="px-4 py-3">Titik Pencegahan &amp; Sumber</th>
              <th class="px-4 py-3 text-right">Nilai Klaim</th>
              <th class="px-4 py-3">Tenggat Internal</th>
              <th class="px-4 py-3 text-right">Lama Selesai</th>
              <th class="px-4 py-3">PIC</th>
              <th class="px-4 py-3 text-center">Hasil</th>
              <th v-if="canMutate" class="no-print px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="crudLoading && pendings.length === 0">
              <td :colspan="canMutate ? 10 : 9" class="px-4 py-6 text-center text-slate-500">
                Memuat register klaim pending...
              </td>
            </tr>
            <tr v-else-if="pendings.length === 0">
              <td :colspan="canMutate ? 10 : 9" class="px-4 py-6 text-center text-slate-500">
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
                <div v-if="row.jenis_pending" class="mt-1 text-[10px] text-slate-500">
                  {{ formatJenisPendingLabel(row.jenis_pending) }}
                </div>
              </td>
              <td class="px-4 py-2.5">
                <div class="font-medium text-slate-900">{{ row.penyebab }}</div>
                <div class="text-[11px] text-slate-500">Unit: {{ row.unit_asal }}</div>
              </td>
              <td class="px-4 py-2.5">
                <div class="flex flex-wrap items-center gap-1">
                  <span
                    v-if="row.sumber_penyebab"
                    class="badge-pill text-[10px] font-semibold"
                    :class="sumberPenyebabBadge(row.sumber_penyebab)"
                  >
                    {{ formatSumberPenyebabLabel(row.sumber_penyebab) }}
                  </span>
                  <span
                    v-if="row.titik_pencegahan"
                    class="badge-pill bg-teal-50 text-[10px] font-semibold text-teal-800 ring-1 ring-teal-200"
                  >
                    {{ formatTitikPencegahanLabel(row.titik_pencegahan) }}
                  </span>
                  <span v-if="!row.sumber_penyebab && !row.titik_pencegahan" class="text-[11px] text-slate-400">
                    —
                  </span>
                </div>
                <p
                  v-if="row.pelajaran_untuk_tim"
                  class="mt-1 line-clamp-1 max-w-[220px] text-[10px] italic text-slate-500"
                  :title="row.pelajaran_untuk_tim"
                >
                  Pelajaran: {{ row.pelajaran_untuk_tim }}
                </p>
              </td>
              <td class="px-4 py-2.5 text-right font-semibold tabular-nums">
                {{ row.nilai_klaim == null ? 'Belum tersedia' : formatRupiah(row.nilai_klaim) }}
              </td>
              <td class="px-4 py-2.5 tabular-nums">
                <div>{{ row.tenggat_internal }}</div>
                <div v-if="row.tenggat_telaah_dpjp" class="text-[10px] text-slate-500">
                  DPJP: {{ row.tenggat_telaah_dpjp }}
                </div>
              </td>
              <td class="px-4 py-2.5 text-right tabular-nums">
                <span
                  v-if="computePendingResolutionDays(row) !== null"
                  class="font-semibold text-slate-800"
                >
                  {{ formatInteger(computePendingResolutionDays(row)!) }} hari
                </span>
                <span v-else class="text-[11px] text-slate-400">
                  {{ row.hasil === 'TERBUKA' ? 'Terbuka' : '—' }}
                </span>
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
      <div role="dialog" aria-modal="true" aria-labelledby="pending-form-title" class="max-h-full w-full max-w-lg overflow-y-auto rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 id="pending-form-title" class="text-sm font-bold text-slate-900">Catat Klaim Pending (Zero PII)</h3>
          <button type="button" aria-label="Tutup" :disabled="submitting" class="text-slate-400 hover:text-slate-700" @click="closeCreatePending">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreatePending">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div v-if="!selectedClaim">
            <label for="pending-sep-query" class="block font-semibold text-slate-700">Cari No. SEP</label>
            <div class="mt-1 flex gap-2">
              <input
                id="pending-sep-query"
                ref="sepSearchInput"
                v-model="sepQuery"
                type="text"
                maxlength="40"
                autocomplete="off"
                placeholder="Ketik awalan atau tempel nomor lengkap"
                class="min-w-0 flex-1 rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
                @keydown.enter.prevent="loadPendingClaimOptions"
              />
              <button type="button" class="rounded-lg border border-slate-300 px-3 py-2 font-semibold hover:bg-slate-50" @click="loadPendingClaimOptions">
                Cari SEP
              </button>
            </div>
            <p class="mt-2 text-slate-500">Daftar awal menampilkan SEP Pending BPJS yang belum tercatat pada periode pulang {{ filterPeriod }}.</p>
            <p v-if="searchingClaims" role="status" class="mt-2 text-slate-500">Memuat data SEP…</p>
            <p v-else-if="claimSearchError" role="alert" class="mt-2 text-rose-700">{{ claimSearchError }}</p>
            <ul v-else-if="pendingClaims.length" class="mt-2 max-h-52 divide-y divide-slate-200 overflow-y-auto rounded-lg border border-slate-200">
              <li v-for="claim in pendingClaims" :key="claim.no_sep">
                <button type="button" class="block w-full px-3 py-2 text-left hover:bg-slate-50" @click="selectPendingClaim(claim)">
                  <span class="block font-mono font-semibold text-slate-900">{{ claim.no_sep }}</span>
                  <span class="text-slate-600">{{ claim.tgl_pulang }} · {{ claim.jenis_rawat === 'RI' ? 'Rawat Inap' : 'Rawat Jalan' }} · {{ formatSmfLabel(claim.smf_code) }}</span>
                </button>
              </li>
            </ul>
            <p v-else class="mt-2 text-slate-600">Tidak ada SEP yang cocok. Coba cari dengan nomor lengkap.</p>
          </div>
          <template v-else>
            <div class="flex items-start justify-between gap-3 rounded-lg bg-slate-50 px-3 py-2">
              <div>
                <p class="font-semibold text-slate-900">SEP <span class="font-mono">{{ selectedClaim.no_sep }}</span></p>
                <p class="mt-1 text-slate-600">
                  Pulang {{ selectedClaim.tgl_pulang }} · {{ selectedClaim.jenis_rawat === 'RI' ? 'Rawat Inap' : 'Rawat Jalan' }} · {{ formatSmfLabel(selectedClaim.smf_code) }}
                </p>
                <p class="mt-1 text-slate-600">Episode SIMRS · Status BPJS {{ selectedClaim.status_klaim }}</p>
              </div>
              <button type="button" :disabled="submitting" class="shrink-0 font-semibold text-clinical-700 hover:underline" @click="clearPendingClaim">
                Ganti SEP
              </button>
            </div>
            <fieldset :disabled="submitting" class="space-y-3">
              <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label for="pending-feedback-date" class="block font-semibold text-slate-700">Tgl Umpan Balik *</label>
                  <input
                    id="pending-feedback-date"
                    ref="feedbackDateInput"
                    v-model="pendingForm.tgl_umpan_balik"
                    type="date"
                    required
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  />
                  <p class="mt-1 text-slate-500">Tanggal umpan balik diterima.</p>
                </div>
                <div>
                  <label for="pending-category" class="block font-semibold text-slate-700">Kategori *</label>
                  <select
                    id="pending-category"
                    v-model="pendingForm.kategori"
                    required
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  >
                    <option disabled value="">Pilih kategori</option>
                    <option value="ADMINISTRASI">Administrasi</option>
                    <option value="KODING">Koding</option>
                    <option value="MEDIS">Medis</option>
                  </select>
                </div>
                <div>
                  <label for="pending-nominal" class="block font-semibold text-slate-700">Nominal Pengajuan (Rp)</label>
                  <input
                    id="pending-nominal"
                    v-model.number="pendingForm.nilai_klaim"
                    type="number"
                    min="0"
                    step="1"
                    :readonly="selectedClaim.nilai_diajukan !== null"
                    placeholder="Belum tersedia"
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  />
                  <p class="mt-1 text-slate-500">{{ selectedClaim.nilai_diajukan !== null ? 'Nominal dari V-Klaim.' : 'Isi jika nominal pengajuan diketahui.' }}</p>
                </div>
              </div>
              <div>
                <label for="pending-cause" class="block font-semibold text-slate-700">Penyebab Pending sesuai Umpan Balik *</label>
                <input
                  id="pending-cause"
                  v-model="pendingForm.penyebab"
                  type="text"
                  required
                  placeholder="Contoh: Resume medis belum lengkap / Konfirmasi diagnosis sekunder"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
              <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <div>
                  <label for="pending-origin-unit" class="block font-semibold text-slate-700">Unit Asal *</label>
                  <select
                    id="pending-origin-unit"
                    v-model="pendingForm.unit_asal"
                    required
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  >
                    <option disabled value="">Pilih unit</option>
                    <option v-for="unit in unitOptions" :key="unit.code" :value="unit.code">{{ unit.label }}</option>
                  </select>
                  <button v-if="suggestedUnit && !pendingForm.unit_asal" type="button" class="mt-1 text-left text-clinical-700 hover:underline" @click="pendingForm.unit_asal = suggestedUnit.code">
                    Pilih saran {{ suggestedUnit.label }}
                  </button>
                  <p v-if="unitOptionsError" class="mt-1 text-rose-700">
                    {{ unitOptionsError }} <button type="button" class="underline" @click="loadUnitOptions">Muat kembali</button>
                  </p>
                </div>
                <div>
                  <label for="pending-pic" class="block font-semibold text-slate-700">PIC Tindak Lanjut *</label>
                  <input
                    id="pending-pic"
                    v-model="pendingForm.pic_name"
                    type="text"
                    required
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                  />
                  <button v-if="authStore.user && !pendingForm.pic_name" type="button" class="mt-1 text-left text-clinical-700 hover:underline" @click="pendingForm.pic_name = authStore.user.display_name">
                    Tugaskan ke saya
                  </button>
                </div>
              </div>
              <!-- Analisis Akar Masalah & Pencegahan (Toolkit iDRG) -->
              <div class="space-y-3 rounded-lg border border-teal-200/80 bg-teal-50/40 p-3">
                <p class="text-[11px] font-bold uppercase tracking-wide text-teal-900">
                  Analisis Akar Masalah &amp; Titik Pencegahan (Opsional)
                </p>
                <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  <div>
                    <label for="pending-jenis" class="block font-semibold text-slate-700">Jenis Pending</label>
                    <select
                      id="pending-jenis"
                      v-model="pendingForm.jenis_pending"
                      class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                    >
                      <option value="">— Pilih jenis pending —</option>
                      <option v-for="opt in jenisPendingOptions" :key="opt.code" :value="opt.code">
                        {{ opt.label }}
                      </option>
                    </select>
                  </div>
                  <div>
                    <label for="pending-sumber" class="block font-semibold text-slate-700">Sumber Penyebab</label>
                    <select
                      id="pending-sumber"
                      v-model="pendingForm.sumber_penyebab"
                      class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                    >
                      <option value="">— Pilih sumber —</option>
                      <option v-for="opt in sumberPenyebabOptions" :key="opt.code" :value="opt.code">
                        {{ opt.label }}
                      </option>
                    </select>
                  </div>
                </div>
                <div>
                  <label for="pending-prevention" class="block font-semibold text-slate-700">Titik Pencegahan Hulu</label>
                  <select
                    id="pending-prevention"
                    v-model="pendingForm.titik_pencegahan"
                    class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                  >
                    <option value="">— Pilih titik pencegahan —</option>
                    <option v-for="opt in titikPencegahanOptions" :key="opt.code" :value="opt.code">
                      {{ opt.label }}
                    </option>
                  </select>
                </div>
                <div>
                  <label for="pending-lesson" class="block font-semibold text-slate-700">
                    Pelajaran untuk Tim (Non-Punitif · Tanpa PII)
                  </label>
                  <textarea
                    id="pending-lesson"
                    v-model="pendingForm.pelajaran_untuk_tim"
                    rows="2"
                    placeholder="Contoh: Pastikan hasil PA & laporan operasi terlampir sebelum koding final."
                    class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                  />
                </div>
              </div>

              <div>
                <label for="pending-note" class="block font-semibold text-slate-700">Catatan (Tanpa Data Identitas Pasien)</label>
                <textarea
                  id="pending-note"
                  v-model="pendingForm.catatan"
                  rows="2"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
            </fieldset>
          </template>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              :disabled="submitting"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="closeCreatePending"
            >
              Batal
            </button>
            <button
              v-if="selectedClaim"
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
      <div class="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-xl bg-white p-5 shadow-xl">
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
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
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
          </div>

          <div class="space-y-3 rounded-lg border border-teal-200/80 bg-teal-50/40 p-3">
            <p class="text-[11px] font-bold uppercase tracking-wide text-teal-900">
              Analisis Pencegahan &amp; Pembelajaran Tim
            </p>
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label class="block font-semibold text-slate-700">Jenis Pending</label>
                <select
                  v-model="pendingUpdateForm.jenis_pending"
                  class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                >
                  <option value="">— Belum diklasifikasi —</option>
                  <option v-for="opt in jenisPendingOptions" :key="opt.code" :value="opt.code">
                    {{ opt.label }}
                  </option>
                </select>
              </div>
              <div>
                <label class="block font-semibold text-slate-700">Sumber Penyebab</label>
                <select
                  v-model="pendingUpdateForm.sumber_penyebab"
                  class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
                >
                  <option value="">— Belum diklasifikasi —</option>
                  <option v-for="opt in sumberPenyebabOptions" :key="opt.code" :value="opt.code">
                    {{ opt.label }}
                  </option>
                </select>
              </div>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Titik Pencegahan Hulu</label>
              <select
                v-model="pendingUpdateForm.titik_pencegahan"
                class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
              >
                <option value="">— Belum diklasifikasi —</option>
                <option v-for="opt in titikPencegahanOptions" :key="opt.code" :value="opt.code">
                  {{ opt.label }}
                </option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">
                Pelajaran untuk Tim (Non-Punitif · Tanpa PII)
              </label>
              <textarea
                v-model="pendingUpdateForm.pelajaran_untuk_tim"
                rows="2"
                placeholder="Ringkas langkah pencegahan agar kasus serupa tidak terulang..."
                class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs"
              />
            </div>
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

    <!-- Modal: Reusable Excel (.xlsx) Import for Pending Tracker (Zero-PII) -->
    <XlsxImportModal
      :open="showImportModal"
      title="Impor Tracker Pending (.xlsx)"
      subtitle="Unggah file Tracker Pending format Bonus 2 (.xlsx, maks. 5 MB / 1.000 baris)."
      template-label="Unduh Template Pending .xlsx"
      :on-download-template="downloadPendingsTemplateXlsx"
      :on-upload="importPendingsXlsx"
      @close="showImportModal = false"
      @imported="handlePendingsImported"
    />
  </div>
</template>
