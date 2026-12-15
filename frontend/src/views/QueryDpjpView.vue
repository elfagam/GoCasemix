<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { EChartsCoreOption } from 'echarts'
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  Lock,
  MessageSquarePlus,
  Plus,
  Printer,
  RefreshCw,
  ShieldCheck,
  Trash2,
  X,
} from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import AssignDpjpDialog from '@/components/AssignDpjpDialog.vue'
import { DPJP_RESPONSE_LABELS } from '@/lib/dpjpInbox'
import ClaimSepField from '@/components/ClaimSepField.vue'
import DpjpQueryEvidencePanel from '@/components/DpjpQueryEvidencePanel.vue'
import DpjpQueryPrintModal from '@/components/DpjpQueryPrintModal.vue'
import DpjpVerificationDialog from '@/components/DpjpVerificationDialog.vue'
import DpjpWhatsAppDialog from '@/components/DpjpWhatsAppDialog.vue'
import FilterBar from '@/components/FilterBar.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import RiDocumentChecklistPanel from '@/components/RiDocumentChecklistPanel.vue'
import { DPJP_VERIFICATION_LABELS } from '@/lib/dpjpVerification'
import {
  ApiError,
  createDpjpQuery,
  fetchDocumentation,
  fetchDpjpQueriesDashboard,
  listDpjpQueries,
  searchOperationalClaims,
  updateDpjpQuery,
} from '@/lib/api'
import {
  DPJP_QUERY_FORMATS,
  ensureLockedNeutralOptions,
  getDpjpFormatMeta,
  lintQueryNeutrality,
  LOCKED_NEUTRAL_OPTIONS,
} from '@/lib/dpjpQueryToolkit'
import {
  formatDecimal, formatInteger, formatPercent, formatSmfLabel, formatWitaDateTime,
  SHORT_MONTH_LABELS, witaInputDateTime,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  D08Result,
  D12DocumentationData,
  DPJPQuery,
  DPJPQueryFormat,
  DpjpEvidenceChoice,
  OperationalClaimOption,
  KpiTargetStatus,
  NarrativePayload,
  RoleCode,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()
const route = useRoute()
const router = useRouter()

const MUTATE_ROLES: ReadonlySet<RoleCode> = new Set([
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])

const canMutateQuery = computed<boolean>(() =>
  authStore.role ? MUTATE_ROLES.has(authStore.role) : false,
)

const loading = ref(false)
const d08Loading = ref(false)
const listLoading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)

const d12 = ref<D12DocumentationData | null>(null)
const d08 = ref<D08Result | null>(null)
const d08Narrative = ref<NarrativePayload | null>(null)
const dpjpQueries = ref<DPJPQuery[]>([])
type VerificationFilter = 'ALL' | 'WAITING' | 'VERIFIED' | 'CLARIFICATION'
const verificationFilter = ref<VerificationFilter>('ALL')
const verificationOptions = [
  { value: 'ALL', label: 'Semua status telaah' },
  { value: 'WAITING', label: 'Menunggu Verifikasi' },
  { value: 'VERIFIED', label: 'Terverifikasi' },
  { value: 'CLARIFICATION', label: 'Perlu Klarifikasi Lanjutan' },
]

const filteredQueries = computed(() => {
  const filter = verificationFilter.value
  if (filter === 'ALL') return dpjpQueries.value
  return dpjpQueries.value.filter((row) => {
    const outcome = row.latest_verification?.hasil
    if (filter === 'WAITING') return Boolean(row.waktu_jawab && !outcome)
    if (filter === 'CLARIFICATION') return outcome === 'PERLU_KLARIFIKASI'
    return outcome === 'KOREKSI_TERVERIFIKASI' || outcome === 'ALASAN_TANPA_KOREKSI_DITERIMA'
  })
})
const canVerifyQuery = computed(() => authStore.role === 'VERIFIKATOR')
let latestLoad = 0

// Modals state
const showCreateModal = ref(false)
const answeringQuery = ref<DPJPQuery | null>(null)
const verifyingQuery = ref<DPJPQuery | null>(null)
const followUpParent = ref<DPJPQuery | null>(null)
const printingQuery = ref<DPJPQuery | null>(null)
const assigningQuery = ref<DPJPQuery | null>(null)
const whatsappQueryId = ref<number | null>(null)
const submitting = ref(false)
const formError = ref<string | null>(null)

function toIsoTimestamp(witaDateTime: string): string {
  return new Date(`${witaDateTime}+08:00`).toISOString()
}

const queryPeriodLabel = computed(() => {
  const { tahun, bulan } = appStore.filters
  return `${bulan ? SHORT_MONTH_LABELS[bulan - 1] : 'Jan–Des'} ${tahun}`
})

const selectedClaim = ref<OperationalClaimOption | null>(null)
const prefillSep = ref('')
const createSep = computed(() => followUpParent.value?.no_sep ?? selectedClaim.value?.no_sep ?? (prefillSep.value || undefined))
const createSmf = computed(() => followUpParent.value?.smf_code ?? selectedClaim.value?.smf_code)
const createCareType = computed(() => followUpParent.value?.jenis_rawat ?? selectedClaim.value?.jenis_rawat)
const showQueryEvidence = ref(false)
const selectedQueryFacts = ref<DpjpEvidenceChoice[]>([])

const createForm = reactive({
  kode_dpjp: '',
  waktu_query: '',
  format_query: 'FORMAT_A_TIDAK_SPESIFIK' as DPJPQueryFormat,
  fakta_klinis: '',
  isu: '',
  custom_opsi: [] as string[],
  etika_netral_confirmed: false,
})

const answerForm = reactive({
  waktu_jawab: '',
  kode_berubah: false,
  jawaban_dpjp: '',
})

const selectedFormatMeta = computed(() => getDpjpFormatMeta(createForm.format_query))
const selectedEvidenceIds = computed(() => selectedQueryFacts.value.map((evidence) => evidence.id))
const starterIsuSet = new Set(DPJP_QUERY_FORMATS.map((f) => f.starterIsu))
const starterFaktaSet = new Set(DPJP_QUERY_FORMATS.map((f) => f.starterFakta))

const queryFacts = computed(() => {
  const manual = createForm.fakta_klinis.trim()
  const fromSimrs = selectedQueryFacts.value.map((evidence) => evidence.fact)
  return [fromSimrs.length && starterFaktaSet.has(manual) ? '' : manual, ...fromSimrs].filter(Boolean).join('\n')
})

const ethicsWarnings = computed(() =>
  lintQueryNeutrality(createForm.isu, queryFacts.value, createForm.custom_opsi),
)

function applyFormatTemplate(format: DPJPQueryFormat, force = false): void {
  const previous = selectedFormatMeta.value
  createForm.format_query = format
  if (previous?.code !== format) {
    selectedQueryFacts.value = selectedQueryFacts.value.filter((evidence) => evidence.format === format)
    createForm.etika_netral_confirmed = false
  }
  const tpl = getDpjpFormatMeta(format)
  if (!tpl) return

  if (force || !createForm.isu.trim() || starterIsuSet.has(createForm.isu.trim())) {
    createForm.isu = tpl.starterIsu
  }
  if (force || !createForm.fakta_klinis.trim() || starterFaktaSet.has(createForm.fakta_klinis.trim())) {
    createForm.fakta_klinis = selectedQueryFacts.value.length ? '' : tpl.starterFakta
  }
  if (force || createForm.custom_opsi.length === 0) {
    createForm.custom_opsi = [...tpl.starterOpsi]
  } else if (previous && previous.code !== tpl.code) {
    createForm.custom_opsi = createForm.custom_opsi.map((option) => {
      const index = previous.starterOpsi.indexOf(option.trim())
      return tpl.starterOpsi[index] ?? option
    })
  }
}

function useQueryEvidence(suggestion: DpjpEvidenceChoice): void {
  if (selectedClaim.value?.jenis_rawat !== 'RI' || submitting.value || selectedEvidenceIds.value.includes(suggestion.id)) return
  selectedQueryFacts.value.push(suggestion)
  applyFormatTemplate(suggestion.format)
  const examples = selectedFormatMeta.value?.starterOpsi ?? []
  createForm.custom_opsi = createForm.custom_opsi.filter((option) => !examples.includes(option.trim()))
  createForm.etika_netral_confirmed = false
}

function removeQueryEvidence(id: string): void {
  selectedQueryFacts.value = selectedQueryFacts.value.filter((evidence) => evidence.id !== id)
  createForm.etika_netral_confirmed = false
}

function addCustomOption(): void {
  createForm.custom_opsi.push('')
}

function removeCustomOption(index: number): void {
  createForm.custom_opsi.splice(index, 1)
}

async function loadData(): Promise<void> {
  const load = ++latestLoad
  const filters = { ...appStore.filters }
  loading.value = true
  d08Loading.value = true
  listLoading.value = true
  errorMessage.value = null
  d08.value = null
  d08Narrative.value = null
  dpjpQueries.value = []

  try {
    const listQuery = {
      tahun: filters.tahun,
      bulan: filters.bulan ?? undefined,
      smf_code: filters.smf_code || undefined,
    }

    const [d12Res, d08Res, listRes] = await Promise.allSettled([
      fetchDocumentation(filters),
      fetchDpjpQueriesDashboard(filters),
      listDpjpQueries(listQuery),
    ])
    if (load !== latestLoad) return

    if (d12Res.status === 'fulfilled') {
      d12.value = d12Res.value
    } else {
      const err = d12Res.reason
      errorMessage.value =
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal memuat data Kelengkapan Resume Medis (D12) dari server.'
    }

    if (d08Res.status === 'fulfilled') {
      d08.value = d08Res.value.d08
      d08Narrative.value = d08Res.value.narrative
    } else if (!errorMessage.value) {
      const err = d08Res.reason
      errorMessage.value =
        err instanceof ApiError
          ? `${err.message} (${err.code})`
          : 'Gagal memuat data Respons Query DPJP (D08) dari server.'
    }

    if (listRes.status === 'fulfilled') {
      dpjpQueries.value = listRes.value
    }
  } finally {
    if (load === latestLoad) {
      loading.value = false
      d08Loading.value = false
      listLoading.value = false
    }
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
  void consumePrefillQuery()
})

watch(
  () => route.query.new_query,
  (val) => {
    if (val === '1') {
      void consumePrefillQuery()
    }
  },
)

// ---------------------------------------------------------------------------
// D12 Computed (Preserved from Phase 1)
// ---------------------------------------------------------------------------

const targetPct = computed(() => d12.value?.target_kepatuhan_pct ?? 90)

const complianceStatus = computed<KpiTargetStatus>(() => {
  const pct = d12.value?.kepatuhan_resume_24_jam_pct
  if (pct === null || pct === undefined) return 'NEUTRAL'
  return pct >= targetPct.value ? 'ON_TARGET' : 'BELOW_TARGET'
})

const sortedSmfRows = computed(() => {
  const rows = d12.value?.by_smf ?? []
  return [...rows].sort((a, b) => (a.kepatuhan_pct ?? -1) - (b.kepatuhan_pct ?? -1))
})

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (d12.value?.narrative) return d12.value.narrative
  if (!d12.value) return null

  const pct = d12.value.kepatuhan_resume_24_jam_pct
  const belowCount = sortedSmfRows.value.filter(
    (r) => r.kepatuhan_pct !== null && r.kepatuhan_pct < targetPct.value,
  ).length
  const lowestSmf = sortedSmfRows.value.find((r) => r.kepatuhan_pct !== null)

  const severity =
    pct === null
      ? 'OK'
      : pct >= targetPct.value
        ? 'OK'
        : pct < 75
          ? 'CRITICAL'
          : 'WARNING'

  const bullets: string[] = [
    `Sebanyak ${formatInteger(d12.value.resume_tepat_24_jam)} dari ${formatInteger(d12.value.total_ri)} episode Rawat Inap menyelesaikan resume medis ≤ 24 jam (${formatInteger(d12.value.resume_terlambat)} terlambat).`,
  ]
  if (lowestSmf) {
    bullets.push(
      `SMF dengan kepatuhan terendah: ${lowestSmf.smf_label || formatSmfLabel(lowestSmf.smf_code)} (${formatPercent(lowestSmf.kepatuhan_pct)}).`,
    )
  }
  bullets.push(
    `${formatInteger(belowCount)} SMF berada di bawah target minimal ${formatPercent(targetPct.value)}.`,
  )

  return {
    severity,
    headline: `Kepatuhan Resume Medis RI ≤ 24 jam mencapai ${formatPercent(pct)} dibandingkan target ${formatPercent(targetPct.value)}.`,
    bullets,
  }
})

/** D12 Gauge Chart: Overall Resume <= 24 Jam Compliance */
const d12GaugeOption = computed<EChartsCoreOption | null>(() => {
  const pct = d12.value?.kepatuhan_resume_24_jam_pct
  if (pct === null || pct === undefined) return null

  const targetRatio = Math.min(1, Math.max(0, targetPct.value / 100))

  return {
    series: [
      {
        type: 'gauge',
        startAngle: 200,
        endAngle: -20,
        min: 0,
        max: 100,
        center: ['50%', '58%'],
        radius: '92%',
        axisLine: {
          lineStyle: {
            width: 14,
            color: [
              [0.75, '#e11d48'],
              [targetRatio, '#f59e0b'],
              [1, '#0d9488'],
            ],
          },
        },
        pointer: {
          length: '58%',
          width: 5,
          itemStyle: { color: '#0f172a' },
        },
        axisTick: { show: false },
        splitLine: { length: 8, lineStyle: { color: '#ffffff', width: 2 } },
        axisLabel: {
          distance: 18,
          color: '#64748b',
          fontSize: 10,
          formatter: '{value}%',
        },
        title: {
          offsetCenter: [0, '36%'],
          color: '#64748b',
          fontSize: 11,
        },
        detail: {
          valueAnimation: true,
          fontSize: 24,
          fontWeight: 700,
          color: pct >= targetPct.value ? '#0f766e' : '#be123c',
          offsetCenter: [0, '14%'],
          formatter: (val: number) => `${val.toFixed(2).replace('.', ',')}%`,
        },
        data: [
          {
            value: Number(pct.toFixed(2)),
            name: `Target ≥ ${targetPct.value}%`,
          },
        ],
      },
    ],
  }
})

/** D12 Bar Chart per SMF with Target 90% MarkLine */
const d12BarOption = computed<EChartsCoreOption | null>(() => {
  if (sortedSmfRows.value.length === 0) return null

  const labels = sortedSmfRows.value.map(
    (r) => r.smf_label || formatSmfLabel(r.smf_code),
  )

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = sortedSmfRows.value[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.smf_label || formatSmfLabel(row.smf_code)}</div>`,
          `<div>Total RI: <strong>${formatInteger(row.total_ri)}</strong></div>`,
          `<div>Tepat ≤ 24 Jam: <strong>${formatInteger(row.resume_tepat_24_jam)}</strong></div>`,
          `<div>Terlambat: <strong>${formatInteger(row.resume_terlambat)}</strong></div>`,
          `<div>Kepatuhan: <strong>${formatPercent(row.kepatuhan_pct)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 24, left: 48, right: 24, bottom: 48 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLabel: { color: '#475569', fontSize: 10, rotate: labels.length > 5 ? 20 : 0 },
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
        name: 'Kepatuhan ≤ 24 Jam (%)',
        type: 'bar',
        barMaxWidth: 28,
        data: sortedSmfRows.value.map((r) => {
          const val = r.kepatuhan_pct ?? 0
          const color = val >= targetPct.value ? '#0d9488' : val >= 75 ? '#f59e0b' : '#e11d48'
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
            formatter: `Target ${targetPct.value}%`,
            color: '#0369a1',
            fontSize: 11,
          },
          data: [{ yAxis: targetPct.value }],
        },
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// D08 Computed & Chart (Wave 2)
// ---------------------------------------------------------------------------

const slaHours = computed<number>(() => d08.value?.sla_hours ?? 48)

const d08SlaStatus = computed<KpiTargetStatus>(() => {
  const val = d08.value?.kepatuhan_sla_pct
  if (val === null || val === undefined) return 'NEUTRAL'
  return val >= 85 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const effectiveD08Narrative = computed<NarrativePayload | null>(() => {
  if (d08Narrative.value) return d08Narrative.value
  if (!d08.value) return null
  const overdue = d08.value.terbuka_lewat_48j_count
  const pct = d08.value.kepatuhan_sla_pct
  const severity = overdue > 0 ? 'CRITICAL' : pct !== null && pct < 85 ? 'WARNING' : 'OK'
  return {
    severity,
    headline: `Kepatuhan respons Query DPJP ≤ ${slaHours.value} jam mencapai ${formatPercent(pct)} dengan rata-rata durasi ${formatDecimal(d08.value.rata_durasi_jam, 'jam')}.`,
    bullets: [
      `Total ${formatInteger(d08.value.total_query)} query tercatat, ${formatInteger(d08.value.terjawab_count)} telah dijawab (${formatInteger(d08.value.tepat_waktu_sla_count)} tepat waktu SLA).`,
      `Terdapat ${formatInteger(overdue)} query terbuka yang telah melewati batas ${slaHours.value} jam dan memerlukan eskalasi.`,
      `Sebanyak ${formatInteger(d08.value.kode_berubah_count)} query menghasilkan pembaruan kode diagnosis/prosedur.`,
    ],
  }
})

const sortedDpjpRows = computed(() => {
  const rows = d08.value?.by_dpjp ?? []
  return [...rows].sort((a, b) => (a.kepatuhan_sla_pct ?? -1) - (b.kepatuhan_sla_pct ?? -1))
})

const d08BarOption = computed<EChartsCoreOption | null>(() => {
  if (sortedDpjpRows.value.length === 0) return null

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = sortedDpjpRows.value[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.kode_dpjp} (${formatSmfLabel(row.smf_code)})</div>`,
          `<div>Total Query: <strong>${formatInteger(row.total_query)}</strong> · Terjawab: <strong>${formatInteger(row.terjawab_count)}</strong></div>`,
          `<div>Kepatuhan SLA ≤ ${slaHours.value}j: <strong>${formatPercent(row.kepatuhan_sla_pct)}</strong></div>`,
          `<div>Rata Durasi: <strong>${formatDecimal(row.rata_durasi_jam, 'jam')}</strong></div>`,
          `<div>Terbuka &gt; ${slaHours.value} jam pada periode ini: <strong style="color:#be123c">${formatInteger(row.terbuka_lewat_48j_count)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 24, left: 48, right: 24, bottom: 48 },
    xAxis: {
      type: 'category',
      data: sortedDpjpRows.value.map((r) => r.kode_dpjp),
      axisLabel: { color: '#475569', fontSize: 10, rotate: sortedDpjpRows.value.length > 6 ? 20 : 0 },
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
        name: `Kepatuhan SLA ≤ ${slaHours.value}j (%)`,
        type: 'bar',
        barMaxWidth: 30,
        data: sortedDpjpRows.value.map((r) => {
          const val = r.kepatuhan_sla_pct ?? 0
          const color = val >= 85 ? '#0d9488' : val >= 70 ? '#f59e0b' : '#e11d48'
          return {
            value: val,
            itemStyle: { color, borderRadius: [4, 4, 0, 0] },
          }
        }),
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: '#0284c7', type: 'dashed', width: 1.5 },
          label: { formatter: 'Target 85%', color: '#0369a1', fontSize: 11 },
          data: [{ yAxis: 85 }],
        },
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// CRUD Handlers: Create & Answer DPJP Query
// ---------------------------------------------------------------------------

function selectQueryClaim(claim: OperationalClaimOption | null): void {
  if (claim?.no_sep !== selectedClaim.value?.no_sep) {
    showQueryEvidence.value = false
    selectedQueryFacts.value = []
    createForm.etika_netral_confirmed = false
  }
  selectedClaim.value = claim
  const code = claim?.kode_dpjp.trim() ?? ''
  createForm.kode_dpjp = code.toUpperCase() === 'UNKNOWN' ? '' : code
  formError.value = null
}

function openCreateModal(parent?: DPJPQuery): void {
  prefillSep.value = ''
  selectQueryClaim(null)
  followUpParent.value = parent ?? null
  if (parent) createForm.kode_dpjp = parent.kode_dpjp
  createForm.waktu_query = ''
  createForm.etika_netral_confirmed = false
  applyFormatTemplate('FORMAT_A_TIDAK_SPESIFIK', true)
  showCreateModal.value = true
}

function queryParamSingle(raw: unknown): string {
  if (Array.isArray(raw)) return typeof raw[0] === 'string' ? raw[0].trim() : ''
  return typeof raw === 'string' ? raw.trim() : ''
}

function mapPrefillFormat(raw: string): DPJPQueryFormat {
  const upper = raw.toUpperCase()
  if (upper === 'B' || upper === 'FORMAT_B_TEMUAN_TANPA_DIAGNOSIS') {
    return 'FORMAT_B_TEMUAN_TANPA_DIAGNOSIS'
  }
  if (upper === 'C' || upper === 'FORMAT_C_BERTENTANGAN') {
    return 'FORMAT_C_BERTENTANGAN'
  }
  return 'FORMAT_A_TIDAK_SPESIFIK'
}

async function consumePrefillQuery(): Promise<void> {
  if (queryParamSingle(route.query.new_query) !== '1' || !canMutateQuery.value) return
  const noSep = queryParamSingle(route.query.no_sep)
  const format = mapPrefillFormat(queryParamSingle(route.query.format))
  const fakta = queryParamSingle(route.query.fakta).slice(0, 1000)

  openCreateModal()
  applyFormatTemplate(format, true)
  if (fakta) {
    createForm.fakta_klinis = fakta
  }
  createForm.etika_netral_confirmed = false

  if (noSep) {
    prefillSep.value = noSep
    const ctrl = new AbortController()
    try {
      const options = await searchOperationalClaims(noSep, ctrl.signal)
      const matched = options.find((item) => item.no_sep === noSep)
      if (matched) selectQueryClaim(matched)
    } catch {
      // keep prefillSep populated so ClaimSepField allows manual re-selection
    }
  }

  const nextQuery = { ...route.query }
  delete nextQuery.new_query
  delete nextQuery.no_sep
  delete nextQuery.format
  delete nextQuery.fakta
  void router.replace({ query: nextQuery })
}

async function submitCreateQuery(): Promise<void> {
  formError.value = null
  const noSep = createSep.value
  if (!noSep || !createForm.kode_dpjp.trim() || !createForm.waktu_query || !createForm.isu.trim()) {
    formError.value = 'Pilih SEP, lalu lengkapi kode DPJP, waktu kirim, dan isu klarifikasi.'
    return
  }
  if (!createForm.etika_netral_confirmed) {
    formError.value =
      'Centang pernyataan Guardrail Etika Netral sebelum menyimpan query ke DPJP.'
    return
  }
  submitting.value = true
  try {
    const created = await createDpjpQuery({
      no_sep: noSep,
      parent_query_id: followUpParent.value?.id,
      kode_dpjp: createForm.kode_dpjp.trim().toUpperCase(),
      waktu_query: toIsoTimestamp(createForm.waktu_query),
      isu: createForm.isu.trim(),
      format_query: createForm.format_query,
      fakta_klinis: queryFacts.value || null,
      opsi_jawaban: ensureLockedNeutralOptions(createForm.custom_opsi),
      etika_netral_confirmed: createForm.etika_netral_confirmed,
    })
    showCreateModal.value = false
    const warnCount = created.ethics_warnings?.length ?? 0
    feedbackMessage.value =
      warnCount > 0
        ? `Query klarifikasi DPJP tersimpan (${warnCount} catatan pengingat etika netral — silakan tinjau sebelum mencetak/menyalin ke RME).`
        : 'Query klarifikasi DPJP berhasil dicatat.'
    await loadData()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal menyimpan Query DPJP.'
  } finally {
    submitting.value = false
  }
}

async function handleDPJPAssigned(): Promise<void> {
  assigningQuery.value = null
  feedbackMessage.value = 'Query tersedia di kotak masuk akun DPJP yang ditugaskan.'
  await loadData()
}

function handleWhatsAppSent(sentAt: string): void {
  const row = dpjpQueries.value.find((query) => query.id === whatsappQueryId.value)
  if (row) row.dpjp_sent_at = sentAt
  whatsappQueryId.value = null
  feedbackMessage.value = 'Konfirmasi pengiriman WhatsApp telah dicatat.'
  void loadData()
}

function openAnswerModal(row: DPJPQuery): void {
  formError.value = null
  answeringQuery.value = row
  answerForm.waktu_jawab = row.waktu_jawab ? witaInputDateTime(new Date(row.waktu_jawab)) : ''
  answerForm.kode_berubah = Boolean(row.kode_berubah)
  answerForm.jawaban_dpjp = row.jawaban_dpjp ?? ''
}

async function submitAnswerQuery(): Promise<void> {
  if (!answeringQuery.value) return
  formError.value = null
  const codeOnly = Boolean(answeringQuery.value.dpjp_user_id || answeringQuery.value.latest_verification)
  if (!codeOnly && !answerForm.waktu_jawab) {
    formError.value = 'Isi waktu DPJP menjawab sesuai kejadian.'
    return
  }
  submitting.value = true
  try {
    const queryId = answeringQuery.value.id
    if (codeOnly) {
      await updateDpjpQuery(queryId, { kode_berubah: answerForm.kode_berubah })
    } else {
      const savedTime = answeringQuery.value.waktu_jawab
      const answerTime = savedTime && answerForm.waktu_jawab === witaInputDateTime(new Date(savedTime))
        ? savedTime
        : toIsoTimestamp(answerForm.waktu_jawab)
      await updateDpjpQuery(queryId, {
        waktu_jawab: answerTime,
        kode_berubah: answerForm.kode_berubah,
        jawaban_dpjp: answerForm.jawaban_dpjp.trim() || null,
      })
    }
    answeringQuery.value = null
    feedbackMessage.value = codeOnly
      ? 'Dampak pembaruan kode sudah dicatat.'
      : 'Respons DPJP berhasil dicatat dan durasi SLA diperbarui.'
    await loadData()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal mencatat jawaban Query DPJP.'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <!-- Filter Bar (RI-only for D12) -->
    <FilterBar :show-jenis-rawat="false" all-months-label="Semua Bulan" year-label="Tahun" :loading="loading || d08Loading" @refresh="loadData()" />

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
        @click="loadData()"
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

    <!-- =================================================================== -->
    <!-- BAGIAN 1: D08 — QUERY KODER & RESPONS DPJP (<= 48 JAM · WAVE 2)     -->
    <!-- =================================================================== -->
    <NarrativeCard
      :narrative="effectiveD08Narrative"
      title="Jawaban Singkat — Ketepatan Respons Query DPJP (D08)"
      :subtitle="`Periode waktu kirim query ${queryPeriodLabel} · SLA ${slaHours} jam kontinu`"
      :loading="d08Loading"
    />

    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <KpiCard
        code="D08"
        :label="`Respons Tepat Waktu ≤ ${slaHours} Jam`"
        :value="d08?.kepatuhan_sla_pct ?? null"
        format="percent"
        target-label="Target ≥ 85,00%"
        :status="d08SlaStatus"
        :delta-text="
          d08 ? `${formatInteger(d08.tepat_waktu_sla_count)} dari ${formatInteger(d08.terjawab_count)} terjawab dalam periode` : null
        "
        :loading="d08Loading"
      />
      <KpiCard
        code="D08"
        label="Rata-Rata Durasi Respons"
        :value="d08?.rata_durasi_jam ?? null"
        format="decimal"
        unit-suffix="jam"
        :target-label="`Batas SLA ${slaHours} jam kontinu`"
        :loading="d08Loading"
      />
      <KpiCard
        code="D08"
        :label="`Backlog Terbuka > ${slaHours} Jam`"
        :value="d08 && (d08.total_query || d08.open_backlog_count) ? d08.terbuka_lewat_48j_count : null"
        format="integer"
        target-label="Lintas periode dalam SMF terpilih"
        :delta-text="d08?.backlog_as_of ? `${formatInteger(d08.open_backlog_count)} terbuka · ${formatWitaDateTime(d08.backlog_as_of)} WITA` : null"
        :status="!d08 || !(d08.total_query || d08.open_backlog_count) ? 'NEUTRAL' : d08.terbuka_lewat_48j_count === 0 ? 'ON_TARGET' : 'BELOW_TARGET'"
        :delta-tone="(d08?.terbuka_lewat_48j_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="d08Loading"
      />
      <KpiCard
        code="D08"
        label="Query Mengubah Kode"
        :value="d08?.kode_berubah_count ?? null"
        format="integer"
        target-label="Dampak akurasi koding"
        :delta-text="d08 ? `Dari ${formatInteger(d08.total_query)} total query` : null"
        delta-tone="positive"
        :loading="d08Loading"
      />
    </section>

    <!-- D08 Bar Chart & Summary Table per DPJP -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-5">
      <div class="card-surface print-avoid-break p-5 lg:col-span-3">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">
            D08 — Kepatuhan SLA Respons Query per DPJP (≤ {{ slaHours }} Jam)
          </h2>
          <p class="text-xs text-slate-500">
            Diurutkan dari kepatuhan terendah untuk koordinasi Komite Medik &amp; Ketua SMF.
          </p>
        </div>
        <BaseChart
          :option="d08BarOption"
          :loading="d08Loading"
          height="260px"
          empty-text="Belum ada data respons Query DPJP (D08) untuk filter yang dipilih."
          aria-label="Grafik batang D08 Kepatuhan SLA per DPJP"
        />
      </div>

      <div class="card-surface print-avoid-break overflow-hidden lg:col-span-2">
        <div class="border-b border-slate-200 px-4 py-3">
          <h3 class="text-sm font-bold text-slate-900">Ringkasan per DPJP</h3>
        </div>
        <div class="max-h-[300px] overflow-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-3 py-2.5">DPJP / SMF</th>
                <th class="px-3 py-2.5 text-right">Jawab/Total</th>
                <th class="px-3 py-2.5 text-right">SLA %</th>
                <th class="px-3 py-2.5 text-right">&gt; {{ slaHours }} Jam (Periode)</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="sortedDpjpRows.length === 0">
                <td colspan="4" class="px-3 py-6 text-center text-slate-500">
                  Belum ada data agregat per DPJP.
                </td>
              </tr>
              <tr
                v-for="row in sortedDpjpRows"
                :key="`${row.kode_dpjp}-${row.smf_code}`"
                class="hover:bg-slate-50/70"
              >
                <td class="px-3 py-2">
                  <div class="font-mono text-[11px] font-bold text-slate-900">{{ row.kode_dpjp }}</div>
                  <div class="text-[10px] text-slate-500">
                    {{ formatSmfLabel(row.smf_code) }} · {{ formatDecimal(row.rata_durasi_jam, 'jam') }}
                  </div>
                </td>
                <td class="px-3 py-2 text-right tabular-nums">
                  {{ formatInteger(row.terjawab_count) }}/{{ formatInteger(row.total_query) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-bold tabular-nums"
                  :class="
                    row.kepatuhan_sla_pct !== null && row.kepatuhan_sla_pct >= 85
                      ? 'text-emerald-700'
                      : 'text-rose-700'
                  "
                >
                  {{ formatPercent(row.kepatuhan_sla_pct) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-semibold tabular-nums"
                  :class="row.terbuka_lewat_48j_count > 0 ? 'text-rose-700' : 'text-slate-500'"
                >
                  {{ formatInteger(row.terbuka_lewat_48j_count) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- D08 Operational Register & CRUD -->
    <section class="card-surface overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5">
        <div>
          <h3 class="text-sm font-bold text-slate-900">
            Register Query DPJP (FRM-003 / REG-003 · Zero PII)
          </h3>
          <p class="text-xs text-slate-500">
            Query dikirim pada {{ queryPeriodLabel }}, termasuk backlog terbuka dari luar periode. Waktu ditampilkan dalam WITA.
          </p>
        </div>
        <button
          v-if="canMutateQuery"
          type="button"
          class="no-print inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
          @click="openCreateModal()"
        >
          <MessageSquarePlus class="h-3.5 w-3.5" />
          Buat Query DPJP
        </button>
      </div>

      <div class="flex flex-wrap items-center gap-2 border-b border-slate-100 px-5 py-2.5 text-xs">
        <label for="dpjp-verification-filter" class="font-semibold text-slate-700">Status telaah</label>
        <select id="dpjp-verification-filter" v-model="verificationFilter" class="rounded-md border border-slate-300 bg-white px-2 py-1.5">
          <option v-for="option in verificationOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
        <span class="text-slate-500">{{ formatInteger(filteredQueries.length) }} query</span>
      </div>
      <div class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">No. SEP</th>
              <th class="px-4 py-3">DPJP / SMF</th>
              <th class="px-4 py-3">Format</th>
              <th class="px-4 py-3">Isu Klarifikasi</th>
              <th class="px-4 py-3">Waktu Query (WITA)</th>
              <th class="px-4 py-3">Waktu Jawab (WITA)</th>
              <th class="px-4 py-3">Telaah Casemix</th>
              <th class="px-4 py-3 text-right">Durasi (Jam)</th>
              <th class="px-4 py-3 text-center">Kode Berubah</th>
              <th class="no-print px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="listLoading && dpjpQueries.length === 0">
              <td colspan="10" class="px-4 py-6 text-center text-slate-500">
                Memuat register Query DPJP...
              </td>
            </tr>
            <tr v-else-if="filteredQueries.length === 0">
              <td colspan="10" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan Query DPJP untuk filter ini.
              </td>
            </tr>
            <tr v-for="row in filteredQueries" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5 font-mono text-[11px] font-semibold text-slate-900">
                {{ row.no_sep }}
              </td>
              <td class="px-4 py-2.5">
                <div class="font-mono text-[11px] font-bold text-slate-900">{{ row.kode_dpjp }}</div>
                <div class="text-[10px] text-slate-500">{{ formatSmfLabel(row.smf_code) }}</div>
              </td>
              <td class="px-4 py-2.5">
                <span
                  v-if="getDpjpFormatMeta(row.format_query)"
                  class="badge-pill border text-[10px] font-semibold"
                  :class="getDpjpFormatMeta(row.format_query)?.badgeClass"
                  :title="getDpjpFormatMeta(row.format_query)?.fullTitle"
                >
                  {{ getDpjpFormatMeta(row.format_query)?.shortLabel }}
                </span>
                <span
                  v-else
                  class="badge-pill border border-slate-200 bg-slate-50 text-[10px] font-medium text-slate-600"
                >
                  Umum
                </span>
              </td>
              <td class="max-w-xs px-4 py-2.5">
                <div class="font-medium text-slate-800">{{ row.isu }}</div>
                <p v-if="row.parent_query_id" class="mt-1 text-[10px] text-slate-500">Lanjutan query #{{ row.parent_query_id }}</p>
                <p v-if="row.follow_up_query_id" class="mt-1 text-[10px] text-slate-500">Query lanjutan #{{ row.follow_up_query_id }}</p>
                <div
                  v-if="row.jawaban_dpjp"
                  class="mt-1 line-clamp-2 text-[10px] text-emerald-700"
                >
                  <strong>Jawab DPJP:</strong> {{ row.jawaban_dpjp }}
                </div>
              </td>
              <td class="px-4 py-2.5 tabular-nums text-[11px]">
                {{ formatWitaDateTime(row.waktu_query) }}
                <span v-if="row.outside_period" class="block text-amber-800">Backlog luar periode</span>
              </td>
              <td class="px-4 py-2.5 tabular-nums text-[11px]">
                <span v-if="row.waktu_jawab">{{ formatWitaDateTime(row.waktu_jawab) }}</span>
                <span v-else class="badge-pill bg-amber-50 text-[10px] font-semibold text-amber-800">
                  MENUNGGU
                </span>
              </td>
              <td class="px-4 py-2.5 text-[11px]">
                <template v-if="row.latest_verification">
                  <span class="font-semibold" :class="row.latest_verification.hasil === 'PERLU_KLARIFIKASI' ? 'text-amber-800' : 'text-emerald-800'">
                    {{ DPJP_VERIFICATION_LABELS[row.latest_verification.hasil] }}
                  </span>
                  <span class="block text-slate-600">{{ formatWitaDateTime(row.latest_verification.waktu_verifikasi) }} WITA</span>
                </template>
                <span v-else-if="row.waktu_jawab" class="font-semibold text-amber-800">Menunggu Verifikasi</span>
                <span v-else class="text-slate-500">Menunggu Respons</span>
              </td>
              <td
                class="px-4 py-2.5 text-right font-semibold tabular-nums"
                :class="
                  row.tepat_waktu_48j === true ? 'text-emerald-700'
                    : row.tepat_waktu_48j === false ? 'text-rose-700' : 'text-slate-400'
                "
              >
                {{ formatDecimal(row.durasi_jam) }}
                <span v-if="row.tepat_waktu_48j === false" class="block text-[10px] font-medium">Lewat SLA</span>
              </td>
              <td class="px-4 py-2.5 text-center">
                <span
                  v-if="row.kode_berubah === true"
                  class="badge-pill bg-clinical-50 text-[10px] font-semibold text-clinical-700"
                >
                  YA
                </span>
                <span
                  v-else-if="row.kode_berubah === false"
                  class="badge-pill bg-slate-100 text-[10px] font-semibold text-slate-600"
                >
                  TIDAK
                </span>
                <span v-else class="text-slate-400">—</span>
              </td>
              <td class="no-print px-4 py-2.5 text-right">
                <p v-if="row.dpjp_user_id" class="mb-1 text-[11px] text-slate-700">
                  DPJP {{ row.dpjp_khanza_code }}
                </p>
                <ul v-if="row.dpjp_user_id" class="mb-1 space-y-0.5 text-[11px] text-slate-600">
                  <li>WhatsApp {{ row.dpjp_sent_at ? 'dicatat ' + formatWitaDateTime(row.dpjp_sent_at) : 'belum dicatat' }}</li>
                  <li>{{ row.dpjp_opened_at ? 'Dibuka ' + formatWitaDateTime(row.dpjp_opened_at) : 'Belum dibuka' }}</li>
                  <li v-if="row.dpjp_response">{{ DPJP_RESPONSE_LABELS[row.dpjp_response] }}</li>
                </ul>
                <div class="inline-flex flex-wrap items-center justify-end gap-1.5">
                  <button
                    v-if="canMutateQuery && !row.waktu_jawab && !row.dpjp_opened_at"
                    type="button"
                    class="rounded-md border border-clinical-300 bg-white px-2 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                    @click="assigningQuery = row"
                  >
                    {{ row.dpjp_user_id ? 'Ubah Penugasan' : 'Tugaskan DPJP' }}
                  </button>
                  <button
                    v-if="canMutateQuery && row.dpjp_user_id && !row.dpjp_sent_at"
                    type="button"
                    class="rounded-md border border-emerald-300 bg-white px-2 py-1 text-[11px] font-semibold text-emerald-800 hover:bg-emerald-50"
                    @click="whatsappQueryId = row.id"
                  >
                    Kirim via WhatsApp
                  </button>
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                    title="Cetak Lembar Query FRM-003 atau Salin Teks ke RME"
                    @click="printingQuery = row"
                  >
                    <Printer class="h-3 w-3 text-slate-500" />
                    <span>Cetak / Salin RME</span>
                  </button>
                  <button
                    v-if="canMutateQuery && (!row.dpjp_user_id || row.dpjp_response)"
                    type="button"
                    class="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                    @click="openAnswerModal(row)"
                  >
                    {{ row.dpjp_response || row.latest_verification ? 'Catat Dampak Kode' : row.waktu_jawab ? 'Ubah Jawab' : 'Catat Jawab' }}
                  </button>
                  <button
                    v-if="row.waktu_jawab"
                    type="button"
                    class="rounded-md border border-clinical-300 bg-white px-2 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                    @click="verifyingQuery = row"
                  >
                    {{ canVerifyQuery && (!row.latest_verification || row.latest_verification.hasil === 'PERLU_KLARIFIKASI') ? 'Verifikasi Tindak Lanjut' : 'Lihat Telaah' }}
                  </button>
                  <button
                    v-if="canMutateQuery && row.latest_verification?.hasil === 'PERLU_KLARIFIKASI' && !row.follow_up_query_id"
                    type="button"
                    class="rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                    @click="openCreateModal(row)"
                  >
                    Buat Query Lanjutan
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- =================================================================== -->
    <!-- BAGIAN 2: D12 — KELENGKAPAN RESUME MEDIS RI <= 24 JAM (PHASE 1)     -->
    <!-- =================================================================== -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Dokumentasi Klinis & Resume Medis (D12)"
      subtitle="Capaian ketepatan penyelesaian Resume Medis Rawat Inap ≤ 24 jam per SMF"
      :loading="loading"
    />

    <!-- D12 KPI Cards -->
    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <KpiCard
        code="D12"
        label="Kepatuhan Resume ≤ 24 Jam"
        :value="d12?.kepatuhan_resume_24_jam_pct ?? null"
        format="percent"
        :target-label="`Target ≥ ${formatPercent(targetPct)}`"
        :status="complianceStatus"
        :loading="loading"
      />
      <KpiCard
        code="D12"
        label="Total Episode Rawat Inap"
        :value="d12?.total_ri ?? null"
        format="integer"
        target-label="Episode RI dengan data resume"
        :loading="loading"
      />
      <KpiCard
        code="D12"
        label="Resume Tepat Waktu (≤ 24 Jam)"
        :value="d12?.resume_tepat_24_jam ?? null"
        format="integer"
        target-label="Ditandatangani ≤ 24 jam pulang"
        delta-tone="positive"
        :loading="loading"
      />
      <KpiCard
        code="D12"
        label="Resume Terlambat (> 24 Jam)"
        :value="d12?.resume_terlambat ?? null"
        format="integer"
        target-label="Perlu tindak lanjut SMF/DPJP"
        :delta-tone="(d12?.resume_terlambat ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
    </section>

    <!-- D12 Gauge & Bar Charts -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-3">
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-2 flex items-center justify-between gap-2">
          <div>
            <h2 class="text-sm font-bold text-slate-900">D12 — Capaian Kepatuhan</h2>
            <p class="text-xs text-slate-500">Gauge keseluruhan vs target {{ targetPct }}%.</p>
          </div>
          <span class="badge-pill bg-clinical-50 text-clinical-700">RI ≤ 24 Jam</span>
        </div>
        <BaseChart
          :option="d12GaugeOption"
          :loading="loading"
          height="260px"
          empty-text="Belum ada data kepatuhan Resume Medis RI."
          aria-label="Gauge D12 Kepatuhan Resume Medis 24 Jam"
        />
      </div>

      <div class="card-surface print-avoid-break p-5 lg:col-span-2">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">
            D12 — Kepatuhan Resume Medis ≤ 24 Jam per SMF
          </h2>
          <p class="text-xs text-slate-500">
            Garis putus-putus menandai target minimal {{ targetPct }}%. Diurutkan dari kepatuhan terendah untuk prioritas pembinaan.
          </p>
        </div>
        <BaseChart
          :option="d12BarOption"
          :loading="loading"
          height="260px"
          empty-text="Belum ada data per SMF untuk filter yang dipilih."
          aria-label="Grafik batang D12 Kepatuhan Resume Medis per SMF"
        />
      </div>
    </section>

    <!-- D12 Summary Table per SMF -->
    <section class="card-surface print-avoid-break overflow-hidden">
      <div class="border-b border-slate-200 px-5 py-3.5">
        <h3 class="text-sm font-bold text-slate-900">
          Tabel Ringkas Kelengkapan &amp; Ketepatan Resume Medis per SMF (D12)
        </h3>
      </div>
      <div class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">SMF</th>
              <th class="px-4 py-3 text-right">Total RI</th>
              <th class="px-4 py-3 text-right">Tepat ≤ 24 Jam</th>
              <th class="px-4 py-3 text-right">Terlambat &gt; 24 Jam</th>
              <th class="px-4 py-3 text-right">Kepatuhan %</th>
              <th class="px-4 py-3 text-center">Status Target</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="sortedSmfRows.length === 0">
              <td colspan="6" class="px-4 py-6 text-center text-slate-500">
                Belum ada data Resume Medis per SMF untuk filter yang dipilih.
              </td>
            </tr>
            <tr
              v-for="row in sortedSmfRows"
              :key="row.smf_code"
              class="hover:bg-slate-50/70"
            >
              <td class="px-4 py-2.5 font-semibold text-slate-900">
                {{ row.smf_label || formatSmfLabel(row.smf_code) }}
              </td>
              <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.total_ri) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums text-emerald-700">
                {{ formatInteger(row.resume_tepat_24_jam) }}
              </td>
              <td class="px-4 py-2.5 text-right tabular-nums text-rose-700">
                {{ formatInteger(row.resume_terlambat) }}
              </td>
              <td class="px-4 py-2.5 text-right font-bold tabular-nums">
                {{ formatPercent(row.kepatuhan_pct) }}
              </td>
              <td class="px-4 py-2.5 text-center">
                <span
                  v-if="row.kepatuhan_pct !== null"
                  class="badge-pill border text-[10px] font-semibold"
                  :class="
                    row.kepatuhan_pct >= targetPct
                      ? 'border-emerald-200 bg-emerald-50 text-emerald-700'
                      : 'border-rose-200 bg-rose-50 text-rose-700'
                  "
                >
                  {{ row.kepatuhan_pct >= targetPct ? 'SESUAI TARGET' : 'PERLU PERHATIAN' }}
                </span>
                <span v-else class="text-slate-400">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- =================================================================== -->
    <!-- BAGIAN 3: MODUL D — DAFTAR PERIKSA KELENGKAPAN BERKAS RI -->
    <!-- =================================================================== -->
    <RiDocumentChecklistPanel />

    <!-- Modal Query DPJP dengan Format A/B/C -->
    <div
      v-if="showCreateModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="flex max-h-[92vh] w-full max-w-2xl flex-col overflow-hidden rounded-xl bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
          <div>
            <h3 class="text-sm font-bold text-slate-900">
              Buat Query Klarifikasi DPJP (FRM-003 · Zero PII)
            </h3>
            <p class="text-[11px] text-slate-500">
              Pilih Format A/B/C standar koder iDRG · Tanpa data identitas pasien &amp; tanpa referensi tarif/severity.
            </p>
          </div>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="showCreateModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="flex-1 space-y-4 overflow-y-auto px-5 py-4 text-xs" @submit.prevent="submitCreateQuery">
          <div v-if="formError" class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <p v-if="followUpParent" class="rounded-md bg-clinical-50 px-3 py-2 font-semibold text-clinical-800">
            Klarifikasi lanjutan untuk query #{{ followUpParent.id }} · SEP {{ followUpParent.no_sep }}
          </p>

          <!-- Format A / B / C Selector Pills -->
          <div>
            <div class="flex items-center justify-between gap-2">
              <label class="block font-semibold text-slate-700">Template Format Query</label>
              <button
                type="button"
                class="text-[11px] font-semibold text-clinical-700 hover:underline"
                @click="applyFormatTemplate(createForm.format_query, true)"
              >
                Isi Ulang Contoh Template
              </button>
            </div>
            <div class="mt-1.5 grid grid-cols-1 gap-2 sm:grid-cols-3">
              <button
                v-for="fmt in DPJP_QUERY_FORMATS"
                :key="fmt.code"
                type="button"
                class="rounded-lg border px-3 py-2 text-left transition"
                :class="
                  createForm.format_query === fmt.code
                    ? 'border-clinical-500 bg-clinical-50/70 ring-1 ring-clinical-500'
                    : 'border-slate-200 bg-white hover:border-slate-300 hover:bg-slate-50'
                "
                @click="applyFormatTemplate(fmt.code)"
              >
                <div class="flex items-center justify-between gap-1">
                  <span class="font-bold text-slate-900">{{ fmt.pillTitle }}</span>
                </div>
                <p class="mt-1 text-[10px] leading-snug text-slate-500">
                  {{ fmt.description }}
                </p>
              </button>
            </div>
          </div>

          <!-- Metadata Grid -->
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <ClaimSepField v-if="!followUpParent" id="query-dpjp-sep" :existing-sep="prefillSep || undefined" :disabled="submitting" @select="selectQueryClaim" />
            <div>
              <label for="query-dpjp-smf" class="block font-semibold text-slate-700">SMF dari SEP</label>
              <input
                id="query-dpjp-smf"
                :value="createSmf ? formatSmfLabel(createSmf) : ''"
                readonly
                placeholder="Terisi setelah SEP dipilih"
                class="mt-1 w-full rounded-lg border border-slate-300 bg-slate-50 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Kode DPJP *</label>
              <input
                v-model="createForm.kode_dpjp"
                type="text"
                required
                :disabled="!createSep || submitting"
                placeholder="Isi kode DPJP tujuan"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Waktu Kirim Query (WITA) *</label>
              <input
                v-model="createForm.waktu_query"
                type="datetime-local"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
              <button type="button" :disabled="submitting" class="mt-1 text-[11px] font-semibold text-clinical-700 hover:underline" @click="createForm.waktu_query = witaInputDateTime()">
                Gunakan waktu sekarang
              </button>
            </div>
          </div>

          <div v-if="createCareType === 'RI' && createSep">
            <button
              type="button"
              :disabled="submitting"
              :aria-expanded="showQueryEvidence"
              :aria-controls="showQueryEvidence ? 'query-dpjp-evidence' : undefined"
              class="rounded-md border border-clinical-300 px-3 py-1.5 font-semibold text-clinical-700 hover:bg-clinical-50 disabled:opacity-60"
              @click="showQueryEvidence = !showQueryEvidence"
            >
              {{ showQueryEvidence ? 'Tutup hasil pemeriksaan' : 'Periksa bukti SIMRS' }}
            </button>
            <DpjpQueryEvidencePanel
              v-if="showQueryEvidence"
              :key="createSep"
              :no-sep="createSep"
              :selected-ids="selectedEvidenceIds"
              :disabled="submitting"
              @use="useQueryEvidence"
            />
          </div>

          <!-- Fakta Klinis Objektif -->
          <div>
            <label class="block font-semibold text-slate-700">
              Fakta Klinis Objektif dari Rekam Medis (Tanpa PII)
            </label>
            <textarea
              v-model="createForm.fakta_klinis"
              rows="2"
              placeholder="Tuliskan temuan objektif dari resume, CPPT, hasil lab/radiologi, atau terapi..."
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
            <ul v-if="selectedQueryFacts.length" class="mt-2 space-y-1.5" aria-label="Fakta dari SIMRS yang akan disimpan">
              <li v-for="(evidence, index) in selectedQueryFacts" :key="evidence.id" class="flex items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-slate-700">
                <span class="whitespace-pre-line">{{ evidence.fact }}</span>
                <button
                  type="button"
                  :disabled="submitting"
                  :aria-label="`Hapus fakta ${index + 1}`"
                  class="shrink-0 rounded p-1 text-slate-600 hover:bg-slate-200"
                  @click="removeQueryEvidence(evidence.id)"
                >
                  <X class="h-3.5 w-3.5" />
                </button>
              </li>
            </ul>
          </div>

          <!-- Pertanyaan / Isu Klarifikasi Netral -->
          <div>
            <label class="block font-semibold text-slate-700">
              Pertanyaan / Isu Klarifikasi Netral *
            </label>
            <textarea
              v-model="createForm.isu"
              rows="2"
              required
              placeholder="Contoh: Mohon klarifikasi spesifikasi klinis diagnosis yang tertulis pada resume medis"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>

          <!-- Opsi Jawaban Klinis Netral -->
          <div>
            <div class="flex items-center justify-between gap-2">
              <label class="block font-semibold text-slate-700">
                Opsi Jawaban Klinis Netral untuk DPJP
              </label>
              <button
                type="button"
                class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                @click="addCustomOption()"
              >
                <Plus class="h-3 w-3" />
                Tambah Opsi
              </button>
            </div>
            <div class="mt-1.5 space-y-2">
              <div
                v-for="(_, idx) in createForm.custom_opsi"
                :key="idx"
                class="flex items-center gap-2"
              >
                <input
                  v-model="createForm.custom_opsi[idx]"
                  type="text"
                  :placeholder="`Opsi klinis netral ${idx + 1}`"
                  class="flex-1 rounded-lg border border-slate-300 px-3 py-1.5 text-xs"
                />
                <button
                  type="button"
                  aria-label="Hapus opsi"
                  class="rounded-md p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600"
                  @click="removeCustomOption(idx)"
                >
                  <Trash2 class="h-3.5 w-3.5" />
                </button>
              </div>

              <!-- Locked Neutral Options -->
              <div class="rounded-lg border border-slate-200 bg-slate-50 p-2.5 space-y-1.5">
                <p class="text-[10px] font-semibold uppercase tracking-wide text-slate-500">
                  Opsi Terbuka Wajib (Otomatis Disertakan — Terkunci)
                </p>
                <div
                  v-for="lockedOpt in LOCKED_NEUTRAL_OPTIONS"
                  :key="lockedOpt"
                  class="flex items-center justify-between gap-2 rounded-md border border-slate-200 bg-white px-2.5 py-1.5 text-[11px] text-slate-700"
                >
                  <span class="flex items-center gap-1.5">
                    <Lock class="h-3 w-3 text-slate-400" />
                    <span>{{ lockedOpt }}</span>
                  </span>
                  <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-500">
                    Terkunci
                  </span>
                </div>
              </div>
            </div>
          </div>

          <!-- Real-Time Guardrail Etika Netral Warning Banner -->
          <div
            v-if="ethicsWarnings.length > 0"
            role="alert"
            class="rounded-xl border border-amber-300 bg-amber-50 p-3 text-amber-900"
          >
            <div class="flex items-start gap-2">
              <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
              <div class="space-y-1">
                <p class="text-xs font-bold">
                  Peringatan Guardrail Etika Netral ({{ ethicsWarnings.length }} temuan)
                </p>
                <p class="text-[11px] text-amber-800">
                  Terdeteksi istilah finansial/severity yang berisiko dianggap <em>leading query</em>. Mohon ubah redaksi agar murni berbasis fakta klinis:
                </p>
                <ul class="list-disc pl-4 text-[11px] space-y-0.5">
                  <li v-for="w in ethicsWarnings" :key="w.term">
                    <strong>{{ w.term }}:</strong> {{ w.message }}
                  </li>
                </ul>
              </div>
            </div>
          </div>

          <!-- Required Etika Netral Confirmation Checkbox -->
          <label
            class="flex items-start gap-2.5 rounded-xl border px-3.5 py-2.5 text-xs transition"
            :class="
              createForm.etika_netral_confirmed
                ? 'border-emerald-300 bg-emerald-50/70 text-emerald-950'
                : 'border-slate-200 bg-slate-50 text-slate-700'
            "
          >
            <input
              v-model="createForm.etika_netral_confirmed"
              type="checkbox"
              required
              class="mt-0.5 h-4 w-4 rounded border-slate-300 text-clinical-600 focus:ring-clinical-500"
            />
            <span class="leading-snug">
              <span class="inline-flex items-center gap-1 font-semibold">
                <ShieldCheck class="h-3.5 w-3.5 text-emerald-600" />
                Konfirmasi Guardrail Etika Netral *:
              </span>
              Saya memastikan query ini netral, berbasis fakta klinis, dan tidak menyebut nilai klaim/severity.
            </span>
          </label>

          <div class="flex items-center justify-between gap-2 border-t border-slate-200 pt-3">
            <span class="text-[10px] text-slate-500">
              Format aktif: <strong>{{ selectedFormatMeta?.shortLabel ?? 'Format A' }}</strong> · Zero-PII
            </span>
            <div class="flex gap-2">
              <button
                type="button"
                class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
                @click="showCreateModal = false"
              >
                Batal
              </button>
              <button
                type="submit"
                :disabled="submitting || !selectedClaim || !createForm.etika_netral_confirmed"
                class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:cursor-not-allowed disabled:opacity-60"
              >
                {{ submitting ? 'Menyimpan...' : 'Simpan Query' }}
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>

    <!-- Modal: Answer DPJP Query -->
    <div
      v-if="answeringQuery"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">
            {{ answeringQuery.dpjp_response || answeringQuery.latest_verification ? 'Catat Dampak Kode' : 'Catat Jawaban DPJP' }} · <span class="font-mono">{{ answeringQuery.no_sep }}</span>
          </h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="answeringQuery = null">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitAnswerQuery">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div class="rounded-lg border border-slate-200 bg-slate-50 p-3 text-[11px] text-slate-700 space-y-1">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span><strong>DPJP:</strong> {{ answeringQuery.kode_dpjp }} ({{ formatSmfLabel(answeringQuery.smf_code) }})</span>
              <span
                v-if="getDpjpFormatMeta(answeringQuery.format_query)"
                class="badge-pill border text-[10px] font-semibold"
                :class="getDpjpFormatMeta(answeringQuery.format_query)?.badgeClass"
              >
                {{ getDpjpFormatMeta(answeringQuery.format_query)?.shortLabel }}
              </span>
            </div>
            <div v-if="answeringQuery.fakta_klinis">
              <strong>Fakta Klinis:</strong> {{ answeringQuery.fakta_klinis }}
            </div>
            <div><strong>Isu:</strong> {{ answeringQuery.isu }}</div>
          </div>
          <div v-if="!answeringQuery.dpjp_user_id && !answeringQuery.latest_verification">
            <label for="answer-dpjp-time" class="block font-semibold text-slate-700">Waktu Jawab DPJP (WITA) *</label>
            <input
              id="answer-dpjp-time"
              v-model="answerForm.waktu_jawab"
              type="datetime-local"
              required
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
            <button type="button" :disabled="submitting" class="mt-1 text-[11px] font-semibold text-clinical-700 hover:underline" @click="answerForm.waktu_jawab = witaInputDateTime()">
              Gunakan waktu sekarang
            </button>
          </div>
          <div v-if="!answeringQuery.dpjp_user_id && !answeringQuery.latest_verification">
            <label class="block font-semibold text-slate-700">
              Ringkasan Jawaban Klinis DPJP (Tanpa PII)
            </label>
            <textarea
              v-model="answerForm.jawaban_dpjp"
              rows="3"
              placeholder="Contoh: DPJP mengonfirmasi diagnosis sepsis bakterial dengan gagal ginjal akut stadium 2 dan telah menambahkan addendum pada resume medis."
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <label class="flex items-center gap-2 rounded-lg border border-slate-200 px-3 py-2.5 font-medium text-slate-700">
            <input
              v-model="answerForm.kode_berubah"
              type="checkbox"
              class="h-4 w-4 rounded border-slate-300 text-clinical-600 focus:ring-clinical-500"
            />
            <span>Jawaban DPJP mengubah kode diagnosis / prosedur INA-CBG / iDRG</span>
          </label>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="answeringQuery = null"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : answeringQuery.dpjp_response || answeringQuery.latest_verification ? 'Simpan Dampak Kode' : 'Simpan Jawaban' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <DpjpVerificationDialog
      v-if="verifyingQuery"
      :key="verifyingQuery.id"
      :query="verifyingQuery"
      :can-verify="canVerifyQuery"
      :can-read-resume="canMutateQuery"
      @close="verifyingQuery = null"
      @saved="loadData()"
    />

    <AssignDpjpDialog
      v-if="assigningQuery"
      :key="assigningQuery.id"
      :query="assigningQuery"
      @close="assigningQuery = null"
      @assigned="handleDPJPAssigned"
    />
    <DpjpWhatsAppDialog
      v-if="whatsappQueryId !== null"
      :key="whatsappQueryId"
      :query-id="whatsappQueryId"
      @close="whatsappQueryId = null"
      @sent="handleWhatsAppSent"
    />

    <!-- Modal: Print / Copy Lembar Query DPJP (FRM-003 Zero-PII) -->
    <DpjpQueryPrintModal :query="printingQuery" @close="printingQuery = null" />
  </div>
</template>
