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
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import {
  ApiError,
  approveCasemixReconciliation,
  createReconciliation,
  downloadCsvExport,
  fetchCostAnalysis,
  fetchReconciliationDashboard,
  getReconciliation,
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
  D11LosReadmisiData,
  JenisRawat,
  KpiTargetStatus,
  NarrativePayload,
  ReconciliationStatus,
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

const d10 = ref<D10Result | null>(null)
const d10Narrative = ref<NarrativePayload | null>(null)

const exportingCsv = ref<string | null>(null)
const busyRowId = ref<number | null>(null)

async function loadData(): Promise<void> {
  loading.value = true
  d10Loading.value = authStore.canAccessD10()
  errorMessage.value = null
  d10ErrorMessage.value = null

  try {
    const tasks: [
      Promise<Awaited<ReturnType<typeof fetchCostAnalysis>>>,
      Promise<Awaited<ReturnType<typeof fetchReconciliationDashboard>> | null>,
    ] = [
      fetchCostAnalysis(appStore.filters),
      authStore.canAccessD10()
        ? fetchReconciliationDashboard(appStore.filters)
        : Promise.resolve(null),
    ]

    const [costRes, reconRes] = await Promise.allSettled(tasks)

    if (costRes.status === 'fulfilled') {
      d09.value = costRes.value.d09
      d11.value = costRes.value.d11
      apiNarrative.value = costRes.value.narrative
    } else {
      const err = costRes.reason
      if (err instanceof ApiError) {
        errorMessage.value = `${err.message} (${err.code})`
      } else {
        errorMessage.value = 'Gagal memuat data Analisis Biaya (D09) & LOS/Readmisi (D11).'
      }
    }

    if (reconRes.status === 'fulfilled') {
      if (reconRes.value) {
        d10.value = reconRes.value.d10
        d10Narrative.value = reconRes.value.narrative
      } else {
        d10.value = null
        d10Narrative.value = null
      }
    } else if (authStore.canAccessD10()) {
      const err = reconRes.reason
      if (err instanceof ApiError) {
        d10ErrorMessage.value = `${err.message} (${err.code})`
      } else {
        d10ErrorMessage.value = 'Gagal memuat data Rekonsiliasi & Piutang (D10).'
      }
    }
  } finally {
    loading.value = false
    d10Loading.value = false
  }
}

async function refreshD10Only(): Promise<void> {
  if (!authStore.canAccessD10()) return
  d10Loading.value = true
  d10ErrorMessage.value = null
  try {
    const bundle = await fetchReconciliationDashboard(appStore.filters)
    d10.value = bundle.d10
    d10Narrative.value = bundle.narrative
  } catch (err) {
    if (err instanceof ApiError) {
      d10ErrorMessage.value = `${err.message} (${err.code})`
    } else {
      d10ErrorMessage.value = 'Gagal memuat ulang data Rekonsiliasi & Piutang (D10).'
    }
  } finally {
    d10Loading.value = false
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
  if (gap === null || gap === undefined) return 'NEUTRAL'
  return gap >= 0 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const longLosThreshold = computed(() => d11.value?.long_los_threshold_days ?? 10)

const sortedD09Rows = computed(() => {
  const rows = d09.value?.by_smf ?? []
  return [...rows].sort((a, b) => a.cost_gap - b.cost_gap)
})

const d11Rows = computed(() => d11.value?.by_smf ?? [])

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (apiNarrative.value) return apiNarrative.value
  if (!d09.value && !d11.value) return null

  const gap = d09.value?.total_cost_gap ?? 0
  const isDeficit = gap < 0
  const worstSmf = sortedD09Rows.value[0]

  const bullets: string[] = []
  if (d09.value) {
    bullets.push(
      `Rasio coverage Tarif INA-CBG terhadap Biaya Riil RS sebesar ${formatPercent(d09.value.cost_coverage_ratio_pct)} dengan margin ${isDeficit ? 'defisit' : 'surplus'} ${formatRupiah(gap)}.`,
    )
    if (worstSmf && worstSmf.cost_gap < 0) {
      bullets.push(
        `SMF dengan defisit terdalam: ${worstSmf.smf_label || formatSmfLabel(worstSmf.smf_code)} (${formatRupiah(worstSmf.cost_gap)} dari ${formatInteger(worstSmf.total_sep)} SEP).`,
      )
    }
  }
  if (d11.value) {
    bullets.push(
      `ALOS rawat inap ${formatDecimal(d11.value.alos, 'hari')}, proporsi LOS panjang (> ${longLosThreshold.value} hari) ${formatPercent(d11.value.proporsi_los_panjang_pct)}, dan tingkat readmisi ≤ 30 hari ${formatPercent(d11.value.tingkat_readmisi_30_pct)}.`,
    )
  }

  return {
    severity: isDeficit ? 'WARNING' : 'OK',
    headline: isDeficit
      ? `Total Cost Gap menunjukkan defisit ${formatRupiah(gap)} terhadap biaya riil rumah sakit.`
      : `Total Cost Gap berada pada posisi surplus ${formatRupiah(gap)} terhadap biaya riil rumah sakit.`,
    bullets,
  }
})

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

const d10PiutangStatus = computed<KpiTargetStatus>(() => {
  if (!d10.value) return 'NEUTRAL'
  if (d10.value.overdue_piutang_count > 0) return 'BELOW_TARGET'
  return d10.value.total_piutang === 0 ? 'ON_TARGET' : 'NEUTRAL'
})

const effectiveD10Narrative = computed<NarrativePayload | null>(() => {
  if (d10Narrative.value) return d10Narrative.value
  if (!d10.value) return null

  const r = d10.value
  const hasOverdue = r.overdue_piutang_count > 0
  return {
    severity: hasOverdue ? 'CRITICAL' : r.total_piutang > 0 ? 'WARNING' : 'OK',
    headline: hasOverdue
      ? `Terdapat ${formatInteger(r.overdue_piutang_count)} periode piutang lewat jatuh tempo senilai ${formatRupiah(r.overdue_piutang_nominal)}.`
      : `Realisasi pembayaran klaim BPJS mencapai ${formatPercent(r.rasio_realisasi_bayar_pct)} dari nilai Berita Acara.`,
    bullets: [
      `Total diajukan ${formatRupiah(r.total_diajukan)}, disetujui BA ${formatRupiah(r.total_disetujui_ba)} (selisih BA ${formatRupiah(r.total_selisih_ba)}).`,
      `Total dibayar Keuangan ${formatRupiah(r.total_dibayar)} dengan sisa piutang berjalan ${formatRupiah(r.total_piutang)}.`,
    ],
  }
})

function formatPeriodLabel(tahun: number, bulan: number): string {
  const m = SHORT_MONTH_LABELS[(bulan - 1 + 12) % 12] ?? `Bln ${bulan}`
  return `${m} ${tahun}`
}

function reconStatusMeta(status: ReconciliationStatus): { label: string; badgeClass: string } {
  if (status === 'APPROVED_CMX') {
    return {
      label: 'APPROVED_CMX (Closed)',
      badgeClass: 'bg-emerald-100 text-emerald-800 ring-1 ring-emerald-300',
    }
  }
  if (status === 'VERIFIED_KEU') {
    return {
      label: 'VERIFIED_KEU',
      badgeClass: 'bg-sky-100 text-sky-800 ring-1 ring-sky-300',
    }
  }
  return {
    label: 'DRAFT',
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
          `<div>Disetujui BA: <strong>${formatRupiah(p.total_disetujui_ba)}</strong></div>`,
          `<div>Dibayar: <strong>${formatRupiah(p.total_dibayar)}</strong></div>`,
          `<div>Selisih BA: <strong>${formatRupiah(p.selisih_ba)}</strong></div>`,
          `<div>Piutang Berjalan: <strong style="color:${p.is_overdue ? '#e11d48' : '#0f172a'}">${formatRupiah(p.piutang)}</strong>${p.is_overdue ? ' (LEWAT JATUH TEMPO)' : ''}</div>`,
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
        data: d10Periods.value.map((p) => p.total_disetujui_ba),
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

async function handleExportCsv(type: 'reconciliations' | 'claims-summary'): Promise<void> {
  exportingCsv.value = type
  actionFeedback.value = null
  const tahun = appStore.filters.tahun
  const bulanPart = appStore.filters.bulan ? `_b${String(appStore.filters.bulan).padStart(2, '0')}` : ''
  const endpoint =
    type === 'reconciliations' ? '/exports/reconciliations.csv' : '/exports/claims-summary.csv'
  const filename =
    type === 'reconciliations'
      ? `rekonsiliasi_piutang_${tahun}${bulanPart}.csv`
      : `rekap_klaim_${tahun}${bulanPart}.csv`

  try {
    await downloadCsvExport(endpoint, filename, {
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
          : 'Gagal mengunduh berkas CSV. Periksa koneksi atau izin peran Anda.',
    }
  } finally {
    exportingCsv.value = null
  }
}

// ---------------------------------------------------------------------------
// Workflow Modals: 1) Casemix Draft (Create / Edit)
// ---------------------------------------------------------------------------

interface DraftItemRow {
  id?: number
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
const draftSelisihBa = computed(() => draftTotalDiajukan.value - draftTotalDisetujuiBa.value)

function openCreateDraftModal(): void {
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
    draftForm.tahun = detail.tahun
    draftForm.bulan_pelayanan = detail.bulan_pelayanan ?? detail.bulan ?? period.bulan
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
      }))
    }
  } catch (err) {
    draftModalError.value =
      err instanceof ApiError
        ? `Gagal memuat rincian draft: ${err.message}`
        : 'Gagal memuat rincian item rekonsiliasi.'
  } finally {
    draftLoadingDetail.value = false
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
  if (draftForm.items.length <= 1) return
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
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Analisis Biaya (D09) & LOS/Readmisi (D11)"
      subtitle="Ringkasan margin tarif INA-CBG terhadap biaya riil RS, ALOS, dan readmisi 30 hari"
      :loading="loading"
    />

    <!-- D09 Section: Cost Gap -->
    <section class="space-y-4">
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          code="D09"
          label="Rasio Tarif vs Biaya RS"
          :value="d09?.cost_coverage_ratio_pct ?? null"
          format="percent"
          target-label="Target ≥ 100,00% (Surplus)"
          :status="coverageStatus"
          :loading="loading"
        />
        <KpiCard
          code="D09"
          label="Margin Surplus / Defisit"
          :value="d09?.total_cost_gap ?? null"
          format="rupiah"
          target-label="Tarif INA-CBG − Biaya Riil RS"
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
          :value="d09?.total_tarif_inacbg ?? null"
          format="rupiah"
          target-label="Rupiah utuh (BIGINT)"
          :delta-text="d09 ? `${formatInteger(d09.total_sep)} SEP` : null"
          :loading="loading"
        />
        <KpiCard
          code="D09"
          label="Total Biaya Riil RS"
          :value="d09?.total_biaya_riil_rs ?? null"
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
          empty-text="Belum ada data Cost Gap per SMF untuk filter yang dipilih."
          aria-label="Grafik batang horizontal D09 Cost Gap per SMF"
        />
      </div>
    </section>

    <!-- D11 Section: ALOS, LOS Panjang & Readmisi <= 30 Hari -->
    <section class="space-y-4">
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
          label="Tingkat Readmisi ≤ 30 Hari"
          :value="d11?.tingkat_readmisi_30_pct ?? null"
          format="percent"
          target-label="Kalkulasi SIMRS (Zero PII)"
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
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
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
              Pemisahan wewenang ketat: Casemix (<code class="font-mono">KEPALA_PENJAMINAN</code> /
              <code class="font-mono">VERIFIKATOR</code>) mengelola pengajuan &amp; BA; Bagian Keuangan
              (<code class="font-mono">KEUANGAN</code>) menginput pembayaran &amp; verifikasi;
              <code class="font-mono">KEPALA_PENJAMINAN</code> melakukan closing &amp; reopen.
            </p>
          </div>

          <div class="no-print flex flex-wrap items-center gap-2">
            <template v-if="authStore.canExportFinancialCsv()">
              <button
                type="button"
                :disabled="exportingCsv !== null"
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 shadow-sm transition-colors hover:bg-slate-50 disabled:opacity-60"
                @click="handleExportCsv('reconciliations')"
              >
                <Download class="h-3.5 w-3.5 text-clinical-600" />
                <span>
                  {{ exportingCsv === 'reconciliations' ? 'Mengunduh...' : 'Export CSV Rekonsiliasi' }}
                </span>
              </button>
              <button
                type="button"
                :disabled="exportingCsv !== null"
                class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 shadow-sm transition-colors hover:bg-slate-50 disabled:opacity-60"
                @click="handleExportCsv('claims-summary')"
              >
                <FileSpreadsheet class="h-3.5 w-3.5 text-emerald-600" />
                <span>
                  {{ exportingCsv === 'claims-summary' ? 'Mengunduh...' : 'Export CSV Rekap Klaim' }}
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

      <!-- D10 NarrativeCard -->
      <NarrativeCard
        :narrative="effectiveD10Narrative"
        title="Jawaban Singkat — Rekonsiliasi & Piutang Klaim (D10)"
        subtitle="Status realisasi pembayaran BPJS, selisih Berita Acara, dan piutang lewat jatuh tempo"
        :loading="d10Loading"
      />

      <!-- D10 KPI Cards -->
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-5">
        <KpiCard
          code="D10"
          label="Total Diajukan"
          :value="d10?.total_diajukan ?? null"
          format="rupiah"
          target-label="Pengajuan Casemix"
          :delta-text="`${formatInteger(d10Periods.length)} periode tercatat`"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Disetujui Berita Acara"
          :value="d10?.total_disetujui_ba ?? null"
          format="rupiah"
          target-label="Nilai BA BPJS"
          :delta-text="d10 ? `Selisih BA: ${formatRupiah(d10.total_selisih_ba)}` : null"
          :delta-tone="d10 && d10.total_selisih_ba > 0 ? 'negative' : 'neutral'"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Total Dibayar"
          :value="d10?.total_dibayar ?? null"
          format="rupiah"
          target-label="Realisasi Bagian Keuangan"
          delta-tone="positive"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Rasio Realisasi Bayar"
          :value="d10?.rasio_realisasi_bayar_pct ?? null"
          format="percent"
          target-label="Dibayar / Disetujui BA"
          :status="d10RealisasiStatus"
          :loading="d10Loading"
        />
        <KpiCard
          code="D10"
          label="Piutang Berjalan"
          :value="d10?.total_piutang ?? null"
          format="rupiah"
          target-label="Disetujui BA − Dibayar"
          :status="d10PiutangStatus"
          :delta-text="
            d10 && d10.overdue_piutang_count > 0
              ? `${formatInteger(d10.overdue_piutang_count)} overdue (${formatRupiahCompact(d10.overdue_piutang_nominal)})`
              : 'Tidak ada piutang overdue'
          "
          :delta-tone="d10 && d10.overdue_piutang_count > 0 ? 'negative' : 'positive'"
          :loading="d10Loading"
        />
      </div>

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
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-4 py-3">Periode</th>
                <th class="px-4 py-3">Status</th>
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
                <td colspan="8" class="px-4 py-8 text-center text-slate-500">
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
                <td class="px-4 py-3 tabular-nums">
                  <div>BA: <strong>{{ period.tgl_ba || '—' }}</strong></div>
                  <div class="text-[11px]" :class="period.is_overdue ? 'font-bold text-rose-700' : 'text-slate-500'">
                    JT: {{ period.tgl_jatuh_tempo || '—' }}
                    <span
                      v-if="period.is_overdue"
                      class="ml-1 inline-block rounded bg-rose-100 px-1.5 py-0.5 text-[10px] font-bold text-rose-800"
                    >
                      OVERDUE
                    </span>
                  </div>
                  <div v-if="period.tgl_bayar" class="text-[11px] text-emerald-700">
                    Bayar: {{ period.tgl_bayar }}
                  </div>
                </td>
                <td class="px-4 py-3 text-right font-medium tabular-nums">
                  {{ formatRupiah(period.total_diajukan) }}
                </td>
                <td class="px-4 py-3 text-right tabular-nums">
                  <div class="font-semibold text-slate-900">{{ formatRupiah(period.total_disetujui_ba) }}</div>
                  <div
                    v-if="period.selisih_ba !== 0"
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
                  {{ formatRupiah(period.piutang) }}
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
                      <span>Reopen</span>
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
      <div class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl bg-white shadow-xl">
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
                  :disabled="editingReconId !== null"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs disabled:bg-slate-100"
                />
              </label>

              <label class="block">
                <span class="font-semibold text-slate-700">Bulan Pelayanan</span>
                <select
                  v-model.number="draftForm.bulan_pelayanan"
                  required
                  :disabled="editingReconId !== null"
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
                    v-if="draftForm.items.length > 1"
                    type="button"
                    class="rounded p-1.5 text-rose-600 hover:bg-rose-50"
                    title="Hapus baris"
                    @click="removeDraftItemRow(idx)"
                  >
                    <X class="h-3.5 w-3.5" />
                  </button>
                </div>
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
      <div class="max-h-[90vh] w-full max-w-xl overflow-y-auto rounded-2xl bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="keuangan-modal-title" class="text-sm font-bold text-slate-900">
              Input Pembayaran Bagian Keuangan —
              {{ formatPeriodLabel(keuanganTargetPeriod.tahun, keuanganTargetPeriod.bulan) }}
            </h3>
            <p class="text-xs text-slate-500">
              Nilai Diajukan &amp; Disetujui BA bersifat baca-saja (domain Casemix). Isi realisasi bayar &amp; tanggal bayar.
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
              class="rounded-lg bg-sky-600 px-4 py-2 font-semibold text-white hover:bg-sky-700 disabled:opacity-60"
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
      <div class="w-full max-w-md rounded-2xl bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="reopen-modal-title" class="text-sm font-bold text-slate-900">
              Buka Kembali (Reopen) Rekonsiliasi
            </h3>
            <p class="text-xs text-slate-500">
              Periode {{ formatPeriodLabel(reopenTargetPeriod.tahun, reopenTargetPeriod.bulan) }} akan dikembalikan ke status <code class="font-mono">DRAFT</code>.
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
              Alasan Reopen <span class="text-rose-600">* (minimal 15 karakter)</span>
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
