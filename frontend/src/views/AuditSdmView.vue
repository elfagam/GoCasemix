<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import type { EChartsCoreOption } from 'echarts'
import {
  AlertCircle,
  ArrowRight,
  CheckCircle2,
  ClipboardList,
  Edit3,
  Plus,
  RefreshCw,
  ShieldAlert,
  Users,
  X,
} from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import {
  ApiError,
  createAuditFinding,
  createCoderWorkload,
  fetchAuditHrDashboard,
  fetchEKlaim510xSummary,
  listAuditFindings,
  updateAuditFinding,
} from '@/lib/api'
import {
  formatDecimal,
  formatInteger,
  formatRupiah,
  MONTH_OPTIONS,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  AuditFinding,
  AuditFindingKategori,
  AuditFindingStatus,
  AuditFindingSumber,
  CoderJenjang,
  D13Result,
  D14Result,
  EKlaim510xDashboardSummary,
  KpiTargetStatus,
  NarrativePayload,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const loading = ref(false)
const findingsLoading = ref(false)
const errorMessage = ref<string | null>(null)
const actionFeedback = ref<{ type: 'success' | 'error'; message: string } | null>(null)

const d13 = ref<D13Result | null>(null)
const d14 = ref<D14Result | null>(null)
const apiNarrative = ref<NarrativePayload | null>(null)
const findings = ref<AuditFinding[]>([])
const findingStatusFilter = ref<'ALL' | AuditFindingStatus>('ALL')
const eklaim510x = ref<EKlaim510xDashboardSummary | null>(null)
const eklaim510xLoading = ref(false)

const AUDIT_FLAG_LABELS: Record<string, string> = {
  AUDIT_TB_SITB: 'TB belum validasi SITB',
  AUDIT_IDRG_UNGROUPABLE: 'iDRG Ungroupable (36xxxxx)',
  AUDIT_UPGRADE_CLASS: 'Anomali Naik Kelas / Kelas 3',
  AUDIT_HD_DIALIZER_DARAH: 'HD Dializer / Kantong Darah',
  AUDIT_STROKE_ALTEPLASE: 'Stroke Alteplase (G-4-14)',
  AUDIT_NEONATE_APGAR: 'Neonatus APGAR belum lengkap',
  AUDIT_PERSALINAN_SHK: 'Persalinan / SHK belum lengkap',
}

function formatAuditFlagCodeLabel(code: string): string {
  return AUDIT_FLAG_LABELS[code] ?? code
}

function auditFlagBadgeClass(severity: string): string {
  const upper = severity.toUpperCase()
  if (upper === 'CRITICAL') return 'border-rose-200 bg-rose-50 text-rose-900'
  if (upper === 'WARNING') return 'border-amber-200 bg-amber-50 text-amber-950'
  return 'border-slate-200 bg-slate-50 text-slate-800'
}

const maxUngroupableCount = computed<number>(() => {
  const rows = eklaim510x.value?.ungroupable_pareto ?? []
  return rows.reduce((max, row) => (row.count > max ? row.count : max), 1)
})

const isKoderOnly = computed(() => authStore.role === 'KODER')
const canWrite = computed(() => authStore.canManageAuditSdm())
const selectableMonths = computed(() => MONTH_OPTIONS.filter((m) => m.value !== null))

const SUMBER_OPTIONS: Array<{ value: AuditFindingSumber; label: string }> = [
  { value: 'INTERNAL', label: 'Audit Internal' },
  { value: 'BPJS', label: 'BPJS Kesehatan' },
  { value: 'SPI', label: 'SPI Rumah Sakit' },
  { value: 'RED_FLAG', label: 'Red Flag / Sinyal Potensi Fraud' },
]

const KATEGORI_OPTIONS: Array<{ value: AuditFindingKategori; label: string }> = [
  { value: 'KODING', label: 'Koding' },
  { value: 'ADMINISTRASI', label: 'Administrasi' },
  { value: 'DOKUMENTASI', label: 'Dokumentasi' },
  { value: 'SINYAL_FRAUD', label: 'Sinyal Fraud' },
  { value: 'KEUANGAN', label: 'Keuangan' },
]

const STATUS_OPTIONS: Array<{ value: AuditFindingStatus; label: string }> = [
  { value: 'TERBUKA', label: 'Terbuka' },
  { value: 'PROSES', label: 'Dalam Proses' },
  { value: 'ESKALASI', label: 'Eskalasi' },
  { value: 'SELESAI', label: 'Selesai' },
]

const JENJANG_OPTIONS: Array<{ value: CoderJenjang; label: string }> = [
  { value: 'JUNIOR', label: 'Junior' },
  { value: 'MADYA', label: 'Madya' },
  { value: 'SENIOR', label: 'Senior' },
  { value: 'KOORDINATOR', label: 'Koordinator' },
]

const EKLAIM_AUTO_JENJANG = 'Koder E-Klaim'

function isAutoEklaimJenjang(jenjang: string | null | undefined): boolean {
  const normalized = (jenjang ?? '').trim().toLowerCase()
  return normalized === '' || normalized === 'koder e-klaim'
}

function formatJenjangLabel(jenjang: string | null | undefined): string {
  const trimmed = (jenjang ?? '').trim()
  if (!trimmed || trimmed.toLowerCase() === 'koder e-klaim') {
    return EKLAIM_AUTO_JENJANG
  }
  const map: Record<string, string> = {
    JUNIOR: 'Junior',
    MADYA: 'Madya',
    SENIOR: 'Senior',
    KOORDINATOR: 'Koordinator',
    LEAD: 'Lead',
  }
  return map[trimmed.toUpperCase()] ?? trimmed
}

function jenjangBadgeClass(jenjang: string | null | undefined): string {
  if (isAutoEklaimJenjang(jenjang)) {
    return 'bg-tealcare-50 text-tealcare-700 ring-1 ring-teal-200'
  }
  const upper = (jenjang ?? '').trim().toUpperCase()
  if (upper === 'KOORDINATOR' || upper === 'LEAD') {
    return 'bg-clinical-50 text-clinical-700 ring-1 ring-clinical-200'
  }
  if (upper === 'SENIOR') {
    return 'bg-slate-100 text-slate-800 ring-1 ring-slate-300'
  }
  return 'bg-slate-100 text-slate-700 ring-1 ring-slate-200'
}

function jenjangBadgeTitle(jenjang: string | null | undefined): string {
  if (isAutoEklaimJenjang(jenjang)) {
    return 'Disinkronkan otomatis dari E-Klaim (belum ada override jenjang manual)'
  }
  return 'Jenjang koder tercatat melalui input manual (DATA_KODER)'
}

function escapeTooltipHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function formatSumberLabel(sumber: string): string {
  const map: Record<string, string> = {
    INTERNAL: 'Internal',
    AUDIT_INTERNAL: 'Audit Internal',
    BPJS: 'BPJS',
    SPI: 'SPI',
    RED_FLAG: 'Red Flag',
    BPKP: 'BPKP',
    TIM_PK_JKN: 'Tim PK-JKN',
  }
  return map[sumber.toUpperCase()] ?? sumber
}

function findingStatusClass(status: AuditFindingStatus): string {
  if (status === 'SELESAI') return 'bg-emerald-100 text-emerald-800 ring-1 ring-emerald-300'
  if (status === 'ESKALASI') return 'bg-rose-100 text-rose-800 ring-1 ring-rose-300'
  if (status === 'PROSES') return 'bg-sky-100 text-sky-800 ring-1 ring-sky-300'
  return 'bg-amber-100 text-amber-800 ring-1 ring-amber-300'
}

async function loadData(): Promise<void> {
  loading.value = true
  findingsLoading.value = !isKoderOnly.value
  eklaim510xLoading.value = !isKoderOnly.value
  errorMessage.value = null

  try {
    const [dashRes, findingsRes, summary510xRes] = await Promise.allSettled([
      fetchAuditHrDashboard(appStore.filters),
      !isKoderOnly.value
        ? listAuditFindings({
            tahun: appStore.filters.tahun,
            bulan: appStore.filters.bulan ?? undefined,
          })
        : Promise.resolve([] as AuditFinding[]),
      !isKoderOnly.value
        ? fetchEKlaim510xSummary(appStore.filters)
        : Promise.resolve(null as EKlaim510xDashboardSummary | null),
    ])

    if (dashRes.status === 'fulfilled') {
      d13.value = dashRes.value.d13
      d14.value = dashRes.value.d14
      apiNarrative.value = dashRes.value.narrative
    } else {
      const err = dashRes.reason
      errorMessage.value =
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal memuat data Dashboard Audit (D13) & SDM Koder (D14).'
    }

    if (findingsRes.status === 'fulfilled') {
      findings.value = findingsRes.value
    } else {
      findings.value = []
    }

    eklaim510x.value = summary510xRes.status === 'fulfilled' ? summary510xRes.value : null
  } finally {
    loading.value = false
    findingsLoading.value = false
    eklaim510xLoading.value = false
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
// Narrative & KPI Status Computeds
// ---------------------------------------------------------------------------

const lewatTenggatStatus = computed<KpiTargetStatus>(() => {
  const val = d13.value?.lewat_tenggat_count
  if (val === null || val === undefined) return 'NEUTRAL'
  return val === 0 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const peringatanDiniStatus = computed<KpiTargetStatus>(() => {
  const val = d13.value?.peringatan_dini_count
  if (val === null || val === undefined) return 'NEUTRAL'
  return val === 0 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const hasManualOvertime = computed<boolean>(() => (d14.value?.total_jam_lembur ?? 0) > 0)

const peakCoderWorkload = computed(() => {
  const rows = d14.value?.by_koder ?? []
  if (rows.length === 0) return null
  return (
    [...rows].sort(
      (a, b) => (b.rata_total_berkas_per_hari ?? 0) - (a.rata_total_berkas_per_hari ?? 0),
    )[0] ?? null
  )
})

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (apiNarrative.value) return apiNarrative.value
  if (!d13.value && !d14.value) return null

  const bullets: string[] = []
  let severity: NarrativePayload['severity'] = 'OK'

  if (d13.value && !isKoderOnly.value) {
    if (d13.value.lewat_tenggat_count > 0) severity = 'CRITICAL'
    else if (d13.value.peringatan_dini_count > 0 || d13.value.terbuka_count > 0) severity = 'WARNING'

    bullets.push(
      `Terdapat ${formatInteger(d13.value.terbuka_count)} temuan audit terbuka (${formatInteger(d13.value.lewat_tenggat_count)} lewat tenggat, ${formatInteger(d13.value.peringatan_dini_count)} peringatan dini ≤ 14 hari) dengan nilai dampak terbuka ${formatRupiah(d13.value.total_nilai_dampak_terbuka)}.`,
    )
  }

  if (d14.value) {
    const busiest = peakCoderWorkload.value
    const overtimePart = hasManualOvertime.value
      ? `, dan ${formatDecimal(d14.value.total_jam_lembur, 'jam')} lembur (input SDM)`
      : ''
    bullets.push(
      `Produktivitas tim (${formatInteger(d14.value.total_koder)} koder): rata-rata ${formatDecimal(d14.value.rata_berkas_per_hari_tim, 'berkas/hari')} dari data riil E-Klaim, total ${formatInteger(d14.value.total_pending_dijawab)} pending dijawab${overtimePart}.`,
    )
    if (busiest) {
      const jenjangDesc = isAutoEklaimJenjang(busiest.jenjang)
        ? 'sinkron otomatis E-Klaim'
        : `jenjang ${formatJenjangLabel(busiest.jenjang)}`
      const overtimeSuffix =
        hasManualOvertime.value && busiest.jam_lembur > 0
          ? ` dengan ${formatDecimal(busiest.jam_lembur, 'jam')} lembur SDM`
          : ''
      bullets.push(
        `Puncak beban harian tercatat pada ${busiest.kode_koder} (${jenjangDesc}): ${formatDecimal(busiest.rata_total_berkas_per_hari, 'berkas/hari')}${overtimeSuffix}.`,
      )
    }
  }

  const headline =
    d13.value && d13.value.lewat_tenggat_count > 0 && !isKoderOnly.value
      ? `${formatInteger(d13.value.lewat_tenggat_count)} temuan audit telah melewati tenggat tindak lanjut dan memerlukan eskalasi segera.`
      : `Pemantauan Audit & SDM Koder periode ${appStore.filters.tahun} aktif dengan ${formatInteger(d14.value?.total_berkas ?? 0)} total berkas diproses.`

  return { severity, headline, bullets }
})

const hasAutoEklaimCoders = computed<boolean>(() =>
  (d14.value?.by_koder ?? []).some((row) => isAutoEklaimJenjang(row.jenjang)),
)

const filteredFindings = computed<AuditFinding[]>(() => {
  if (findingStatusFilter.value === 'ALL') return findings.value
  return findings.value.filter((f) => f.status === findingStatusFilter.value)
})

// ---------------------------------------------------------------------------
// Charts: D13 Bar per Sumber & D14 Dual-Axis Produktivitas Koder
// ---------------------------------------------------------------------------

const d13ChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = d13.value?.by_sumber ?? []
  if (rows.length === 0) return null

  const labels = rows.map((r) => formatSumberLabel(r.sumber))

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
          `<div style="font-weight:700;margin-bottom:4px">${formatSumberLabel(row.sumber)}</div>`,
          `<div>Total Temuan: <strong>${formatInteger(row.total)}</strong></div>`,
          `<div>Masih Terbuka: <strong style="color:#e11d48">${formatInteger(row.terbuka)}</strong></div>`,
          `<div>Nilai Dampak Terbuka: <strong>${formatRupiah(row.nilai_dampak_terbuka)}</strong></div>`,
        ].join('')
      },
    },
    legend: {
      bottom: 0,
      textStyle: { color: '#475569', fontSize: 11 },
    },
    grid: { top: 20, left: 42, right: 16, bottom: 44 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#475569', fontSize: 11 },
    },
    yAxis: {
      type: 'value',
      minInterval: 1,
      splitLine: { lineStyle: { color: '#f1f5f9' } },
      axisLabel: { color: '#64748b', fontSize: 11 },
    },
    series: [
      {
        name: 'Total Temuan',
        type: 'bar',
        barMaxWidth: 26,
        itemStyle: { color: '#64748b', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.total),
      },
      {
        name: 'Terbuka',
        type: 'bar',
        barMaxWidth: 26,
        itemStyle: { color: '#e11d48', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.terbuka),
      },
    ],
  }
})

const d14ChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = d14.value?.by_koder ?? []
  if (rows.length === 0) return null

  const labels = rows.map((r) => r.kode_koder)

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'cross' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = rows[first?.dataIndex ?? 0]
        if (!row) return ''
        const safeKode = escapeTooltipHtml(row.kode_koder)
        const safeJenjang = escapeTooltipHtml(formatJenjangLabel(row.jenjang))
        const jenjangHtml = isAutoEklaimJenjang(row.jenjang)
          ? `<span style="font-weight:600;color:#0f766e">(${safeJenjang} · Otomatis)</span>`
          : `<span style="font-weight:500;color:#475569">(${safeJenjang})</span>`
        const lines = [
          `<div style="font-weight:700;margin-bottom:4px">${safeKode} ${jenjangHtml}</div>`,
          `<div>Hari Kerja: <strong>${formatInteger(row.hari_kerja)} hari</strong></div>`,
          `<div>Berkas RI: <strong>${formatInteger(row.berkas_ri)}</strong> (${formatDecimal(row.rata_berkas_ri_per_hari, '/hr')})</div>`,
          `<div>Berkas RJ: <strong>${formatInteger(row.berkas_rj)}</strong> (${formatDecimal(row.rata_berkas_rj_per_hari, '/hr')})</div>`,
          `<div>Total Berkas: <strong>${formatInteger(row.total_berkas)}</strong></div>`,
          `<div>Rata-rata / Hari: <strong style="color:#d97706">${formatDecimal(row.rata_total_berkas_per_hari, 'berkas/hari')}</strong></div>`,
          `<div>Pending Dijawab: <strong>${formatInteger(row.pending_dijawab)}</strong></div>`,
        ]
        if (row.jam_lembur > 0) {
          lines.push(
            `<div>Jam Lembur (SDM): <strong style="color:#b45309">${formatDecimal(row.jam_lembur, 'jam')}</strong></div>`,
          )
        }
        return lines.join('')
      },
    },
    legend: {
      bottom: 0,
      textStyle: { color: '#475569', fontSize: 11 },
    },
    grid: { top: 28, left: 48, right: 54, bottom: 46 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLine: { lineStyle: { color: '#cbd5e1' } },
      axisLabel: { color: '#475569', fontSize: 11 },
    },
    yAxis: [
      {
        type: 'value',
        name: 'Berkas',
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { lineStyle: { color: '#f1f5f9' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
      },
      {
        type: 'value',
        name: 'Berkas / Hari',
        nameTextStyle: { color: '#64748b', fontSize: 11 },
        splitLine: { show: false },
        axisLabel: { color: '#64748b', fontSize: 11 },
      },
    ],
    series: [
      {
        name: 'Berkas RI',
        type: 'bar',
        stack: 'berkas',
        yAxisIndex: 0,
        barMaxWidth: 26,
        itemStyle: { color: '#0284c7' },
        data: rows.map((r) => r.berkas_ri),
      },
      {
        name: 'Berkas RJ',
        type: 'bar',
        stack: 'berkas',
        yAxisIndex: 0,
        barMaxWidth: 26,
        itemStyle: { color: '#0d9488', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.berkas_rj),
      },
      {
        name: 'Rata-rata / Hari',
        type: 'line',
        yAxisIndex: 1,
        smooth: true,
        symbolSize: 7,
        lineStyle: { width: 2.5, color: '#f59e0b' },
        itemStyle: { color: '#f59e0b' },
        data: rows.map((r) => r.rata_total_berkas_per_hari),
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// CRUD Modal 1: Create / Update Temuan Audit (D13)
// ---------------------------------------------------------------------------

const NIK_PATTERN = /\b\d{16}\b/

const showCreateFindingModal = ref(false)
const findingSaving = ref(false)
const findingModalError = ref<string | null>(null)

const createFindingForm = reactive({
  kode_temuan: '',
  tanggal: new Date().toISOString().slice(0, 10),
  sumber: 'INTERNAL' as AuditFindingSumber,
  kategori: 'KODING' as AuditFindingKategori,
  temuan: '',
  nilai_dampak: 0,
  pic: '',
  tenggat: '',
})

function openCreateFindingModal(): void {
  findingModalError.value = null
  const today = new Date()
  const due = new Date(today.getTime() + 14 * 86400 * 1000)
  createFindingForm.kode_temuan = `TMN-${appStore.filters.tahun}-${String(findings.value.length + 1).padStart(3, '0')}`
  createFindingForm.tanggal = today.toISOString().slice(0, 10)
  createFindingForm.sumber = 'INTERNAL'
  createFindingForm.kategori = 'KODING'
  createFindingForm.temuan = ''
  createFindingForm.nilai_dampak = 0
  createFindingForm.pic = ''
  createFindingForm.tenggat = due.toISOString().slice(0, 10)
  showCreateFindingModal.value = true
}

async function submitCreateFinding(): Promise<void> {
  findingModalError.value = null
  if (NIK_PATTERN.test(createFindingForm.temuan) || NIK_PATTERN.test(createFindingForm.pic)) {
    findingModalError.value =
      'Pelanggaran Zero PII (CKL-026): deskripsi temuan atau PIC dilarang memuat pola 16 digit NIK.'
    return
  }

  findingSaving.value = true
  try {
    await createAuditFinding({
      kode_temuan: createFindingForm.kode_temuan.trim(),
      tanggal: createFindingForm.tanggal,
      sumber: createFindingForm.sumber,
      kategori: createFindingForm.kategori,
      temuan: createFindingForm.temuan.trim(),
      nilai_dampak: Math.max(0, Math.round(Number(createFindingForm.nilai_dampak) || 0)),
      pic: createFindingForm.pic.trim(),
      tenggat: createFindingForm.tenggat,
      status: 'TERBUKA',
    })
    actionFeedback.value = {
      type: 'success',
      message: `Temuan audit ${createFindingForm.kode_temuan.trim()} berhasil ditambahkan.`,
    }
    showCreateFindingModal.value = false
    await loadData()
  } catch (err) {
    findingModalError.value =
      err instanceof ApiError ? `${err.message} (${err.code})` : 'Gagal menyimpan temuan audit.'
  } finally {
    findingSaving.value = false
  }
}

const showUpdateFindingModal = ref(false)
const updatingFinding = ref<AuditFinding | null>(null)
const updateFindingForm = reactive({
  status: 'PROSES' as AuditFindingStatus,
  tgl_selesai: '',
  pic: '',
  tenggat: '',
})

function openUpdateFindingModal(item: AuditFinding): void {
  updatingFinding.value = item
  findingModalError.value = null
  updateFindingForm.status = item.status
  updateFindingForm.tgl_selesai = item.tgl_selesai ?? ''
  updateFindingForm.pic = item.pic
  updateFindingForm.tenggat = item.tenggat
  showUpdateFindingModal.value = true
}

async function submitUpdateFinding(): Promise<void> {
  if (!updatingFinding.value) return
  findingModalError.value = null
  findingSaving.value = true
  try {
    await updateAuditFinding(updatingFinding.value.id, {
      status: updateFindingForm.status,
      tgl_selesai:
        updateFindingForm.status === 'SELESAI'
          ? updateFindingForm.tgl_selesai || new Date().toISOString().slice(0, 10)
          : null,
      pic: updateFindingForm.pic.trim(),
      tenggat: updateFindingForm.tenggat,
    })
    actionFeedback.value = {
      type: 'success',
      message: `Status temuan ${updatingFinding.value.kode_temuan} diperbarui menjadi ${updateFindingForm.status}.`,
    }
    showUpdateFindingModal.value = false
    await loadData()
  } catch (err) {
    findingModalError.value =
      err instanceof ApiError ? `${err.message} (${err.code})` : 'Gagal memperbarui status temuan.'
  } finally {
    findingSaving.value = false
  }
}

// ---------------------------------------------------------------------------
// CRUD Modal 2: Input Beban Kerja Koder (D14)
// ---------------------------------------------------------------------------

const showWorkloadModal = ref(false)
const workloadSaving = ref(false)
const workloadModalError = ref<string | null>(null)

const workloadForm = reactive({
  tahun: appStore.filters.tahun,
  bulan: appStore.filters.bulan ?? new Date().getMonth() + 1,
  kode_koder: '',
  jenjang: 'MADYA' as CoderJenjang,
  hari_kerja: 20,
  berkas_ri: 0,
  berkas_rj: 0,
  pending_dijawab: 0,
  jam_lembur: 0,
})

function openWorkloadModal(): void {
  workloadModalError.value = null
  workloadForm.tahun = appStore.filters.tahun
  workloadForm.bulan = appStore.filters.bulan ?? new Date().getMonth() + 1
  workloadForm.kode_koder = ''
  workloadForm.jenjang = 'MADYA'
  workloadForm.hari_kerja = 20
  workloadForm.berkas_ri = 0
  workloadForm.berkas_rj = 0
  workloadForm.pending_dijawab = 0
  workloadForm.jam_lembur = 0
  showWorkloadModal.value = true
}

async function submitWorkloadForm(): Promise<void> {
  workloadModalError.value = null
  if (!workloadForm.kode_koder.trim()) {
    workloadModalError.value = 'Kode Koder wajib diisi (contoh: KDR-01).'
    return
  }
  workloadSaving.value = true
  try {
    await createCoderWorkload({
      tahun: Number(workloadForm.tahun),
      bulan: Number(workloadForm.bulan),
      kode_koder: workloadForm.kode_koder.trim().toUpperCase(),
      jenjang: workloadForm.jenjang,
      hari_kerja: Math.max(1, Math.min(31, Math.round(Number(workloadForm.hari_kerja) || 1))),
      berkas_ri: Math.max(0, Math.round(Number(workloadForm.berkas_ri) || 0)),
      berkas_rj: Math.max(0, Math.round(Number(workloadForm.berkas_rj) || 0)),
      pending_dijawab: Math.max(0, Math.round(Number(workloadForm.pending_dijawab) || 0)),
      jam_lembur: Math.max(0, Number(workloadForm.jam_lembur) || 0),
    })
    actionFeedback.value = {
      type: 'success',
      message: `Beban kerja koder ${workloadForm.kode_koder.trim().toUpperCase()} berhasil disimpan.`,
    }
    showWorkloadModal.value = false
    await loadData()
  } catch (err) {
    workloadModalError.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal menyimpan beban kerja koder.'
  } finally {
    workloadSaving.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <!-- Global Filter Bar -->
    <FilterBar :loading="loading" @refresh="loadData()" />

    <!-- Error Alert -->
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

    <!-- Action Feedback -->
    <div
      v-if="actionFeedback"
      role="status"
      class="no-print flex items-center justify-between gap-2 rounded-xl border px-4 py-3 text-xs"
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

    <!-- Jawaban Singkat -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Audit Temuan (D13) &amp; Produktivitas Koder (D14)"
      subtitle="Ringkasan temuan audit terbuka/lewat tenggat, dampak finansial, serta produktivitas &amp; beban kerja harian koder"
      :loading="loading"
    />

    <!-- D13 Section: Temuan Audit & Sinyal Potensi Kecurangan -->
    <section v-if="!isKoderOnly" class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <ShieldAlert class="h-4 w-4 text-rose-600" />
          <h2 class="text-sm font-bold text-slate-900">
            D13 — Temuan Audit &amp; Sinyal Potensi Kecurangan (Zero PII)
          </h2>
        </div>
        <button
          v-if="canWrite"
          type="button"
          class="no-print inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700"
          @click="openCreateFindingModal()"
        >
          <Plus class="h-3.5 w-3.5" />
          <span>Tambah Temuan Audit</span>
        </button>
      </div>

      <!-- D13 KPI Cards -->
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          code="D13"
          label="Temuan Terbuka"
          :value="d13?.terbuka_count ?? null"
          format="integer"
          target-label="Status TERBUKA / PROSES / ESKALASI"
          :delta-text="
            d13
              ? `${formatInteger(d13.total_temuan)} total · ${formatInteger(d13.selesai_count)} selesai`
              : null
          "
          :loading="loading"
        />
        <KpiCard
          code="D13"
          label="Lewat Tenggat"
          :value="d13?.lewat_tenggat_count ?? null"
          format="integer"
          target-label="Target 0 temuan overdue"
          :status="lewatTenggatStatus"
          :delta-tone="lewatTenggatStatus === 'BELOW_TARGET' ? 'negative' : 'positive'"
          :loading="loading"
        />
        <KpiCard
          code="D13"
          label="Peringatan Dini (≤ 14 Hari)"
          :value="d13?.peringatan_dini_count ?? null"
          format="integer"
          target-label="Mendekati tenggat tindak lanjut"
          :status="peringatanDiniStatus"
          :loading="loading"
        />
        <KpiCard
          code="D13"
          label="Total Nilai Dampak Terbuka"
          :value="d13?.total_nilai_dampak_terbuka ?? null"
          format="rupiah"
          target-label="Akumulasi temuan belum selesai"
          :delta-tone="(d13?.total_nilai_dampak_terbuka ?? 0) > 0 ? 'negative' : 'positive'"
          :loading="loading"
        />
      </div>

      <!-- Panel Sinyal Risiko E-Klaim 5.10.x (D13) & Pareto Ungroupable (D14) -->
      <div class="card-surface print-avoid-break space-y-4 p-5">
        <div class="flex flex-wrap items-start justify-between gap-2">
          <div>
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="text-sm font-bold text-slate-900">
                Sinyal Risiko E-Klaim 5.10.x (D13) &amp; Pareto Ungroupable iDRG
              </h3>
              <span class="badge-pill bg-clinical-50 text-clinical-700 ring-1 ring-clinical-200">
                {{ formatInteger(eklaim510x?.total_synced_claims ?? 0) }} SEP Tersinkron
              </span>
            </div>
            <p class="mt-0.5 text-xs text-slate-500">
              Agregasi Zero-PII sinyal audit klinis 5.10.x (TB SITB, naik kelas, klinis) dan Pareto penyebab ungroupable
              <code class="font-mono">36xxxxx</code> untuk pembinaan koder (D14).
            </p>
          </div>
          <RouterLink
            v-if="authStore.canAccessRoute('koding-idrg')"
            to="/koding-idrg"
            class="no-print inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-semibold text-clinical-700 hover:border-clinical-300 hover:bg-clinical-50"
          >
            <span>Buka Koding &amp; iDRG</span>
            <ArrowRight class="h-3.5 w-3.5" aria-hidden="true" />
          </RouterLink>
        </div>

        <div v-if="eklaim510xLoading && !eklaim510x" class="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <div v-for="n in 4" :key="n" class="h-16 animate-pulse rounded-lg bg-slate-100" />
        </div>

        <div
          v-else-if="!eklaim510x || eklaim510x.total_synced_claims === 0"
          class="rounded-lg border border-dashed border-slate-200 bg-slate-50/70 px-4 py-4 text-xs text-slate-600"
        >
          Belum ada SEP tersinkron E-Klaim 5.10.x pada periode dan filter ini. Sinyal audit klinis dan Pareto
          <code class="font-mono">36xxxxx</code> akan muncul otomatis setelah sinkronisasi E-Klaim berjalan.
        </div>

        <template v-else>
          <!-- Severity & Risk Summary Strip (1-Click Drill-Down to /koding-idrg) -->
          <div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <component
              :is="authStore.canAccessRoute('koding-idrg') ? RouterLink : 'div'"
              :to="authStore.canAccessRoute('koding-idrg') ? { path: '/koding-idrg', query: { severity: 'CRITICAL' } } : undefined"
              aria-label="Lihat antrean SEP risiko CRITICAL di Koding dan iDRG"
              class="group block rounded-lg border border-rose-200 bg-rose-50/80 px-3.5 py-2.5 transition-all hover:border-rose-400 hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
            >
              <span class="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide text-rose-800">
                <span>Kritis (CRITICAL)</span>
                <ArrowRight v-if="authStore.canAccessRoute('koding-idrg')" class="h-3 w-3 opacity-60 transition-transform group-hover:translate-x-0.5 group-hover:opacity-100" aria-hidden="true" />
              </span>
              <strong class="mt-1 block text-lg font-bold tabular-nums text-rose-950">
                {{ formatInteger(eklaim510x.audit_flag_summary.critical_count) }}
              </strong>
            </component>

            <component
              :is="authStore.canAccessRoute('koding-idrg') ? RouterLink : 'div'"
              :to="authStore.canAccessRoute('koding-idrg') ? { path: '/koding-idrg', query: { severity: 'WARNING' } } : undefined"
              aria-label="Lihat antrean SEP risiko WARNING di Koding dan iDRG"
              class="group block rounded-lg border border-amber-200 bg-amber-50/80 px-3.5 py-2.5 transition-all hover:border-amber-400 hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
            >
              <span class="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wide text-amber-900">
                <span>Peringatan (WARNING)</span>
                <ArrowRight v-if="authStore.canAccessRoute('koding-idrg')" class="h-3 w-3 opacity-60 transition-transform group-hover:translate-x-0.5 group-hover:opacity-100" aria-hidden="true" />
              </span>
              <strong class="mt-1 block text-lg font-bold tabular-nums text-amber-950">
                {{ formatInteger(eklaim510x.audit_flag_summary.warning_count) }}
              </strong>
            </component>

            <component
              :is="authStore.canAccessRoute('koding-idrg') ? RouterLink : 'div'"
              :to="authStore.canAccessRoute('koding-idrg') ? { path: '/koding-idrg', query: { audit: 'AUDIT_TB_SITB' } } : undefined"
              aria-label="Lihat antrean SEP TB belum validasi SITB di Koding dan iDRG"
              class="group block rounded-lg border border-amber-200 bg-white px-3.5 py-2.5 transition-all hover:border-amber-400 hover:bg-amber-50/40 hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
            >
              <span class="flex items-center justify-between text-[11px] font-semibold text-slate-700">
                <span>TB Belum Validasi SITB</span>
                <ArrowRight v-if="authStore.canAccessRoute('koding-idrg')" class="h-3 w-3 text-slate-400 transition-transform group-hover:translate-x-0.5 group-hover:text-amber-700" aria-hidden="true" />
              </span>
              <strong class="mt-1 block text-lg font-bold tabular-nums" :class="eklaim510x.audit_flag_summary.tb_unvalidated_count > 0 ? 'text-amber-800' : 'text-emerald-700'">
                {{ formatInteger(eklaim510x.audit_flag_summary.tb_unvalidated_count) }}
              </strong>
            </component>

            <component
              :is="authStore.canAccessRoute('koding-idrg') ? RouterLink : 'div'"
              :to="authStore.canAccessRoute('koding-idrg') ? { path: '/koding-idrg', query: { audit: 'AUDIT_IDRG_UNGROUPABLE' } } : undefined"
              aria-label="Lihat antrean SEP iDRG Ungroupable di Koding dan iDRG"
              class="group block rounded-lg border border-rose-200 bg-white px-3.5 py-2.5 transition-all hover:border-rose-400 hover:bg-rose-50/40 hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
            >
              <span class="flex items-center justify-between text-[11px] font-semibold text-slate-700">
                <span>iDRG Ungroupable (36xxxxx)</span>
                <ArrowRight v-if="authStore.canAccessRoute('koding-idrg')" class="h-3 w-3 text-slate-400 transition-transform group-hover:translate-x-0.5 group-hover:text-rose-700" aria-hidden="true" />
              </span>
              <strong class="mt-1 block text-lg font-bold tabular-nums" :class="eklaim510x.ungroupable_total > 0 ? 'text-rose-700' : 'text-emerald-700'">
                {{ formatInteger(eklaim510x.ungroupable_total) }}
              </strong>
            </component>
          </div>

          <!-- Top Clinical Audit Flag Breakdown -->
          <div v-if="eklaim510x.audit_flag_summary.by_code.length > 0" class="space-y-1.5">
            <p class="text-[11px] font-semibold uppercase tracking-wide text-slate-500">
              Rincian Sinyal Audit Klinis Aktif (klik untuk lihat daftar SEP)
              <span v-if="eklaim510x.audit_flag_summary.info_count > 0" class="font-normal normal-case text-slate-500">
                (termasuk {{ formatInteger(eklaim510x.audit_flag_summary.info_count) }} INFO)
              </span>
            </p>
            <div class="flex flex-wrap gap-2">
              <component
                :is="authStore.canAccessRoute('koding-idrg') ? RouterLink : 'span'"
                v-for="flag in eklaim510x.audit_flag_summary.by_code"
                :key="flag.code"
                :to="authStore.canAccessRoute('koding-idrg') ? { path: '/koding-idrg', query: { audit: flag.code } } : undefined"
                class="inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition-all hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
                :class="auditFlagBadgeClass(flag.severity)"
              >
                <span>{{ formatAuditFlagCodeLabel(flag.code) }}</span>
                <strong class="tabular-nums">{{ formatInteger(flag.count) }}</strong>
                <ArrowRight v-if="authStore.canAccessRoute('koding-idrg')" class="h-3 w-3 opacity-60" aria-hidden="true" />
              </component>
            </div>
          </div>

          <!-- Pareto Penyebab Ungroupable iDRG (36xxxxx) -->
          <div class="space-y-2">
            <h4 class="text-xs font-bold text-slate-800">
              Pareto Penyebab Ungroupable iDRG (<code class="font-mono">36xxxxx</code>) — Fokus Pembinaan Koder
            </h4>
            <div
              v-if="eklaim510x.ungroupable_pareto.length === 0"
              class="rounded-lg border border-emerald-200 bg-emerald-50/60 px-3.5 py-2.5 text-xs font-medium text-emerald-900"
            >
              Tidak ditemukan kasus iDRG Ungroupable (36xxxxx) pada periode ini.
            </div>
            <div v-else class="overflow-x-auto rounded-lg border border-slate-200">
              <table class="min-w-full divide-y divide-slate-200 text-xs">
                <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-600">
                  <tr>
                    <th scope="col" class="px-3 py-2.5">Kode</th>
                    <th scope="col" class="px-3 py-2.5">Judul Resmi E-Klaim 5.10.x</th>
                    <th scope="col" class="px-3 py-2.5 text-right">Kasus</th>
                    <th scope="col" class="px-3 py-2.5">Rekomendasi Pembinaan</th>
                    <th v-if="authStore.canAccessRoute('koding-idrg')" scope="col" class="no-print px-3 py-2.5 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
                  <tr v-for="row in eklaim510x.ungroupable_pareto" :key="row.code" class="hover:bg-slate-50/70">
                    <td class="px-3 py-2 font-mono font-bold text-rose-800">
                      <RouterLink
                        v-if="authStore.canAccessRoute('koding-idrg')"
                        :to="{ path: '/koding-idrg', query: { ungroupable: row.code } }"
                        class="underline decoration-rose-300 underline-offset-2 hover:text-rose-950 hover:decoration-rose-600"
                      >
                        {{ row.code }}
                      </RouterLink>
                      <span v-else>{{ row.code }}</span>
                    </td>
                    <td class="px-3 py-2 font-semibold text-slate-900">{{ row.title }}</td>
                    <td class="px-3 py-2 text-right">
                      <div class="inline-flex flex-col items-end gap-1">
                        <span class="font-bold tabular-nums text-slate-900">{{ formatInteger(row.count) }}</span>
                        <div class="h-1.5 w-16 overflow-hidden rounded-full bg-rose-100">
                          <div
                            class="h-full rounded-full bg-rose-600"
                            :style="{ width: `${Math.max(12, Math.round((row.count / maxUngroupableCount) * 100))}%` }"
                          />
                        </div>
                      </div>
                    </td>
                    <td class="px-3 py-2 text-slate-700">{{ row.recommendation }}</td>
                    <td v-if="authStore.canAccessRoute('koding-idrg')" class="no-print px-3 py-2 text-right whitespace-nowrap">
                      <RouterLink
                        :to="{ path: '/koding-idrg', query: { ungroupable: row.code } }"
                        class="inline-flex items-center gap-1 rounded-md border border-clinical-200 bg-white px-2 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                      >
                        <span>Lihat SEP</span>
                        <ArrowRight class="h-3 w-3" aria-hidden="true" />
                      </RouterLink>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </template>
      </div>

      <!-- D13 Chart per Sumber -->
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="text-sm font-bold text-slate-900">
              Distribusi Temuan Audit per Sumber (INTERNAL / BPJS / SPI / RED_FLAG)
            </h3>
            <p class="text-xs text-slate-500">
              Perbandingan total temuan tercatat terhadap temuan yang masih terbuka berdasarkan sumber audit.
            </p>
          </div>
          <span class="badge-pill bg-rose-50 text-rose-700">D13 Sumber Audit</span>
        </div>

        <BaseChart
          :option="d13ChartOption"
          :loading="loading"
          height="270px"
          empty-text="Belum ada data temuan audit D13 untuk periode yang dipilih."
          aria-label="Grafik batang D13 Temuan Audit per Sumber"
        />
      </div>

      <!-- D13 Findings Table -->
      <div class="card-surface print-avoid-break overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-5 py-3.5">
          <div class="flex items-center gap-2">
            <ClipboardList class="h-4 w-4 text-slate-500" />
            <h3 class="text-sm font-bold text-slate-900">Daftar Temuan Audit (DATA_TEMUAN)</h3>
          </div>
          <div class="no-print flex items-center gap-2">
            <select
              v-model="findingStatusFilter"
              class="rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-xs text-slate-700"
              aria-label="Filter status temuan"
            >
              <option value="ALL">Semua Status</option>
              <option v-for="st in STATUS_OPTIONS" :key="st.value" :value="st.value">
                {{ st.label }}
              </option>
            </select>
          </div>
        </div>

        <div class="overflow-x-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-4 py-3">Kode / Tanggal</th>
                <th class="px-4 py-3">Sumber &amp; Kategori</th>
                <th class="px-4 py-3">Uraian Temuan (Zero PII)</th>
                <th class="px-4 py-3">PIC &amp; Tenggat</th>
                <th class="px-4 py-3 text-right">Nilai Dampak</th>
                <th class="px-4 py-3">Status</th>
                <th v-if="canWrite" class="no-print px-4 py-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="findingsLoading && findings.length === 0">
                <td :colspan="canWrite ? 7 : 6" class="px-4 py-6 text-center text-slate-500">
                  Memuat daftar temuan audit...
                </td>
              </tr>
              <tr v-else-if="filteredFindings.length === 0">
                <td :colspan="canWrite ? 7 : 6" class="px-4 py-6 text-center text-slate-500">
                  Belum ada temuan audit untuk filter yang dipilih.
                </td>
              </tr>
              <tr
                v-for="item in filteredFindings"
                :key="item.id"
                class="hover:bg-slate-50/70"
                :class="item.is_overdue && item.status !== 'SELESAI' ? 'bg-rose-50/30' : ''"
              >
                <td class="px-4 py-2.5">
                  <div class="font-mono font-bold text-slate-900">{{ item.kode_temuan }}</div>
                  <div class="text-[11px] text-slate-500">{{ item.tanggal }}</div>
                </td>
                <td class="px-4 py-2.5">
                  <div class="font-semibold text-slate-800">{{ formatSumberLabel(item.sumber) }}</div>
                  <div class="text-[11px] text-slate-500">{{ item.kategori }}</div>
                </td>
                <td class="max-w-xs px-4 py-2.5 text-slate-700">
                  <p class="line-clamp-2">{{ item.temuan }}</p>
                </td>
                <td class="px-4 py-2.5">
                  <div class="font-medium text-slate-800">{{ item.pic }}</div>
                  <div
                    class="text-[11px] tabular-nums"
                    :class="item.is_overdue && item.status !== 'SELESAI' ? 'font-bold text-rose-700' : 'text-slate-500'"
                  >
                    Tenggat: {{ item.tenggat }}
                  </div>
                </td>
                <td class="px-4 py-2.5 text-right font-semibold tabular-nums">
                  {{ formatRupiah(item.nilai_dampak) }}
                </td>
                <td class="px-4 py-2.5">
                  <span class="badge-pill text-[10px] font-bold" :class="findingStatusClass(item.status)">
                    {{ item.status }}
                  </span>
                  <div v-if="item.tgl_selesai" class="mt-0.5 text-[10px] text-emerald-700">
                    Selesai: {{ item.tgl_selesai }}
                  </div>
                </td>
                <td v-if="canWrite" class="no-print px-4 py-2.5 text-right">
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                    @click="openUpdateFindingModal(item)"
                  >
                    <Edit3 class="h-3 w-3" />
                    <span>Update</span>
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- D14 Section: Produktivitas & Beban Kerja Koder -->
    <section class="space-y-4 print-page-break">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <Users class="h-4 w-4 text-clinical-600" />
          <h2 class="text-sm font-bold text-slate-900">
            D14 — Produktivitas &amp; Beban Kerja Koder
          </h2>
          <span
            v-if="isKoderOnly"
            class="badge-pill bg-amber-50 text-amber-800 ring-1 ring-amber-200"
          >
            Isolasi Peran: Data Pribadi ({{ authStore.user?.kode_koder || authStore.user?.username }})
          </span>
        </div>
        <button
          v-if="canWrite"
          type="button"
          class="no-print inline-flex items-center gap-1.5 rounded-lg bg-tealcare-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-tealcare-700"
          @click="openWorkloadModal()"
        >
          <Plus class="h-3.5 w-3.5" />
          <span>Input Beban Kerja Koder</span>
        </button>
      </div>

      <!-- D14 KPI Cards -->
      <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <KpiCard
          code="D14"
          label="Total Koder Aktif"
          :value="d14?.total_koder ?? null"
          format="integer"
          target-label="Personel tercatat pada periode"
          :delta-text="d14 ? `${formatInteger(d14.total_berkas)} total berkas` : null"
          :loading="loading"
        />
        <KpiCard
          code="D14"
          label="Rata Berkas / Hari Tim"
          :value="d14?.rata_berkas_per_hari_tim ?? null"
          format="decimal"
          unit-suffix="berkas/hr"
          target-label="Gabungan RI + RJ per hari kerja"
          :delta-text="
            d14
              ? `RI: ${formatInteger(d14.total_berkas_ri)} · RJ: ${formatInteger(d14.total_berkas_rj)}`
              : null
          "
          :loading="loading"
        />
        <KpiCard
          code="D14"
          label="Total Pending Dijawab"
          :value="d14?.total_pending_dijawab ?? null"
          format="integer"
          target-label="Penyelesaian umpan balik BPJS"
          delta-tone="positive"
          :loading="loading"
        />
        <KpiCard
          code="D14"
          label="Puncak Beban Harian"
          :value="peakCoderWorkload?.rata_total_berkas_per_hari ?? null"
          format="decimal"
          unit-suffix="berkas/hr"
          :target-label="
            peakCoderWorkload
              ? `Koder: ${peakCoderWorkload.kode_koder} (${formatInteger(peakCoderWorkload.total_berkas)} berkas)`
              : 'Koder dengan beban harian tertinggi'
          "
          :delta-text="
            hasManualOvertime && d14
              ? `Lembur SDM: ${formatDecimal(d14.total_jam_lembur, 'jam')}`
              : null
          "
          :loading="loading"
        />
      </div>

      <!-- D14 Chart: Produktivitas per Koder (RI/RJ + Rata-rata Berkas/Hari) -->
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="text-sm font-bold text-slate-900">
              Produktivitas Berkas RI / RJ &amp; Rata-rata Harian per Koder
            </h3>
            <p class="text-xs text-slate-500">
              Bar RI &amp; RJ dengan garis Rata-rata Berkas/Hari (data riil E-Klaim).
            </p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">Dual-Axis ECharts</span>
        </div>

        <BaseChart
          :option="d14ChartOption"
          :loading="loading"
          height="300px"
          empty-text="Belum ada data beban kerja koder D14 untuk filter yang dipilih."
          aria-label="Grafik D14 Produktivitas Berkas RI RJ dan Rata-rata Berkas per Hari per Koder"
        />
      </div>

      <!-- D14 Table per Koder -->
      <div class="card-surface print-avoid-break overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 px-5 py-3.5">
          <h3 class="text-sm font-bold text-slate-900">Rincian Produktivitas &amp; Beban Kerja Koder (DATA_KODER)</h3>
          <span
            v-if="hasAutoEklaimCoders"
            class="badge-pill inline-flex items-center gap-1.5 bg-tealcare-50 text-[10px] font-semibold text-tealcare-700 ring-1 ring-teal-200"
          >
            <span class="h-1.5 w-1.5 rounded-full bg-tealcare-500" aria-hidden="true" />
            Sinkronisasi Otomatis E-Klaim Aktif
          </span>
        </div>
        <div class="overflow-x-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-4 py-3">Kode Koder</th>
                <th class="px-4 py-3">Jenjang</th>
                <th class="px-4 py-3 text-right">Hari Kerja</th>
                <th class="px-4 py-3 text-right">Berkas RI</th>
                <th class="px-4 py-3 text-right">Berkas RJ</th>
                <th class="px-4 py-3 text-right">Total Berkas</th>
                <th class="px-4 py-3 text-right">Rata / Hari</th>
                <th class="px-4 py-3 text-right">Pending Dijawab</th>
                <th v-if="hasManualOvertime" class="px-4 py-3 text-right">Jam Lembur</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="!d14 || d14.by_koder.length === 0">
                <td :colspan="hasManualOvertime ? 9 : 8" class="px-4 py-6 text-center text-slate-500">
                  Belum ada catatan produktivitas koder untuk filter yang dipilih.
                </td>
              </tr>
              <tr
                v-for="row in d14?.by_koder ?? []"
                :key="row.kode_koder"
                class="hover:bg-slate-50/70"
              >
                <td class="px-4 py-2.5 font-mono font-bold text-slate-900">{{ row.kode_koder }}</td>
                <td class="px-4 py-2.5">
                  <span
                    class="badge-pill inline-flex items-center gap-1.5 text-[10px] font-semibold"
                    :class="jenjangBadgeClass(row.jenjang)"
                    :title="jenjangBadgeTitle(row.jenjang)"
                  >
                    <span
                      v-if="isAutoEklaimJenjang(row.jenjang)"
                      class="h-1.5 w-1.5 rounded-full bg-tealcare-500"
                      aria-hidden="true"
                    />
                    {{ formatJenjangLabel(row.jenjang) }}
                  </span>
                </td>
                <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.hari_kerja) }}</td>
                <td class="px-4 py-2.5 text-right tabular-nums">
                  <div>{{ formatInteger(row.berkas_ri) }}</div>
                  <div class="text-[10px] text-slate-400">
                    {{ formatDecimal(row.rata_berkas_ri_per_hari, '/hr') }}
                  </div>
                </td>
                <td class="px-4 py-2.5 text-right tabular-nums">
                  <div>{{ formatInteger(row.berkas_rj) }}</div>
                  <div class="text-[10px] text-slate-400">
                    {{ formatDecimal(row.rata_berkas_rj_per_hari, '/hr') }}
                  </div>
                </td>
                <td class="px-4 py-2.5 text-right font-semibold text-slate-900 tabular-nums">
                  {{ formatInteger(row.total_berkas) }}
                </td>
                <td class="px-4 py-2.5 text-right font-bold text-clinical-700 tabular-nums">
                  {{ formatDecimal(row.rata_total_berkas_per_hari) }}
                </td>
                <td class="px-4 py-2.5 text-right tabular-nums">
                  {{ formatInteger(row.pending_dijawab) }}
                </td>
                <td
                  v-if="hasManualOvertime"
                  class="px-4 py-2.5 text-right font-semibold tabular-nums"
                  :class="
                    row.jam_lembur > 10
                      ? 'text-amber-700'
                      : row.jam_lembur > 0
                        ? 'text-slate-700'
                        : 'text-slate-400'
                  "
                >
                  {{ row.jam_lembur > 0 ? formatDecimal(row.jam_lembur, 'jam') : '—' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- Governance Note -->
    <section class="card-surface print-avoid-break p-4 text-xs text-slate-500">
      <strong class="text-slate-700">Tata Kelola &amp; Isolasi Peran (RBAC):</strong>
      Peran <code class="font-mono">KODER</code> hanya dapat melihat metrik produktivitas D14 miliknya sendiri,
      sedangkan <code class="font-mono">KEPALA_PENJAMINAN</code> dan <code class="font-mono">VERIFIKATOR</code>
      dapat mengelola temuan audit (D13) dan beban kerja koder (D14). Seluruh catatan bebas PII (Zero PII).
    </section>

    <!-- MODAL 1: Tambah Temuan Audit (D13) -->
    <div
      v-if="showCreateFindingModal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="create-finding-title"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
    >
      <div class="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="create-finding-title" class="text-sm font-bold text-slate-900">
              Tambah Temuan Audit / Sinyal Potensi Kecurangan
            </h3>
            <p class="text-xs text-slate-500">
              Dilarang memasukkan nama pasien, No. RM, atau NIK 16 digit (Zero PII).
            </p>
          </div>
          <button
            type="button"
            class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
            @click="showCreateFindingModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="space-y-3.5 p-5 text-xs" @submit.prevent="submitCreateFinding()">
          <div
            v-if="findingModalError"
            role="alert"
            class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800"
          >
            {{ findingModalError }}
          </div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label class="block">
              <span class="font-semibold text-slate-700">Kode Temuan *</span>
              <input
                v-model="createFindingForm.kode_temuan"
                type="text"
                required
                placeholder="TMN-2027-001"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs font-mono"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Tanggal Temuan *</span>
              <input
                v-model="createFindingForm.tanggal"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Sumber Audit *</span>
              <select
                v-model="createFindingForm.sumber"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="s in SUMBER_OPTIONS" :key="s.value" :value="s.value">
                  {{ s.label }}
                </option>
              </select>
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Kategori *</span>
              <select
                v-model="createFindingForm.kategori"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="k in KATEGORI_OPTIONS" :key="k.value" :value="k.value">
                  {{ k.label }}
                </option>
              </select>
            </label>
          </div>

          <label class="block">
            <span class="font-semibold text-slate-700">Uraian Temuan (Tanpa PII) *</span>
            <textarea
              v-model="createFindingForm.temuan"
              rows="3"
              required
              placeholder="Ringkasan temuan audit atau ketidaksesuaian koding/dokumentasi..."
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </label>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <label class="block">
              <span class="font-semibold text-slate-700">Nilai Dampak (Rp)</span>
              <input
                v-model.number="createFindingForm.nilai_dampak"
                type="number"
                min="0"
                step="1"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs tabular-nums"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">PIC Tindak Lanjut *</span>
              <input
                v-model="createFindingForm.pic"
                type="text"
                required
                placeholder="Koordinator Casemix"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Tenggat *</span>
              <input
                v-model="createFindingForm.tenggat"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>
          </div>

          <div class="flex items-center justify-end gap-2 border-t border-slate-200 pt-4">
            <button
              type="button"
              class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showCreateFindingModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="findingSaving"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ findingSaving ? 'Menyimpan...' : 'Simpan Temuan' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL 2: Update Status Temuan Audit -->
    <div
      v-if="showUpdateFindingModal && updatingFinding"
      role="dialog"
      aria-modal="true"
      aria-labelledby="update-finding-title"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
    >
      <div class="w-full max-w-md rounded-2xl bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="update-finding-title" class="text-sm font-bold text-slate-900">
              Update Tindak Lanjut — {{ updatingFinding.kode_temuan }}
            </h3>
            <p class="text-xs text-slate-500">{{ formatSumberLabel(updatingFinding.sumber) }} · {{ updatingFinding.kategori }}</p>
          </div>
          <button
            type="button"
            class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
            @click="showUpdateFindingModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="space-y-3.5 p-5 text-xs" @submit.prevent="submitUpdateFinding()">
          <div
            v-if="findingModalError"
            role="alert"
            class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800"
          >
            {{ findingModalError }}
          </div>

          <label class="block">
            <span class="font-semibold text-slate-700">Status Tindak Lanjut</span>
            <select
              v-model="updateFindingForm.status"
              required
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            >
              <option v-for="st in STATUS_OPTIONS" :key="st.value" :value="st.value">
                {{ st.label }}
              </option>
            </select>
          </label>

          <label v-if="updateFindingForm.status === 'SELESAI'" class="block">
            <span class="font-semibold text-slate-700">Tanggal Selesai</span>
            <input
              v-model="updateFindingForm.tgl_selesai"
              type="date"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </label>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label class="block">
              <span class="font-semibold text-slate-700">PIC</span>
              <input
                v-model="updateFindingForm.pic"
                type="text"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Tenggat</span>
              <input
                v-model="updateFindingForm.tenggat"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>
          </div>

          <div class="flex items-center justify-end gap-2 border-t border-slate-200 pt-4">
            <button
              type="button"
              class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showUpdateFindingModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="findingSaving"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ findingSaving ? 'Menyimpan...' : 'Simpan Perubahan' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- MODAL 3: Input Beban Kerja Koder (D14) -->
    <div
      v-if="showWorkloadModal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="workload-modal-title"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
    >
      <div class="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="workload-modal-title" class="text-sm font-bold text-slate-900">
              Input Beban Kerja &amp; Produktivitas Koder (D14)
            </h3>
            <p class="text-xs text-slate-500">
              Catat berkas RI/RJ bulanan, hari kerja efektif, pending dijawab, serta jam lembur (opsional).
            </p>
          </div>
          <button
            type="button"
            class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
            @click="showWorkloadModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="space-y-3.5 p-5 text-xs" @submit.prevent="submitWorkloadForm()">
          <div
            v-if="workloadModalError"
            role="alert"
            class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800"
          >
            {{ workloadModalError }}
          </div>

          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label class="block">
              <span class="font-semibold text-slate-700">Tahun *</span>
              <input
                v-model.number="workloadForm.tahun"
                type="number"
                min="2020"
                max="2035"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Bulan *</span>
              <select
                v-model.number="workloadForm.bulan"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="m in selectableMonths" :key="String(m.value)" :value="m.value">
                  {{ m.label }}
                </option>
              </select>
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Kode Koder *</span>
              <input
                v-model="workloadForm.kode_koder"
                type="text"
                required
                placeholder="KDR-01"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs font-mono uppercase"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Jenjang Koder *</span>
              <select
                v-model="workloadForm.jenjang"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="j in JENJANG_OPTIONS" :key="j.value" :value="j.value">
                  {{ j.label }}
                </option>
              </select>
            </label>
          </div>

          <div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <label class="block">
              <span class="font-semibold text-slate-700">Hari Kerja (1–31) *</span>
              <input
                v-model.number="workloadForm.hari_kerja"
                type="number"
                min="1"
                max="31"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs tabular-nums"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Berkas RI *</span>
              <input
                v-model.number="workloadForm.berkas_ri"
                type="number"
                min="0"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs tabular-nums"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Berkas RJ *</span>
              <input
                v-model.number="workloadForm.berkas_rj"
                type="number"
                min="0"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs tabular-nums"
              />
            </label>
            <label class="block">
              <span class="font-semibold text-slate-700">Pending Dijawab</span>
              <input
                v-model.number="workloadForm.pending_dijawab"
                type="number"
                min="0"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs tabular-nums"
              />
            </label>
            <label class="block sm:col-span-2">
              <span class="font-semibold text-slate-700">Jam Lembur (Opsional — Input SDM)</span>
              <input
                v-model.number="workloadForm.jam_lembur"
                type="number"
                min="0"
                step="0.25"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs tabular-nums"
              />
              <span class="mt-1 block text-[11px] text-slate-400">
                Hanya ditampilkan di tabel jika diisi (&gt; 0).
              </span>
            </label>
          </div>

          <div class="flex items-center justify-end gap-2 border-t border-slate-200 pt-4">
            <button
              type="button"
              class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showWorkloadModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="workloadSaving"
              class="rounded-lg bg-tealcare-600 px-4 py-2 font-semibold text-white hover:bg-tealcare-700 disabled:opacity-60"
            >
              {{ workloadSaving ? 'Menyimpan...' : 'Simpan Beban Kerja' }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>
