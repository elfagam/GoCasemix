<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import {
  AlertCircle,
  CheckCircle2,
  Download,
  Edit3,
  FileSpreadsheet,
  Lock,
  Plus,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Wallet,
  X,
} from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import CostClaimDetails from '@/components/CostClaimDetails.vue'
import D10VKlaimSync from '@/components/D10VKlaimSync.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import {
  ApiError,
  approveCasemixReconciliation,
  createReconciliation,
  downloadCsvExport,
  downloadXlsxFile,
  fetchCostAnalysis,
  fetchEKlaim510xSummary,
  fetchReconciliationDashboard,
  getReconciliation,
  listReconciliations,
  reopenReconciliation,
  submitKeuanganInput,
  updateReconciliation,
  verifyKeuanganReconciliation,
} from '@/lib/api'
import {
  formatDecimal,
  formatInteger,
  formatPercent,
  formatRupiah,
  formatRupiahCompact,
  formatSmfLabel,
  MONTH_OPTIONS,
  SHORT_MONTH_LABELS,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  D09CostGapData,
  D10PeriodMetric,
  D10Result,
  D10SyncJob,
  D11LosReadmisiData,
  EKlaim510xDashboardSummary,
  JenisRawat,
  KpiTargetStatus,
  NarrativePayload,
  ReconciliationStatus,
  ReconciliationRecord,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const loading = ref(false)
const d10Loading = ref(false)
const errorMessage = ref<string | null>(null)
const d10ErrorMessage = ref<string | null>(null)
const actionFeedback = ref<{ type: 'success' | 'error'; message: string } | null>(null)

const d09 = ref<D09CostGapData | null>(null)
const d11 = ref<D11LosReadmisiData | null>(null)
const apiNarrative = ref<NarrativePayload | null>(null)
const costAsOf = ref<string>()
const eklaim510x = ref<EKlaim510xDashboardSummary | null>(null)
const canViewCostClaims = computed(() => Boolean(authStore.user?.permissions?.includes('dashboard:claim_audit')))
let latestCostLoad = 0

function formatWeight(val?: number | null): string {
  if (val === null || val === undefined || !Number.isFinite(val)) return '—'
  return val.toFixed(4)
}

const d10 = ref<D10Result | null>(null)
const d10Narrative = ref<NarrativePayload | null>(null)
let latestD10Load = 0

const exportingFile = ref<string | null>(null)
const busyRowId = ref<number | null>(null)

async function loadData(): Promise<void> {
  const load = ++latestCostLoad
  const filters = { ...appStore.filters }
  loading.value = true
  errorMessage.value = null
  void refreshD10Only()

  try {
    const [costRes, summary510xRes] = await Promise.allSettled([
      fetchCostAnalysis(filters),
      fetchEKlaim510xSummary(filters),
    ])
    if (load !== latestCostLoad) return

    eklaim510x.value = summary510xRes.status === 'fulfilled' ? summary510xRes.value : null

    if (costRes.status === 'fulfilled') {
      const result = costRes.value
      d09.value = result.d09
      d11.value = result.d11
      apiNarrative.value = result.narrative
      costAsOf.value = result.asOfDate
    } else {
      const err = costRes.reason
      d09.value = null
      d11.value = null
      apiNarrative.value = null
      costAsOf.value = undefined
      errorMessage.value = err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal memuat data Analisis Biaya (D09) & LOS/Readmisi (D11).'
    }
  } finally {
    if (load === latestCostLoad) loading.value = false
  }
}

async function refreshD10Only(): Promise<void> {
  const load = ++latestD10Load
  const allowed = authStore.canAccessD10()
  d10Loading.value = allowed
  d10ErrorMessage.value = null
  d10.value = null
  d10Narrative.value = null
  if (!allowed) return

  try {
    const bundle = await fetchReconciliationDashboard(appStore.filters)
    if (load !== latestD10Load) return
    d10.value = bundle.d10
    d10Narrative.value = bundle.narrative
  } catch (err) {
    if (load !== latestD10Load) return
    d10ErrorMessage.value = err instanceof ApiError
      ? `${err.message} (${err.code})`
      : 'Gagal memuat data Rekonsiliasi & Piutang (D10).'
  } finally {
    if (load === latestD10Load) d10Loading.value = false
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

// ---------------------------------------------------------------------------
// D09 & D11 Computeds
// ---------------------------------------------------------------------------

const coverageStatus = computed<KpiTargetStatus>(() => {
  const ratio = d09.value?.cost_coverage_ratio_pct
  if (ratio === null || ratio === undefined) return 'NEUTRAL'
  return ratio >= 100 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const marginStatus = computed<KpiTargetStatus>(() => {
  const gap = d09.value?.total_cost_gap
  if (!d09.value?.total_sep || gap === null || gap === undefined) return 'NEUTRAL'
  return gap >= 0 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const longLosThreshold = computed(() => d11.value?.long_los_threshold_days ?? 10)

const sortedD09Rows = computed(() => {
  const rows = d09.value?.by_smf ?? []
  return [...rows].sort((a, b) => a.cost_gap - b.cost_gap)
})

const d11Rows = computed(() => d11.value?.by_smf ?? [])

/** D09 Horizontal Bar per SMF (Surplus vs Defisit) */
const d09ChartOption = computed<EChartsCoreOption | null>(() => {
  if (sortedD09Rows.value.length === 0) return null

  const labels = sortedD09Rows.value.map((r) => r.smf_label || formatSmfLabel(r.smf_code))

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

// ---------------------------------------------------------------------------
// D10 Rekonsiliasi & Piutang Computeds + Chart
// ---------------------------------------------------------------------------

const d10Periods = computed<D10PeriodMetric[]>(() => {
  const list = d10.value?.periods ?? []
  return [...list].sort((a, b) => (a.tahun !== b.tahun ? a.tahun - b.tahun : a.bulan - b.bulan))
})

const d10RealisasiStatus = computed<KpiTargetStatus>(() => {
  const pct = d10.value?.rasio_realisasi_bayar_pct
  if (pct === null || pct === undefined) return 'NEUTRAL'
  return pct >= 90 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const d10HasBA = computed(() => d10Periods.value.some((period) => period.tgl_ba))

const d10PiutangStatus = computed<KpiTargetStatus>(() => {
  const data = d10.value
  if (!data || !d10HasBA.value) return 'NEUTRAL'
  if (data.overdue_piutang_count > 0) return 'BELOW_TARGET'
  return data.total_piutang === 0 ? 'ON_TARGET' : 'NEUTRAL'
})

const d10PeriodLabel = computed(() => appStore.filters.bulan
  ? formatPeriodLabel(appStore.filters.tahun, appStore.filters.bulan)
  : `Jan–Des ${appStore.filters.tahun}`)

const d10PaymentLabels: Record<D10PeriodMetric['status_jatuh_tempo'], string> = {
  MENUNGGU_BA: 'Menunggu BA',
  BELUM_JATUH_TEMPO: 'Belum Jatuh Tempo',
  LEWAT_JATUH_TEMPO: 'Lewat Jatuh Tempo',
  LUNAS: 'Lunas',
}

function formatPeriodLabel(tahun: number, bulan: number): string {
  const m = SHORT_MONTH_LABELS[(bulan - 1 + 12) % 12] ?? `Bln ${bulan}`
  return `${m} ${tahun}`
}

function reconStatusMeta(status: ReconciliationStatus): { label: string; badgeClass: string } {
  if (status === 'APPROVED_CMX') {
    return {
      label: 'Disetujui Casemix',
      badgeClass: 'bg-emerald-100 text-emerald-800 ring-1 ring-emerald-300',
    }
  }
  if (status === 'VERIFIED_KEU') {
    return {
      label: 'Diverifikasi Keuangan',
      badgeClass: 'bg-sky-100 text-sky-800 ring-1 ring-sky-300',
    }
  }
  return {
    label: 'Draft',
    badgeClass: 'bg-amber-100 text-amber-800 ring-1 ring-amber-300',
  }
}

/** D10 Grouped Bar Bulanan: Diajukan vs Disetujui BA vs Dibayar */
const d10ChartOption = computed<EChartsCoreOption | null>(() => {
  if (d10Periods.value.length === 0) return null

  const labels = d10Periods.value.map((p) => formatPeriodLabel(p.tahun, p.bulan))

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const p = d10Periods.value[first?.dataIndex ?? 0]
        if (!p) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${formatPeriodLabel(p.tahun, p.bulan)} (${p.status})</div>`,
          `<div>Diajukan: <strong>${formatRupiah(p.total_diajukan)}</strong></div>`,
          `<div>Disetujui BA: <strong>${formatRupiah(p.tgl_ba ? p.total_disetujui_ba : null)}</strong></div>`,
          `<div>Dibayar: <strong>${formatRupiah(p.total_dibayar)}</strong></div>`,
          `<div>Selisih BA: <strong>${formatRupiah(p.tgl_ba ? p.selisih_ba : null)}</strong></div>`,
          `<div>Piutang Berjalan: <strong style="color:${p.is_overdue ? '#e11d48' : '#0f172a'}">${formatRupiah(p.tgl_ba ? p.piutang : null)}</strong> · ${d10PaymentLabels[p.status_jatuh_tempo] ?? '—'}</div>`,
        ].join('')
      },
    },
    legend: {
      bottom: 0,
      textStyle: { color: '#475569', fontSize: 11 },
    },
    grid: { top: 20, left: 68, right: 20, bottom: 44 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#475569', fontSize: 11 },
    },
    yAxis: {
      type: 'value',
      splitLine: { lineStyle: { color: '#f1f5f9' } },
      axisLabel: {
        color: '#64748b',
        fontSize: 11,
        formatter: (val: number) => formatRupiahCompact(val),
      },
    },
    series: [
      {
        name: 'Diajukan',
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: { color: '#64748b', borderRadius: [4, 4, 0, 0] },
        data: d10Periods.value.map((p) => p.total_diajukan),
      },
      {
        name: 'Disetujui BA',
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: { color: '#0284c7', borderRadius: [4, 4, 0, 0] },
        data: d10Periods.value.map((p) => p.tgl_ba ? p.total_disetujui_ba : null),
      },
      {
        name: 'Dibayar',
        type: 'bar',
        barMaxWidth: 20,
        itemStyle: { color: '#0d9488', borderRadius: [4, 4, 0, 0] },
        data: d10Periods.value.map((p) => p.total_dibayar),
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// CSV Exports (DIREKSI, KEPALA_PENJAMINAN, KEUANGAN)
// ---------------------------------------------------------------------------

async function handleExport(type: 'reconciliations' | 'claims-summary'): Promise<void> {
  exportingFile.value = type
  actionFeedback.value = null
  const tahun = appStore.filters.tahun
  const bulanPart = appStore.filters.bulan ? `_b${String(appStore.filters.bulan).padStart(2, '0')}` : ''
  const endpoint =
    type === 'reconciliations' ? '/exports/reconciliations.csv' : '/exports/claims-summary.xlsx'
  const filename =
    type === 'reconciliations'
      ? `rekonsiliasi_piutang_${tahun}${bulanPart}.csv`
      : `rekap_klaim_${tahun}${bulanPart}.xlsx`

  try {
    const download = type === 'reconciliations' ? downloadCsvExport : downloadXlsxFile
    await download(endpoint, filename, {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      jenis_rawat:
        type === 'claims-summary' && appStore.filters.jenis_rawat !== 'ALL'
          ? appStore.filters.jenis_rawat
          : undefined,
      smf_code:
        type === 'claims-summary' && appStore.filters.smf_code
          ? appStore.filters.smf_code
          : undefined,
    })
    actionFeedback.value = {
      type: 'success',
      message: `Berkas ${filename} berhasil diunduh (Zero PII).`,
    }
  } catch (err) {
    actionFeedback.value = {
      type: 'error',
      message:
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal mengunduh berkas. Periksa koneksi atau izin peran Anda.',
    }
  } finally {
    exportingFile.value = null
  }
}

// ---------------------------------------------------------------------------
// Workflow Modals: 1) Casemix Draft (Create / Edit)
// ---------------------------------------------------------------------------

interface DraftItemRow {
  id?: number
  nilai_dibayar?: number
  penjelasan_selisih?: string
  jenis_rawat: JenisRawat
  nomor_ba: string
  jumlah_berkas: number
  nilai_diajukan: number
  nilai_disetujui_ba: number
}

const showDraftModal = ref(false)
const draftSaving = ref(false)
const draftLoadingDetail = ref(false)
const draftModalError = ref<string | null>(null)
const editingReconId = ref<number | null>(null)
const draftFromVKlaim = ref(false)

const draftForm = reactive({
  tahun: appStore.filters.tahun,
  bulan_pelayanan: appStore.filters.bulan ?? new Date().getMonth() + 1,
  tgl_kirim: '',
  tgl_ba: '',
  penjelasan_selisih: '',
  items: [] as DraftItemRow[],
})

const draftTotalDiajukan = computed(() =>
  draftForm.items.reduce((acc, item) => acc + Math.max(0, Math.round(Number(item.nilai_diajukan) || 0)), 0),
)
const draftTotalDisetujuiBa = computed(() =>
  draftForm.items.reduce(
    (acc, item) => acc + Math.max(0, Math.round(Number(item.nilai_disetujui_ba) || 0)),
    0,
  ),
)
const draftSelisihBa = computed(() => draftForm.tgl_ba ? draftTotalDiajukan.value - draftTotalDisetujuiBa.value : 0)

function openCreateDraftModal(): void {
  draftFromVKlaim.value = false
  editingReconId.value = null
  draftModalError.value = null
  draftForm.tahun = appStore.filters.tahun
  draftForm.bulan_pelayanan = appStore.filters.bulan ?? new Date().getMonth() + 1
  draftForm.tgl_kirim = ''
  draftForm.tgl_ba = ''
  draftForm.penjelasan_selisih = ''
  draftForm.items = [
    { jenis_rawat: 'RI', nomor_ba: '', jumlah_berkas: 0, nilai_diajukan: 0, nilai_disetujui_ba: 0 },
    { jenis_rawat: 'RJ', nomor_ba: '', jumlah_berkas: 0, nilai_diajukan: 0, nilai_disetujui_ba: 0 },
  ]
  showDraftModal.value = true
}

async function openEditDraftModal(period: D10PeriodMetric): Promise<void> {
  draftFromVKlaim.value = false
  editingReconId.value = period.id
  draftModalError.value = null
  draftLoadingDetail.value = true
  draftForm.tahun = period.tahun
  draftForm.bulan_pelayanan = period.bulan
  draftForm.tgl_kirim = period.tgl_kirim ?? ''
  draftForm.tgl_ba = period.tgl_ba ?? ''
  draftForm.penjelasan_selisih = period.penjelasan_selisih ?? ''
  draftForm.items = [
    {
      jenis_rawat: 'RI',
      nomor_ba: '',
      jumlah_berkas: 0,
      nilai_diajukan: period.total_diajukan,
      nilai_disetujui_ba: period.total_disetujui_ba,
    },
  ]
  showDraftModal.value = true

  try {
    const detail = await getReconciliation(period.id)
    setDraftDetail(detail, period.bulan)
  } catch (err) {
    draftModalError.value =
      err instanceof ApiError
        ? `Gagal memuat rincian draft: ${err.message}`
        : 'Gagal memuat rincian item rekonsiliasi.'
  } finally {
    draftLoadingDetail.value = false
  }
}

function setDraftDetail(detail: ReconciliationRecord, fallbackMonth: number): void {
  draftForm.tahun = detail.tahun
  draftForm.bulan_pelayanan = detail.bulan_pelayanan ?? detail.bulan ?? fallbackMonth
  draftForm.tgl_kirim = detail.tgl_kirim ?? ''
  draftForm.tgl_ba = detail.tgl_ba ?? ''
  draftForm.penjelasan_selisih = detail.penjelasan_selisih ?? ''
  if (Array.isArray(detail.items) && detail.items.length > 0) {
    draftForm.items = detail.items.map((it) => ({
      id: it.id,
      jenis_rawat: it.jenis_rawat,
      nomor_ba: it.nomor_ba ?? '',
      jumlah_berkas: it.jumlah_berkas ?? 0,
      nilai_diajukan: it.nilai_diajukan ?? 0,
      nilai_disetujui_ba: it.nilai_disetujui_ba ?? 0,
      nilai_dibayar: it.nilai_dibayar ?? 0,
      penjelasan_selisih: it.penjelasan_selisih ?? undefined,
    }))
  }
}

const applyingVKlaim = ref(false)

async function openDraftFromVKlaim(job: D10SyncJob): Promise<void> {
  const groups = job.report?.groups.filter((group) => group.layak > 0) ?? []
  if (!authStore.canManageReconciliationDraft() || !groups.length || groups.some((group) => group.layak_nominal_kosong)) return
  applyingVKlaim.value = true
  actionFeedback.value = null

  try {
    const periods = await listReconciliations({ tahun: job.tahun })
    const existing = periods.find((period) => (period.bulan_pelayanan ?? period.bulan) === job.bulan)
    const detail = existing ? await getReconciliation(existing.id) : undefined
    if (detail && detail.status !== 'DRAFT') {
      actionFeedback.value = { type: 'error', message: 'Periode sudah diverifikasi atau ditutup. Rekap V-Klaim tersedia untuk ditelaah.' }
      return
    }
    for (const group of groups) {
      const items = (detail?.items ?? []).filter((item) => item.jenis_rawat === group.jenis_rawat)
      if (items.length > 1 || items.some((item) => item.nilai_dibayar > 0 ||
          (item.nilai_disetujui_ba > 0 && item.nilai_disetujui_ba !== group.persetujuan_layak))) {
        actionFeedback.value = { type: 'error', message: `Rincian ${group.jenis_rawat} perlu dicocokkan per BA karena ada beberapa item, pembayaran, atau nominal BA berbeda. Gunakan hasil V-Klaim sebagai referensi saat mengedit draft.` }
        return
      }
    }

    openCreateDraftModal()
    draftFromVKlaim.value = true
    draftForm.tahun = job.tahun
    draftForm.bulan_pelayanan = job.bulan
    if (detail) {
      editingReconId.value = detail.id
      setDraftDetail(detail, job.bulan)
    } else {
      draftForm.items = []
    }

    for (const group of groups) {
      const values = {
        jenis_rawat: group.jenis_rawat,
        jumlah_berkas: group.layak,
        nilai_diajukan: group.pengajuan_layak,
        nilai_disetujui_ba: group.persetujuan_layak,
      }
      const existingItem = draftForm.items.find((item) => item.jenis_rawat === group.jenis_rawat)
      if (existingItem) Object.assign(existingItem, values)
      else draftForm.items.push({ nomor_ba: '', ...values })
    }
  } catch (err) {
    actionFeedback.value = {
      type: 'error',
      message: err instanceof ApiError ? err.message : 'Draft rekonsiliasi tidak dapat dibuka.',
    }
  } finally {
    applyingVKlaim.value = false
  }
}

function addDraftItemRow(): void {
  draftForm.items.push({
    jenis_rawat: 'RI',
    nomor_ba: '',
    jumlah_berkas: 0,
    nilai_diajukan: 0,
    nilai_disetujui_ba: 0,
  })
}

function removeDraftItemRow(index: number): void {
  if (draftForm.items.length <= 1 || (draftForm.items[index]?.nilai_dibayar ?? 0) > 0) return
  draftForm.items.splice(index, 1)
}

async function submitDraftForm(): Promise<void> {
  draftModalError.value = null
  if (draftForm.items.length === 0) {
    draftModalError.value = 'Minimal harus ada 1 rincian item (RI/RJ).'
    return
  }
  if (
    draftSelisihBa.value !== 0 &&
    draftForm.penjelasan_selisih.trim().length > 0 &&
    draftForm.penjelasan_selisih.trim().length < 10
  ) {
    draftModalError.value =
      'Penjelasan selisih minimal 10 karakter apabila nilai diajukan berbeda dengan disetujui BA.'
    return
  }

  draftSaving.value = true
  try {
    const payload = {
      tahun: Number(draftForm.tahun),
      bulan_pelayanan: Number(draftForm.bulan_pelayanan),
      bulan: Number(draftForm.bulan_pelayanan),
      tgl_kirim: draftForm.tgl_kirim || null,
      tgl_ba: draftForm.tgl_ba || null,
      penjelasan_selisih: draftForm.penjelasan_selisih.trim(),
      total_diajukan: draftTotalDiajukan.value,
      total_disetujui_ba: draftTotalDisetujuiBa.value,
      items: draftForm.items.map((it) => ({
        id: it.id,
        jenis_rawat: it.jenis_rawat,
        nomor_ba: it.nomor_ba.trim() || undefined,
        jumlah_berkas: Math.max(0, Math.round(Number(it.jumlah_berkas) || 0)),
        nilai_diajukan: Math.max(0, Math.round(Number(it.nilai_diajukan) || 0)),
        nilai_disetujui_ba: Math.max(0, Math.round(Number(it.nilai_disetujui_ba) || 0)),
        penjelasan_selisih: it.penjelasan_selisih,
      })),
    }

    if (editingReconId.value !== null) {
      await updateReconciliation(editingReconId.value, payload)
      actionFeedback.value = {
        type: 'success',
        message: `Draft rekonsiliasi ${formatPeriodLabel(payload.tahun, payload.bulan_pelayanan)} berhasil diperbarui.`,
      }
    } else {
      await createReconciliation(payload)
      actionFeedback.value = {
        type: 'success',
        message: `Draft rekonsiliasi ${formatPeriodLabel(payload.tahun, payload.bulan_pelayanan)} berhasil dibuat.`,
      }
    }

    showDraftModal.value = false
    await refreshD10Only()
  } catch (err) {
    draftModalError.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal menyimpan draft rekonsiliasi.'
  } finally {
    draftSaving.value = false
  }
}

// ---------------------------------------------------------------------------
// Workflow Modals: 2) Keuangan Payment Input (KEUANGAN only)
// ---------------------------------------------------------------------------

interface KeuanganItemRow {
  id?: number
  jenis_rawat: JenisRawat
  nomor_ba: string
  nilai_diajukan: number
  nilai_disetujui_ba: number
  nilai_dibayar: number
}

const showKeuanganModal = ref(false)
const keuanganSaving = ref(false)
const keuanganLoadingDetail = ref(false)
const keuanganModalError = ref<string | null>(null)
const keuanganTargetPeriod = ref<D10PeriodMetric | null>(null)

const keuanganForm = reactive({
  tgl_bayar: '',
  items: [] as KeuanganItemRow[],
})

const keuanganTotalDibayar = computed(() =>
  keuanganForm.items.reduce(
    (acc, item) => acc + Math.max(0, Math.round(Number(item.nilai_dibayar) || 0)),
    0,
  ),
)

async function openKeuanganModal(period: D10PeriodMetric): Promise<void> {
  keuanganTargetPeriod.value = period
  keuanganModalError.value = null
  keuanganLoadingDetail.value = true
  keuanganForm.tgl_bayar = period.tgl_bayar ?? ''
  keuanganForm.items = [
    {
      jenis_rawat: 'RI',
      nomor_ba: '',
      nilai_diajukan: period.total_diajukan,
      nilai_disetujui_ba: period.total_disetujui_ba,
      nilai_dibayar: period.total_dibayar,
    },
  ]
  showKeuanganModal.value = true

  try {
    const detail = await getReconciliation(period.id)
    keuanganForm.tgl_bayar = detail.tgl_bayar ?? period.tgl_bayar ?? ''
    if (Array.isArray(detail.items) && detail.items.length > 0) {
      keuanganForm.items = detail.items.map((it) => ({
        id: it.id,
        jenis_rawat: it.jenis_rawat,
        nomor_ba: it.nomor_ba ?? '',
        nilai_diajukan: it.nilai_diajukan ?? 0,
        nilai_disetujui_ba: it.nilai_disetujui_ba ?? 0,
        nilai_dibayar: it.nilai_dibayar ?? 0,
      }))
    }
  } catch (err) {
    keuanganModalError.value =
      err instanceof ApiError
        ? `Gagal memuat rincian pembayaran: ${err.message}`
        : 'Gagal memuat rincian item untuk input pembayaran Keuangan.'
  } finally {
    keuanganLoadingDetail.value = false
  }
}

async function submitKeuanganForm(): Promise<void> {
  if (!keuanganTargetPeriod.value) return
  keuanganModalError.value = null
  keuanganSaving.value = true

  try {
    const target = keuanganTargetPeriod.value
    await submitKeuanganInput(target.id, {
      tgl_bayar: keuanganForm.tgl_bayar || null,
      total_dibayar: keuanganTotalDibayar.value,
      nilai_dibayar: keuanganTotalDibayar.value,
      items: keuanganForm.items.map((it) => ({
        id: it.id,
        jenis_rawat: it.jenis_rawat,
        nilai_dibayar: Math.max(0, Math.round(Number(it.nilai_dibayar) || 0)),
      })),
    })

    actionFeedback.value = {
      type: 'success',
      message: `Input pembayaran Keuangan untuk ${formatPeriodLabel(target.tahun, target.bulan)} berhasil disimpan (${formatRupiah(keuanganTotalDibayar.value)}).`,
    }
    showKeuanganModal.value = false
    await refreshD10Only()
  } catch (err) {
    keuanganModalError.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal menyimpan input pembayaran Keuangan.'
  } finally {
    keuanganSaving.value = false
  }
}

// ---------------------------------------------------------------------------
// Workflow Transitions: Verify Keuangan, Approve Casemix, Reopen
// ---------------------------------------------------------------------------

async function handleVerifyKeuangan(period: D10PeriodMetric): Promise<void> {
  actionFeedback.value = null
  if (!period.tgl_ba) {
    actionFeedback.value = {
      type: 'error',
      message: `Tanggal BA untuk ${formatPeriodLabel(period.tahun, period.bulan)} belum diisi oleh Casemix. Verifikasi Keuangan membutuhkan tgl_ba.`,
    }
    return
  }
  if (period.selisih_ba !== 0 && (period.penjelasan_selisih?.trim().length ?? 0) < 10) {
    actionFeedback.value = {
      type: 'error',
      message: `Selisih BA sebesar ${formatRupiah(period.selisih_ba)} wajib disertai penjelasan selisih minimal 10 karakter oleh Casemix sebelum verifikasi.`,
    }
    return
  }

  busyRowId.value = period.id
  try {
    await verifyKeuanganReconciliation(period.id)
    actionFeedback.value = {
      type: 'success',
      message: `Periode ${formatPeriodLabel(period.tahun, period.bulan)} berhasil diverifikasi Bagian Keuangan (DRAFT → VERIFIED_KEU).`,
    }
    await refreshD10Only()
  } catch (err) {
    actionFeedback.value = {
      type: 'error',
      message:
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal memverifikasi rekonsiliasi.',
    }
  } finally {
    busyRowId.value = null
  }
}

async function handleApproveCasemix(period: D10PeriodMetric): Promise<void> {
  actionFeedback.value = null
  busyRowId.value = period.id
  try {
    await approveCasemixReconciliation(period.id)
    actionFeedback.value = {
      type: 'success',
      message: `Periode ${formatPeriodLabel(period.tahun, period.bulan)} resmi di-closing (VERIFIED_KEU → APPROVED_CMX). Baris terkunci.`,
    }
    await refreshD10Only()
  } catch (err) {
    actionFeedback.value = {
      type: 'error',
      message:
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal melakukan closing rekonsiliasi.',
    }
  } finally {
    busyRowId.value = null
  }
}

// Reopen Modal (KEPALA_PENJAMINAN only, mandatory reason >= 15 chars)
const showReopenModal = ref(false)
const reopenSaving = ref(false)
const reopenModalError = ref<string | null>(null)
const reopenTargetPeriod = ref<D10PeriodMetric | null>(null)
const reopenReason = ref('')

function openReopenModal(period: D10PeriodMetric): void {
  reopenTargetPeriod.value = period
  reopenReason.value = ''
  reopenModalError.value = null
  showReopenModal.value = true
}

async function submitReopenForm(): Promise<void> {
  if (!reopenTargetPeriod.value) return
  const trimmed = reopenReason.value.trim()
  if (trimmed.length < 15) {
    reopenModalError.value = `Alasan reopen wajib minimal 15 karakter (saat ini ${trimmed.length} karakter).`
    return
  }

  reopenSaving.value = true
  reopenModalError.value = null
  try {
    const target = reopenTargetPeriod.value
    await reopenReconciliation(target.id, { reason: trimmed })
    actionFeedback.value = {
      type: 'success',
      message: `Periode ${formatPeriodLabel(target.tahun, target.bulan)} dibuka kembali ke DRAFT dan tercatat di audit_logs.`,
    }
    showReopenModal.value = false
    await refreshD10Only()
  } catch (err) {
    reopenModalError.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal membuka kembali periode rekonsiliasi.'
  } finally {
    reopenSaving.value = false
  }
}

const selectableMonths = computed(() => MONTH_OPTIONS.filter((m) => m.value !== null))
</script>

<template>
  <div class="space-y-6">
    <!-- Global Filter Bar -->
    <FilterBar :loading="loading" @refresh="loadData()" />

    <!-- Global Error Alert -->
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

    <!-- Jawaban Singkat D09 & D11 -->
    <NarrativeCard
      :narrative="apiNarrative"
      title="Jawaban Singkat — Analisis Biaya (D09) & LOS/Readmisi (D11)"
      subtitle="Tarif INA-CBG dan biaya SIMRS pada SEP yang dapat dibandingkan, serta indikator rawat inap"
      :loading="loading"
    />

    <!-- D09 Section: Cost Gap -->
    <section class="space-y-4">
      <div v-if="d09 && !loading" class="card-surface space-y-2 p-4">
        <p class="text-sm font-semibold text-slate-900">{{ formatInteger(d09.total_sep) }} SEP dapat dibandingkan</p>
        <p class="text-xs text-slate-600">
          Perbandingan memakai tarif INA-CBG dan biaya SIMRS yang sama-sama positif.
          <span v-if="costAsOf">Tanggal acuan {{ costAsOf }} WITA.</span>
        </p>
        <dl class="grid gap-3 text-sm sm:grid-cols-3">
          <div>
            <dt class="text-xs text-slate-600">Biaya ada, tarif belum tersedia</dt>
            <dd class="font-semibold">{{ formatInteger(d09.missing_tariff_sep) }} SEP · {{ formatRupiah(d09.cost_without_tariff) }}</dd>
          </div>
          <div>
            <dt class="text-xs text-slate-600">Tarif ada, biaya belum tersedia</dt>
            <dd class="font-semibold">{{ formatInteger(d09.missing_cost_sep) }} SEP · {{ formatRupiah(d09.tariff_without_cost) }}</dd>
          </div>
          <div>
            <dt class="text-xs text-slate-600">Tarif dan biaya belum tersedia</dt>
            <dd class="font-semibold">{{ formatInteger(d09.missing_both_sep) }} SEP</dd>
          </div>
        </dl>
      </div>
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          code="D09"
          label="Rasio Tarif vs Biaya RS"
          :value="d09?.cost_coverage_ratio_pct ?? null"
          format="percent"
          target-label="Tarif menutup biaya mulai 100%"
          :status="coverageStatus"
          :loading="loading"
        />
        <KpiCard
          code="D09"
          label="Margin Surplus / Defisit"
          :value="d09?.total_sep ? d09.total_cost_gap : null"
          format="rupiah"
          target-label="Tarif INA-CBG − biaya SIMRS"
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
          :value="d09?.total_sep ? d09.total_tarif_inacbg : null"
          format="rupiah"
          target-label="SEP yang dapat dibandingkan"
          :delta-text="d09 ? `${formatInteger(d09.total_sep)} SEP` : null"
          :loading="loading"
        />
        <KpiCard
          code="D09"
          label="Total Biaya SIMRS"
          :value="d09?.total_sep ? d09.total_biaya_riil_rs : null"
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
          <span class="badge-pill bg-clinical-50 text-clinical-700">D09 Cost Gap</span>
        </div>

        <BaseChart
          :option="d09ChartOption"
          :loading="loading"
          height="320px"
          empty-text="Belum ada SEP yang dapat dibandingkan pada filter ini."
          aria-label="Grafik batang horizontal D09 Cost Gap per SMF"
        />
        <CostClaimDetails
          v-if="!loading && costAsOf && d09?.by_case_group.length"
          :filters="appStore.filters"
          :as-of-date="costAsOf"
          :groups="d09.by_case_group"
          :can-view-claims="canViewCostClaims"
        />
      </div>

      <!-- Kontribusi Top-Up iDRG & Bobot KRIS (E-Klaim 5.10.x — Additive) -->
      <div class="card-surface print-avoid-break space-y-4 p-5">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 class="text-sm font-bold text-slate-900">
              Kontribusi Top-Up iDRG &amp; Bobot KRIS (E-Klaim 5.10.x)
            </h2>
            <p class="text-xs text-slate-500">
              Ringkasan nominal top-up iDRG (rupiah bulat) dan rata-rata bobot KRIS dari SEP yang telah tersinkron.
            </p>
          </div>
          <span class="badge-pill bg-tealcare-50 text-tealcare-700 ring-1 ring-teal-200">
            {{ formatInteger(eklaim510x?.total_synced_claims ?? 0) }} SEP Tersinkron
          </span>
        </div>

        <div
          v-if="!eklaim510x || eklaim510x.total_synced_claims === 0"
          class="rounded-lg border border-dashed border-slate-200 bg-slate-50/70 px-4 py-4 text-xs text-slate-600"
        >
          Belum ada data sinkronisasi E-Klaim 5.10.x untuk menghitung kontribusi top-up iDRG dan bobot KRIS pada filter ini.
        </div>

        <template v-else>
          <dl class="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <div class="rounded-lg border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
              <dt class="text-[11px] font-medium text-slate-600">Total Tarif Top-Up iDRG</dt>
              <dd class="mt-1 text-base font-bold tabular-nums text-slate-900">
                {{ formatRupiah(eklaim510x.topup_kris_summary.total_topup_tarif) }}
              </dd>
            </div>
            <div class="rounded-lg border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
              <dt class="text-[11px] font-medium text-slate-600">SEP dengan Top-Up</dt>
              <dd class="mt-1 text-base font-bold tabular-nums text-slate-900">
                {{ formatInteger(eklaim510x.topup_kris_summary.claims_with_topup) }}
                <span class="text-xs font-normal text-slate-500">SEP</span>
              </dd>
            </div>
            <div class="rounded-lg border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
              <dt class="text-[11px] font-medium text-slate-600">Rata-rata Cost Weight</dt>
              <dd class="mt-1 font-mono text-base font-bold tabular-nums text-slate-900">
                {{ formatWeight(eklaim510x.topup_kris_summary.avg_cost_weight) }}
              </dd>
            </div>
            <div class="rounded-lg border border-clinical-200 bg-clinical-50/60 px-3.5 py-2.5">
              <dt class="text-[11px] font-medium text-clinical-800">Rata-rata KRIS Cost Weight</dt>
              <dd class="mt-1 font-mono text-base font-bold tabular-nums text-clinical-900">
                {{ formatWeight(eklaim510x.topup_kris_summary.avg_kris_cost_weight) }}
              </dd>
            </div>
          </dl>

          <div
            v-if="eklaim510x.topup_kris_summary.by_smf.length > 0"
            class="overflow-x-auto rounded-lg border border-slate-200"
          >
            <table class="min-w-full divide-y divide-slate-200 text-xs">
              <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-600">
                <tr>
                  <th scope="col" class="px-3.5 py-2.5">SMF</th>
                  <th scope="col" class="px-3.5 py-2.5 text-right">SEP Top-Up</th>
                  <th scope="col" class="px-3.5 py-2.5 text-right">Total Tarif Top-Up</th>
                  <th scope="col" class="px-3.5 py-2.5 text-right">Avg Cost Weight</th>
                  <th scope="col" class="px-3.5 py-2.5 text-right">Avg KRIS CW</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
                <tr
                  v-for="row in eklaim510x.topup_kris_summary.by_smf"
                  :key="row.smf_code"
                  class="hover:bg-slate-50/70"
                >
                  <td class="px-3.5 py-2 font-semibold text-slate-900">{{ formatSmfLabel(row.smf_code) }}</td>
                  <td class="px-3.5 py-2 text-right tabular-nums">{{ formatInteger(row.claims_with_topup) }}</td>
                  <td class="px-3.5 py-2 text-right font-semibold tabular-nums text-slate-900">
                    {{ formatRupiah(row.total_topup_tarif) }}
                  </td>
                  <td class="px-3.5 py-2 text-right font-mono tabular-nums">{{ formatWeight(row.avg_cost_weight) }}</td>
                  <td class="px-3.5 py-2 text-right font-mono font-semibold tabular-nums text-clinical-800">
                    {{ formatWeight(row.avg_kris_cost_weight) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
      </div>
    </section>

    <!-- D11 Section: ALOS, LOS Panjang & Readmisi <= 30 Hari -->
    <p v-if="appStore.filters.jenis_rawat === 'RJ'" class="card-surface p-4 text-sm text-slate-600">
      D11 tersedia untuk Rawat Inap. Pilih Rawat Inap atau Semua Jenis Rawat untuk melihat indikatornya.
    </p>
    <section v-else class="space-y-4">
      <p class="text-xs text-slate-600">
        Readmisi mengikuti penanda SIMRS. Pada adapter Khanza, episode ditandai bila pasien masuk kembali 1–30 hari
        setelah episode rawat inap sebelumnya, termasuk kemungkinan masuk kembali terencana.
      </p>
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
          label="Episode Terdeteksi Readmisi"
          :value="d11?.tingkat_readmisi_30_pct ?? null"
          format="percent"
          target-label="Proporsi dari seluruh SEP rawat inap"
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
            <thead class="border-b border-slate-200/80 bg-slate-50/80 text-left table-th">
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
              <tr v-for="row in d11Rows" :key="row.smf_code" class="hover:bg-slate-50/70">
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
      <div v-if="!loading && costAsOf && d11?.total_ri && canViewCostClaims" class="card-surface p-4">
        <CostClaimDetails
          :filters="appStore.filters"
          :as-of-date="costAsOf"
          :long-los-threshold="longLosThreshold"
          :can-view-claims="canViewCostClaims"
        />
      </div>
    </section>

    <!-- D10 Rekonsiliasi & Piutang (Gelombang 3 — RBAC Guarded) -->
    <section v-if="authStore.canAccessD10()" class="space-y-4 print-page-break">
      <!-- D10 Section Header + Export CSV & Create Draft Actions -->
      <div class="card-surface print-avoid-break p-5">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="text-sm font-bold text-slate-900">
                D10 — Rekonsiliasi &amp; Piutang Klaim
              </h2>
              <span class="badge-pill bg-clinical-50 text-clinical-700 ring-1 ring-clinical-200">
                DRAFT → VERIFIED_KEU → APPROVED_CMX
              </span>
            </div>
            <p class="mt-1 text-xs text-slate-500">
              {{ d10PeriodLabel }} · Seluruh SMF dan jenis rawat
            </p>
          </div>

          <div class="no-print flex flex-wrap items-center gap-2">
            <template v-if="authStore.canExportFinancialCsv()">
              <button
                type="button"
                :disabled="exportingFile !== null"
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 shadow-sm transition-colors hover:bg-slate-50 disabled:opacity-60"
                @click="handleExport('reconciliations')"
              >
                <Download class="h-3.5 w-3.5 text-clinical-600" />
                <span>
                  {{ exportingFile === 'reconciliations' ? 'Mengunduh...' : 'Export CSV Rekonsiliasi' }}
                </span>
              </button>
              <button
                type="button"
                :disabled="exportingFile !== null"
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 shadow-sm transition-colors hover:bg-slate-50 disabled:opacity-60"
                @click="handleExport('claims-summary')"
              >
                <FileSpreadsheet class="h-3.5 w-3.5 text-emerald-600" />
                <span>
                  {{ exportingFile === 'claims-summary' ? 'Mengunduh...' : 'Ekspor Excel Rekap Klaim' }}
                </span>
              </button>
            </template>

            <button
              v-if="authStore.canManageReconciliationDraft()"
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700"
              @click="openCreateDraftModal()"
            >
              <Plus class="h-3.5 w-3.5" />
              <span>Buat Draft Rekonsiliasi</span>
            </button>
          </div>
        </div>

        <!-- Feedback Banner -->
        <div
          v-if="actionFeedback"
          role="status"
          class="no-print mt-4 flex items-center justify-between gap-2 rounded-lg border px-3.5 py-2.5 text-xs"
          :class="
            actionFeedback.type === 'success'
              ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
              : 'border-rose-200 bg-rose-50 text-rose-800'
          "
        >
          <div class="flex items-center gap-2">
            <CheckCircle2 v-if="actionFeedback.type === 'success'" class="h-4 w-4 shrink-0 text-emerald-600" />
            <AlertCircle v-else class="h-4 w-4 shrink-0 text-rose-600" />
            <span>{{ actionFeedback.message }}</span>
          </div>
          <button
            type="button"
            class="rounded p-0.5 hover:bg-black/5"
            aria-label="Tutup pesan"
            @click="actionFeedback = null"
          >
            <X class="h-3.5 w-3.5" />
          </button>
        </div>

        <!-- D10 Load Error -->
        <div
          v-if="d10ErrorMessage"
          role="alert"
          class="no-print mt-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-800"
        >
          <div class="flex items-center gap-2">
            <AlertCircle class="h-4 w-4 shrink-0 text-rose-600" />
            <span>{{ d10ErrorMessage }}</span>
          </div>
          <button
            type="button"
            class="inline-flex items-center gap-1 rounded-md border border-rose-300 bg-white px-2.5 py-1 font-semibold text-rose-700 hover:bg-rose-100"
            @click="refreshD10Only()"
          >
            <RefreshCw class="h-3 w-3" />
            Muat Ulang D10
          </button>
        </div>
      </div>

      <D10VKlaimSync
        v-if="authStore.canManageReconciliationDraft() || authStore.canInputKeuangan()"
        :initial-year="appStore.filters.tahun"
        :initial-month="appStore.filters.bulan"
        :can-apply="authStore.canManageReconciliationDraft()"
        :applying="applyingVKlaim"
        @apply="openDraftFromVKlaim"
      />

      <NarrativeCard
        v-if="d10Periods.length > 0 || d10Loading"
        :narrative="d10Narrative"
        title="Jawaban Singkat — Rekonsiliasi & Piutang Klaim (D10)"
        :loading="d10Loading"
      />

      <div v-if="d10 && !d10Loading && !d10ErrorMessage && d10Periods.length === 0" class="card-surface p-4 text-sm text-slate-600">
        Belum ada rekonsiliasi untuk {{ d10PeriodLabel }}.
      </div>

      <p v-if="d10Periods.some((period) => period.status !== 'APPROVED_CMX')" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-900">
        Ringkasan mencakup {{ formatInteger(d10Periods.filter((period) => period.status !== 'APPROVED_CMX').length) }} periode
        yang belum disetujui Casemix. Angka periode tersebut masih bersifat sementara.
      </p>

      <div v-if="d10Periods.length > 0 || d10Loading" class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-5">
        <KpiCard
          code="D10"
          label="Total Diajukan"
          :value="d10?.total_diajukan ?? null"
          format="rupiah"
          :delta-text="`${formatInteger(d10Periods.length)} periode tercatat`"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Pengajuan Menunggu BA"
          :value="d10?.menunggu_ba_nominal ?? null"
          format="rupiah"
          :delta-text="d10 ? `${formatInteger(d10.menunggu_ba_count)} periode` : null"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Disetujui Berita Acara"
          :value="d10HasBA ? d10?.total_disetujui_ba : null"
          format="rupiah"
          :delta-text="d10 && d10HasBA ? `Selisih periode ber-BA ${formatRupiah(d10.total_selisih_ba)}` : null"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Pembayaran Tercatat"
          :value="d10?.total_dibayar ?? null"
          format="rupiah"
          :target-label="d10?.rasio_realisasi_bayar_pct != null ? `${formatPercent(d10.rasio_realisasi_bayar_pct)} nilai BA terlunasi` : undefined"
          :status="d10RealisasiStatus"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Piutang Berdasarkan BA"
          :value="d10HasBA ? d10?.total_piutang : null"
          format="rupiah"
          :status="d10PiutangStatus"
          :target-label="d10 && d10HasBA ? `Belum jatuh tempo ${formatRupiah(d10.belum_jatuh_tempo_nominal)}` : undefined"
          :delta-text="d10 && d10HasBA ? `Lewat jatuh tempo ${formatRupiah(d10.overdue_piutang_nominal)}` : null"
          :delta-tone="d10 && d10.overdue_piutang_count > 0 ? 'negative' : 'neutral'"
          :loading="d10Loading"
        />
      </div>

      <p v-if="d10 && d10.total_kelebihan_bayar > 0" class="rounded-lg bg-amber-50 px-4 py-3 text-xs font-medium text-amber-900">
        Kelebihan bayar {{ formatRupiah(d10.total_kelebihan_bayar) }}
      </p>

      <!-- D10 ECharts Grouped Bar Chart -->
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="text-sm font-bold text-slate-900">
              D10 — Perbandingan Bulanan Diajukan vs Disetujui BA vs Dibayar ({{ appStore.filters.tahun }})
            </h3>
            <p class="text-xs text-slate-500">
              Memantau celah antara klaim yang diajukan, disetujui Berita Acara, dan dana yang telah cair.
            </p>
          </div>
          <span class="badge-pill bg-tealcare-50 text-tealcare-700">Rupiah Utuh (BIGINT)</span>
        </div>

        <BaseChart
          :option="d10ChartOption"
          :loading="d10Loading"
          height="300px"
          empty-text="Belum ada periode rekonsiliasi tercatat untuk filter yang dipilih."
          aria-label="Grafik batang berkelompok D10 Diajukan vs Disetujui BA vs Dibayar"
        />
      </div>

      <!-- D10 Interactive Workflow Table -->
      <div class="card-surface print-avoid-break overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-5 py-3.5">
          <div>
            <h3 class="text-sm font-bold text-slate-900">
              Daftar Periode Rekonsiliasi &amp; Alur Persetujuan (REG-015)
            </h3>
            <p class="text-xs text-slate-500">
              Setiap transisi status dicatat pada <code class="font-mono">audit_logs</code> secara immutable.
            </p>
          </div>
          <span class="text-xs font-medium text-slate-500">
            {{ formatInteger(d10Periods.length) }} periode
          </span>
        </div>

        <div class="overflow-x-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="border-b border-slate-200/80 bg-slate-50/80 text-left table-th">
              <tr>
                <th class="px-4 py-3">Periode</th>
                <th class="px-4 py-3">Status Persetujuan</th>
                <th class="px-4 py-3">Status Pembayaran</th>
                <th class="px-4 py-3">Tgl BA / Jatuh Tempo</th>
                <th class="px-4 py-3 text-right">Diajukan</th>
                <th class="px-4 py-3 text-right">Disetujui BA</th>
                <th class="px-4 py-3 text-right">Dibayar</th>
                <th class="px-4 py-3 text-right">Piutang</th>
                <th class="no-print px-4 py-3 text-right">Aksi Workflow</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="d10Periods.length === 0">
                <td colspan="9" class="px-4 py-8 text-center text-slate-500">
                  Belum ada data rekonsiliasi untuk tahun {{ appStore.filters.tahun }}.
                  <span v-if="authStore.canManageReconciliationDraft()">
                    Klik <strong>Buat Draft Rekonsiliasi</strong> untuk memulai.
                  </span>
                </td>
              </tr>
              <tr
                v-for="period in d10Periods"
                :key="period.id"
                class="hover:bg-slate-50/70"
                :class="period.is_overdue ? 'bg-rose-50/30' : ''"
              >
                <td class="px-4 py-3">
                  <div class="font-bold text-slate-900">
                    {{ formatPeriodLabel(period.tahun, period.bulan) }}
                  </div>
                  <div v-if="period.tgl_kirim" class="text-[11px] text-slate-500">
                    Kirim: {{ period.tgl_kirim }}
                  </div>
                </td>
                <td class="px-4 py-3">
                  <span class="badge-pill text-[10px] font-bold" :class="reconStatusMeta(period.status).badgeClass">
                    <Lock v-if="period.status === 'APPROVED_CMX'" class="h-3 w-3" />
                    <span>{{ reconStatusMeta(period.status).label }}</span>
                  </span>
                  <div
                    v-if="period.penjelasan_selisih"
                    class="mt-1 max-w-[200px] truncate text-[11px] text-slate-500"
                    :title="period.penjelasan_selisih"
                  >
                    Catatan: {{ period.penjelasan_selisih }}
                  </div>
                </td>
                <td class="px-4 py-3" :class="period.is_overdue ? 'font-semibold text-rose-700' : 'text-slate-700'">
                  {{ d10PaymentLabels[period.status_jatuh_tempo] ?? '—' }}
                  <div v-if="period.hari_terlambat > 0" class="text-[11px]">
                    {{ formatInteger(period.hari_terlambat) }} hari
                  </div>
                </td>
                <td class="px-4 py-3 tabular-nums">
                  <div>BA: <strong>{{ period.tgl_ba || '—' }}</strong></div>
                  <div class="text-[11px]" :class="period.is_overdue ? 'font-bold text-rose-700' : 'text-slate-500'">
                    JT: {{ period.tgl_jatuh_tempo || '—' }}
                  </div>
                  <div v-if="period.tgl_bayar" class="text-[11px] text-emerald-700">
                    Bayar: {{ period.tgl_bayar }}
                  </div>
                </td>
                <td class="px-4 py-3 text-right font-medium tabular-nums">
                  {{ formatRupiah(period.total_diajukan) }}
                </td>
                <td class="px-4 py-3 text-right tabular-nums">
                  <div class="font-semibold text-slate-900">{{ formatRupiah(period.tgl_ba ? period.total_disetujui_ba : null) }}</div>
                  <div
                    v-if="period.tgl_ba && period.selisih_ba !== 0"
                    class="text-[11px]"
                    :class="period.selisih_ba > 0 ? 'text-amber-700' : 'text-emerald-700'"
                  >
                    Selisih: {{ formatRupiah(period.selisih_ba) }}
                  </div>
                </td>
                <td class="px-4 py-3 text-right font-semibold text-tealcare-700 tabular-nums">
                  {{ formatRupiah(period.total_dibayar) }}
                </td>
                <td
                  class="px-4 py-3 text-right font-bold tabular-nums"
                  :class="period.is_overdue ? 'text-rose-700' : period.piutang > 0 ? 'text-amber-700' : 'text-emerald-700'"
                >
                  {{ formatRupiah(period.tgl_ba ? period.piutang : null) }}
                  <div v-if="period.kelebihan_bayar > 0" class="text-[11px] font-medium text-amber-800">
                    Lebih bayar {{ formatRupiah(period.kelebihan_bayar) }}
                  </div>
                </td>
                <td class="no-print px-4 py-3 text-right">
                  <div class="flex flex-wrap items-center justify-end gap-1.5">
                    <!-- Casemix: Edit Draft -->
                    <button
                      v-if="period.status === 'DRAFT' && authStore.canManageReconciliationDraft()"
                      type="button"
                      :disabled="busyRowId === period.id"
                      class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                      @click="openEditDraftModal(period)"
                    >
                      <Edit3 class="h-3 w-3" />
                      <span>Edit Draft</span>
                    </button>

                    <!-- Keuangan: Input Pembayaran & Verifikasi Keuangan -->
                    <button
                      v-if="period.status === 'DRAFT' && authStore.canInputKeuangan()"
                      type="button"
                      :disabled="busyRowId === period.id"
                      class="inline-flex items-center gap-1 rounded-md border border-sky-300 bg-sky-50 px-2.5 py-1 text-[11px] font-semibold text-sky-800 hover:bg-sky-100 disabled:opacity-50"
                      @click="openKeuanganModal(period)"
                    >
                      <Wallet class="h-3 w-3" />
                      <span>Input Bayar</span>
                    </button>

                    <button
                      v-if="period.status === 'DRAFT' && authStore.canInputKeuangan()"
                      type="button"
                      :disabled="busyRowId === period.id"
                      class="inline-flex items-center gap-1 rounded-md bg-sky-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-sky-700 disabled:opacity-50"
                      @click="handleVerifyKeuangan(period)"
                    >
                      <ShieldCheck class="h-3 w-3" />
                      <span>{{ busyRowId === period.id ? 'Memproses...' : 'Verifikasi Keuangan' }}</span>
                    </button>

                    <!-- Kepala Penjaminan: Approve & Closing -->
                    <button
                      v-if="period.status === 'VERIFIED_KEU' && authStore.canApproveReconciliation()"
                      type="button"
                      :disabled="busyRowId === period.id"
                      class="inline-flex items-center gap-1 rounded-md bg-emerald-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-emerald-700 disabled:opacity-50"
                      @click="handleApproveCasemix(period)"
                    >
                      <CheckCircle2 class="h-3 w-3" />
                      <span>{{ busyRowId === period.id ? 'Closing...' : 'Approve & Closing' }}</span>
                    </button>

                    <!-- Kepala Penjaminan: Reopen -->
                    <button
                      v-if="period.status === 'APPROVED_CMX' && authStore.canApproveReconciliation()"
                      type="button"
                      :disabled="busyRowId === period.id"
                      class="inline-flex items-center gap-1 rounded-md border border-amber-300 bg-amber-50 px-2.5 py-1 text-[11px] font-semibold text-amber-800 hover:bg-amber-100 disabled:opacity-50"
                      @click="openReopenModal(period)"
                    >
                      <RotateCcw class="h-3 w-3" />
                      <span>Buka Ulang</span>
                    </button>

                    <!-- Read-only indicator when no action available for current role/status -->
                    <span
                      v-if="
                        !(period.status === 'DRAFT' && authStore.canManageReconciliationDraft()) &&
                        !(period.status === 'DRAFT' && authStore.canInputKeuangan()) &&
                        !(period.status === 'VERIFIED_KEU' && authStore.canApproveReconciliation()) &&
                        !(period.status === 'APPROVED_CMX' && authStore.canApproveReconciliation())
                      "
                      class="text-[11px] text-slate-400"
                    >
                      {{ period.status === 'APPROVED_CMX' ? 'Terkunci' : 'Menunggu peran terkait' }}
                    </span>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- MODAL 1: Casemix Draft Rekonsiliasi (KEPALA_PENJAMINAN / VERIFIKATOR) -->
    <div
      v-if="showDraftModal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="draft-modal-title"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
    >
      <div class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl border border-slate-200/80 bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="draft-modal-title" class="text-sm font-bold text-slate-900">
              {{ editingReconId !== null ? 'Edit Draft Rekonsiliasi (Casemix)' : 'Buat Draft Rekonsiliasi Baru' }}
            </h3>
            <p class="text-xs text-slate-500">
              Hanya mengelola pengajuan &amp; Berita Acara. Input pembayaran diisi eksklusif oleh Bagian Keuangan.
            </p>
          </div>
          <button
            type="button"
            class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
            @click="showDraftModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="space-y-4 p-5 text-xs" @submit.prevent="submitDraftForm()">
          <div
            v-if="draftModalError"
            role="alert"
            class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800"
          >
            {{ draftModalError }}
          </div>

          <div v-if="draftLoadingDetail" class="py-4 text-center text-slate-500">
            Memuat rincian item rekonsiliasi...
          </div>

          <template v-else>
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label class="block">
                <span class="font-semibold text-slate-700">Tahun Pelayanan</span>
                <input
                  v-model.number="draftForm.tahun"
                  type="number"
                  min="2020"
                  max="2035"
                  required
                  :disabled="editingReconId !== null || draftFromVKlaim"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs disabled:bg-slate-100"
                />
              </label>

              <label class="block">
                <span class="font-semibold text-slate-700">Bulan Pelayanan</span>
                <select
                  v-model.number="draftForm.bulan_pelayanan"
                  required
                  :disabled="editingReconId !== null || draftFromVKlaim"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs disabled:bg-slate-100"
                >
                  <option v-for="m in selectableMonths" :key="String(m.value)" :value="m.value">
                    {{ m.label }}
                  </option>
                </select>
              </label>

              <label class="block">
                <span class="font-semibold text-slate-700">Tanggal Kirim Klaim</span>
                <input
                  v-model="draftForm.tgl_kirim"
                  type="date"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </label>

              <label class="block">
                <span class="font-semibold text-slate-700">Tanggal Berita Acara (BA)</span>
                <input
                  v-model="draftForm.tgl_ba"
                  type="date"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </label>
            </div>

            <!-- Rincian Item RI / RJ -->
            <div class="space-y-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5">
              <div class="flex items-center justify-between">
                <span class="font-bold text-slate-800">Rincian Item Rekonsiliasi (RI / RJ)</span>
                <button
                  type="button"
                  class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                  @click="addDraftItemRow()"
                >
                  <Plus class="h-3 w-3" />
                  Tambah Baris
                </button>
              </div>

              <div
                v-for="(item, idx) in draftForm.items"
                :key="idx"
                class="grid grid-cols-1 gap-2 rounded-lg border border-slate-200 bg-white p-3 sm:grid-cols-12"
              >
                <label class="sm:col-span-2">
                  <span class="text-[11px] font-medium text-slate-600">Jenis</span>
                  <select
                    v-model="item.jenis_rawat"
                    :disabled="(item.nilai_dibayar ?? 0) > 0"
                    class="mt-0.5 w-full rounded border border-slate-300 px-2 py-1.5 text-xs"
                  >
                    <option value="RI">RI</option>
                    <option value="RJ">RJ</option>
                  </select>
                </label>

                <label class="sm:col-span-3">
                  <span class="text-[11px] font-medium text-slate-600">No. BA</span>
                  <input
                    v-model="item.nomor_ba"
                    :readonly="(item.nilai_dibayar ?? 0) > 0"
                    type="text"
                    placeholder="BA-2027-01"
                    class="mt-0.5 w-full rounded border border-slate-300 px-2 py-1.5 text-xs"
                  />
                </label>

                <label class="sm:col-span-3">
                  <span class="text-[11px] font-medium text-slate-600">Nilai Diajukan (Rp)</span>
                  <input
                    v-model.number="item.nilai_diajukan"
                    type="number"
                    min="0"
                    step="1"
                    required
                    class="mt-0.5 w-full rounded border border-slate-300 px-2 py-1.5 text-xs tabular-nums"
                  />
                </label>

                <label class="sm:col-span-3">
                  <span class="text-[11px] font-medium text-slate-600">Disetujui BA (Rp)</span>
                  <input
                    v-model.number="item.nilai_disetujui_ba"
                    type="number"
                    min="0"
                    step="1"
                    required
                    class="mt-0.5 w-full rounded border border-slate-300 px-2 py-1.5 text-xs tabular-nums"
                  />
                </label>

                <div class="flex items-end justify-end sm:col-span-1">
                  <button
                    v-if="draftForm.items.length > 1 && !(item.nilai_dibayar ?? 0)"
                    type="button"
                    class="rounded p-1.5 text-rose-600 hover:bg-rose-50"
                    title="Hapus baris"
                    @click="removeDraftItemRow(idx)"
                  >
                    <X class="h-3.5 w-3.5" />
                  </button>
                </div>
                <p v-if="(item.nilai_dibayar ?? 0) > 0" class="text-[11px] text-slate-600 sm:col-span-12">
                  Pembayaran tercatat {{ formatRupiah(item.nilai_dibayar) }} · jenis rawat dan nomor BA terkunci
                </p>
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2 pt-1 text-[11px] text-slate-700">
                <span>Total Diajukan: <strong>{{ formatRupiah(draftTotalDiajukan) }}</strong></span>
                <span>Total Disetujui BA: <strong>{{ formatRupiah(draftTotalDisetujuiBa) }}</strong></span>
                <span :class="draftSelisihBa !== 0 ? 'font-bold text-amber-700' : 'text-emerald-700'">
                  Selisih BA: {{ formatRupiah(draftSelisihBa) }}
                </span>
              </div>
            </div>

            <label class="block">
              <span class="font-semibold text-slate-700">
                Penjelasan Selisih
                <span v-if="draftSelisihBa !== 0" class="text-rose-600">(Wajib ≥ 10 karakter sebelum verifikasi)</span>
              </span>
              <textarea
                v-model="draftForm.penjelasan_selisih"
                rows="3"
                placeholder="Jelaskan penyebab selisih antara nilai diajukan dan disetujui BA (tanpa identitas pasien / Zero PII)..."
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>
          </template>

          <div class="flex items-center justify-end gap-2 border-t border-slate-200 pt-4">
            <button
              type="button"
              class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showDraftModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="draftSaving || draftLoadingDetail"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ draftSaving ? 'Menyimpan...' : 'Simpan Draft' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL 2: Keuangan Payment Input (KEUANGAN ONLY) -->
    <div
      v-if="showKeuanganModal && keuanganTargetPeriod"
      role="dialog"
      aria-modal="true"
      aria-labelledby="keuangan-modal-title"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
    >
      <div class="max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-2xl border border-slate-200/80 bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="keuangan-modal-title" class="text-sm font-bold text-slate-900">
              Input Pembayaran Bagian Keuangan —
              {{ formatPeriodLabel(keuanganTargetPeriod.tahun, keuanganTargetPeriod.bulan) }}
            </h3>
            <p class="text-xs text-slate-500">
              Isi total kumulatif yang sudah diterima per rincian dan tanggal pembayaran terakhir.
            </p>
          </div>
          <button
            type="button"
            class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
            @click="showKeuanganModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="space-y-4 p-5 text-xs" @submit.prevent="submitKeuanganForm()">
          <div
            v-if="keuanganModalError"
            role="alert"
            class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800"
          >
            {{ keuanganModalError }}
          </div>

          <div v-if="keuanganLoadingDetail" class="py-4 text-center text-slate-500">
            Memuat rincian pembayaran...
          </div>

          <template v-else>
            <label class="block">
              <span class="font-semibold text-slate-700">Tanggal Pembayaran (Transfer BPJS)</span>
              <input
                v-model="keuanganForm.tgl_bayar"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>

            <div class="space-y-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3.5">
              <p class="font-bold text-slate-800">Rincian Realisasi Bayar per Item</p>
              <div
                v-for="(item, idx) in keuanganForm.items"
                :key="item.id ?? idx"
                class="grid grid-cols-1 gap-2 rounded-lg border border-slate-200 bg-white p-3 sm:grid-cols-3"
              >
                <div>
                  <span class="text-[11px] text-slate-500">Item ({{ item.jenis_rawat }})</span>
                  <div class="mt-0.5 font-semibold text-slate-800">
                    {{ item.nomor_ba || `Batch ${item.jenis_rawat}` }}
                  </div>
                </div>
                <div>
                  <span class="text-[11px] text-slate-500">Disetujui BA (Read-Only)</span>
                  <div class="mt-0.5 font-semibold text-slate-900 tabular-nums">
                    {{ formatRupiah(item.nilai_disetujui_ba) }}
                  </div>
                </div>
                <label>
                  <span class="text-[11px] font-semibold text-sky-800">Nilai Dibayar (Rp)</span>
                  <input
                    v-model.number="item.nilai_dibayar"
                    type="number"
                    min="0"
                    step="1"
                    required
                    class="mt-0.5 w-full rounded border border-sky-300 px-2 py-1.5 text-xs tabular-nums focus:border-sky-500"
                  />
                </label>
              </div>

              <div class="flex items-center justify-between pt-1 text-xs font-bold text-slate-900">
                <span>Total Dibayar (Otomatis):</span>
                <span class="text-tealcare-700 tabular-nums">{{ formatRupiah(keuanganTotalDibayar) }}</span>
              </div>
            </div>
          </template>

          <div class="flex items-center justify-end gap-2 border-t border-slate-200 pt-4">
            <button
              type="button"
              class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showKeuanganModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="keuanganSaving || keuanganLoadingDetail"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ keuanganSaving ? 'Menyimpan...' : 'Simpan Pembayaran' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL 3: Reopen Rekonsiliasi (KEPALA_PENJAMINAN ONLY, Reason >= 15 chars) -->
    <div
      v-if="showReopenModal && reopenTargetPeriod"
      role="dialog"
      aria-modal="true"
      aria-labelledby="reopen-modal-title"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
    >
      <div class="w-full max-w-md rounded-2xl border border-slate-200/80 bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="reopen-modal-title" class="text-sm font-bold text-slate-900">
              Buka Ulang Rekonsiliasi
            </h3>
            <p class="text-xs text-slate-500">
              {{ formatPeriodLabel(reopenTargetPeriod.tahun, reopenTargetPeriod.bulan) }} kembali ke Draft.
              Untuk pembayaran susulan, Keuangan memperbarui total yang diterima lalu melakukan verifikasi sebelum Casemix menyetujui kembali.
            </p>
          </div>
          <button
            type="button"
            class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
            @click="showReopenModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="space-y-4 p-5 text-xs" @submit.prevent="submitReopenForm()">
          <div
            v-if="reopenModalError"
            role="alert"
            class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800"
          >
            {{ reopenModalError }}
          </div>

          <label class="block">
            <span class="font-semibold text-slate-700">
              Alasan Buka Ulang <span class="text-rose-600">* (minimal 15 karakter)</span>
            </span>
            <textarea
              v-model="reopenReason"
              rows="3"
              required
              minlength="15"
              placeholder="Contoh: Koreksi Berita Acara susulan dari BPJS Kesehatan terkait batch susulan RI..."
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
            <span
              class="mt-1 block text-[11px]"
              :class="reopenReason.trim().length >= 15 ? 'text-emerald-700' : 'text-amber-700'"
            >
              {{ reopenReason.trim().length }} / 15 karakter minimum · Alasan dicatat permanen di audit_logs.
            </span>
          </label>

          <div class="flex items-center justify-end gap-2 border-t border-slate-200 pt-4">
            <button
              type="button"
              class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showReopenModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="reopenSaving || reopenReason.trim().length < 15"
              class="rounded-lg bg-amber-600 px-4 py-2 font-semibold text-white hover:bg-amber-700 disabled:opacity-60"
            >
              {{ reopenSaving ? 'Memproses...' : 'Konfirmasi Reopen' }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>
