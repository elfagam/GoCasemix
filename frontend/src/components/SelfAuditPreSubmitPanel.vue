<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import {
  AlertCircle,
  CheckCircle2,
  ClipboardCheck,
  Download,
  Edit3,
  FileSpreadsheet,
  HeartHandshake,
  Plus,
  RefreshCw,
  Search,
  Upload,
  X,
} from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import XlsxImportModal from '@/components/XlsxImportModal.vue'
import {
  ApiError,
  createSelfAudit,
  downloadSelfAuditsTemplateXlsx,
  exportSelfAuditsXlsx,
  fetchSelfAuditSummary,
  importSelfAuditsXlsx,
  listSelfAudits,
  searchPendingClaims,
  updateSelfAudit,
} from '@/lib/api'
import {
  formatDecimal,
  formatInteger,
  formatPercent,
  formatSmfLabel,
  witaInputDateTime,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  CodingSelfAudit,
  PendingClaimOption,
  RoleCode,
  SelfAuditAnswer,
  SelfAuditCheckKey,
  SelfAuditStatus,
  SelfAuditSummary,
  XlsxImportResult,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const WRITE_ROLES: ReadonlySet<RoleCode> = new Set([
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])
const EXPORT_ROLES: ReadonlySet<RoleCode> = new Set([
  'DIREKSI',
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])

const canWrite = computed<boolean>(() =>
  authStore.role ? WRITE_ROLES.has(authStore.role) : false,
)
const canExport = computed<boolean>(() =>
  authStore.role ? EXPORT_ROLES.has(authStore.role) : false,
)

interface CheckItemMeta {
  key: SelfAuditCheckKey
  number: number
  shortLabel: string
  title: string
  hint: string
}

const CHECK_ITEMS: ReadonlyArray<CheckItemMeta> = [
  {
    key: 'cek_du_konsisten',
    number: 1,
    shortLabel: '1. DU Konsisten',
    title: 'Diagnosis Utama (DU) konsisten dengan resume & sebab utama dirawat',
    hint: 'Pastikan DU mencerminkan kondisi utama yang menjadi alasan perawatan, bukan gejala semata.',
  },
  {
    key: 'cek_ds_berbukti',
    number: 2,
    shortLabel: '2. DS Berbukti',
    title: 'Diagnosis Sekunder (DS) didukung bukti klinis, terapi, atau penunjang',
    hint: 'Setiap DS yang dikode memiliki jejak evaluasi, terapi, atau pemeriksaan penunjang di rekam medis.',
  },
  {
    key: 'cek_ds_tidak_terlewat',
    number: 3,
    shortLabel: '3. DS Tidak Terlewat',
    title: 'Tidak ada Diagnosis Sekunder relevan yang terlewat',
    hint: 'Komorbiditas/komplikasi yang memengaruhi tatalaksana atau LOS sudah teridentifikasi.',
  },
  {
    key: 'cek_spesifik_query',
    number: 4,
    shortLabel: '4. Spesifik / Query',
    title: 'Diagnosis sudah spesifik atau sudah diklarifikasi via Query DPJP',
    hint: 'Hindari kode tidak spesifik (.9) bila dokumentasi atau klarifikasi DPJP memungkinkan spesifikasi.',
  },
  {
    key: 'cek_kamus_im_benar',
    number: 5,
    shortLabel: '5. Kamus IM / Aturan',
    title: 'Penggunaan Kamus IM & aturan koding (ICD-10/ICD-9-CM/iDRG) sesuai',
    hint: 'Ikuti kombinasi kode, dagger-asterisk, dan pedoman Kamus IM RS terbaru.',
  },
  {
    key: 'cek_prosedur_sesuai',
    number: 6,
    shortLabel: '6. Prosedur Sesuai',
    title: 'Prosedur/tindakan sesuai laporan operasi atau laporan tindakan',
    hint: 'Semua prosedur signifikan terkode akurat sesuai laporan tindakan resmi yang ditandatangani.',
  },
  {
    key: 'cek_berkas_lengkap',
    number: 7,
    shortLabel: '7. Berkas Lengkap',
    title: 'Berkas pendukung utama lengkap sebelum kirim klaim',
    hint: 'Resume medis bertanda tangan, hasil lab/radiologi, laporan OP/tindakan, dan SEP lengkap.',
  },
  {
    key: 'cek_grouper_wajar',
    number: 8,
    shortLabel: '8. Grouper Wajar',
    title: 'Hasil grouper wajar terhadap gambaran klinis pasien',
    hint: 'Lakukan sanity check apakah grup & severity masuk akal secara klinis sebelum submit.',
  },
]

const ANSWER_OPTIONS: ReadonlyArray<{ value: SelfAuditAnswer; label: string }> = [
  { value: 'YA', label: 'Ya' },
  { value: 'TIDAK', label: 'Tidak' },
  { value: 'NA', label: 'N/A' },
]

function todayIso(): string {
  return witaInputDateTime().slice(0, 10)
}

const loading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)
const downloadingTemplate = ref(false)
const exportingXlsx = ref(false)

const records = ref<CodingSelfAudit[]>([])
const summary = ref<SelfAuditSummary | null>(null)

// Table Filters
const searchQuery = ref('')
const statusFilter = ref<'ALL' | 'SIAP_KIRIM' | 'PERLU_PERBAIKAN' | 'DRAFT'>('ALL')
const findingFilter = ref<'ALL' | 'WITH_FINDINGS' | 'ZERO_FINDINGS'>('ALL')

// Modals
const showFormModal = ref(false)
const showImportModal = ref(false)
const editingRecord = ref<CodingSelfAudit | null>(null)
const submitting = ref(false)
const formError = ref<string | null>(null)
const statusManuallyTouched = ref(false)

// SEP Autocomplete state
const sepSuggestions = ref<PendingClaimOption[]>([])
const showSepDropdown = ref(false)
const searchingSep = ref(false)
let sepAbortController: AbortController | undefined
let sepDebounceTimer: ReturnType<typeof setTimeout> | undefined

const form = reactive({
  no_sep: '',
  tgl_audit: todayIso(),
  smf_code: '',
  kode_koder: '',
  auditor_name: '',
  cek_du_konsisten: 'YA' as SelfAuditAnswer,
  cek_ds_berbukti: 'YA' as SelfAuditAnswer,
  cek_ds_tidak_terlewat: 'YA' as SelfAuditAnswer,
  cek_spesifik_query: 'YA' as SelfAuditAnswer,
  cek_kamus_im_benar: 'YA' as SelfAuditAnswer,
  cek_prosedur_sesuai: 'YA' as SelfAuditAnswer,
  cek_berkas_lengkap: 'YA' as SelfAuditAnswer,
  cek_grouper_wajar: 'YA' as SelfAuditAnswer,
  status_pre_submit: 'SIAP_KIRIM' as SelfAuditStatus,
  catatan_pembelajaran: '',
})

const liveJumlahTemuan = computed<number>(() =>
  CHECK_ITEMS.reduce((acc, item) => acc + (form[item.key] === 'TIDAK' ? 1 : 0), 0),
)

const liveCheckedCount = computed<number>(() =>
  CHECK_ITEMS.reduce((acc, item) => acc + (form[item.key] !== 'NA' ? 1 : 0), 0),
)

watch(liveJumlahTemuan, (count) => {
  if (!statusManuallyTouched.value) {
    form.status_pre_submit = count > 0 ? 'PERLU_PERBAIKAN' : 'SIAP_KIRIM'
  }
})

async function loadData(): Promise<void> {
  loading.value = true
  errorMessage.value = null
  try {
    const query = {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      smf_code: appStore.filters.smf_code || undefined,
    }
    const [listRes, summaryRes] = await Promise.all([
      listSelfAudits(query),
      fetchSelfAuditSummary(appStore.filters),
    ])
    records.value = listRes
    summary.value = summaryRes
  } catch (err) {
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat data Self-Audit 8 Butir Pre-Submit dari server.'
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => [
    appStore.filters.tahun,
    appStore.filters.bulan,
    appStore.filters.smf_code,
  ],
  () => {
    void loadData()
  },
)

onMounted(() => {
  void loadData()
})

onBeforeUnmount(() => {
  sepAbortController?.abort()
  if (sepDebounceTimer) clearTimeout(sepDebounceTimer)
})

// Filtered register rows
const filteredRecords = computed<CodingSelfAudit[]>(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return records.value.filter((rec) => {
    if (statusFilter.value !== 'ALL') {
      const normalizedStatus = normalizeDisplayStatus(rec.status_pre_submit)
      if (normalizedStatus !== statusFilter.value) return false
    }
    if (findingFilter.value === 'WITH_FINDINGS' && rec.jumlah_temuan <= 0) return false
    if (findingFilter.value === 'ZERO_FINDINGS' && rec.jumlah_temuan > 0) return false
    if (q) {
      const hay = [
        rec.no_sep,
        rec.kode_koder,
        rec.smf_code,
        formatSmfLabel(rec.smf_code),
        rec.auditor_name ?? '',
        rec.catatan_pembelajaran ?? '',
      ]
        .join(' ')
        .toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })
})

function normalizeDisplayStatus(
  status: SelfAuditStatus,
): 'SIAP_KIRIM' | 'PERLU_PERBAIKAN' | 'DRAFT' {
  if (status === 'DRAFT') return 'DRAFT'
  if (status === 'PERLU_PERBAIKAN' || status === 'PERLU_REVISI') return 'PERLU_PERBAIKAN'
  return 'SIAP_KIRIM'
}

function formatStatusLabel(status: SelfAuditStatus): string {
  switch (status) {
    case 'DRAFT':
      return 'Draft'
    case 'PERLU_PERBAIKAN':
    case 'PERLU_REVISI':
      return 'Perlu Perbaikan'
    case 'SELESAI_REVISI':
      return 'Selesai Revisi'
    case 'SIAP_KIRIM':
    default:
      return 'Siap Kirim'
  }
}

function statusBadgeClass(status: SelfAuditStatus): string {
  const norm = normalizeDisplayStatus(status)
  if (norm === 'DRAFT') {
    return 'bg-slate-100 text-slate-700 ring-1 ring-slate-200'
  }
  if (norm === 'PERLU_PERBAIKAN') {
    return 'bg-amber-50 text-amber-800 ring-1 ring-amber-200'
  }
  return 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200'
}

function answerDotClass(ans: SelfAuditAnswer): string {
  if (ans === 'TIDAK') return 'bg-rose-500 text-white'
  if (ans === 'NA') return 'bg-slate-200 text-slate-600'
  return 'bg-emerald-500 text-white'
}

/** Top priority finding category for next month's team focus */
const topPriorityCategory = computed(() => {
  const cats = summary.value?.by_category ?? []
  const withFindings = cats.filter((c) => c.temuan_count > 0)
  if (withFindings.length === 0) return null
  return [...withFindings].sort((a, b) => (b.temuan_pct ?? 0) - (a.temuan_pct ?? 0))[0] ?? null
})

/** ECharts Pareto Horizontal Bar — % Temuan per 8 Kategori */
const paretoChartOption = computed<EChartsCoreOption | null>(() => {
  const cats = summary.value?.by_category ?? []
  if (cats.length === 0 || (summary.value?.total_berkas ?? 0) === 0) return null

  const sortedDesc = [...cats].sort((a, b) => (b.temuan_pct ?? 0) - (a.temuan_pct ?? 0))
  // ECharts horizontal bar puts index 0 at bottom, so reverse to show highest at top
  const rows = [...sortedDesc].reverse()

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
          `<div style="font-weight:700;margin-bottom:4px;max-width:260px;white-space:normal">${row.label}</div>`,
          `<div>Temuan (Tidak): <strong style="color:#be123c">${formatInteger(row.temuan_count)}</strong> dari <strong>${formatInteger(row.checked_count)}</strong> berkas berlaku</div>`,
          `<div>Persentase Temuan: <strong>${formatPercent(row.temuan_pct)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 12, left: 158, right: 48, bottom: 26 },
    xAxis: {
      type: 'value',
      min: 0,
      max: (val: { max: number }) => Math.max(25, Math.min(100, Math.ceil(val.max / 10) * 10 + 10)),
      axisLabel: { color: '#64748b', fontSize: 10, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    yAxis: {
      type: 'category',
      data: rows.map((r) => {
        const meta = CHECK_ITEMS.find((item) => item.key === r.item_key)
        return meta ? meta.shortLabel : r.label
      }),
      axisLabel: { color: '#334155', fontSize: 11, fontWeight: 500 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    series: [
      {
        name: '% Temuan',
        type: 'bar',
        barMaxWidth: 20,
        data: rows.map((r) => {
          const pct = r.temuan_pct ?? 0
          const color =
            pct >= 20 ? '#e11d48' : pct >= 10 ? '#f59e0b' : pct > 0 ? '#0284c7' : '#0d9488'
          return {
            value: pct,
            itemStyle: { color, borderRadius: [0, 4, 4, 0] },
          }
        }),
        label: {
          show: true,
          position: 'right',
          color: '#334155',
          fontSize: 10,
          fontWeight: 600,
          formatter: (params: unknown) => {
            const p = params as { dataIndex?: number }
            const row = rows[p.dataIndex ?? 0]
            if (!row) return ''
            return `${formatPercent(row.temuan_pct)} (${formatInteger(row.temuan_count)})`
          },
        },
      },
    ],
  }
})

// SEP Lookup Autocomplete
function onSepInput(): void {
  if (editingRecord.value) return
  const q = form.no_sep.trim()
  if (sepDebounceTimer) clearTimeout(sepDebounceTimer)
  if (q.length < 3) {
    sepSuggestions.value = []
    showSepDropdown.value = false
    return
  }
  sepDebounceTimer = setTimeout(() => {
    void lookupSepOptions(q)
  }, 240)
}

async function lookupSepOptions(query: string): Promise<void> {
  sepAbortController?.abort()
  const ctrl = new AbortController()
  sepAbortController = ctrl
  searchingSep.value = true
  try {
    const list = await searchPendingClaims(appStore.filters, query, ctrl.signal)
    if (ctrl.signal.aborted) return
    sepSuggestions.value = list.slice(0, 8)
    showSepDropdown.value = sepSuggestions.value.length > 0
  } catch {
    if (!ctrl.signal.aborted) {
      sepSuggestions.value = []
      showSepDropdown.value = false
    }
  } finally {
    if (!ctrl.signal.aborted) {
      searchingSep.value = false
    }
  }
}

function selectSepOption(opt: PendingClaimOption): void {
  form.no_sep = opt.no_sep
  if (!authStore.isSmfLocked && opt.smf_code) {
    form.smf_code = opt.smf_code
  }
  showSepDropdown.value = false
}

// Modal Open / Submit
function openCreateModal(): void {
  editingRecord.value = null
  formError.value = null
  statusManuallyTouched.value = false
  sepSuggestions.value = []
  showSepDropdown.value = false

  form.no_sep = ''
  form.tgl_audit = todayIso()
  form.smf_code = authStore.isSmfLocked
    ? authStore.lockedSmfCode
    : appStore.filters.smf_code || ''
  form.kode_koder = authStore.user?.kode_koder || ''
  form.auditor_name = authStore.user?.display_name || ''
  form.cek_du_konsisten = 'YA'
  form.cek_ds_berbukti = 'YA'
  form.cek_ds_tidak_terlewat = 'YA'
  form.cek_spesifik_query = 'YA'
  form.cek_kamus_im_benar = 'YA'
  form.cek_prosedur_sesuai = 'YA'
  form.cek_berkas_lengkap = 'YA'
  form.cek_grouper_wajar = 'YA'
  form.status_pre_submit = 'SIAP_KIRIM'
  form.catatan_pembelajaran = ''
  showFormModal.value = true
}

function openEditModal(rec: CodingSelfAudit): void {
  editingRecord.value = rec
  formError.value = null
  statusManuallyTouched.value = true
  sepSuggestions.value = []
  showSepDropdown.value = false

  form.no_sep = rec.no_sep
  form.tgl_audit = rec.tgl_audit ? rec.tgl_audit.slice(0, 10) : todayIso()
  form.smf_code = rec.smf_code || ''
  form.kode_koder = rec.kode_koder || ''
  form.auditor_name = rec.auditor_name || authStore.user?.display_name || ''
  form.cek_du_konsisten = rec.cek_du_konsisten
  form.cek_ds_berbukti = rec.cek_ds_berbukti
  form.cek_ds_tidak_terlewat = rec.cek_ds_tidak_terlewat
  form.cek_spesifik_query = rec.cek_spesifik_query
  form.cek_kamus_im_benar = rec.cek_kamus_im_benar
  form.cek_prosedur_sesuai = rec.cek_prosedur_sesuai
  form.cek_berkas_lengkap = rec.cek_berkas_lengkap
  form.cek_grouper_wajar = rec.cek_grouper_wajar
  form.status_pre_submit = normalizeDisplayStatus(rec.status_pre_submit)
  form.catatan_pembelajaran = rec.catatan_pembelajaran || ''
  showFormModal.value = true
}

async function submitForm(): Promise<void> {
  formError.value = null
  const noSep = form.no_sep.trim()
  const kodeKoder = form.kode_koder.trim().toUpperCase()

  if (!noSep) {
    formError.value = 'No. SEP wajib diisi (gunakan pencarian SEP untuk memastikan klaim valid).'
    return
  }
  if (!kodeKoder) {
    formError.value = 'Kode Koder wajib diisi (contoh: KDR-01).'
    return
  }
  if (!form.tgl_audit) {
    formError.value = 'Tanggal self-audit wajib diisi.'
    return
  }

  submitting.value = true
  try {
    const payload = {
      no_sep: noSep,
      tgl_audit: form.tgl_audit,
      smf_code: form.smf_code || undefined,
      kode_koder: kodeKoder,
      auditor_name: form.auditor_name.trim() || null,
      cek_du_konsisten: form.cek_du_konsisten,
      cek_ds_berbukti: form.cek_ds_berbukti,
      cek_ds_tidak_terlewat: form.cek_ds_tidak_terlewat,
      cek_spesifik_query: form.cek_spesifik_query,
      cek_kamus_im_benar: form.cek_kamus_im_benar,
      cek_prosedur_sesuai: form.cek_prosedur_sesuai,
      cek_berkas_lengkap: form.cek_berkas_lengkap,
      cek_grouper_wajar: form.cek_grouper_wajar,
      status_pre_submit: form.status_pre_submit,
      catatan_pembelajaran: form.catatan_pembelajaran.trim() || null,
    }

    if (editingRecord.value) {
      await updateSelfAudit(editingRecord.value.id, payload)
      feedbackMessage.value = `Self-audit 8 butir untuk SEP ${noSep} berhasil diperbarui.`
    } else {
      await createSelfAudit(payload)
      feedbackMessage.value = `Self-audit 8 butir untuk SEP ${noSep} berhasil disimpan (${liveJumlahTemuan.value} temuan).`
    }

    showFormModal.value = false
    await loadData()
  } catch (err) {
    formError.value =
      err instanceof ApiError
        ? `${err.message}${err.code ? ` (${err.code})` : ''}`
        : 'Gagal menyimpan data self-audit 8 butir.'
  } finally {
    submitting.value = false
  }
}

async function handleDownloadTemplate(): Promise<void> {
  errorMessage.value = null
  downloadingTemplate.value = true
  try {
    await downloadSelfAuditsTemplateXlsx()
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError ? err.message : 'Gagal mengunduh template Excel Self-Audit (.xlsx).'
  } finally {
    downloadingTemplate.value = false
  }
}

async function handleExportXlsx(): Promise<void> {
  errorMessage.value = null
  exportingXlsx.value = true
  try {
    await exportSelfAuditsXlsx(appStore.filters)
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError ? err.message : 'Gagal mengekspor data Self-Audit ke Excel (.xlsx).'
  } finally {
    exportingXlsx.value = false
  }
}

async function handleImported(result: XlsxImportResult): Promise<void> {
  feedbackMessage.value = `Impor Self-Audit selesai: ${formatInteger(result.imported)} baris disimpan${
    result.skipped > 0 ? `, ${formatInteger(result.skipped)} dilewati` : ''
  }.`
  await loadData()
}
</script>

<template>
  <section class="space-y-4">
    <!-- Panel Header & Toolbar -->
    <div class="card-surface overflow-hidden">
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-200 px-5 py-4">
        <div class="flex items-start gap-2.5">
          <div
            class="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-clinical-50 text-clinical-700 ring-1 ring-clinical-200"
          >
            <ClipboardCheck class="h-4.5 w-4.5" />
          </div>
          <div>
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="text-sm font-bold text-slate-900">
                Kit Self-Audit Klaim iDRG Pre-Submit (8 Butir)
              </h2>
              <span class="badge-pill bg-teal-50 text-[10px] font-semibold text-teal-800 ring-1 ring-teal-200">
                Non-Punitif · Zero-PII
              </span>
            </div>
            <p class="mt-0.5 text-xs text-slate-500">
              Cek mandiri 8 butir per-SEP sebelum klaim dikirim ke BPJS. Terpisah dari angka resmi
              <code class="font-mono">D05 (FRM-020)</code>.
            </p>
          </div>
        </div>

        <div class="no-print flex flex-wrap items-center gap-2">
          <button
            v-if="canWrite"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700"
            @click="openCreateModal()"
          >
            <Plus class="h-3.5 w-3.5" />
            Catat Self-Audit 8 Butir
          </button>
          <button
            v-if="canWrite"
            type="button"
            :disabled="downloadingTemplate"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 shadow-sm hover:bg-slate-50 disabled:opacity-60"
            @click="handleDownloadTemplate()"
          >
            <Download class="h-3.5 w-3.5 text-clinical-600" />
            {{ downloadingTemplate ? 'Mengunduh…' : 'Unduh Template .xlsx' }}
          </button>
          <button
            v-if="canWrite"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-emerald-300 bg-emerald-50 px-2.5 py-1.5 text-xs font-semibold text-emerald-800 shadow-sm hover:bg-emerald-100"
            @click="showImportModal = true"
          >
            <Upload class="h-3.5 w-3.5" />
            Impor .xlsx
          </button>
          <button
            v-if="canExport"
            type="button"
            :disabled="exportingXlsx"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 shadow-sm hover:bg-slate-50 disabled:opacity-60"
            @click="handleExportXlsx()"
          >
            <FileSpreadsheet class="h-3.5 w-3.5 text-emerald-600" />
            {{ exportingXlsx ? 'Mengekspor…' : 'Ekspor .xlsx' }}
          </button>
        </div>
      </div>

      <!-- Non-Punitive Governance Banner -->
      <div class="border-b border-teal-100 bg-teal-50/70 px-5 py-2.5">
        <div class="flex items-start gap-2 text-xs text-teal-950">
          <HeartHandshake class="mt-0.5 h-4 w-4 shrink-0 text-teal-700" />
          <p class="leading-relaxed">
            <strong>Prinsip Tata Kelola Non-Punitif:</strong>
            Self-audit untuk perbaikan cara kerja tim, bukan sanksi individu. Klaim yang sudah
            terkirim tidak boleh diubah sepihak.
          </p>
        </div>
      </div>

      <!-- Inline Feedback & Error -->
      <div
        v-if="errorMessage"
        role="alert"
        class="no-print mx-5 mt-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-800"
      >
        <div class="flex items-center gap-2">
          <AlertCircle class="h-4 w-4 shrink-0 text-rose-600" />
          <span>{{ errorMessage }}</span>
        </div>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded border border-rose-300 bg-white px-2 py-1 font-semibold text-rose-700 hover:bg-rose-100"
          @click="loadData()"
        >
          <RefreshCw class="h-3 w-3" />
          Muat Ulang
        </button>
      </div>

      <div
        v-if="feedbackMessage"
        class="no-print mx-5 mt-4 flex items-center justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2 text-xs text-emerald-800"
      >
        <div class="flex items-center gap-2">
          <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-600" />
          <span>{{ feedbackMessage }}</span>
        </div>
        <button type="button" class="text-emerald-700 hover:text-emerald-900" @click="feedbackMessage = null">
          <X class="h-3.5 w-3.5" />
        </button>
      </div>

      <!-- Summary KPI Cards -->
      <div class="grid grid-cols-2 gap-3 p-5 lg:grid-cols-4">
        <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5">
          <p class="text-[11px] font-semibold uppercase tracking-wide text-slate-500">
            Total Berkas Diperiksa
          </p>
          <p class="mt-1 text-2xl font-bold tabular-nums text-slate-900">
            {{ formatInteger(summary?.total_berkas ?? 0) }}
          </p>
          <p class="mt-0.5 text-[11px] text-slate-500">
            SEP diperiksa pre-submit
          </p>
        </div>

        <div class="rounded-xl border border-emerald-200/80 bg-emerald-50/50 p-3.5">
          <p class="text-[11px] font-semibold uppercase tracking-wide text-emerald-700">
            Bebas Temuan (0 Butir)
          </p>
          <p class="mt-1 text-2xl font-bold tabular-nums text-emerald-900">
            {{ formatPercent(summary?.zero_finding_pct ?? null) }}
          </p>
          <p class="mt-0.5 text-[11px] text-emerald-700">
            {{ formatInteger(summary?.zero_finding_count ?? 0) }} /
            {{ formatInteger(summary?.total_berkas ?? 0) }} berkas bersih
          </p>
        </div>

        <div class="rounded-xl border border-amber-200/80 bg-amber-50/50 p-3.5">
          <p class="text-[11px] font-semibold uppercase tracking-wide text-amber-800">
            Status Pre-Submit
          </p>
          <p class="mt-1 text-2xl font-bold tabular-nums text-slate-900">
            {{ formatInteger(summary?.siap_kirim_count ?? 0) }}
            <span class="text-sm font-semibold text-emerald-700">Siap</span>
          </p>
          <p class="mt-0.5 text-[11px] text-amber-800">
            {{ formatInteger(summary?.perlu_perbaikan_count ?? 0) }} perlu perbaikan sebelum kirim
          </p>
        </div>

        <div class="rounded-xl border border-slate-200 bg-slate-50/70 p-3.5">
          <p class="text-[11px] font-semibold uppercase tracking-wide text-slate-500">
            Rata-rata Temuan / Berkas
          </p>
          <p class="mt-1 text-2xl font-bold tabular-nums text-slate-900">
            {{ formatDecimal(summary?.rata_temuan_per_berkas ?? null) }}
          </p>
          <p class="mt-0.5 text-[11px] text-slate-500">
            Total {{ formatInteger(summary?.total_temuan ?? 0) }} temuan dari 8 butir
          </p>
        </div>
      </div>

      <!-- Pareto Chart + Compact Rekap per Koder -->
      <div class="grid grid-cols-1 gap-5 border-t border-slate-200 p-5 lg:grid-cols-5">
        <div class="print-avoid-break lg:col-span-3">
          <div class="mb-2 flex flex-wrap items-start justify-between gap-2">
            <div>
              <h3 class="text-xs font-bold uppercase tracking-wide text-slate-800">
                Grafik Pareto 8 Kategori Temuan (% Temuan)
              </h3>
              <p class="text-[11px] text-slate-500">
                Menentukan prioritas pelatihan &amp; perbaikan alur kerja tim bulan depan.
              </p>
            </div>
            <span
              v-if="topPriorityCategory"
              class="badge-pill bg-amber-50 text-[10px] font-semibold text-amber-800 ring-1 ring-amber-200"
            >
              Fokus Utama: {{ CHECK_ITEMS.find((c) => c.key === topPriorityCategory?.item_key)?.shortLabel ?? topPriorityCategory.label }}
              ({{ formatPercent(topPriorityCategory.temuan_pct) }})
            </span>
          </div>
          <BaseChart
            :option="paretoChartOption"
            :loading="loading"
            height="265px"
            empty-text="Belum ada data self-audit 8 butir pada filter ini."
            aria-label="Grafik Pareto 8 Kategori Temuan Self-Audit Pre-Submit"
          />
        </div>

        <div class="print-avoid-break flex flex-col overflow-hidden rounded-xl border border-slate-200 lg:col-span-2">
          <div class="border-b border-slate-200 bg-slate-50 px-3.5 py-2.5">
            <h3 class="text-xs font-bold text-slate-800">Rekap per Koder (Pembelajaran Tim)</h3>
            <p class="text-[11px] text-slate-500">Cakupan cek mandiri &amp; rasio berkas bebas temuan</p>
          </div>
          <div class="max-h-[250px] flex-1 overflow-auto">
            <table class="min-w-full divide-y divide-slate-200 text-xs">
              <thead class="sticky top-0 bg-white text-left font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th class="px-3 py-2">Koder</th>
                  <th class="px-3 py-2 text-right">Berkas</th>
                  <th class="px-3 py-2 text-right">Bebas Temuan</th>
                  <th class="px-3 py-2 text-right">Rata Temuan</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
                <tr v-if="(summary?.by_koder ?? []).length === 0">
                  <td colspan="4" class="px-3 py-6 text-center text-slate-500">
                    Belum ada rekap koder.
                  </td>
                </tr>
                <tr
                  v-for="row in summary?.by_koder ?? []"
                  :key="row.kode_koder"
                  class="hover:bg-slate-50/70"
                >
                  <td class="px-3 py-2 font-mono text-[11px] font-bold text-slate-900">
                    {{ row.kode_koder }}
                  </td>
                  <td class="px-3 py-2 text-right tabular-nums">
                    {{ formatInteger(row.total_berkas) }}
                  </td>
                  <td class="px-3 py-2 text-right tabular-nums font-semibold text-emerald-700">
                    {{ formatPercent(row.zero_finding_pct) }}
                  </td>
                  <td class="px-3 py-2 text-right tabular-nums text-slate-700">
                    {{ formatDecimal(row.rata_temuan_per_berkas) }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </div>

      <!-- Filterable Register Self-Audit Table -->
      <div class="border-t border-slate-200">
        <div class="no-print flex flex-wrap items-center justify-between gap-2.5 bg-slate-50/70 px-5 py-3">
          <div class="flex flex-wrap items-center gap-2">
            <div class="relative">
              <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
              <input
                v-model="searchQuery"
                type="text"
                placeholder="Cari No. SEP / Koder / catatan…"
                class="w-56 rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-3 text-xs text-slate-800 focus:border-clinical-500 focus:outline-none focus:ring-1 focus:ring-clinical-500"
              />
            </div>

            <select
              v-model="statusFilter"
              class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700"
            >
              <option value="ALL">Semua Status</option>
              <option value="SIAP_KIRIM">Siap Kirim</option>
              <option value="PERLU_PERBAIKAN">Perlu Perbaikan</option>
              <option value="DRAFT">Draft</option>
            </select>

            <select
              v-model="findingFilter"
              class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-700"
            >
              <option value="ALL">Semua Temuan</option>
              <option value="WITH_FINDINGS">Ada Temuan (&gt; 0)</option>
              <option value="ZERO_FINDINGS">Bebas Temuan (0)</option>
            </select>
          </div>

          <p class="text-[11px] text-slate-500">
            Menampilkan <strong>{{ formatInteger(filteredRecords.length) }}</strong> dari
            <strong>{{ formatInteger(records.length) }}</strong> catatan self-audit
          </p>
        </div>

        <div class="overflow-x-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-4 py-2.5">Tgl Audit</th>
                <th class="px-4 py-2.5">No. SEP</th>
                <th class="px-4 py-2.5">Koder / SMF</th>
                <th class="px-4 py-2.5">8 Butir Cek</th>
                <th class="px-4 py-2.5 text-center">Temuan</th>
                <th class="px-4 py-2.5">Status Pre-Submit</th>
                <th class="px-4 py-2.5">Catatan &amp; Tindak Lanjut</th>
                <th v-if="canWrite" class="no-print px-4 py-2.5 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="loading && records.length === 0">
                <td :colspan="canWrite ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                  Memuat register self-audit 8 butir…
                </td>
              </tr>
              <tr v-else-if="filteredRecords.length === 0">
                <td :colspan="canWrite ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                  Belum ada catatan self-audit yang cocok dengan filter ini.
                </td>
              </tr>
              <tr
                v-for="row in filteredRecords"
                :key="row.id"
                class="hover:bg-slate-50/70"
              >
                <td class="whitespace-nowrap px-4 py-2.5 tabular-nums text-slate-600">
                  {{ row.tgl_audit ? row.tgl_audit.slice(0, 10) : '—' }}
                </td>
                <td class="whitespace-nowrap px-4 py-2.5 font-mono text-[11px] font-semibold text-slate-900">
                  {{ row.no_sep }}
                </td>
                <td class="px-4 py-2.5">
                  <div class="font-mono text-[11px] font-bold text-slate-900">{{ row.kode_koder }}</div>
                  <div class="text-[10px] text-slate-500">
                    {{ formatSmfLabel(row.smf_code) }}
                    <span v-if="row.auditor_name"> · Auditor: {{ row.auditor_name }}</span>
                  </div>
                </td>
                <td class="px-4 py-2.5">
                  <div class="flex items-center gap-1" aria-label="Ringkasan 8 butir cek">
                    <span
                      v-for="item in CHECK_ITEMS"
                      :key="item.key"
                      :title="`${item.shortLabel}: ${row[item.key]}`"
                      class="inline-flex h-5 w-5 items-center justify-center rounded text-[10px] font-bold tabular-nums"
                      :class="answerDotClass(row[item.key])"
                    >
                      {{ item.number }}
                    </span>
                  </div>
                </td>
                <td class="px-4 py-2.5 text-center">
                  <span
                    class="inline-flex min-w-[26px] items-center justify-center rounded-full px-2 py-0.5 text-[11px] font-bold tabular-nums"
                    :class="
                      row.jumlah_temuan > 0
                        ? 'bg-rose-50 text-rose-700 ring-1 ring-rose-200'
                        : 'bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200'
                    "
                  >
                    {{ formatInteger(row.jumlah_temuan) }}
                  </span>
                </td>
                <td class="whitespace-nowrap px-4 py-2.5">
                  <span
                    class="badge-pill text-[10px] font-semibold"
                    :class="statusBadgeClass(row.status_pre_submit)"
                  >
                    {{ formatStatusLabel(row.status_pre_submit) }}
                  </span>
                </td>
                <td class="max-w-xs px-4 py-2.5 text-slate-600">
                  <p class="line-clamp-2">{{ row.catatan_pembelajaran || '—' }}</p>
                </td>
                <td v-if="canWrite" class="no-print whitespace-nowrap px-4 py-2.5 text-right">
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
                    @click="openEditModal(row)"
                  >
                    <Edit3 class="h-3 w-3 text-clinical-600" />
                    Edit
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Modal: Checklist Self-Audit 8 Butir Pre-Submit -->
    <div
      v-if="showFormModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
      @click.self="showFormModal = false"
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby="self-audit-modal-title"
        class="flex max-h-[92vh] w-full max-w-2xl flex-col overflow-hidden rounded-xl bg-white shadow-xl"
      >
        <!-- Modal Header -->
        <div class="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-4">
          <div>
            <h3 id="self-audit-modal-title" class="text-sm font-bold text-slate-900">
              {{ editingRecord ? 'Perbarui Self-Audit 8 Butir Pre-Submit' : 'Catat Self-Audit 8 Butir Pre-Submit' }}
            </h3>
            <p class="mt-0.5 text-xs text-slate-500">
              Alat cek mandiri sebelum klaim dikirim (Zero-PII · gunakan No. SEP, tanpa nama/No. RM pasien).
            </p>
          </div>
          <button
            type="button"
            aria-label="Tutup modal"
            class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
            @click="showFormModal = false"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <!-- Modal Form Body -->
        <form class="flex-1 space-y-4 overflow-y-auto px-5 py-4 text-xs" @submit.prevent="submitForm">
          <div
            v-if="formError"
            role="alert"
            class="flex items-start gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-800"
          >
            <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
            <span>{{ formError }}</span>
          </div>

          <!-- Header Metadata Fields -->
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <!-- No. SEP with autocomplete -->
            <div class="relative sm:col-span-2">
              <label class="block font-semibold text-slate-700">No. SEP *</label>
              <input
                v-model="form.no_sep"
                type="text"
                required
                :readonly="Boolean(editingRecord)"
                placeholder="Ketik minimal 3 karakter No. SEP untuk pencarian…"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
                :class="editingRecord ? 'bg-slate-100 text-slate-600' : 'bg-white'"
                @input="onSepInput"
                @focus="showSepDropdown = sepSuggestions.length > 0"
              />
              <span
                v-if="searchingSep"
                class="pointer-events-none absolute right-3 top-[30px] text-[10px] text-slate-400"
              >
                Mencari…
              </span>
              <div
                v-if="showSepDropdown && !editingRecord"
                class="absolute z-20 mt-1 max-h-48 w-full overflow-y-auto rounded-lg border border-slate-200 bg-white shadow-lg"
              >
                <button
                  v-for="opt in sepSuggestions"
                  :key="opt.no_sep"
                  type="button"
                  class="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-xs hover:bg-clinical-50"
                  @click="selectSepOption(opt)"
                >
                  <div>
                    <p class="font-mono font-semibold text-slate-900">{{ opt.no_sep }}</p>
                    <p class="text-[10px] text-slate-500">
                      {{ formatSmfLabel(opt.smf_code) }} · {{ opt.jenis_rawat }} · Pulang {{ opt.tgl_pulang }}
                    </p>
                  </div>
                  <span class="badge-pill bg-slate-100 text-[10px] font-semibold text-slate-700">
                    {{ opt.status_klaim }}
                  </span>
                </button>
              </div>
            </div>

            <div>
              <label class="block font-semibold text-slate-700">Tanggal Self-Audit *</label>
              <input
                v-model="form.tgl_audit"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>

            <div>
              <label class="block font-semibold text-slate-700">Kode Koder *</label>
              <input
                v-model="form.kode_koder"
                type="text"
                required
                placeholder="Contoh: KDR-01"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs uppercase"
              />
            </div>

            <div>
              <label class="block font-semibold text-slate-700">SMF (otomatis dari SEP bila tersedia)</label>
              <select
                v-model="form.smf_code"
                :disabled="authStore.isSmfLocked"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option value="">Otomatis dari klaim SEP</option>
                <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                  {{ smf.label }}
                </option>
              </select>
            </div>

            <div>
              <label class="block font-semibold text-slate-700">Auditor / Penelaah</label>
              <input
                v-model="form.auditor_name"
                type="text"
                placeholder="Nama / inisial penelaah (opsional)"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>

          <!-- 8-Point Interactive Checklist -->
          <div class="space-y-2">
            <div class="flex items-center justify-between">
              <h4 class="text-xs font-bold uppercase tracking-wide text-slate-800">
                Checklist 8 Butir Pre-Submit
              </h4>
              <span class="text-[11px] text-slate-500">
                Pilih <strong>Tidak</strong> bila perlu perbaikan sebelum submit
              </span>
            </div>

            <div class="divide-y divide-slate-200 overflow-hidden rounded-xl border border-slate-200">
              <div
                v-for="item in CHECK_ITEMS"
                :key="item.key"
                class="flex flex-col justify-between gap-2.5 bg-white px-3.5 py-2.5 sm:flex-row sm:items-center"
                :class="form[item.key] === 'TIDAK' ? 'bg-rose-50/40' : ''"
              >
                <div class="min-w-0 flex-1">
                  <p class="font-semibold text-slate-900">
                    <span class="mr-1 inline-flex h-4.5 w-4.5 items-center justify-center rounded-full bg-slate-100 font-mono text-[10px] font-bold text-slate-700">
                      {{ item.number }}
                    </span>
                    {{ item.title }}
                  </p>
                  <p class="mt-0.5 text-[11px] text-slate-500">{{ item.hint }}</p>
                </div>

                <!-- Segmented Ya / Tidak / NA Toggle -->
                <div
                  role="radiogroup"
                  :aria-label="item.title"
                  class="inline-flex shrink-0 rounded-lg border border-slate-200 bg-slate-100 p-0.5"
                >
                  <button
                    v-for="opt in ANSWER_OPTIONS"
                    :key="opt.value"
                    type="button"
                    role="radio"
                    :aria-checked="form[item.key] === opt.value"
                    class="rounded-md px-2.5 py-1 text-[11px] font-semibold transition-colors"
                    :class="
                      form[item.key] === opt.value
                        ? opt.value === 'YA'
                          ? 'bg-emerald-600 text-white shadow-sm'
                          : opt.value === 'TIDAK'
                            ? 'bg-rose-600 text-white shadow-sm'
                            : 'bg-slate-600 text-white shadow-sm'
                        : 'text-slate-600 hover:text-slate-900'
                    "
                    @click="form[item.key] = opt.value"
                  >
                    {{ opt.label }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <!-- Live Calculation & Status Pre-Submit -->
          <div class="grid grid-cols-1 gap-3 rounded-xl border border-slate-200 bg-slate-50 p-3.5 sm:grid-cols-2">
            <div>
              <p class="text-[11px] font-semibold uppercase tracking-wide text-slate-500">
                Ringkasan Otomatis
              </p>
              <div class="mt-1.5 flex items-baseline gap-2">
                <span
                  class="text-xl font-bold tabular-nums"
                  :class="liveJumlahTemuan > 0 ? 'text-rose-700' : 'text-emerald-700'"
                >
                  {{ formatInteger(liveJumlahTemuan) }} Temuan
                </span>
                <span class="text-[11px] text-slate-500">
                  dari {{ formatInteger(liveCheckedCount) }} butir berlaku
                </span>
              </div>
              <p class="mt-0.5 text-[11px] text-slate-500">
                {{
                  liveJumlahTemuan === 0
                    ? 'Seluruh butir berlaku terpenuhi — berkas siap kirim.'
                    : 'Selesaikan perbaikan temuan sebelum klaim dikirim ke BPJS.'
                }}
              </p>
            </div>

            <div>
              <label class="block text-[11px] font-semibold uppercase tracking-wide text-slate-700">
                Status Pre-Submit *
              </label>
              <select
                v-model="form.status_pre_submit"
                class="mt-1.5 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-800"
                @change="statusManuallyTouched = true"
              >
                <option value="SIAP_KIRIM">SIAP_KIRIM — Siap Dikirim ke BPJS</option>
                <option value="PERLU_PERBAIKAN">PERLU_PERBAIKAN — Perlu Revisi Pre-Submit</option>
                <option value="DRAFT">DRAFT — Pemeriksaan Belum Selesai</option>
              </select>
            </div>
          </div>

          <!-- Catatan Temuan & Tindak Lanjut -->
          <div>
            <label class="block font-semibold text-slate-700">
              Catatan Temuan &amp; Tindak Lanjut (Zero-PII — tanpa nama/No. RM pasien)
            </label>
            <textarea
              v-model="form.catatan_pembelajaran"
              rows="2"
              placeholder="Contoh: Perlu konfirmasi spesifikasi sepsis ke DPJP sebelum submit; tambahkan kode prosedur endoskopi sesuai laporan tindakan."
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>

          <!-- Footer Actions -->
          <div class="flex items-center justify-end gap-2 border-t border-slate-200 pt-3">
            <button
              type="button"
              :disabled="submitting"
              class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-60"
              @click="showFormModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white shadow-sm hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan…' : editingRecord ? 'Simpan Perubahan' : 'Simpan Self-Audit' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Reusable Zero-PII Excel Import Modal -->
    <XlsxImportModal
      :open="showImportModal"
      title="Impor Kit Self-Audit 8 Butir (.xlsx)"
      subtitle="Unggah berkas Excel Kit Self-Audit Pre-Submit (maksimal 5 MB, 1.000 baris)."
      template-label="Unduh Template Self-Audit .xlsx"
      :on-download-template="downloadSelfAuditsTemplateXlsx"
      :on-upload="importSelfAuditsXlsx"
      @close="showImportModal = false"
      @imported="handleImported"
    />
  </section>
</template>
