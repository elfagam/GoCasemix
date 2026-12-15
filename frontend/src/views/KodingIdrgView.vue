<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, AlertTriangle, BookOpen, CheckCircle2, Info, Plus, RefreshCw, ShieldAlert, X } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import ClaimSepField from '@/components/ClaimSepField.vue'
import CodingCheckPanel from '@/components/CodingCheckPanel.vue'
import CodingAuditCasesPanel from '@/components/CodingAuditCasesPanel.vue'
import CodingResumeAnalysisPanel from '@/components/CodingResumeAnalysisPanel.vue'
import FilterBar from '@/components/FilterBar.vue'
import IdrgQuickRefDrawer from '@/components/IdrgQuickRefDrawer.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import SelfAuditPreSubmitPanel from '@/components/SelfAuditPreSubmitPanel.vue'
import SeverityPilotPanel from '@/components/SeverityPilotPanel.vue'
import {
  ApiError,
  createCodingAudit,
  createIdrgParallel,
  fetchCodingIdrg,
  fetchEKlaim510xClaims,
  fetchIDRGUngroupables,
  fetchIdrgParallelDetail,
  listCodingAudits,
  listIdrgParallel,
  syncIdrgClaim,
} from '@/lib/api'
import { matchIDRGUngroupable } from '@/lib/codingResume'
import type { ResumeCheckFields } from '@/lib/codingResume'
import {
  formatInteger,
  formatPercent,
  formatRupiah,
  formatRupiahCompact,
  formatSmfLabel,
  formatWitaDateTime,
  SHORT_MONTH_LABELS,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  CodingAudit,
  D05Result,
  D06Result,
  D07Result,
  EKlaim510xClaimItem,
  EKlaimAuditFlag,
  EKlaimAuditSeverity,
  IDRGGrouping,
  IDRGParallelCase,
  IDRGParallelDetail,
  IDRGParallelStatus,
  IDRGUngroupableInfo,
  KpiTargetStatus,
  NarrativePayload,
  OperationalClaimOption,
  PenyebabBedaIDRG,
  RoleCode,
  SeverityLevel,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()
const route = useRoute()
const router = useRouter()

const auditCasesPanelRef = ref<InstanceType<typeof CodingAuditCasesPanel> | null>(null)
const drilldownSectionRef = ref<HTMLElement | null>(null)

const DRILLDOWN_LIMIT = 20
const drilldownLoading = ref(false)
const drilldownError = ref('')
const drilldownItems = ref<EKlaim510xClaimItem[]>([])
const drilldownTotal = ref(0)
const drilldownOffset = ref(0)
let drilldownRequest: AbortController | undefined

function queryParamText(raw: unknown): string {
  if (Array.isArray(raw)) return typeof raw[0] === 'string' ? raw[0].trim() : ''
  return typeof raw === 'string' ? raw.trim() : ''
}

const drilldownAuditCode = computed(() => queryParamText(route.query.audit).toUpperCase())
const drilldownSeverity = computed<EKlaimAuditSeverity | ''>(() => {
  const sev = queryParamText(route.query.severity).toUpperCase()
  return sev === 'CRITICAL' || sev === 'WARNING' || sev === 'INFO' ? sev : ''
})
const drilldownUngroupableCode = computed(() => queryParamText(route.query.ungroupable))
const hasActiveDrilldown = computed(() =>
  Boolean(drilldownAuditCode.value || drilldownSeverity.value || drilldownUngroupableCode.value),
)

const AUDIT_CODE_LABELS: Record<string, string> = {
  AUDIT_TB_SITB: 'TB Belum Validasi SITB',
  AUDIT_IDRG_UNGROUPABLE: 'iDRG Ungroupable (36xxxxx)',
  AUDIT_UPGRADE_CLASS: 'Anomali Naik Kelas / Kelas 3',
  AUDIT_HD_DIALIZER_DARAH: 'HD Dializer / Kantong Darah',
  AUDIT_STROKE_ALTEPLASE: 'Stroke Alteplase (G-4-14)',
  AUDIT_NEONATE_APGAR: 'Neonatus APGAR',
  AUDIT_PERSALINAN_SHK: 'Persalinan / SHK',
}

function formatAuditCodeLabel(code: string): string {
  return AUDIT_CODE_LABELS[code] ?? code
}

async function loadDrilldownQueue(resetOffset = false, scrollToPanel = false): Promise<void> {
  drilldownRequest?.abort()
  if (!hasActiveDrilldown.value) {
    drilldownItems.value = []
    drilldownTotal.value = 0
    drilldownOffset.value = 0
    drilldownError.value = ''
    drilldownLoading.value = false
    return
  }
  if (resetOffset) drilldownOffset.value = 0
  const request = new AbortController()
  drilldownRequest = request
  drilldownLoading.value = true
  drilldownError.value = ''
  try {
    const res = await fetchEKlaim510xClaims(
      appStore.filters,
      {
        audit_code: drilldownAuditCode.value || undefined,
        severity: drilldownSeverity.value || undefined,
        ungroupable_code: drilldownUngroupableCode.value || undefined,
        limit: DRILLDOWN_LIMIT,
        offset: drilldownOffset.value,
      },
      request.signal,
    )
    if (request.signal.aborted) return
    drilldownItems.value = res.items
    drilldownTotal.value = res.total
    if (scrollToPanel) {
      await nextTick()
      drilldownSectionRef.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }
  } catch (err) {
    if (!request.signal.aborted) {
      drilldownItems.value = []
      drilldownTotal.value = 0
      drilldownError.value =
        err instanceof ApiError ? err.message : 'Gagal memuat antrean tindak lanjut E-Klaim 5.10.x.'
    }
  } finally {
    if (!request.signal.aborted) drilldownLoading.value = false
  }
}

function resetDrilldownFilter(): void {
  const nextQuery = { ...route.query }
  delete nextQuery.audit
  delete nextQuery.severity
  delete nextQuery.ungroupable
  void router.replace({ query: nextQuery })
}

function changeDrilldownPage(delta: number): void {
  const next = drilldownOffset.value + delta * DRILLDOWN_LIMIT
  if (next < 0 || next >= drilldownTotal.value) return
  drilldownOffset.value = next
  void loadDrilldownQueue(false, false)
}

async function handleDrilldownReview(noSep: string): Promise<void> {
  if (canInputAudit.value) {
    activeOpsTab.value = 'audit'
    await nextTick()
    auditCasesPanelRef.value?.openForReview(noSep)
    return
  }
  if (canInputParallel.value) {
    openCreateParallel(noSep)
  }
}

const AUDIT_ROLES: ReadonlySet<RoleCode> = new Set(['KEPALA_PENJAMINAN', 'VERIFIKATOR'])
const PARALLEL_ROLES: ReadonlySet<RoleCode> = new Set(['KEPALA_PENJAMINAN', 'VERIFIKATOR', 'KODER'])

const canInputAudit = computed<boolean>(() =>
  authStore.role ? AUDIT_ROLES.has(authStore.role) : false,
)
const canInputParallel = computed<boolean>(() =>
  authStore.role ? PARALLEL_ROLES.has(authStore.role) : false,
)

const loading = ref(false)
const listLoading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)

const enableIdrg = ref(false)
const d05 = ref<D05Result | null>(null)
const d06 = ref<D06Result | null>(null)
const d07 = ref<D07Result | null>(null)
const apiNarrative = ref<NarrativePayload | null>(null)

const activeOpsTab = ref<'audit' | 'parallel'>('audit')
const codingAudits = ref<CodingAudit[]>([])
const parallelCases = ref<IDRGParallelCase[]>([])
const parallelListError = ref('')
let refreshVersion = 0

const showAuditModal = ref(false)
const showParallelModal = ref(false)
const showManualCodingCheck = ref(false)
const showClaimCodingCheck = ref(false)
const parallelResumeFields = ref<ResumeCheckFields | null>(null)
const showQuickRefDrawer = ref(false)
const submitting = ref(false)
const formError = ref<string | null>(null)

const auditForm = reactive({
  tahun: new Date().getFullYear(),
  bulan: new Date().getMonth() + 1,
  kode_koder: '',
  smf_code: '',
  sampel: 30,
  benar: 29,
  salah_berdampak_tarif: 0,
  kesalahan_utama: '',
})

const COMMON_AUDIT_ERRORS: ReadonlyArray<string> = [
  'Komorbid/CC belum dikode',
  'DU tidak spesifik (.9)',
  'Kode pendamping iDRG kurang (36xxxxx)',
  'TB belum validasi SITB',
  'Multiplicity +N tidak sesuai',
]

const knownKoderCodes = computed<string[]>(() => {
  const set = new Set<string>()
  for (const row of codingAudits.value) {
    if (row.kode_koder?.trim()) set.add(row.kode_koder.trim().toUpperCase())
  }
  for (const row of d05.value?.by_koder ?? []) {
    if (row.kode_koder?.trim()) set.add(row.kode_koder.trim().toUpperCase())
  }
  return [...set].sort()
})

const auditLiveWrongCount = computed<number>(() => {
  const sampel = Math.round(Number(auditForm.sampel) || 0)
  const benar = Math.round(Number(auditForm.benar) || 0)
  return Math.max(0, sampel - benar)
})

const auditLiveAccuracyPct = computed<number | null>(() => {
  const sampel = Math.round(Number(auditForm.sampel) || 0)
  const benar = Math.round(Number(auditForm.benar) || 0)
  if (sampel <= 0 || benar < 0 || benar > sampel) return null
  return Number(((benar * 100) / sampel).toFixed(1))
})

const auditValidationError = computed<string>(() => {
  const sampel = Math.round(Number(auditForm.sampel) || 0)
  const benar = Math.round(Number(auditForm.benar) || 0)
  const salahTarif = Math.round(Number(auditForm.salah_berdampak_tarif) || 0)
  if (sampel <= 0) return 'Jumlah sampel minimal 1.'
  if (benar < 0 || benar > sampel) return 'Jumlah benar tidak boleh melebihi jumlah sampel.'
  if (salahTarif < 0 || salahTarif > sampel - benar) {
    return `Salah berdampak tarif maksimal ${Math.max(0, sampel - benar)} kasus (sampel − benar).`
  }
  return ''
})

const auditPiiWarning = computed<boolean>(() => /\d{10,}/.test(auditForm.kesalahan_utama))

const matchingSepAuditRow = computed<CodingAudit | null>(() => {
  const sepRows = codingAudits.value.filter(
    (r) => r.sumber === 'SEP' && r.tahun === auditForm.tahun && r.bulan === auditForm.bulan,
  )
  if (sepRows.length === 0) return null
  const koder = auditForm.kode_koder.trim().toUpperCase()
  const smf = auditForm.smf_code
  return (
    sepRows.find((r) => (!koder || r.kode_koder.toUpperCase() === koder) && (!smf || r.smf_code === smf)) ??
    sepRows[0] ??
    null
  )
})

function fillAuditFromSepCases(): void {
  const row = matchingSepAuditRow.value
  if (!row) return
  if (!auditForm.kode_koder.trim()) auditForm.kode_koder = row.kode_koder
  if (!auditForm.smf_code && !authStore.isSmfLocked) auditForm.smf_code = row.smf_code
  auditForm.sampel = row.sampel
  auditForm.benar = row.benar
  auditForm.salah_berdampak_tarif = row.salah_berdampak_tarif
  if (row.kesalahan_utama && !auditForm.kesalahan_utama.trim()) {
    auditForm.kesalahan_utama = row.kesalahan_utama
  }
}

function appendAuditErrorChip(label: string): void {
  const current = auditForm.kesalahan_utama.trim()
  if (current.toLowerCase().includes(label.toLowerCase())) return
  auditForm.kesalahan_utama = current ? `${current}; ${label}` : label
}

const parallelForm = reactive({
  idrg_code: '',
  severity_idrg: '' as '' | SeverityLevel,
  tarif_idrg_simulasi: '' as '' | number,
  penyebab_beda: '' as '' | PenyebabBedaIDRG,
  catatan: '',
})
const parallelDetail = ref<IDRGParallelDetail | null>(null)
const parallelLoading = ref(false)
const syncingIDRG = ref(false)
const idrgSyncMessage = ref('')
const selectedParallelSEP = ref('')
const editingParallelSEP = ref('')
const ungroupableCatalog = ref<IDRGUngroupableInfo[]>([])
const ungroupableCatalogLoaded = ref(false)
let parallelRequest: AbortController | undefined

const idrgSummary = computed(() => parallelDetail.value?.coding?.idrg ?? null)
const idrgTopups = computed(() => idrgSummary.value?.topup ?? [])
const idrgTopupTotalTariff = computed<number | null>(() => {
  const summary = idrgSummary.value
  if (!summary) return null
  if (typeof summary.topup_total_tariff === 'number') return summary.topup_total_tariff
  const items = summary.topup ?? []
  if (items.length === 0) return null
  let sum = 0
  let hasAny = false
  for (const item of items) {
    if (typeof item.tariff === 'number') {
      sum += item.tariff
      hasAny = true
    }
  }
  return hasAny ? sum : null
})

const resolvedUngroupableInfo = computed<IDRGUngroupableInfo | null>(() => {
  const detail = parallelDetail.value
  const idrg = idrgSummary.value
  if (!detail || idrg?.state !== 'UNGROUPABLE') return null
  const reasonCode = (idrg.ungroupable_reason_code || idrg.code || '').trim()
  if (detail.ungroupable_info && (!reasonCode || detail.ungroupable_info.code === reasonCode)) {
    return detail.ungroupable_info
  }
  return matchIDRGUngroupable(reasonCode, ungroupableCatalog.value) ?? detail.ungroupable_info ?? null
})

const effectiveAuditFlags = computed<EKlaimAuditFlag[]>(() => {
  const fromCoding = parallelDetail.value?.coding?.audit_flags
  if (fromCoding && fromCoding.length > 0) return fromCoding
  return parallelDetail.value?.audit_flags ?? []
})

async function ensureUngroupableCatalog(): Promise<void> {
  if (ungroupableCatalogLoaded.value) return
  ungroupableCatalogLoaded.value = true
  try {
    ungroupableCatalog.value = await fetchIDRGUngroupables()
  } catch {
    ungroupableCatalogLoaded.value = false
  }
}

watch(idrgSummary, (summary) => {
  if (summary?.state === 'UNGROUPABLE' && !parallelDetail.value?.ungroupable_info) {
    void ensureUngroupableCatalog()
  }
})

const inlineIdrgCodeTrimmed = computed(() => parallelForm.idrg_code.trim())
const isInlineIdrgUngroupable = computed(() => /^36\d{5}$/.test(inlineIdrgCodeTrimmed.value))
const inlineIdrgUngroupableInfo = computed<IDRGUngroupableInfo | null>(() => {
  if (!isInlineIdrgUngroupable.value) return null
  return matchIDRGUngroupable(inlineIdrgCodeTrimmed.value, ungroupableCatalog.value)
})

watch(isInlineIdrgUngroupable, (isUg) => {
  if (isUg) void ensureUngroupableCatalog()
})

const TOPUP_TYPE_LABELS: Record<string, string> = {
  special_procedure: 'Prosedur Khusus',
  special_prosthesis: 'Prostesis',
  special_drug: 'Obat Khusus',
  special_investigation: 'Penunjang Khusus',
  sub_acute: 'Sub-Akut',
  chronic: 'Kronis',
}

function formatTopupType(type?: string): string {
  if (!type) return '—'
  const key = type.trim().toLowerCase()
  return TOPUP_TYPE_LABELS[key] ?? type
}

function formatNbrValue(raw?: string): string {
  if (!raw?.trim()) return '—'
  const parsed = Number(raw)
  if (Number.isFinite(parsed) && parsed > 0) {
    return formatRupiah(Math.round(parsed))
  }
  return raw
}

function auditSeverityStyle(severity: EKlaimAuditSeverity): { card: string; badge: string } {
  switch (severity) {
    case 'CRITICAL':
      return {
        card: 'border-rose-200 bg-rose-50/90 text-rose-950',
        badge: 'bg-rose-700 text-white',
      }
    case 'WARNING':
      return {
        card: 'border-amber-200 bg-amber-50/90 text-amber-950',
        badge: 'bg-amber-700 text-white',
      }
    default:
      return {
        card: 'border-slate-200 bg-slate-50 text-slate-900',
        badge: 'bg-slate-700 text-white',
      }
  }
}

const canCompareTarif = computed(() =>
  parallelDetail.value?.coding?.ina_cbg?.state !== 'UNGROUPABLE' &&
  (parallelDetail.value?.tarif_inacbg ?? 0) > 0 &&
  typeof parallelForm.tarif_idrg_simulasi === 'number' &&
  Number.isSafeInteger(parallelForm.tarif_idrg_simulasi) &&
  parallelForm.tarif_idrg_simulasi > 0,
)
const canCompareSeverity = computed(() =>
  parallelDetail.value?.coding?.ina_cbg?.state !== 'UNGROUPABLE' &&
  ['0', 'I', 'II', 'III'].includes(parallelDetail.value?.severity_inacbg.trim().toUpperCase() ?? '') &&
  parallelForm.severity_idrg !== '',
)
const canSaveSample = computed(() =>
  Boolean(parallelForm.idrg_code.trim()) && (canCompareTarif.value || canCompareSeverity.value),
)

async function loadAnalytics(version: number): Promise<void> {
  loading.value = true
  errorMessage.value = null
  try {
    const bundle = await fetchCodingIdrg(appStore.filters)
    if (version !== refreshVersion) return
    enableIdrg.value = bundle.enable_idrg
    appStore.enableIdrg = bundle.enable_idrg
    d05.value = bundle.d05
    d06.value = bundle.d06
    d07.value = bundle.d07
    apiNarrative.value = bundle.narrative
  } catch (err) {
    if (version !== refreshVersion) return
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat data Koding & Simulasi iDRG (D05–D07) dari server.'
    }
  } finally {
    if (version === refreshVersion) loading.value = false
  }
}

async function loadOperationalLists(version: number): Promise<void> {
  listLoading.value = true
  parallelListError.value = ''
  try {
    const query = {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      smf_code: appStore.filters.smf_code || undefined,
    }
    const [auditRes, parallelRes] = await Promise.allSettled([
      listCodingAudits(query),
      listIdrgParallel({
        ...query,
        jenis_rawat: appStore.filters.jenis_rawat === 'ALL' ? undefined : appStore.filters.jenis_rawat,
      }),
    ])
    if (version !== refreshVersion) return
    if (auditRes.status === 'fulfilled') {
      codingAudits.value = auditRes.value
    }
    if (parallelRes.status === 'fulfilled') {
      parallelCases.value = parallelRes.value
    } else {
      parallelCases.value = []
      parallelListError.value = parallelRes.reason instanceof ApiError
        ? parallelRes.reason.message
        : 'Gagal memuat register koding paralel.'
    }
  } finally {
    if (version === refreshVersion) listLoading.value = false
  }
}

async function loadAll(): Promise<void> {
  const version = ++refreshVersion
  await Promise.all([loadAnalytics(version), loadOperationalLists(version)])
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
  if (hasActiveDrilldown.value) {
    void loadDrilldownQueue(true, true)
  }
})

watch(
  () => [
    drilldownAuditCode.value,
    drilldownSeverity.value,
    drilldownUngroupableCode.value,
    appStore.filters.tahun,
    appStore.filters.bulan,
    appStore.filters.jenis_rawat,
    appStore.filters.smf_code,
  ],
  ([nextAudit, nextSev, nextUg], [prevAudit, prevSev, prevUg]) => {
    const queryChanged = nextAudit !== prevAudit || nextSev !== prevSev || nextUg !== prevUg
    void loadDrilldownQueue(true, queryChanged && hasActiveDrilldown.value)
  },
)

const isIdrgFallback = computed<boolean>(
  () => !enableIdrg.value && (d06.value?.paralel_count ?? 0) === 0 && (d07.value?.total_paralel ?? 0) === 0,
)

const targetAccPct = computed<number>(() => d05.value?.target_min_pct ?? 95)

const d05Status = computed<KpiTargetStatus>(() => {
  const val = d05.value?.akurasi_koding_tim_pct
  if (val === null || val === undefined) return 'NEUTRAL'
  return val >= targetAccPct.value ? 'ON_TARGET' : 'BELOW_TARGET'
})

const cakupanParalelPct = computed<number | null>(() => {
  const total = d06.value?.total_sep ?? 0
  if (total <= 0) return null
  return Number((((d06.value?.paralel_count ?? 0) * 100) / total).toFixed(2))
})

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (apiNarrative.value) return apiNarrative.value
  if (!d05.value && !d06.value) return null

  const acc = d05.value?.akurasi_koding_tim_pct ?? null
  const belowCount = (d05.value?.by_koder ?? []).filter(
    (k) => k.akurasi_pct !== null && k.akurasi_pct < targetAccPct.value,
  ).length

  const bullets: string[] = [
    `Akurasi koding tim: ${formatPercent(acc)} dari ${formatInteger(d05.value?.total_sampel ?? 0)} sampel (${formatInteger(belowCount)} koder di bawah target ${formatPercent(targetAccPct.value)}).`,
  ]
  if (isIdrgFallback.value) {
    bullets.push(
      'Simulasi iDRG belum aktif (ENABLE_IDRG=false) dan belum ada data koding paralel — sistem menampilkan baseline INA-CBG secara graceful tanpa error.',
    )
  } else {
    bullets.push(
      `Simulasi tarif iDRG (${formatInteger(d06.value?.paralel_count ?? 0)} kasus paralel): selisih ${formatRupiah(d06.value?.selisih_tarif_idrg ?? null)} (${formatPercent(d06.value?.dampak_persentase_pct ?? null)}).`,
    )
    bullets.push(
      `Deteksi Severity Drop: ${formatInteger(d07.value?.severity_drop_count ?? 0)} kasus (${formatPercent(d07.value?.severity_drop_pct ?? null)}).`,
    )
  }

  const severity =
    acc !== null && acc < targetAccPct.value
      ? 'WARNING'
      : (d07.value?.severity_drop_pct ?? 0) > 20
        ? 'WARNING'
        : 'OK'

  return {
    severity,
    headline: `Akurasi koding tim mencapai ${formatPercent(acc)} (target ≥ ${formatPercent(targetAccPct.value)}) dengan ${formatInteger(d05.value?.salah_berdampak_tarif ?? 0)} kesalahan berdampak tarif.`,
    bullets,
  }
})

/** D05 Chart: Akurasi Koding per Koder vs Target 95% */
const d05ChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = [...(d05.value?.by_koder ?? [])].sort(
    (a, b) => (a.akurasi_pct ?? -1) - (b.akurasi_pct ?? -1),
  )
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
          `<div style="font-weight:700;margin-bottom:4px">${row.kode_koder} (${formatSmfLabel(row.smf_code)})</div>`,
          `<div>Sampel: <strong>${formatInteger(row.sampel)}</strong> · Benar: <strong>${formatInteger(row.benar)}</strong></div>`,
          `<div>Salah Berdampak Tarif: <strong style="color:#be123c">${formatInteger(row.salah_berdampak_tarif)}</strong></div>`,
          `<div>Akurasi: <strong>${formatPercent(row.akurasi_pct)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 24, left: 48, right: 24, bottom: 44 },
    xAxis: {
      type: 'category',
      data: rows.map((r) => r.kode_koder),
      axisLabel: { color: '#475569', fontSize: 11, rotate: rows.length > 6 ? 20 : 0 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: 100,
      axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: 'Akurasi (%)',
        type: 'bar',
        barMaxWidth: 32,
        data: rows.map((r) => {
          const val = r.akurasi_pct ?? 0
          const color = val >= targetAccPct.value ? '#0d9488' : val >= 85 ? '#f59e0b' : '#e11d48'
          return {
            value: val,
            itemStyle: { color, borderRadius: [4, 4, 0, 0] },
          }
        }),
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: '#0284c7', type: 'dashed', width: 1.5 },
          label: {
            formatter: `Target ${targetAccPct.value}%`,
            color: '#0369a1',
            fontSize: 11,
          },
          data: [{ yAxis: targetAccPct.value }],
        },
      },
    ],
  }
})

/** D06 Chart: Simulasi Tarif INA-CBG vs iDRG per SMF */
const d06ChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = d06.value?.by_smf ?? []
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
        const selisihColor =
          row.selisih_tarif_idrg === null
            ? '#64748b'
            : row.selisih_tarif_idrg < 0
              ? '#be123c'
              : '#0f766e'
        return [
          `<div style="font-weight:700;margin-bottom:4px">${formatSmfLabel(row.smf_code)}</div>`,
          `<div>Kasus Paralel: <strong>${formatInteger(row.paralel_count)}</strong></div>`,
          `<div>Tarif INA-CBG: <strong>${formatRupiah(row.sum_tarif_inacbg_paralel)}</strong></div>`,
          `<div>Simulasi iDRG: <strong>${formatRupiah(row.sum_tarif_idrg_simulasi)}</strong></div>`,
          `<div>Selisih: <strong style="color:${selisihColor}">${formatRupiah(row.selisih_tarif_idrg)} (${formatPercent(row.dampak_persentase_pct)})</strong></div>`,
        ].join('')
      },
    },
    legend: { bottom: 0, textStyle: { color: '#475569', fontSize: 11 } },
    grid: { top: 20, left: 68, right: 20, bottom: 48 },
    xAxis: {
      type: 'category',
      data: rows.map((r) => formatSmfLabel(r.smf_code)),
      axisLabel: { color: '#475569', fontSize: 10, rotate: rows.length > 4 ? 18 : 0 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      axisLabel: {
        color: '#64748b',
        fontSize: 10,
        formatter: (val: number) => formatRupiahCompact(val),
      },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: 'INA-CBG Paralel',
        type: 'bar',
        barMaxWidth: 24,
        itemStyle: { color: '#0284c7', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.sum_tarif_inacbg_paralel),
      },
      {
        name: 'Simulasi iDRG',
        type: 'bar',
        barMaxWidth: 24,
        itemStyle: { color: '#0d9488', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.sum_tarif_idrg_simulasi),
      },
    ],
  }
})

/** D07 Chart: Heatmap Matrix Severity INA-CBG (Y) vs iDRG (X) */
const SEVERITY_LEVELS: SeverityLevel[] = ['0', 'I', 'II', 'III']

const d07HeatmapOption = computed<EChartsCoreOption | null>(() => {
  const cells = d07.value?.matrix ?? []
  if (cells.length === 0) return null

  const countMap = new Map<string, number>()
  let maxVal = 1
  for (const c of cells) {
    const key = `${c.severity_inacbg}|${c.severity_idrg}`
    countMap.set(key, (countMap.get(key) ?? 0) + (c.count ?? 0))
    if (c.count > maxVal) maxVal = c.count
  }

  const heatmapData: [number, number, number][] = []
  for (let y = 0; y < SEVERITY_LEVELS.length; y += 1) {
    for (let x = 0; x < SEVERITY_LEVELS.length; x += 1) {
      const inacbg = SEVERITY_LEVELS[y]
      const idrg = SEVERITY_LEVELS[x]
      const cnt = countMap.get(`${inacbg}|${idrg}`) ?? 0
      heatmapData.push([x, y, cnt])
    }
  }

  return {
    tooltip: {
      position: 'top',
      formatter: (params: unknown) => {
        const p = params as { value?: [number, number, number] }
        if (!p.value) return ''
        const [x, y, val] = p.value
        const inacbg = SEVERITY_LEVELS[y]
        const idrg = SEVERITY_LEVELS[x]
        const note = x < y ? ' <span style="color:#be123c;font-weight:700">(Severity Drop)</span>' : x > y ? ' <span style="color:#0f766e">(Naik)</span>' : ' (Tetap)'
        return `INA-CBG <strong>${inacbg}</strong> → iDRG <strong>${idrg}</strong>${note}<br/>Jumlah: <strong>${formatInteger(val)} kasus</strong>`
      },
    },
    grid: { top: 20, left: 74, right: 24, bottom: 48 },
    xAxis: {
      type: 'category',
      name: 'Severity iDRG',
      nameLocation: 'middle',
      nameGap: 28,
      nameTextStyle: { color: '#475569', fontSize: 11, fontWeight: 600 },
      data: SEVERITY_LEVELS.map((s) => `iDRG ${s}`),
      splitArea: { show: true },
      axisLabel: { color: '#334155', fontSize: 11 },
    },
    yAxis: {
      type: 'category',
      name: 'INA-CBG',
      nameTextStyle: { color: '#475569', fontSize: 11, fontWeight: 600 },
      data: SEVERITY_LEVELS.map((s) => `CBG ${s}`),
      splitArea: { show: true },
      axisLabel: { color: '#334155', fontSize: 11 },
    },
    visualMap: {
      min: 0,
      max: maxVal,
      show: false,
      inRange: {
        color: ['#f8fafc', '#bae6fd', '#38bdf8', '#0284c7', '#0f766e'],
      },
    },
    series: [
      {
        name: 'Matriks Severity',
        type: 'heatmap',
        data: heatmapData,
        label: {
          show: true,
          fontSize: 12,
          fontWeight: 700,
          formatter: (params: unknown) => {
            const p = params as { value?: [number, number, number] }
            const val = p.value?.[2] ?? 0
            return val > 0 ? formatInteger(val) : '0'
          },
        },
        emphasis: {
          itemStyle: {
            shadowBlur: 8,
            shadowColor: 'rgba(15, 23, 42, 0.25)',
          },
        },
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// CRUD Handlers
// ---------------------------------------------------------------------------

function openCreateAudit(): void {
  formError.value = null
  auditForm.tahun = appStore.filters.tahun
  auditForm.bulan = appStore.filters.bulan ?? new Date().getMonth() + 1
  auditForm.kode_koder = ''
  auditForm.smf_code = authStore.isSmfLocked
    ? authStore.lockedSmfCode
    : appStore.filters.smf_code || appStore.smfOptions[0]?.value || 'PENYAKIT_DALAM'
  auditForm.sampel = 30
  auditForm.benar = 29
  auditForm.salah_berdampak_tarif = 0
  auditForm.kesalahan_utama = ''
  showAuditModal.value = true
}

async function submitCreateAudit(): Promise<void> {
  formError.value = null
  const sampel = Math.round(Number(auditForm.sampel) || 0)
  const benar = Math.round(Number(auditForm.benar) || 0)
  const salahTarif = Math.round(Number(auditForm.salah_berdampak_tarif) || 0)

  if (!auditForm.kode_koder.trim() || !auditForm.smf_code) {
    formError.value = 'Kode Koder dan SMF (smf_code) wajib diisi.'
    return
  }
  if (sampel <= 0 || benar < 0 || benar > sampel) {
    formError.value = 'Jumlah sampel harus > 0 dan jumlah benar tidak boleh melebihi sampel.'
    return
  }
  if (salahTarif < 0 || salahTarif > sampel - benar) {
    formError.value = 'Salah berdampak tarif tidak boleh melebihi jumlah kasus salah (sampel - benar).'
    return
  }

  submitting.value = true
  try {
    await createCodingAudit({
      tahun: auditForm.tahun,
      bulan: auditForm.bulan,
      kode_koder: auditForm.kode_koder.trim().toUpperCase(),
      smf_code: auditForm.smf_code,
      sampel,
      benar,
      salah_berdampak_tarif: salahTarif,
      kesalahan_utama: auditForm.kesalahan_utama.trim() || undefined,
    })
    showAuditModal.value = false
    feedbackMessage.value = 'Hasil audit koding bulanan berhasil disimpan.'
    await loadAll()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal menyimpan data audit koding.'
  } finally {
    submitting.value = false
  }
}

function fillParallelGrouping(grouping?: IDRGGrouping): void {
  parallelForm.idrg_code = grouping?.idrg_code ?? ''
  parallelForm.severity_idrg = grouping?.severity_idrg ?? ''
  parallelForm.tarif_idrg_simulasi = grouping?.tarif_idrg_simulasi ?? ''
}

async function loadParallelDetail(noSep: string): Promise<void> {
  parallelRequest?.abort()
  selectedParallelSEP.value = noSep
  showClaimCodingCheck.value = false
  parallelResumeFields.value = null
  parallelDetail.value = null
  parallelLoading.value = Boolean(noSep)
  idrgSyncMessage.value = ''
  formError.value = null
  fillParallelGrouping()
  parallelForm.penyebab_beda = ''
  parallelForm.catatan = ''
  if (!noSep) return

  const request = new AbortController()
  parallelRequest = request
  try {
    const detail = await fetchIdrgParallelDetail(noSep, request.signal)
    if (request.signal.aborted) return
    parallelDetail.value = detail
    fillParallelGrouping(detail.record ?? detail.eklaim ?? undefined)
    parallelForm.penyebab_beda = detail.record?.penyebab_beda ?? ''
    parallelForm.catatan = detail.record?.catatan ?? ''
  } catch (err) {
    if (!request.signal.aborted) {
      formError.value = err instanceof ApiError ? err.message : 'Gagal memuat rincian SEP.'
    }
  } finally {
    if (!request.signal.aborted) parallelLoading.value = false
  }
}

function selectParallelClaim(claim: OperationalClaimOption | null): void {
  void loadParallelDetail(claim?.no_sep ?? '')
}

function useParallelResumeCodes(fields: ResumeCheckFields): void {
  parallelResumeFields.value = { ...fields }
  showClaimCodingCheck.value = true
}

function toggleParallelCodingCheck(): void {
  parallelResumeFields.value = null
  showClaimCodingCheck.value = !showClaimCodingCheck.value
}

function openCreateParallel(noSep = ''): void {
  editingParallelSEP.value = noSep
  showParallelModal.value = true
  void loadParallelDetail(noSep)
}

function closeParallelModal(): void {
  parallelRequest?.abort()
  showParallelModal.value = false
}

onBeforeUnmount(() => {
  parallelRequest?.abort()
  drilldownRequest?.abort()
})

async function syncParallelIDRG(): Promise<void> {
  const detail = parallelDetail.value
  if (!detail?.can_sync_eklaim || syncingIDRG.value || submitting.value) return

  const previous = detail.eklaim
  const canPrefill = !detail.record &&
    parallelForm.idrg_code === (previous?.idrg_code ?? '') &&
    parallelForm.severity_idrg === (previous?.severity_idrg ?? '') &&
    parallelForm.tarif_idrg_simulasi === (previous?.tarif_idrg_simulasi ?? '')

  const request = new AbortController()
  parallelRequest = request
  syncingIDRG.value = true
  idrgSyncMessage.value = ''
  formError.value = null

  try {
    const result = await syncIdrgClaim(detail.no_sep, request.signal)
    if (request.signal.aborted) return
    if (result.status === 'CLAIM_NOT_FOUND') {
      idrgSyncMessage.value = 'E-Klaim belum menemukan SEP ini.'
      return
    }
    parallelDetail.value = { ...detail, eklaim: result.eklaim, coding: result.coding }
    if (result.status === 'UNGROUPABLE') {
      if (canPrefill) fillParallelGrouping()
      idrgSyncMessage.value = 'Grouper iDRG mengembalikan hasil ungroupable. Periksa kode dan dokumentasi sebelum melanjutkan.'
    } else if (result.status === 'NO_RESULT') {
      idrgSyncMessage.value = 'E-Klaim belum mengembalikan hasil grouping iDRG pada pembacaan ini.'
    } else if (result.eklaim) {
      if (canPrefill) fillParallelGrouping(result.eklaim)
      idrgSyncMessage.value = canPrefill
        ? 'Hasil iDRG tersinkron dan sudah terisi pada formulir.'
        : 'Hasil iDRG tersinkron. Pilih Gunakan hasil E-Klaim untuk menyalinnya ke formulir.'
    }
    void loadAll()
  } catch (err) {
    if (!request.signal.aborted) {
      formError.value = err instanceof ApiError ? err.message : 'Gagal menyinkronkan hasil iDRG.'
    }
  } finally {
    syncingIDRG.value = false
  }
}

async function submitCreateParallel(status: IDRGParallelStatus): Promise<void> {
  const detail = parallelDetail.value
  if (!detail || submitting.value || syncingIDRG.value) return
  formError.value = null
  const tariff = parallelForm.tarif_idrg_simulasi
  if (tariff !== '' && (!Number.isSafeInteger(tariff) || tariff <= 0)) {
    formError.value = 'Isi tarif dengan rupiah bulat di atas Rp0, atau kosongkan.'
    return
  }
  if (status === 'READY' && !canSaveSample.value) {
    formError.value = 'Isi kode iDRG serta pasangan tarif atau severity yang valid untuk menyimpan sampel.'
    return
  }
  submitting.value = true
  try {
    await createIdrgParallel({
      no_sep: detail.no_sep,
      status,
      idrg_code: parallelForm.idrg_code.trim().toUpperCase(),
      severity_idrg: parallelForm.severity_idrg,
      tarif_idrg_simulasi: tariff === '' ? null : tariff,
      penyebab_beda: parallelForm.penyebab_beda || null,
      catatan: parallelForm.catatan.trim() || undefined,
    })
    closeParallelModal()
    feedbackMessage.value = status === 'DRAFT' ? 'Draf koding paralel disimpan.' : 'Sampel koding paralel disimpan.'
    await loadAll()
  } catch (err) {
    formError.value = err instanceof ApiError ? err.message : 'Gagal menyimpan data koding paralel iDRG.'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <!-- Global Filter Bar -->
    <FilterBar :loading="loading" @refresh="loadAll()" />

    <!-- Alerts -->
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

    <!-- Feature Flag / Graceful Fallback Banner -->
    <section
      class="card-surface flex flex-wrap items-start justify-between gap-3 border-l-4 p-4"
      :class="isIdrgFallback ? 'border-l-amber-500 bg-amber-50/40' : 'border-l-clinical-600'"
    >
      <div class="flex items-start gap-2.5">
        <Info class="mt-0.5 h-4 w-4 shrink-0" :class="isIdrgFallback ? 'text-amber-600' : 'text-clinical-600'" />
        <div>
          <p class="text-sm font-bold text-slate-900">
            Status Transisi iDRG Q1 2027:
            <span :class="enableIdrg ? 'text-clinical-700' : 'text-amber-800'">
              {{ enableIdrg ? 'ENABLE_IDRG=true (Aktif)' : 'ENABLE_IDRG=false (Mode Fallback INA-CBG)' }}
            </span>
          </p>
          <p v-if="isIdrgFallback" class="mt-0.5 text-xs text-slate-600">
            Simulasi iDRG belum diaktifkan dan belum terdapat sampel koding paralel pada filter ini.
            Panel D06 &amp; D07 berjalan pada mode <strong>graceful fallback</strong> tanpa error. Anda tetap dapat
            mencatat sampel koding paralel melalui form <code class="font-mono">FRM-006</code> di bawah.
          </p>
          <p v-else class="mt-0.5 text-xs text-slate-600">
            <strong>{{ formatInteger(d06?.paralel_count ?? 0) }}</strong> pasangan tarif D06 dan
            <strong>{{ formatInteger(d07?.total_paralel ?? 0) }}</strong> pasangan severity D07.
          </p>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="no-print inline-flex items-center gap-1.5 rounded-lg border border-clinical-200 bg-white px-3 py-1.5 text-xs font-semibold text-clinical-700 shadow-sm transition-colors hover:bg-clinical-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
          @click="showQuickRefDrawer = true"
        >
          <BookOpen class="h-3.5 w-3.5" />
          Referensi INA-CBG vs iDRG
        </button>
        <span
          class="badge-pill text-[11px] font-semibold"
          :class="enableIdrg ? 'bg-clinical-50 text-clinical-700' : 'bg-amber-100 text-amber-800'"
        >
          {{ isIdrgFallback ? 'INACTIVE_FALLBACK' : 'IDRG_SIMULATION' }}
        </span>
      </div>
    </section>

    <!-- Jawaban Singkat -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Mutu Koding & Kesiapan iDRG (D05–D07)"
      subtitle="Ringkasan akurasi koding tim terhadap target 95%, dampak simulasi tarif iDRG, dan Severity Drop"
      :loading="loading"
    />

    <!-- D05–D07 KPI Summary -->
    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-5">
      <KpiCard
        code="D05"
        label="Akurasi Koding Tim"
        :value="d05?.akurasi_koding_tim_pct ?? null"
        format="percent"
        :target-label="`Target ≥ ${formatPercent(targetAccPct)}`"
        :status="d05Status"
        :delta-text="d05 ? `${formatInteger(d05.total_benar)} / ${formatInteger(d05.total_sampel)} sampel` : null"
        :loading="loading"
      />
      <KpiCard
        code="D05"
        label="Salah Berdampak Tarif"
        :value="d05?.salah_berdampak_tarif ?? null"
        format="integer"
        target-label="Kasus audit berdampak rupiah"
        :delta-tone="(d05?.salah_berdampak_tarif ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
      <KpiCard
        code="D06"
        label="Cakupan Koding Paralel"
        :value="cakupanParalelPct"
        format="percent"
        target-label="Target kesiapan CKL-027 ≥ 95%"
        :delta-text="d06 ? `${formatInteger(d06.paralel_count)} / ${formatInteger(d06.total_sep)} SEP` : null"
        :loading="loading"
      />
      <KpiCard
        code="D06"
        label="Selisih Tarif iDRG"
        :value="isIdrgFallback ? null : (d06?.selisih_tarif_idrg ?? null)"
        format="rupiah"
        target-label="iDRG Simulasi − INA-CBG"
        :delta-text="!isIdrgFallback && d06 ? `Dampak ${formatPercent(d06.dampak_persentase_pct)}` : 'Mode fallback'"
        :delta-tone="(d06?.selisih_tarif_idrg ?? 0) < 0 ? 'negative' : 'positive'"
        :loading="loading"
      />
      <KpiCard
        code="D07"
        label="Severity Drop Rate"
        :value="isIdrgFallback ? null : (d07?.severity_drop_pct ?? null)"
        format="percent"
        target-label="iDRG lebih rendah dari INA-CBG"
        :delta-text="!isIdrgFallback && d07 ? `${formatInteger(d07.severity_drop_count)} / ${formatInteger(d07.total_paralel)} paralel` : 'Mode fallback'"
        :delta-tone="(d07?.severity_drop_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
    </section>

    <!-- D05: Akurasi Koding Chart & Table -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-5">
      <div class="card-surface print-avoid-break p-5 lg:col-span-3">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D05 — Akurasi Koding per Koder vs Target 95%</h2>
          <p class="text-xs text-slate-500">
            Audit bulanan per koder &amp; SMF (<code class="font-mono">FRM-020</code>). Diurutkan dari akurasi terendah.
          </p>
        </div>
        <BaseChart
          :option="d05ChartOption"
          :loading="loading"
          height="270px"
          empty-text="Belum ada data audit koding (D05) untuk filter ini."
          aria-label="Grafik D05 Akurasi Koding per Koder"
        />
      </div>

      <div class="card-surface print-avoid-break overflow-hidden lg:col-span-2">
        <div class="border-b border-slate-200 px-4 py-3">
          <h3 class="text-sm font-bold text-slate-900">Rincian Akurasi per Koder</h3>
        </div>
        <div class="max-h-[310px] overflow-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-3 py-2.5">Koder / SMF</th>
                <th class="px-3 py-2.5 text-right">Benar/Sampel</th>
                <th class="px-3 py-2.5 text-right">Dampak Tarif</th>
                <th class="px-3 py-2.5 text-right">Akurasi</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="(d05?.by_koder ?? []).length === 0">
                <td colspan="4" class="px-3 py-6 text-center text-slate-500">
                  Belum ada hasil audit koding.
                </td>
              </tr>
              <tr
                v-for="row in d05?.by_koder ?? []"
                :key="`${row.kode_koder}-${row.smf_code}`"
                class="hover:bg-slate-50/70"
              >
                <td class="px-3 py-2">
                  <div class="font-mono text-[11px] font-bold text-slate-900">{{ row.kode_koder }}</div>
                  <div class="text-[10px] text-slate-500">{{ formatSmfLabel(row.smf_code) }}</div>
                </td>
                <td class="px-3 py-2 text-right tabular-nums">
                  {{ formatInteger(row.benar) }}/{{ formatInteger(row.sampel) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-semibold tabular-nums"
                  :class="row.salah_berdampak_tarif > 0 ? 'text-rose-700' : 'text-slate-500'"
                >
                  {{ formatInteger(row.salah_berdampak_tarif) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-bold tabular-nums"
                  :class="
                    row.akurasi_pct !== null && row.akurasi_pct >= targetAccPct
                      ? 'text-emerald-700'
                      : 'text-rose-700'
                  "
                >
                  {{ formatPercent(row.akurasi_pct) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- D06 & D07 Charts -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D06 — Simulasi Tarif INA-CBG vs iDRG per SMF</h2>
          <p class="text-xs text-slate-500">
            Membandingkan SEP dengan tarif INA-CBG dan iDRG yang keduanya lebih dari Rp0.
          </p>
        </div>
        <BaseChart
          :option="d06ChartOption"
          :loading="loading"
          height="270px"
          :empty-text="
            isIdrgFallback
              ? 'Mode Fallback aktif: belum ada data simulasi iDRG per SMF.'
              : 'Belum ada data simulasi tarif iDRG untuk filter yang dipilih.'
          "
          aria-label="Grafik D06 Simulasi Tarif INA-CBG vs iDRG"
        />
      </div>

      <div class="card-surface print-avoid-break p-5">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D07 — Matriks Pergeseran Severity (INA-CBG → iDRG)</h2>
          <p class="text-xs text-slate-500">
            Sel di sebelah kiri diagonal utama menandakan <strong>Severity Drop</strong> (tingkat keparahan iDRG lebih rendah).
          </p>
        </div>
        <BaseChart
          :option="d07HeatmapOption"
          :loading="loading"
          height="270px"
          :empty-text="
            isIdrgFallback
              ? 'Mode Fallback aktif: matriks Severity Drop akan terisi saat data koding paralel tersedia.'
              : 'Belum ada data matriks severity untuk filter ini.'
          "
          aria-label="Heatmap D07 Matriks Severity INA-CBG vs iDRG"
        />
      </div>
    </section>

    <SeverityPilotPanel />

    <!-- Modul A: Kit Self-Audit 8 Butir Pre-Submit (Non-Punitif, Terpisah dari D05 FRM-020) -->
    <SelfAuditPreSubmitPanel />

    <div v-if="canInputParallel" class="no-print space-y-3">
      <button type="button" :aria-expanded="showManualCodingCheck"
        class="inline-flex items-center gap-2 rounded-lg border border-clinical-200 bg-white px-3 py-2 text-xs font-semibold text-clinical-700"
        @click="showManualCodingCheck = !showManualCodingCheck">
        <BookOpen class="h-4 w-4" />{{ showManualCodingCheck ? 'Tutup Periksa Koding' : 'Periksa Koding Manual' }}
      </button>
      <CodingCheckPanel v-if="showManualCodingCheck" @open-quick-ref="showQuickRefDrawer = true" />
    </div>

    <!-- Antrean Tindak Lanjut Audit E-Klaim 5.10.x (1-Click Drill-Down Queue) -->
    <section
      v-if="hasActiveDrilldown"
      ref="drilldownSectionRef"
      aria-label="Antrean Tindak Lanjut Audit E-Klaim 5.10.x"
      class="card-surface overflow-hidden border-l-4 border-l-clinical-600"
    >
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-200 bg-slate-50/70 px-5 py-3.5">
        <div class="space-y-1.5">
          <div class="flex flex-wrap items-center gap-2">
            <ShieldAlert class="h-4 w-4 text-clinical-700" aria-hidden="true" />
            <h2 class="text-sm font-bold text-slate-900">
              Antrean Tindak Lanjut Audit E-Klaim 5.10.x
            </h2>
            <span class="badge-pill bg-clinical-100 text-clinical-800 font-semibold tabular-nums">
              {{ formatInteger(drilldownTotal) }} SEP
            </span>
          </div>
          <div class="flex flex-wrap items-center gap-1.5 text-[11px]">
            <span class="text-slate-500">Filter aktif:</span>
            <span
              v-if="drilldownAuditCode"
              class="inline-flex items-center rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 font-semibold text-amber-950"
            >
              Audit: {{ formatAuditCodeLabel(drilldownAuditCode) }}
            </span>
            <span
              v-if="drilldownSeverity"
              class="inline-flex items-center rounded-md border px-2 py-0.5 font-semibold"
              :class="auditSeverityStyle(drilldownSeverity).card"
            >
              Severity: {{ drilldownSeverity }}
            </span>
            <span
              v-if="drilldownUngroupableCode"
              class="inline-flex items-center rounded-md border border-rose-200 bg-rose-50 px-2 py-0.5 font-mono font-semibold text-rose-900"
            >
              Ungroupable: {{ drilldownUngroupableCode }}
            </span>
          </div>
        </div>
        <button
          type="button"
          class="no-print inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-100"
          @click="resetDrilldownFilter()"
        >
          <X class="h-3.5 w-3.5" aria-hidden="true" />
          <span>Reset Filter</span>
        </button>
      </div>

      <div class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-600">
            <tr>
              <th scope="col" class="px-4 py-2.5">No. SEP &amp; Tgl Pulang</th>
              <th scope="col" class="px-4 py-2.5">SMF / Jenis</th>
              <th scope="col" class="px-4 py-2.5">INA-CBG &amp; iDRG</th>
              <th scope="col" class="px-4 py-2.5">Sinyal Audit</th>
              <th scope="col" class="px-4 py-2.5 text-right">Tarif INA-CBG</th>
              <th v-if="canInputAudit || canInputParallel" scope="col" class="no-print px-4 py-2.5 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="drilldownLoading">
              <td :colspan="canInputAudit || canInputParallel ? 6 : 5" class="px-4 py-6 text-center text-slate-500">
                Memuat antrean SEP E-Klaim 5.10.x…
              </td>
            </tr>
            <tr v-else-if="drilldownError">
              <td :colspan="canInputAudit || canInputParallel ? 6 : 5" role="alert" class="px-4 py-6 text-center text-rose-700">
                {{ drilldownError }}
              </td>
            </tr>
            <tr v-else-if="drilldownItems.length === 0">
              <td :colspan="canInputAudit || canInputParallel ? 6 : 5" class="px-4 py-6 text-center text-slate-500">
                Tidak ada SEP yang cocok dengan filter sinyal risiko pada periode ini.
              </td>
            </tr>
            <tr v-for="item in drilldownItems" :key="item.no_sep" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5">
                <div class="font-mono text-[11px] font-bold text-slate-900">{{ item.no_sep }}</div>
                <div class="text-[11px] text-slate-500">{{ item.tgl_pulang }}</div>
              </td>
              <td class="px-4 py-2.5">
                <div class="font-semibold text-slate-800">{{ formatSmfLabel(item.smf_code) }}</div>
                <div class="text-[11px] text-slate-500">{{ item.jenis_rawat }}</div>
              </td>
              <td class="px-4 py-2.5">
                <div class="font-mono text-[11px] font-semibold text-slate-800">{{ item.ina_cbg_code || '—' }}</div>
                <div v-if="item.idrg_ungroupable_code" class="mt-0.5 font-mono text-[11px] font-bold text-rose-700">
                  {{ item.idrg_ungroupable_code }} (Ungroupable)
                </div>
                <div v-else-if="item.idrg_code" class="mt-0.5 font-mono text-[11px] text-clinical-700">
                  iDRG {{ item.idrg_code }}
                </div>
              </td>
              <td class="px-4 py-2.5">
                <div class="flex flex-wrap gap-1">
                  <span
                    v-for="(flag, idx) in item.audit_flags"
                    :key="`${item.no_sep}-${flag.code}-${idx}`"
                    class="inline-flex items-center rounded px-1.5 py-0.5 text-[10px] font-bold"
                    :class="auditSeverityStyle(flag.severity).badge"
                    :title="flag.message"
                  >
                    {{ formatAuditCodeLabel(flag.code) }}
                  </span>
                  <span v-if="item.audit_flags.length === 0 && item.ungroupable_info" class="text-[11px] text-rose-800">
                    {{ item.ungroupable_info.title }}
                  </span>
                </div>
              </td>
              <td class="px-4 py-2.5 text-right font-semibold tabular-nums text-slate-900">
                {{ formatRupiah(item.tarif_inacbg || null) }}
              </td>
              <td v-if="canInputAudit || canInputParallel" class="no-print px-4 py-2.5 text-right whitespace-nowrap">
                <button
                  type="button"
                  class="rounded-md bg-clinical-600 px-2.5 py-1.5 text-[11px] font-semibold text-white hover:bg-clinical-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
                  @click="handleDrilldownReview(item.no_sep)"
                >
                  {{ canInputAudit ? 'Telaah SEP' : 'Lihat Detail iDRG' }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div
        v-if="drilldownTotal > DRILLDOWN_LIMIT"
        class="no-print flex items-center justify-between border-t border-slate-200 bg-slate-50/70 px-5 py-2.5 text-xs text-slate-600"
      >
        <span class="tabular-nums">
          Menampilkan {{ formatInteger(drilldownOffset + 1) }}–{{ formatInteger(Math.min(drilldownOffset + drilldownItems.length, drilldownTotal)) }}
          dari {{ formatInteger(drilldownTotal) }} SEP
        </span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="drilldownOffset <= 0 || drilldownLoading"
            class="rounded-md border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="changeDrilldownPage(-1)"
          >
            Sebelumnya
          </button>
          <button
            type="button"
            :disabled="drilldownOffset + DRILLDOWN_LIMIT >= drilldownTotal || drilldownLoading"
            class="rounded-md border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="changeDrilldownPage(1)"
          >
            Berikutnya
          </button>
        </div>
      </div>
    </section>

    <!-- Operational Forms & Lists: Coding Audits & iDRG Parallel -->
    <section class="card-surface overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5">
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="
              activeOpsTab === 'audit'
                ? 'bg-clinical-600 text-white'
                : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
            "
            @click="activeOpsTab = 'audit'"
          >
            Audit Koding Bulanan ({{ formatInteger(codingAudits.length) }})
          </button>
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="
              activeOpsTab === 'parallel'
                ? 'bg-clinical-600 text-white'
                : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
            "
            @click="activeOpsTab = 'parallel'"
          >
            Koding Paralel iDRG ({{ formatInteger(parallelCases.length) }})
          </button>
        </div>

        <div class="no-print flex items-center gap-2">
          <button
            v-if="activeOpsTab === 'audit' && canInputAudit"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
            @click="openCreateAudit()"
          >
            <Plus class="h-3.5 w-3.5" />
            Input Audit Koding
          </button>
          <button
            v-if="activeOpsTab === 'parallel' && canInputParallel"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
            @click="openCreateParallel()"
          >
            <Plus class="h-3.5 w-3.5" />
            Input Koding Paralel iDRG
          </button>
        </div>
      </div>

      <!-- Coding Audits Table -->
      <div v-if="activeOpsTab === 'audit'" class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">Periode</th>
              <th class="px-4 py-3">Kode Koder</th>
              <th class="px-4 py-3">SMF</th>
              <th class="px-4 py-3 text-right">Sampel</th>
              <th class="px-4 py-3 text-right">Benar</th>
              <th class="px-4 py-3 text-right">Salah Tarif</th>
              <th class="px-4 py-3">Kesalahan Utama</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="listLoading && codingAudits.length === 0">
              <td colspan="7" class="px-4 py-6 text-center text-slate-500">Memuat data audit koding...</td>
            </tr>
            <tr v-else-if="codingAudits.length === 0">
              <td colspan="7" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan audit koding untuk filter ini.
              </td>
            </tr>
            <tr v-for="row in codingAudits" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5 tabular-nums">
                {{ SHORT_MONTH_LABELS[(row.bulan - 1 + 12) % 12] }} {{ row.tahun }}
              </td>
              <td class="px-4 py-2.5 font-mono text-[11px] font-bold text-slate-900">{{ row.kode_koder }}
                <span class="block font-sans text-[10px] font-normal text-slate-500">{{ row.sumber === 'SEP' ? 'Telaah SEP' : 'Manual' }}</span>
              </td>
              <td class="px-4 py-2.5">{{ formatSmfLabel(row.smf_code) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.sampel) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums text-emerald-700">{{ formatInteger(row.benar) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums text-rose-700">
                {{ formatInteger(row.salah_berdampak_tarif) }}
                <span v-if="row.dampak_belum_dinilai" class="block text-[10px] font-normal text-amber-800">
                  {{ formatInteger(row.dampak_belum_dinilai) }} belum diukur
                </span>
              </td>
              <td class="px-4 py-2.5 text-slate-600">{{ row.kesalahan_utama || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- iDRG Parallel Cases Table -->
      <div v-else class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">SEP</th>
              <th class="px-4 py-3">Status</th>
              <th class="px-4 py-3">Kode iDRG</th>
              <th class="px-4 py-3 text-center">Severity iDRG</th>
              <th class="px-4 py-3 text-right">Tarif Simulasi iDRG</th>
              <th class="px-4 py-3 text-center">Penyebab Beda</th>
              <th class="px-4 py-3">Catatan</th>
              <th v-if="canInputParallel" class="px-4 py-3">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="listLoading">
              <td :colspan="canInputParallel ? 8 : 7" class="px-4 py-6 text-center text-slate-500">Memuat data koding paralel iDRG...</td>
            </tr>
            <tr v-else-if="parallelListError">
              <td :colspan="canInputParallel ? 8 : 7" class="px-4 py-6 text-center text-rose-700" role="alert">{{ parallelListError }}</td>
            </tr>
            <tr v-else-if="parallelCases.length === 0">
              <td :colspan="canInputParallel ? 8 : 7" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan koding paralel iDRG untuk filter ini.
              </td>
            </tr>
            <template v-else>
              <tr v-for="row in parallelCases" :key="row.id" class="hover:bg-slate-50/70">
                <td class="px-4 py-2.5">
                  <div class="font-mono text-[11px] font-semibold text-slate-900">{{ row.no_sep }}</div>
                  <div class="mt-1 text-slate-500">{{ row.tgl_pulang }} · {{ row.jenis_rawat }} · {{ formatSmfLabel(row.smf_code) }}</div>
                </td>
                <td class="px-4 py-2.5">
                  <span class="badge-pill whitespace-nowrap text-[10px] font-semibold"
                    :class="row.status === 'DRAFT' ? 'bg-amber-100 text-amber-800' : 'bg-emerald-100 text-emerald-800'">
                    {{ row.status === 'DRAFT' ? 'Draf' : 'Siap dibandingkan' }}
                  </span>
                </td>
                <td class="px-4 py-2.5 font-mono text-[11px] font-semibold text-clinical-700">{{ row.idrg_code || '—' }}</td>
                <td class="px-4 py-2.5 text-center">
                  <span class="badge-pill bg-slate-100 text-[10px] font-bold text-slate-800">
                    {{ row.severity_idrg || '—' }}
                  </span>
                </td>
                <td class="px-4 py-2.5 text-right font-semibold tabular-nums">
                  {{ formatRupiah(row.tarif_idrg_simulasi) }}
                </td>
                <td class="px-4 py-2.5 text-center font-mono text-[11px]">{{ row.penyebab_beda || '—' }}</td>
                <td class="px-4 py-2.5 text-slate-600">{{ row.catatan || '—' }}</td>
                <td v-if="canInputParallel" class="px-4 py-2.5">
                  <button type="button" class="font-semibold text-clinical-700 hover:underline" @click="openCreateParallel(row.no_sep)">
                    {{ row.status === 'DRAFT' ? 'Lanjutkan' : 'Ubah' }}
                  </button>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </section>

    <CodingAuditCasesPanel ref="auditCasesPanelRef" v-if="canInputAudit && activeOpsTab === 'audit'" :year="appStore.filters.tahun"
      :month="appStore.filters.bulan ?? null" :scope="appStore.filters.smf_code || ''" :smf-options="appStore.smfOptions"
      @saved="loadAll()" @open-quick-ref="showQuickRefDrawer = true" />

    <!-- Modal: Input Coding Audit (FRM-020) -->
    <Teleport to="body">
      <div
        v-if="showAuditModal"
        class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
        @keydown.esc="!submitting && (showAuditModal = false)"
      >
        <div
          role="dialog"
          aria-modal="true"
          aria-labelledby="frm-020-title"
          class="max-h-[calc(100dvh-2rem)] w-full max-w-lg overflow-y-auto rounded-xl bg-white p-5 shadow-xl"
        >
          <div class="flex items-center justify-between border-b border-slate-200 pb-3">
            <h3 id="frm-020-title" class="text-sm font-bold text-slate-900">Input Audit Koding Bulanan (FRM-020)</h3>
            <button type="button" aria-label="Tutup formulir" class="text-slate-400 hover:text-slate-700" @click="showAuditModal = false">
              <X class="h-4 w-4" />
            </button>
          </div>

          <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreateAudit">
            <div v-if="formError" role="alert" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
              {{ formError }}
            </div>

            <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2">
              <span class="text-[11px] text-slate-600">Rekap otomatis dari Telaah SEP (bila tersedia pada bulan ini):</span>
              <button
                type="button"
                :disabled="!matchingSepAuditRow || submitting"
                :title="matchingSepAuditRow ? `Salin angka dari Telaah SEP ${matchingSepAuditRow.kode_koder}` : 'Belum ada data Telaah SEP untuk periode/koder/SMF terpilih'"
                class="rounded-md border border-clinical-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50 disabled:cursor-not-allowed disabled:opacity-50"
                @click="fillAuditFromSepCases"
              >
                Isi dari Telaah SEP
              </button>
            </div>

            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label class="block font-semibold text-slate-700">Tahun *</label>
                <input
                  v-model.number="auditForm.tahun"
                  type="number"
                  min="2024"
                  max="2035"
                  required
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
              <div>
                <label class="block font-semibold text-slate-700">Bulan *</label>
                <select
                  v-model.number="auditForm.bulan"
                  required
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                >
                  <option v-for="(label, idx) in SHORT_MONTH_LABELS" :key="label" :value="idx + 1">
                    {{ idx + 1 }} — {{ label }}
                  </option>
                </select>
              </div>
              <div>
                <label class="block font-semibold text-slate-700">Kode Koder *</label>
                <input
                  v-model="auditForm.kode_koder"
                  type="text"
                  list="frm-020-koder-list"
                  required
                  autocomplete="off"
                  placeholder="KDR-01"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs uppercase"
                />
                <datalist id="frm-020-koder-list">
                  <option v-for="code in knownKoderCodes" :key="code" :value="code" />
                </datalist>
              </div>
              <div>
                <label class="block font-semibold text-slate-700">SMF *</label>
                <select
                  v-model="auditForm.smf_code"
                  required
                  :disabled="authStore.isSmfLocked"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                >
                  <option value="" disabled>Pilih SMF</option>
                  <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                    {{ smf.label }}
                  </option>
                </select>
              </div>
              <div>
                <label class="block font-semibold text-slate-700">Jumlah Sampel *</label>
                <input
                  v-model.number="auditForm.sampel"
                  type="number"
                  min="1"
                  required
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
              <div>
                <label class="block font-semibold text-slate-700">Jumlah Benar *</label>
                <input
                  v-model.number="auditForm.benar"
                  type="number"
                  min="0"
                  :max="auditForm.sampel"
                  required
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>

              <!-- Live Preview Strip -->
              <div class="sm:col-span-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2">
                <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                  <span class="font-semibold text-slate-700">
                    Akurasi:
                    <strong
                      class="tabular-nums"
                      :class="
                        auditLiveAccuracyPct === null
                          ? 'text-slate-500'
                          : auditLiveAccuracyPct >= targetAccPct
                            ? 'text-emerald-700'
                            : 'text-rose-700'
                      "
                    >
                      {{ auditLiveAccuracyPct !== null ? `${auditLiveAccuracyPct.toFixed(1).replace('.', ',')}%` : '—' }}
                    </strong>
                    · Salah:
                    <strong class="tabular-nums text-slate-900">{{ formatInteger(auditLiveWrongCount) }} kasus</strong>
                  </span>
                  <span class="text-slate-500">Target ≥ {{ formatPercent(targetAccPct) }}</span>
                </div>
                <p v-if="auditValidationError" role="alert" class="mt-1 font-semibold text-rose-700">
                  {{ auditValidationError }}
                </p>
              </div>

              <div class="sm:col-span-2">
                <label class="block font-semibold text-slate-700">Salah Berdampak Tarif</label>
                <input
                  v-model.number="auditForm.salah_berdampak_tarif"
                  type="number"
                  min="0"
                  :max="auditLiveWrongCount"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
                />
              </div>
            </div>

            <div class="space-y-1.5">
              <label class="block font-semibold text-slate-700">Kesalahan Utama (Zero PII)</label>
              <input
                v-model="auditForm.kesalahan_utama"
                type="text"
                placeholder="Contoh: Komorbid/CC belum dikode"
                class="w-full rounded-lg border px-3 py-2 text-xs"
                :class="auditPiiWarning ? 'border-rose-400 bg-rose-50/50 text-rose-900' : 'border-slate-300'"
              />
              <p v-if="auditPiiWarning" role="alert" class="text-[11px] font-semibold text-rose-700">
                Terdeteksi deret angka ≥ 10 digit (potensi NIK / No. SEP / No. RM). Hapus data identitas pasien agar mematuhi Zero-PII.
              </p>
              <div class="flex flex-wrap gap-1.5 pt-0.5">
                <button
                  v-for="chip in COMMON_AUDIT_ERRORS"
                  :key="chip"
                  type="button"
                  class="rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:border-clinical-300 hover:bg-clinical-50 hover:text-clinical-800"
                  @click="appendAuditErrorChip(chip)"
                >
                  + {{ chip }}
                </button>
              </div>
            </div>

            <div class="flex justify-end gap-2 pt-2">
              <button
                type="button"
                class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
                @click="showAuditModal = false"
              >
                Batal
              </button>
              <button
                type="submit"
                :disabled="submitting || Boolean(auditValidationError) || auditPiiWarning"
                class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
              >
                {{ submitting ? 'Menyimpan...' : 'Simpan Audit' }}
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>

    <!-- Modal: Input iDRG Parallel Case -->
    <div
      v-if="showParallelModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
      @keydown.esc="!submitting && !syncingIDRG && closeParallelModal()"
    >
      <div role="dialog" aria-modal="true" aria-labelledby="frm-006-title"
        class="max-h-[calc(100dvh-2rem)] w-full max-w-2xl overflow-y-auto rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 id="frm-006-title" class="text-sm font-bold text-slate-900">Koding Paralel iDRG (FRM-006)</h3>
          <button type="button" aria-label="Tutup formulir" :disabled="submitting || syncingIDRG"
            class="text-slate-400 hover:text-slate-700" @click="closeParallelModal()">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreateParallel('READY')">
          <ClaimSepField id="frm-006-sep" :existing-sep="editingParallelSEP || undefined"
            :disabled="submitting || syncingIDRG" @select="selectParallelClaim" />
          <p v-if="parallelLoading" role="status" class="text-slate-600">Memuat rincian SEP…</p>
          <div v-if="formError" role="alert" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
            <button v-if="selectedParallelSEP && !parallelDetail" type="button" class="ml-1 font-semibold underline"
              @click="loadParallelDetail(selectedParallelSEP)">Coba lagi</button>
          </div>

          <template v-if="parallelDetail">
            <p class="text-slate-600">Pulang {{ parallelDetail.tgl_pulang }} · {{ parallelDetail.jenis_rawat }} · {{ formatSmfLabel(parallelDetail.smf_code) }}</p>
            <div class="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2">
              <h4 class="font-semibold text-slate-800">Hasil Grouper INA-CBG</h4>
              <p v-if="parallelDetail.coding?.ina_cbg?.state === 'UNGROUPABLE'" class="mt-1 font-semibold text-rose-700">
                Ungroupable · {{ parallelDetail.coding.ina_cbg.code }} {{ parallelDetail.coding.ina_cbg.description }}
              </p>
              <dl class="mt-2 grid grid-cols-3 gap-2">
                <div>
                  <dt class="text-slate-500">Kode</dt>
                  <dd class="font-mono font-semibold">{{ parallelDetail.ina_cbg_code || '—' }}</dd>
                </div>
                <div>
                  <dt class="text-slate-500">Severity</dt>
                  <dd class="font-semibold">{{ parallelDetail.coding?.ina_cbg?.state === 'UNGROUPABLE' ? '—' : (parallelDetail.severity_inacbg || '—') }}</dd>
                </div>
                <div>
                  <dt class="text-slate-500">Tarif</dt>
                  <dd class="font-semibold">{{ formatRupiah(parallelDetail.coding?.ina_cbg?.state === 'UNGROUPABLE' ? null : (parallelDetail.tarif_inacbg || null)) }}</dd>
                </div>
              </dl>
            </div>
            <div class="space-y-3 rounded-lg border border-clinical-100 bg-clinical-50 px-3.5 py-3 text-clinical-900">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <h4 class="font-semibold">Hasil iDRG dari E-Klaim</h4>
                <button v-if="parallelDetail.can_sync_eklaim" type="button" :disabled="submitting || syncingIDRG"
                  class="inline-flex items-center gap-1.5 rounded-md border border-clinical-200 bg-white px-2.5 py-1.5 font-semibold hover:bg-clinical-50 disabled:opacity-60"
                  @click="syncParallelIDRG()">
                  <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': syncingIDRG }" />
                  {{ syncingIDRG ? 'Menyinkronkan…' : 'Sinkronkan iDRG' }}
                </button>
              </div>
              <template v-if="parallelDetail.eklaim">
                <div class="space-y-1">
                  <p class="font-semibold text-clinical-950">
                    <span class="font-mono">{{ parallelDetail.eklaim.idrg_code }}</span>
                    · Severity {{ parallelDetail.eklaim.severity_idrg || '—' }}
                    <span v-if="idrgSummary?.description" class="font-normal text-clinical-800"> — {{ idrgSummary.description }}</span>
                  </p>
                  <p v-if="idrgSummary?.mdc_number || idrgSummary?.mdc_description" class="text-[11px] text-clinical-800">
                    MDC {{ idrgSummary.mdc_number || '—' }}<template v-if="idrgSummary.mdc_description"> · {{ idrgSummary.mdc_description }}</template>
                  </p>
                </div>

                <!-- iDRG KRIS & Cost-Weight Metric Strip -->
                <dl class="grid grid-cols-2 gap-2 rounded-lg border border-clinical-200/80 bg-white p-2.5 sm:grid-cols-3 lg:grid-cols-5">
                  <div>
                    <dt class="text-[11px] font-medium text-slate-600">Cost Weight</dt>
                    <dd class="mt-0.5 font-mono text-xs font-bold tabular-nums text-slate-900">
                      {{ idrgSummary?.cost_weight || '—' }}
                    </dd>
                  </div>
                  <div v-if="idrgSummary?.kris_cost_weight">
                    <dt class="text-[11px] font-medium text-clinical-700">KRIS Cost Weight</dt>
                    <dd class="mt-0.5 font-mono text-xs font-bold tabular-nums text-clinical-800">
                      {{ idrgSummary.kris_cost_weight }}
                    </dd>
                  </div>
                  <div>
                    <dt class="text-[11px] font-medium text-slate-600">Total Cost Weight</dt>
                    <dd class="mt-0.5 font-mono text-xs font-bold tabular-nums text-slate-900">
                      {{ idrgSummary?.total_cost_weight || '—' }}
                    </dd>
                  </div>
                  <div>
                    <dt class="text-[11px] font-medium text-slate-600">Tarif Simulasi iDRG</dt>
                    <dd class="mt-0.5 text-xs font-bold tabular-nums text-slate-900">
                      {{ formatRupiah(parallelDetail.eklaim.tarif_idrg_simulasi) }}
                    </dd>
                  </div>
                  <div v-if="idrgSummary?.nbr">
                    <dt class="text-[11px] font-medium text-slate-600">NBR</dt>
                    <dd class="mt-0.5 font-mono text-xs font-bold tabular-nums text-slate-900">
                      {{ formatNbrValue(idrgSummary.nbr) }}
                    </dd>
                  </div>
                </dl>

                <p v-if="idrgSummary?.sub_acute_weight || idrgSummary?.chronic_weight" class="text-[11px] text-clinical-800">
                  Bobot tambahan:
                  <span v-if="idrgSummary.sub_acute_weight" class="font-mono font-semibold">Sub-Akut {{ idrgSummary.sub_acute_weight }}</span>
                  <span v-if="idrgSummary.sub_acute_weight && idrgSummary.chronic_weight"> · </span>
                  <span v-if="idrgSummary.chronic_weight" class="font-mono font-semibold">Kronis {{ idrgSummary.chronic_weight }}</span>
                </p>

                <!-- Top-Up Breakdown Table -->
                <details v-if="idrgTopups.length > 0" open class="rounded-lg border border-clinical-200/80 bg-white">
                  <summary class="cursor-pointer select-none px-3 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-50">
                    Rincian Top-Up iDRG ({{ formatInteger(idrgTopups.length) }} item)
                  </summary>
                  <div class="overflow-x-auto border-t border-slate-200">
                    <table class="min-w-full divide-y divide-slate-200 text-[11px]">
                      <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-600">
                        <tr>
                          <th scope="col" class="px-2.5 py-2">Kode</th>
                          <th scope="col" class="px-2.5 py-2">Deskripsi</th>
                          <th scope="col" class="px-2.5 py-2">Tipe</th>
                          <th scope="col" class="px-2.5 py-2 text-right">Qty</th>
                          <th scope="col" class="px-2.5 py-2 text-right">Cost Weight</th>
                          <th scope="col" class="px-2.5 py-2 text-right">Tarif</th>
                        </tr>
                      </thead>
                      <tbody class="divide-y divide-slate-100 bg-white text-slate-800">
                        <tr v-for="(item, idx) in idrgTopups" :key="`${item.code}-${idx}`">
                          <td class="px-2.5 py-1.5 font-mono font-semibold text-slate-900">{{ item.code }}</td>
                          <td class="px-2.5 py-1.5 text-slate-700">{{ item.description || '—' }}</td>
                          <td class="px-2.5 py-1.5 whitespace-nowrap text-slate-600">{{ formatTopupType(item.type) }}</td>
                          <td class="px-2.5 py-1.5 text-right tabular-nums">{{ item.qty ? formatInteger(item.qty) : '—' }}</td>
                          <td class="px-2.5 py-1.5 text-right font-mono tabular-nums">{{ item.cost_weight || '—' }}</td>
                          <td class="px-2.5 py-1.5 text-right font-semibold tabular-nums text-slate-900">
                            {{ formatRupiah(item.tariff ?? null) }}
                          </td>
                        </tr>
                      </tbody>
                      <tfoot class="border-t border-slate-200 bg-slate-50 font-semibold text-slate-900">
                        <tr>
                          <td colspan="5" class="px-2.5 py-2 text-right">Total Tarif Top-Up</td>
                          <td class="px-2.5 py-2 text-right tabular-nums">{{ formatRupiah(idrgTopupTotalTariff) }}</td>
                        </tr>
                      </tfoot>
                    </table>
                  </div>
                </details>

                <p v-if="idrgSummary?.version || idrgSummary?.upstream_state" class="text-[11px] text-clinical-800">
                  {{ [idrgSummary.version, idrgSummary.upstream_state].filter(Boolean).join(' · ') }}
                </p>
                <div class="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                  <p>Disinkronkan {{ formatWitaDateTime(parallelDetail.eklaim.synced_at) }} WITA</p>
                  <button type="button" class="font-semibold underline hover:text-clinical-700" :disabled="submitting || syncingIDRG"
                    @click="fillParallelGrouping(parallelDetail.eklaim)">Gunakan hasil E-Klaim</button>
                </div>
              </template>

              <!-- 17 Ungroupable Hints Diagnostic Callout -->
              <div
                v-else-if="idrgSummary?.state === 'UNGROUPABLE'"
                role="alert"
                class="space-y-2 rounded-lg border border-rose-300 bg-rose-50 p-3 text-rose-950"
              >
                <div class="flex flex-wrap items-center gap-2">
                  <AlertTriangle class="h-4 w-4 shrink-0 text-rose-700" aria-hidden="true" />
                  <span class="rounded bg-rose-700 px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wide text-white">
                    UNGROUPABLE
                  </span>
                  <span class="font-mono text-xs font-bold text-rose-900">
                    {{ idrgSummary.ungroupable_reason_code || idrgSummary.code }}
                  </span>
                  <span class="font-semibold text-rose-900">
                    {{ resolvedUngroupableInfo?.title || idrgSummary.description || 'Kode iDRG tidak dapat dikelompokkan' }}
                  </span>
                </div>
                <dl v-if="resolvedUngroupableInfo" class="space-y-1.5 text-xs">
                  <div>
                    <dt class="inline font-semibold text-rose-900">Penyebab: </dt>
                    <dd class="inline text-rose-900">{{ resolvedUngroupableInfo.cause }}</dd>
                  </div>
                  <div>
                    <dt class="inline font-semibold text-rose-900">Rekomendasi Perbaikan: </dt>
                    <dd class="inline text-rose-900">{{ resolvedUngroupableInfo.recommendation }}</dd>
                  </div>
                </dl>
                <div
                  v-if="resolvedUngroupableInfo?.suggested_companion_codes?.length"
                  class="flex flex-wrap items-center gap-1.5 pt-0.5"
                >
                  <span class="text-[11px] font-semibold text-rose-900">Kode pendamping:</span>
                  <span
                    v-for="chip in resolvedUngroupableInfo.suggested_companion_codes"
                    :key="chip"
                    class="inline-flex items-center rounded-md border border-rose-300 bg-white px-2 py-0.5 font-mono text-[11px] font-semibold text-rose-800"
                  >
                    {{ chip }}
                  </span>
                </div>
              </div>

              <p v-else class="text-slate-700">Belum ada hasil iDRG tersimpan untuk SEP ini.</p>
              <p v-if="syncingIDRG || idrgSyncMessage" role="status" class="font-medium">
                {{ syncingIDRG ? 'Meminta hasil grouping SEP ini dari E-Klaim…' : idrgSyncMessage }}
              </p>
            </div>

            <!-- Clinical & SITB Audit Badges (E-Klaim 5.10.x) -->
            <section
              v-if="effectiveAuditFlags.length > 0"
              aria-label="Sinyal Audit Klinis dan SITB"
              class="space-y-2 rounded-lg border border-slate-200 bg-white p-3"
            >
              <div class="flex items-center gap-1.5 text-xs font-bold text-slate-900">
                <ShieldAlert class="h-4 w-4 text-amber-700" aria-hidden="true" />
                <span>Sinyal Audit Klinis &amp; SITB ({{ formatInteger(effectiveAuditFlags.length) }})</span>
              </div>
              <ul class="space-y-2">
                <li
                  v-for="(flag, idx) in effectiveAuditFlags"
                  :key="`${flag.code}-${idx}`"
                  class="rounded-lg border px-3 py-2 text-xs"
                  :class="auditSeverityStyle(flag.severity).card"
                >
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span
                      class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wide"
                      :class="auditSeverityStyle(flag.severity).badge"
                    >
                      {{ flag.severity }}
                    </span>
                    <span class="font-mono text-[11px] font-semibold opacity-90">{{ flag.category }}</span>
                  </div>
                  <p class="mt-1 font-medium leading-snug">{{ flag.message }}</p>
                  <details v-if="flag.action_hint" class="mt-1.5">
                    <summary class="cursor-pointer text-[11px] font-semibold underline underline-offset-2">
                      Panduan tindak lanjut
                    </summary>
                    <p class="mt-1 text-[11px] leading-relaxed">{{ flag.action_hint }}</p>
                  </details>
                </li>
              </ul>
            </section>

            <CodingResumeAnalysisPanel v-if="parallelDetail.jenis_rawat === 'RI'" :no-sep="parallelDetail.no_sep"
              :scope="parallelDetail.smf_code" :snapshot="parallelDetail.coding"
              :disabled="submitting || syncingIDRG" @use-codes="useParallelResumeCodes" />
            <button type="button" :aria-expanded="showClaimCodingCheck"
              class="rounded-lg border border-clinical-200 px-3 py-2 font-semibold text-clinical-700"
              @click="toggleParallelCodingCheck">
              {{ showClaimCodingCheck ? 'Tutup Periksa Koding' : 'Periksa Koding' }}
            </button>
            <CodingCheckPanel v-if="showClaimCodingCheck" :claim="parallelDetail" :no-sep="parallelDetail.no_sep"
              :context="{ jenis_rawat: parallelDetail.jenis_rawat }" :resume-fields="parallelResumeFields"
              :disabled="submitting || syncingIDRG" @open-quick-ref="showQuickRefDrawer = true" />

            <fieldset :disabled="submitting || syncingIDRG" class="space-y-3">
              <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <label class="block font-semibold text-slate-700">
                  Kode iDRG
                  <input v-model="parallelForm.idrg_code" type="text" maxlength="32" autocomplete="off"
                    class="mt-1 w-full rounded-lg border px-3 py-2 font-mono text-xs"
                    :class="isInlineIdrgUngroupable ? 'border-rose-400 bg-rose-50/40 text-rose-900' : 'border-slate-300'" />
                  <div
                    v-if="isInlineIdrgUngroupable"
                    role="alert"
                    class="mt-1.5 space-y-1 rounded-lg border border-rose-300 bg-rose-50 px-2.5 py-2 text-[11px] font-normal text-rose-950"
                  >
                    <p class="font-semibold text-rose-900">
                      Peringatan: <span class="font-mono">{{ inlineIdrgCodeTrimmed }}</span> adalah kode Ungroupable iDRG
                      <template v-if="inlineIdrgUngroupableInfo"> — {{ inlineIdrgUngroupableInfo.title }}</template>
                    </p>
                    <p v-if="inlineIdrgUngroupableInfo">{{ inlineIdrgUngroupableInfo.recommendation }}</p>
                    <div v-if="inlineIdrgUngroupableInfo?.suggested_companion_codes?.length" class="flex flex-wrap gap-1 pt-0.5">
                      <span
                        v-for="chip in inlineIdrgUngroupableInfo.suggested_companion_codes"
                        :key="chip"
                        class="rounded border border-rose-300 bg-white px-1.5 py-0.5 font-mono text-[10px] font-semibold text-rose-800"
                      >
                        {{ chip }}
                      </span>
                    </div>
                  </div>
                </label>
                <label class="block font-semibold text-slate-700">
                  Severity iDRG
                  <select v-model="parallelForm.severity_idrg"
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs">
                    <option value="">Belum tersedia</option>
                    <option value="0">0 (Rawat Jalan / Non-Severity)</option>
                    <option value="I">I (Ringan)</option>
                    <option value="II">II (Sedang)</option>
                    <option value="III">III (Berat)</option>
                  </select>
                </label>
                <label class="block font-semibold text-slate-700">
                  Tarif Simulasi iDRG (Rp)
                  <input v-model.number="parallelForm.tarif_idrg_simulasi" type="number" min="1" step="1"
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs" />
                </label>
                <label class="block font-semibold text-slate-700">
                  Penyebab Perbedaan
                  <select v-model="parallelForm.penyebab_beda"
                    class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs">
                    <option value="">Belum dicatat</option>
                    <option value="D">D — Dokumentasi Klinis</option>
                    <option value="S">S — Spesifikasi Kode ICD/iDRG</option>
                    <option value="A">A — Aturan Grouping / Algoritma</option>
                  </select>
                </label>
              </div>
              <label class="block font-semibold text-slate-700">
                Catatan (Tanpa Identitas Pasien)
                <textarea v-model="parallelForm.catatan" rows="2"
                  class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs" />
              </label>
            </fieldset>

            <p class="text-slate-600">
              Jika disimpan sebagai sampel, D06 {{ canSaveSample && canCompareTarif ? 'siap dibandingkan' : 'menunggu pasangan tarif' }}
              dan D07 {{ canSaveSample && canCompareSeverity ? 'siap dibandingkan' : 'menunggu pasangan severity' }}.
            </p>
          </template>

          <div class="flex flex-wrap justify-end gap-2 pt-2">
            <button type="button" :disabled="submitting || syncingIDRG"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="closeParallelModal()">
              Batal
            </button>
            <button type="button" :disabled="submitting || syncingIDRG || !parallelDetail"
              class="rounded-lg border border-clinical-200 px-3 py-2 font-semibold text-clinical-700 hover:bg-clinical-50 disabled:opacity-60"
              @click="submitCreateParallel('DRAFT')">
              Simpan Draf
            </button>
            <button type="submit" :disabled="submitting || syncingIDRG || !parallelDetail || !canSaveSample"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60">
              {{ submitting ? 'Menyimpan…' : 'Simpan Sampel' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Slide-over Drawer: Referensi Cepat INA-CBG vs iDRG (Modul E) -->
    <IdrgQuickRefDrawer
      :open="showQuickRefDrawer"
      @close="showQuickRefDrawer = false"
    />
  </div>
</template>
