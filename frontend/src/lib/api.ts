import { formatSmfLabel, SHORT_MONTH_LABELS } from '@/lib/format'
import type {
  ApiErrorEnvelope,
  ApiMeta,
  ApiSuccessEnvelope,
  AuditFinding,
  AuditHrBundle,
  AuthSessionResponse,
  BackendAuditHrPayload,
  BackendAuthUser,
  BackendCodingIdrgPayload,
  BackendCostAnalysisPayload,
  BackendD01Result,
  BackendD02MonthSeries,
  BackendD09GroupMetric,
  BackendD09Result,
  BackendD11Result,
  BackendD12Result,
  BackendDocumentationPayload,
  BackendDpjpQueriesPayload,
  BackendPendingAgingPayload,
  BackendReconciliationDashboardPayload,
  BackendSummaryPayload,
  ChangePasswordPayload,
  ClaimDispute,
  ClaimPending,
  CoderWorkload,
  CodingAudit,
  CodingIdrgBundle,
  CodingAuditCase,
  CodingAuditCaseDetail,
  CodingAuditCasePayload,
  CodingAuditSampleBatch,
  CodingAuditSampleInput,
  CodingAuditSampleItem,
  CodingAuditSuggestionPage,
  CodingCheckContext,
  CodingCheckResult,
  CodingCodeInput,
  CodingMaster,
  CodingMasterEntry,
  CodingMasterVersion,
  CodingKind,
  CodingSelfAudit,
  CostAnalysisBundle,
  CostClaimMode,
  CostClaimPage,
  D10PackageSEP,
  D10SyncJob,
  CreateAuditFindingPayload,
  CreateCoderWorkloadPayload,
  CreateCodingAuditPayload,
  CreateDisputePayload,
  CreateDPJPQueryPayload,
  CreateIDRGParallelPayload,
  CreatePendingPayload,
  CreateRIChecklistPayload,
  CreateSelfAuditPayload,
  CreateUserPayload,
  D01SummaryData,
  D02MonthlyPoint,
  D04BPJSFilter,
  D04BucketFilter,
  D04DetailPage,
  D04Snapshot,
  D09CostGapData,
  D11LosReadmisiData,
  D12DocumentationData,
  DashboardFilter,
  DashboardSummaryBundle,
  FraudAnalysisResult,
  FraudEvidenceCategory,
  SeverityPilotCategory,
  SeverityPilotResult,
  DPJPQuery,
  DpjpQueriesBundle,
  DpjpQueryEvidence,
  EKlaim510xClaimList,
  EKlaim510xClaimQuery,
  EKlaim510xDashboardSummary,
  HealthResponse,
  IDRGClaimSyncResult,
  IDRGParallelCase,
  IDRGParallelDetail,
  IDRGUngroupableInfo,
  KeuanganInputPayload,
  LoginRequest,
  MasterListItem,
  PendingAgingBundle,
  PendingClaimOption,
  ReconciliationDashboardBundle,
  ReconciliationRecord,
  ReopenReconciliationPayload,
  ResetPasswordPayload,
  RIChecklistItemValue,
  RIChecklistClaimOption,
  RIChecklistEvidence,
  RIChecklistResume,
  RIChecklistMissingItemMetric,
  RIChecklistSpecialCategory,
  RIChecklistStatus,
  RIChecklistSummary,
  RIDocumentChecklist,
  SelfAuditAnswer,
  SelfAuditCategoryMetric,
  SelfAuditCheckKey,
  SelfAuditKoderMetric,
  SelfAuditStatus,
  SelfAuditSummary,
  SystemSettingItem,
  SystemSettingsMap,
  UpdateAuditFindingPayload,
  UpdateDisputePayload,
  UpdateDPJPQueryPayload,
  OperationalClaimOption,
  UpdatePendingPayload,
  UpdateRIChecklistPayload,
  UpdateSelfAuditPayload,
  UpdateUserPayload,
  UpsertReconciliationPayload,
  UserItem,
  UserListFilter,
  UserListResponse,
  UserListSummary,
  UserProfile,
  WatchlistData,
  XlsxImportResult,
  XlsxRowError,
} from '@/types/casemix'

export const API_BASE_URL = '/api/v1'

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly details?: Record<string, unknown>

  constructor(
    status: number,
    code: string,
    message: string,
    details?: Record<string, unknown>,
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
    this.details = details
  }
}

const MUTATING_METHODS = new Set(['POST', 'PUT', 'PATCH', 'DELETE'])
const AUTH_BYPASS_REFRESH_PATHS = new Set([
  '/auth/login',
  '/auth/refresh',
  '/auth/logout',
  '/health',
])

type RefreshHandler = () => Promise<boolean>

let refreshHandler: RefreshHandler | null = null
let activeRefreshPromise: Promise<boolean> | null = null

export function registerAuthRefreshHandler(handler: RefreshHandler | null): void {
  refreshHandler = handler
}

function getCookieValue(name: string): string | null {
  if (typeof document === 'undefined') return null
  const match = document.cookie
    .split('; ')
    .find((row) => row.startsWith(`${name}=`))
  if (!match) return null
  return decodeURIComponent(match.split('=').slice(1).join('='))
}

export function getCsrfToken(): string | null {
  return (
    getCookieValue('casemix_csrf_token') ??
    getCookieValue('csrf_token') ??
    getCookieValue('XSRF-TOKEN')
  )
}

export interface RequestOptions extends Omit<RequestInit, 'body'> {
  body?: unknown
  query?: Record<string, string | number | boolean | null | undefined>
  skipAuthRefresh?: boolean
}

function normalizePath(path: string): string {
  const withSlash = path.startsWith('/') ? path : `/${path}`
  return withSlash.startsWith(API_BASE_URL)
    ? withSlash.slice(API_BASE_URL.length) || '/'
    : withSlash
}

function buildUrl(
  path: string,
  query?: Record<string, string | number | boolean | null | undefined>,
): string {
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  const base = normalizedPath.startsWith(API_BASE_URL)
    ? normalizedPath
    : `${API_BASE_URL}${normalizedPath}`

  if (!query) return base

  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== null && value !== '') {
      params.set(key, String(value))
    }
  }
  const qs = params.toString()
  return qs ? `${base}?${qs}` : base
}

async function attemptTokenRefresh(): Promise<boolean> {
  if (!refreshHandler) return false
  if (!activeRefreshPromise) {
    activeRefreshPromise = refreshHandler().finally(() => {
      activeRefreshPromise = null
    })
  }
  return activeRefreshPromise
}

export async function apiRequest<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const {
    body,
    query,
    headers: customHeaders,
    method = 'GET',
    skipAuthRefresh = false,
    ...rest
  } = options
  const upperMethod = method.toUpperCase()
  const relPath = normalizePath(path)

  const headers = new Headers(customHeaders)
  headers.set('Accept', 'application/json')

  if (body !== undefined && !(body instanceof FormData)) {
    headers.set('Content-Type', 'application/json; charset=utf-8')
  }

  if (MUTATING_METHODS.has(upperMethod)) {
    const csrfToken = getCsrfToken()
    if (csrfToken && !headers.has('X-CSRF-Token')) {
      headers.set('X-CSRF-Token', csrfToken)
    }
  }

  const response = await fetch(buildUrl(path, query), {
    ...rest,
    method: upperMethod,
    credentials: 'include',
    headers,
    body:
      body === undefined
        ? undefined
        : body instanceof FormData
          ? body
          : JSON.stringify(body),
  })

  if (
    response.status === 401 &&
    !skipAuthRefresh &&
    !AUTH_BYPASS_REFRESH_PATHS.has(relPath) &&
    refreshHandler
  ) {
    const refreshed = await attemptTokenRefresh()
    if (refreshed) {
      return apiRequest<T>(path, { ...options, skipAuthRefresh: true })
    }
  }

  if (response.status === 204) {
    return undefined as T
  }

  const contentType = response.headers.get('content-type') ?? ''
  const isJson = contentType.includes('application/json')

  if (!response.ok) {
    if (isJson) {
      const errPayload = (await response.json().catch(() => null)) as ApiErrorEnvelope | null
      if (errPayload?.error) {
        throw new ApiError(
          response.status,
          errPayload.error.code || `HTTP_${response.status}`,
          errPayload.error.message || response.statusText,
          errPayload.error.details,
        )
      }
    }
    throw new ApiError(
      response.status,
      `HTTP_${response.status}`,
      response.statusText || 'Permintaan ke server gagal.',
    )
  }

  if (!isJson) {
    return (await response.text()) as unknown as T
  }

  return (await response.json()) as T
}

export function apiGet<T>(
  path: string,
  query?: RequestOptions['query'],
  options?: Omit<RequestOptions, 'method' | 'query' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'GET', query })
}

export function apiPost<T>(
  path: string,
  body?: unknown,
  options?: Omit<RequestOptions, 'method' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'POST', body })
}

export function apiPut<T>(
  path: string,
  body?: unknown,
  options?: Omit<RequestOptions, 'method' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'PUT', body })
}

export function apiPatch<T>(
  path: string,
  body?: unknown,
  options?: Omit<RequestOptions, 'method' | 'body'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'PATCH', body })
}

export function apiDelete<T>(
  path: string,
  options?: Omit<RequestOptions, 'method'>,
): Promise<T> {
  return apiRequest<T>(path, { ...options, method: 'DELETE' })
}

function unwrapEnvelope<T>(payload: T | ApiSuccessEnvelope<T>): { data: T; meta?: ApiMeta } {
  if (payload && typeof payload === 'object' && 'data' in payload) {
    const env = payload as ApiSuccessEnvelope<T>
    return { data: env.data, meta: env.meta }
  }
  return { data: payload as T }
}

function buildFilterQuery(filters: DashboardFilter): Record<string, string | number | undefined> {
  return {
    tahun: filters.tahun,
    bulan: filters.bulan ?? undefined,
    jenis_rawat: filters.jenis_rawat === 'ALL' ? undefined : filters.jenis_rawat,
    smf_code: filters.smf_code || undefined,
  }
}

// ---------------------------------------------------------------------------
// Normalizers (Backend Go DTO -> Frontend View Models)
// ---------------------------------------------------------------------------

function normalizeUserProfile(
  raw: BackendAuthUser | AuthSessionResponse,
  meta?: ApiMeta,
): UserProfile {
  const isWrapped = 'user' in raw && Boolean(raw.user)
  const src: BackendAuthUser = isWrapped ? (raw as AuthSessionResponse).user : (raw as BackendAuthUser)
  const permissions = isWrapped ? (raw as AuthSessionResponse).permissions : undefined
  const enableIdrg =
    (isWrapped ? (raw as AuthSessionResponse).enable_idrg : undefined) ??
    src.enable_idrg ??
    meta?.enable_idrg ??
    false

  return {
    id: String(src.user_id ?? src.id ?? ''),
    username: src.username,
    display_name: src.full_name || src.display_name || src.username,
    role: src.role,
    smf_code: src.smf_code ?? null,
    kode_koder: src.kode_koder ?? null,
    enable_idrg: Boolean(enableIdrg),
    permissions,
    allowed_routes: src.allowed_routes,
  }
}

function mapD02Months(months: BackendD02MonthSeries[] | null | undefined): D02MonthlyPoint[] {
  if (!Array.isArray(months)) return []
  return months.map((m) => {
    const statuses = m.statuses ?? {}
    const getCount = (key: string): number => statuses[key]?.count ?? 0

    return {
      tahun: m.tahun,
      bulan: m.bulan,
      label: SHORT_MONTH_LABELS[(m.bulan - 1 + 12) % 12] ?? `Bln ${m.bulan}`,
      total_sep: m.total_sep ?? 0,
      layak_count: getCount('LAYAK'),
      pending_count: getCount('PENDING'),
      dispute_count: getCount('DISPUTE'),
      terkirim_count: getCount('TERKIRIM'),
      unconfirmed_submission_count: getCount('KIRIM_BELUM_TERKONFIRMASI'),
      belum_kirim_count: getCount('BELUM_KIRIM'),
      tidak_layak_count: getCount('TIDAK_LAYAK'),
      submitted_sep: m.submitted_sep ?? 0,
      submitted_amount_count: m.submitted_amount_count ?? 0,
      total_tarif_diajukan: m.submitted_amount_count > 0 ? m.submitted_nominal : null,
      total_nilai_disetujui: m.approved_nominal ?? null,
    }
  })
}

function mapD01(raw: BackendD01Result, points: D02MonthlyPoint[]): D01SummaryData {
  const totalSep = raw.total_sep ?? 0
  const submittedSep = raw.submitted_sep ?? 0
  const totalStatus = (key: 'terkirim_count' | 'unconfirmed_submission_count' | 'belum_kirim_count'
    | 'layak_count' | 'dispute_count' | 'tidak_layak_count') =>
    points.reduce((sum, point) => sum + point[key], 0)

  return {
    total_sep: totalSep,
    total_sep_terkirim: submittedSep,
    total_sep_status_terkirim: totalStatus('terkirim_count'),
    total_sep_kirim_belum_terkonfirmasi: totalStatus('unconfirmed_submission_count'),
    total_sep_belum_kirim: totalStatus('belum_kirim_count'),
    total_sep_pending: raw.pending_sep ?? 0,
    unknown_send_date_source_count: raw.unknown_send_date_source_count ?? 0,
    pending_without_register: raw.pending_without_register ?? 0,
    ever_pending_sep: raw.ever_pending_sep ?? 0,
    ever_pending_pct: raw.ever_pending_pct ?? null,
    ever_pending_status: raw.ever_pending_status ?? 'NO_DATA',
    pending_nominal: raw.pending_nominal ?? 0,
    pending_nominal_count: raw.pending_nominal_count ?? 0,
    submitted_amount_count: raw.submitted_amount_count ?? 0,
    total_sep_layak: totalStatus('layak_count'),
    total_sep_dispute: totalStatus('dispute_count'),
    total_sep_tidak_layak: totalStatus('tidak_layak_count'),
    total_tarif_diajukan: raw.total_tarif_diajukan ?? 0,
    total_nilai_disetujui: raw.total_nilai_disetujui ?? 0,
    final_verification_count: raw.final_verification_count ?? 0,
    rasio_persetujuan_pct: raw.rasio_persetujuan_pct ?? null,
    rasio_pending_pct: raw.rasio_pending_pct ?? null,
    rasio_pending_status: raw.rasio_pending_status ?? 'NO_DATA',
    akurasi_koding_tim_pct: raw.akurasi_koding_tim_pct ?? null,
    akurasi_koding_status: raw.akurasi_koding_status ?? 'NO_DATA',
    target_pending_pct: raw.target_pending_max_pct ?? 5,
    target_akurasi_koding_pct: raw.target_coding_acc_min_pct ?? 95,
    audit_sampel: raw.audit_sampel ?? 0,
    audit_benar: raw.audit_benar ?? 0,
    inpatient_count: raw.inpatient_count ?? 0,
    resume_eligible: raw.resume_eligible ?? 0,
    resume_on_time: raw.resume_on_time ?? 0,
    resume_pct: raw.resume_pct ?? null,
    resume_status: raw.resume_status ?? 'NO_DATA',
    target_resume_min_pct: raw.target_resume_min_pct ?? 90,
  }
}

function mapD09(raw: BackendD09Result): D09CostGapData {
  const mapGroup = (row: BackendD09GroupMetric) => ({
    smf_code: row.smf_code,
    smf_label: formatSmfLabel(row.smf_code),
    total_sep: row.total_sep ?? 0,
    total_tarif_inacbg: row.sum_tarif_inacbg ?? 0,
    total_biaya_riil_rs: row.sum_biaya_riil ?? 0,
    cost_gap: row.cost_gap ?? 0,
    cost_coverage_ratio_pct: row.cost_coverage_ratio_pct ?? null,
    cost_gap_per_kasus: row.cost_gap_per_kasus ?? null,
  })

  return {
    total_sep: raw.total_sep ?? 0,
    total_tarif_inacbg: raw.total_tarif_inacbg ?? 0,
    total_biaya_riil_rs: raw.total_biaya_riil ?? 0,
    total_cost_gap: raw.total_cost_gap ?? 0,
    cost_coverage_ratio_pct: raw.cost_coverage_ratio_pct ?? null,
    cost_gap_per_kasus: raw.cost_gap_per_kasus ?? null,
    missing_tariff_sep: raw.missing_tariff_sep ?? 0,
    missing_cost_sep: raw.missing_cost_sep ?? 0,
    missing_both_sep: raw.missing_both_sep ?? 0,
    cost_without_tariff: raw.cost_without_tariff ?? 0,
    tariff_without_cost: raw.tariff_without_cost ?? 0,
    by_smf: Array.isArray(raw.by_smf) ? raw.by_smf.map(mapGroup) : [],
    by_case_group: (raw.by_case_group ?? []).map((row) => ({
      ...mapGroup(row),
      ina_cbg_code: row.ina_cbg_code ?? row.kelompok_kasus ?? 'TANPA KODE',
    })),
  }
}

function mapD11(raw: BackendD11Result): D11LosReadmisiData {
  const rows = Array.isArray(raw.by_smf) ? raw.by_smf : []
  const mappedRows = rows.map((row) => ({
    smf_code: row.smf_code,
    smf_label: formatSmfLabel(row.smf_code),
    total_ri: row.total_ri ?? 0,
    alos: row.alos ?? null,
    long_los_count: row.count_los_panjang ?? 0,
    proporsi_los_panjang_pct: row.proporsi_los_panjang_pct ?? null,
    readmisi_30_count: row.count_readmisi_30_hari ?? 0,
    tingkat_readmisi_30_pct: row.tingkat_readmisi_30_hari_pct ?? null,
  }))

  const totalLongLos = mappedRows.reduce((acc, r) => acc + r.long_los_count, 0)
  const totalReadmisi = mappedRows.reduce((acc, r) => acc + r.readmisi_30_count, 0)

  return {
    total_ri: raw.total_ri ?? 0,
    long_los_threshold_days: raw.long_los_threshold_days ?? 10,
    alos: raw.alos ?? null,
    long_los_count: totalLongLos,
    proporsi_los_panjang_pct: raw.proporsi_los_panjang_pct ?? null,
    readmisi_30_count: totalReadmisi,
    tingkat_readmisi_30_pct: raw.tingkat_readmisi_30_hari_pct ?? null,
    by_smf: mappedRows,
  }
}

function mapD12(
  raw: BackendD12Result,
  narrative: BackendDocumentationPayload['narrative'],
  meta?: ApiMeta,
): D12DocumentationData {
  const rows = Array.isArray(raw.by_smf) ? raw.by_smf : []
  const totalEligible = raw.eligible_count ?? 0
  const totalOnTime = raw.resume_24h_count ?? 0

  return {
    total_ri: totalEligible,
    resume_tepat_24_jam: totalOnTime,
    resume_terlambat: Math.max(0, totalEligible - totalOnTime),
    kepatuhan_resume_24_jam_pct: raw.kepatuhan_resume_24_jam_pct ?? null,
    target_kepatuhan_pct: raw.target_min_pct ?? 90,
    status: raw.status ?? 'NO_DATA',
    by_smf: rows.map((row) => {
      const eligible = row.eligible_count ?? 0
      const onTime = row.resume_24h_count ?? 0
      return {
        smf_code: row.smf_code,
        smf_label: formatSmfLabel(row.smf_code),
        total_ri: eligible,
        resume_tepat_24_jam: onTime,
        resume_terlambat: Math.max(0, eligible - onTime),
        kepatuhan_pct: row.kepatuhan_resume_24_jam_pct ?? null,
        status: row.status ?? 'NO_DATA',
      }
    }),
    narrative: narrative ?? null,
    meta,
  }
}

function parseSettingValue(item: SystemSettingItem): number | string | boolean {
  const vtype = (item.value_type || '').toUpperCase()
  const rawVal = item.value
  if (vtype === 'BOOL' || vtype === 'BOOLEAN') {
    return rawVal.toLowerCase() === 'true'
  }
  if (vtype === 'INT' || vtype === 'INTEGER' || vtype === 'FLOAT' || vtype === 'NUMBER' || vtype === 'NUMERIC') {
    const parsed = Number(rawVal)
    return Number.isNaN(parsed) ? rawVal : parsed
  }
  const asNum = Number(rawVal)
  if (rawVal.trim() !== '' && !Number.isNaN(asNum)) {
    return asNum
  }
  return rawVal
}

// ---------------------------------------------------------------------------
// Health & Auth APIs
// ---------------------------------------------------------------------------

export async function fetchHealth(): Promise<HealthResponse> {
  const res = await apiGet<HealthResponse | ApiSuccessEnvelope<HealthResponse>>('/health', undefined, {
    skipAuthRefresh: true,
  })
  const { data, meta } = unwrapEnvelope(res)
  return {
    ...data,
    enable_idrg: data.enable_idrg ?? meta?.enable_idrg,
  }
}

export async function loginApi(payload: LoginRequest): Promise<UserProfile> {
  const res = await apiPost<
    BackendAuthUser | AuthSessionResponse | ApiSuccessEnvelope<BackendAuthUser | AuthSessionResponse>
  >('/auth/login', payload, { skipAuthRefresh: true })
  const { data, meta } = unwrapEnvelope(res)
  return normalizeUserProfile(data, meta)
}

export async function logoutApi(): Promise<void> {
  await apiPost<void>('/auth/logout', undefined, { skipAuthRefresh: true })
}

export async function refreshSessionApi(): Promise<void> {
  await apiPost<unknown>('/auth/refresh', undefined, { skipAuthRefresh: true })
}

export async function fetchMeApi(): Promise<UserProfile> {
  const res = await apiGet<
    BackendAuthUser | AuthSessionResponse | ApiSuccessEnvelope<BackendAuthUser | AuthSessionResponse>
  >('/auth/me')
  const { data, meta } = unwrapEnvelope(res)
  return normalizeUserProfile(data, meta)
}

// ---------------------------------------------------------------------------
// Settings & Master Lists APIs
// ---------------------------------------------------------------------------

interface SettingsListEnvelope {
  settings: SystemSettingItem[]
}

export async function fetchSettings(): Promise<SystemSettingsMap> {
  const res = await apiGet<
    SettingsListEnvelope | SystemSettingsMap | ApiSuccessEnvelope<SettingsListEnvelope | SystemSettingsMap>
  >('/settings')
  const { data } = unwrapEnvelope(res)

  if (data && typeof data === 'object' && 'settings' in data && Array.isArray(data.settings)) {
    const mapped: SystemSettingsMap = {}
    for (const item of data.settings) {
      if (item && typeof item.key === 'string') {
        mapped[item.key] = parseSettingValue(item)
      }
    }
    return mapped
  }

  return (data as SystemSettingsMap) ?? {}
}

export async function fetchMasterLists(category?: string): Promise<MasterListItem[]> {
  const res = await apiGet<
    | MasterListItem[]
    | { items: MasterListItem[] }
    | ApiSuccessEnvelope<MasterListItem[] | { items: MasterListItem[] }>
  >('/master-lists', category ? { category } : undefined)
  const { data } = unwrapEnvelope(res)
  if (Array.isArray(data)) return data
  if (data && typeof data === 'object' && 'items' in data && Array.isArray(data.items)) {
    return data.items
  }
  return []
}

// ---------------------------------------------------------------------------
// Wave 1 Analytics APIs (D01, D02, D09, D11, D12) — Zero PII
// ---------------------------------------------------------------------------

export async function fetchDashboardSummary(
  filters: DashboardFilter,
): Promise<DashboardSummaryBundle> {
  const res = await apiGet<BackendSummaryPayload | ApiSuccessEnvelope<BackendSummaryPayload>>(
    '/dashboard/summary',
    buildFilterQuery(filters),
  )
  const { data, meta } = unwrapEnvelope(res)
  const points = mapD02Months(data.d02?.months)
  const d01 = mapD01(data.d01, points)

  return {
    d01,
    d02: {
      tahun: filters.tahun,
      points,
    },
    narrative: data.narrative ?? null,
    meta,
  }
}

export async function fetchCostAnalysis(filters: DashboardFilter): Promise<CostAnalysisBundle> {
  const res = await apiGet<
    BackendCostAnalysisPayload | ApiSuccessEnvelope<BackendCostAnalysisPayload>
  >('/dashboard/cost-analysis', buildFilterQuery(filters))
  const { data, meta } = unwrapEnvelope(res)

  return {
    asOfDate: data.as_of_date,
    d09: mapD09(data.d09),
    d11: mapD11(data.d11),
    narrative: data.narrative ?? null,
    meta,
  }
}

export async function fetchCostClaimDetails(
  filters: DashboardFilter,
  detail: { mode: CostClaimMode; caseGroup?: string; asOfDate: string; page: number },
  signal: AbortSignal,
): Promise<CostClaimPage> {
  const response = await apiGet<ApiSuccessEnvelope<CostClaimPage>>('/dashboard/cost-analysis/claims', {
    ...buildFilterQuery(filters),
    mode: detail.mode,
    ina_cbg_code: detail.caseGroup,
    as_of_date: detail.asOfDate,
    page: detail.page,
  }, { signal })
  return response.data
}

export async function fetchDocumentation(filters: DashboardFilter): Promise<D12DocumentationData> {
  const res = await apiGet<
    BackendDocumentationPayload | ApiSuccessEnvelope<BackendDocumentationPayload>
  >('/dashboard/documentation', {
    tahun: filters.tahun,
    bulan: filters.bulan ?? undefined,
    smf_code: filters.smf_code || undefined,
  })
  const { data, meta } = unwrapEnvelope(res)
  return mapD12(data.d12, data.narrative, meta)
}

// ---------------------------------------------------------------------------
// Wave 2 Analytics APIs (D03-D08 & Watchlist) — Exact 1:1 Backend Contract
// ---------------------------------------------------------------------------

function unwrapList<T>(payload: unknown): T[] {
  const { data } = unwrapEnvelope<unknown>(payload as ApiSuccessEnvelope<unknown>)
  if (Array.isArray(data)) return data as T[]
  if (data && typeof data === 'object' && 'items' in data && Array.isArray((data as { items: unknown }).items)) {
    return (data as { items: T[] }).items
  }
  return []
}

export async function fetchPendingAging(filters: DashboardFilter, signal?: AbortSignal): Promise<PendingAgingBundle> {
  const res = await apiGet<
    BackendPendingAgingPayload | ApiSuccessEnvelope<BackendPendingAgingPayload>
  >('/dashboard/pending-aging', buildFilterQuery(filters), { signal })
  const { data, meta } = unwrapEnvelope(res)
  return {
    d03: {
      as_of_date: data.d03?.as_of_date ?? '',
      total_pending_count: data.d03?.total_pending_count ?? 0,
      total_pending_nominal: data.d03?.total_pending_nominal ?? 0,
      pending_without_nominal_count: data.d03?.pending_without_nominal_count ?? 0,
      overdue_pending_count: data.d03?.overdue_pending_count ?? 0,
      open_pending_count: data.d03?.open_pending_count ?? 0,
      by_category: Array.isArray(data.d03?.by_category) ? data.d03.by_category : [],
      top_causes: Array.isArray(data.d03?.top_causes) ? data.d03.top_causes : [],
      by_titik_pencegahan: Array.isArray(data.d03?.by_titik_pencegahan)
        ? data.d03.by_titik_pencegahan
        : [],
      by_sumber_penyebab: Array.isArray(data.d03?.by_sumber_penyebab)
        ? data.d03.by_sumber_penyebab
        : [],
      by_jenis_pending: Array.isArray(data.d03?.by_jenis_pending)
        ? data.d03.by_jenis_pending
        : [],
      avg_lama_penyelesaian_hari: data.d03?.avg_lama_penyelesaian_hari ?? null,
      total_dispute_count: data.d03?.total_dispute_count ?? 0,
      open_dispute_over_60d_count: data.d03?.open_dispute_over_60d_count ?? 0,
    },
    d03_registration_coverage: data.d03_registration_coverage ?? null,
    d04: {
      as_of_date: data.d04?.as_of_date ?? '',
      future_discharge_count: data.d04?.future_discharge_count ?? 0,
      risk_after_days: data.d04?.risk_after_days ?? 60,
      total_unsent_count: data.d04?.total_unsent_count ?? 0,
      total_unsent_nominal: data.d04?.total_unsent_nominal ?? 0,
      over_60d_count: data.d04?.over_60d_count ?? 0,
      over_60d_nominal: data.d04?.over_60d_nominal ?? 0,
      buckets: Array.isArray(data.d04?.buckets) ? data.d04.buckets : [],
      by_smf: Array.isArray(data.d04?.by_smf) ? data.d04.by_smf : [],
    },
    pending_calendar: data.pending_calendar ?? {
      administration_days: 3, medical_days: 5, review_days: 2, holiday_count: null,
    },
    narrative: data.narrative ?? null,
    meta,
  }
}

export async function fetchD04Snapshot(filters: DashboardFilter, signal?: AbortSignal): Promise<D04Snapshot | null> {
  const result = await apiGet<ApiSuccessEnvelope<D04Snapshot | null>>(
    '/dashboard/pending-aging/snapshot', buildFilterQuery(filters), { signal },
  )
  return result.data
}

export async function saveD04Snapshot(filters: DashboardFilter): Promise<D04Snapshot> {
  const result = await apiPost<ApiSuccessEnvelope<D04Snapshot>>(
    '/dashboard/pending-aging/snapshot', undefined, { query: buildFilterQuery(filters) },
  )
  return result.data
}

export async function savePublicHoliday(date: string, description: string): Promise<void> {
  await apiPut('/settings/public-holidays', { date, description })
}

export async function fetchD04ClaimDetails(
  filters: DashboardFilter,
  detail: { bpjs: D04BPJSFilter; bucket: D04BucketFilter; noSEP: string; page: number; asOfDate?: string },
  signal: AbortSignal,
): Promise<D04DetailPage> {
  const result = await apiGet<ApiSuccessEnvelope<D04DetailPage>>(
    '/dashboard/pending-aging/claims',
    { ...buildFilterQuery(filters), bpjs: detail.bpjs, bucket: detail.bucket, page: detail.page, as_of_date: detail.asOfDate },
    { signal, headers: detail.noSEP ? { 'X-Claim-SEP': detail.noSEP } : undefined },
  )
  return result.data
}

export async function fetchFraudAnalysis(
  filters: DashboardFilter,
  threshold: number,
  evidence: { category: FraudEvidenceCategory; smf: string; page: number } | null,
  signal: AbortSignal,
): Promise<FraudAnalysisResult> {
  const result = await apiGet<ApiSuccessEnvelope<FraudAnalysisResult>>(
    '/dashboard/fraud-analysis',
    {
      ...buildFilterQuery({ ...filters, jenis_rawat: 'RI' }),
      ambang_poin: threshold,
      rincian: evidence?.category,
      smf_rincian: evidence?.smf || undefined,
      page: evidence?.page,
    },
    { signal },
  )
  return result.data
}

export async function fetchSeverityPilot(
  filters: DashboardFilter,
  category: SeverityPilotCategory | null,
  page: number,
  signal: AbortSignal,
): Promise<SeverityPilotResult> {
  const result = await apiGet<ApiSuccessEnvelope<SeverityPilotResult>>(
    '/dashboard/severity-pilot',
    { ...buildFilterQuery({ ...filters, jenis_rawat: 'RI' }), kategori: category ?? undefined, page: category ? page : undefined },
    { signal },
  )
  return result.data
}

export async function fetchCodingIdrg(filters: DashboardFilter): Promise<CodingIdrgBundle> {
  const res = await apiGet<
    BackendCodingIdrgPayload | ApiSuccessEnvelope<BackendCodingIdrgPayload>
  >('/dashboard/coding-idrg', buildFilterQuery(filters))
  const { data, meta } = unwrapEnvelope(res)
  const enableIdrg = Boolean(data.enable_idrg ?? meta?.enable_idrg ?? false)
  return {
    enable_idrg: enableIdrg,
    d05: {
      target_min_pct: data.d05?.target_min_pct ?? 95,
      total_sampel: data.d05?.total_sampel ?? 0,
      total_benar: data.d05?.total_benar ?? 0,
      salah_berdampak_tarif: data.d05?.salah_berdampak_tarif ?? 0,
      akurasi_koding_tim_pct: data.d05?.akurasi_koding_tim_pct ?? null,
      status: data.d05?.status ?? 'NO_DATA',
      by_koder: Array.isArray(data.d05?.by_koder) ? data.d05.by_koder : [],
    },
    d06: {
      enable_idrg: Boolean(data.d06?.enable_idrg ?? enableIdrg),
      paralel_count: data.d06?.paralel_count ?? 0,
      total_sep: data.d06?.total_sep ?? 0,
      sum_tarif_inacbg_paralel: data.d06?.sum_tarif_inacbg_paralel ?? 0,
      sum_tarif_idrg_simulasi: data.d06?.sum_tarif_idrg_simulasi ?? 0,
      selisih_tarif_idrg: data.d06?.selisih_tarif_idrg ?? null,
      dampak_persentase_pct: data.d06?.dampak_persentase_pct ?? null,
      by_smf: Array.isArray(data.d06?.by_smf)
        ? data.d06.by_smf.map((row) => ({
            ...row,
            selisih_tarif_idrg: row.selisih_tarif_idrg ?? null,
            dampak_persentase_pct: row.dampak_persentase_pct ?? null,
          }))
        : [],
    },
    d07: {
      enable_idrg: Boolean(data.d07?.enable_idrg ?? enableIdrg),
      total_paralel: data.d07?.total_paralel ?? 0,
      severity_drop_count: data.d07?.severity_drop_count ?? 0,
      severity_drop_pct: data.d07?.severity_drop_pct ?? null,
      matrix: Array.isArray(data.d07?.matrix) ? data.d07.matrix : [],
    },
    narrative: data.narrative ?? null,
    meta,
  }
}

export async function fetchDpjpQueriesDashboard(
  filters: DashboardFilter,
): Promise<DpjpQueriesBundle> {
  const res = await apiGet<
    BackendDpjpQueriesPayload | ApiSuccessEnvelope<BackendDpjpQueriesPayload>
  >('/dashboard/dpjp-queries', {
    tahun: filters.tahun,
    bulan: filters.bulan ?? undefined,
    smf_code: filters.smf_code || undefined,
  })
  const { data, meta } = unwrapEnvelope(res)
  return {
    d08: {
      backlog_as_of: data.d08?.backlog_as_of ?? '',
      open_backlog_count: data.d08?.open_backlog_count ?? 0,
      sla_hours: data.d08?.sla_hours ?? 48,
      total_query: data.d08?.total_query ?? 0,
      terjawab_count: data.d08?.terjawab_count ?? 0,
      tepat_waktu_sla_count: data.d08?.tepat_waktu_sla_count ?? 0,
      kepatuhan_sla_pct: data.d08?.kepatuhan_sla_pct ?? null,
      rata_durasi_jam: data.d08?.rata_durasi_jam ?? null,
      terbuka_lewat_48j_count: data.d08?.terbuka_lewat_48j_count ?? 0,
      kode_berubah_count: data.d08?.kode_berubah_count ?? 0,
      by_dpjp: Array.isArray(data.d08?.by_dpjp) ? data.d08.by_dpjp : [],
      by_format: Array.isArray(data.d08?.by_format) ? data.d08.by_format : [],
    },
    narrative: data.narrative ?? null,
    meta,
  }
}

export async function fetchWatchlist(filters?: DashboardFilter): Promise<WatchlistData> {
  const res = await apiGet<WatchlistData | ApiSuccessEnvelope<WatchlistData>>(
    '/dashboard/watchlist',
    filters ? buildFilterQuery(filters) : undefined,
  )
  const { data, meta } = unwrapEnvelope(res)
  return {
    total_critical: data?.total_critical ?? 0,
    total_warning: data?.total_warning ?? 0,
    items: Array.isArray(data?.items) ? data.items : [],
    meta,
  }
}

// ---------------------------------------------------------------------------
// Wave 2 Operational CRUD APIs (Zero PII; CSRF auto-attached on POST/PATCH)
// ---------------------------------------------------------------------------

export async function listPendings(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<ClaimPending[]> {
  const res = await apiGet<unknown>('/pendings', query)
  return unwrapList<ClaimPending>(res)
}

export async function createPending(payload: CreatePendingPayload): Promise<ClaimPending> {
  const res = await apiPost<ClaimPending | ApiSuccessEnvelope<ClaimPending>>('/pendings', payload)
  return unwrapEnvelope(res).data
}

export async function searchPendingClaims(
  filters: DashboardFilter,
  noSep: string,
  signal?: AbortSignal,
): Promise<PendingClaimOption[]> {
  const res = await apiGet<unknown>(
    '/pendings/claim-options',
    buildFilterQuery(filters),
    { signal, headers: noSep ? { 'X-Claim-SEP': noSep } : undefined },
  )
  return unwrapList<PendingClaimOption>(res)
}

export async function updatePending(
  id: number,
  payload: UpdatePendingPayload,
): Promise<ClaimPending> {
  const res = await apiPatch<ClaimPending | ApiSuccessEnvelope<ClaimPending>>(
    `/pendings/${id}`,
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function listDisputes(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<ClaimDispute[]> {
  const res = await apiGet<unknown>('/disputes', query)
  return unwrapList<ClaimDispute>(res)
}

export async function createDispute(payload: CreateDisputePayload): Promise<ClaimDispute> {
  const res = await apiPost<ClaimDispute | ApiSuccessEnvelope<ClaimDispute>>('/disputes', payload)
  return unwrapEnvelope(res).data
}

export async function updateDispute(
  id: number,
  payload: UpdateDisputePayload,
): Promise<ClaimDispute> {
  const res = await apiPatch<ClaimDispute | ApiSuccessEnvelope<ClaimDispute>>(
    `/disputes/${id}`,
    payload,
  )
  return unwrapEnvelope(res).data
}

function normalizeDpjpQuery(raw: DPJPQuery): DPJPQuery {
  return {
    ...raw,
    format_query: raw.format_query ?? null,
    fakta_klinis: raw.fakta_klinis ?? null,
    opsi_jawaban: Array.isArray(raw.opsi_jawaban)
      ? raw.opsi_jawaban.map((item) => String(item))
      : [],
    jawaban_dpjp: raw.jawaban_dpjp ?? null,
    etika_netral_confirmed: Boolean(raw.etika_netral_confirmed),
    ethics_warnings: Array.isArray(raw.ethics_warnings)
      ? raw.ethics_warnings.map((item) => String(item))
      : [],
  }
}

export async function listDpjpQueries(
  query?: Record<string, string | number | boolean | null | undefined>,
  episode?: { noSep: string; signal: AbortSignal },
): Promise<DPJPQuery[]> {
  const res = await apiGet<unknown>('/dpjp-queries', query, episode && {
    signal: episode.signal,
    headers: { 'X-Claim-SEP': episode.noSep },
  })
  return unwrapList<DPJPQuery>(res).map(normalizeDpjpQuery)
}

export function hasDpjpAnswer(query: DPJPQuery): boolean {
  return Boolean(query.waktu_jawab && query.jawaban_dpjp?.trim())
}

export async function searchOperationalClaims(noSep: string, signal: AbortSignal): Promise<OperationalClaimOption[]> {
  const res = await apiGet<unknown>('/claim-options', undefined, {
    signal, headers: { 'X-Claim-SEP': noSep },
  })
  return unwrapList<OperationalClaimOption>(res)
}

export async function fetchDpjpQueryEvidence(noSep: string, signal: AbortSignal): Promise<DpjpQueryEvidence> {
  const res = await apiGet<ApiSuccessEnvelope<DpjpQueryEvidence>>('/dpjp-queries/evidence', undefined, {
    signal,
    headers: { 'X-Claim-SEP': noSep },
  })
  return res.data
}

export async function createDpjpQuery(payload: CreateDPJPQueryPayload): Promise<DPJPQuery> {
  const res = await apiPost<DPJPQuery | ApiSuccessEnvelope<DPJPQuery>>('/dpjp-queries', payload)
  return normalizeDpjpQuery(unwrapEnvelope(res).data)
}

export async function updateDpjpQuery(
  id: number,
  payload: UpdateDPJPQueryPayload,
): Promise<DPJPQuery> {
  const res = await apiPatch<DPJPQuery | ApiSuccessEnvelope<DPJPQuery>>(
    `/dpjp-queries/${id}`,
    payload,
  )
  return normalizeDpjpQuery(unwrapEnvelope(res).data)
}

export async function listCodingAudits(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<CodingAudit[]> {
  const res = await apiGet<unknown>('/coding-audits', query)
  return unwrapList<CodingAudit>(res)
}

export async function createCodingAudit(payload: CreateCodingAuditPayload): Promise<CodingAudit> {
  const res = await apiPost<CodingAudit | ApiSuccessEnvelope<CodingAudit>>(
    '/coding-audits',
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function listCodingAuditCases(tahun: number, bulan: number | null, smfCode: string, signal: AbortSignal) {
  const res = await apiGet<unknown>('/coding-audit-cases', { tahun, bulan, smf_code: smfCode }, { signal })
  return unwrapList<CodingAuditCase>(res)
}

export async function listCodingAuditSuggestions(tahun: number, bulan: number, smfCode: string, page: number, signal: AbortSignal) {
  const res = await apiGet<ApiSuccessEnvelope<CodingAuditSuggestionPage>>('/coding-audit-cases/suggestions',
    { tahun, bulan, smf_code: smfCode, page }, { signal })
  return unwrapEnvelope(res).data
}

export async function listCodingAuditSamples(tahun: number, bulan: number, smfCode: string, signal: AbortSignal) {
  const res = await apiGet<unknown>('/coding-audit-cases/samples', { tahun, bulan, smf_code: smfCode }, { signal })
  return unwrapList<CodingAuditSampleBatch>(res)
}

export async function listCodingAuditSampleItems(id: number, smfCode: string, signal: AbortSignal) {
  const res = await apiGet<unknown>(`/coding-audit-cases/samples/${id}`, { smf_code: smfCode }, { signal })
  return unwrapList<CodingAuditSampleItem>(res)
}

export async function createCodingAuditSample(tahun: number, bulan: number, smfCode: string, payload: CodingAuditSampleInput) {
  const query = new URLSearchParams({ tahun: String(tahun), bulan: String(bulan), smf_code: smfCode })
  const res = await apiPost<ApiSuccessEnvelope<CodingAuditSampleBatch>>(`/coding-audit-cases/samples?${query}`, payload)
  return unwrapEnvelope(res).data
}

export async function getCodingAuditCase(noSep: string, scope: string, signal: AbortSignal) {
  const res = await apiGet<ApiSuccessEnvelope<CodingAuditCaseDetail>>('/coding-audit-cases/detail',
    { smf_code: scope }, { signal, headers: { 'X-Claim-SEP': noSep } })
  return unwrapEnvelope(res).data
}

export async function saveCodingAuditCase(noSep: string, scope: string, payload: CodingAuditCasePayload) {
  const path = scope ? `/coding-audit-cases?smf_code=${encodeURIComponent(scope)}` : '/coding-audit-cases'
  const res = await apiPost<ApiSuccessEnvelope<CodingAuditCase>>(path, payload, { headers: { 'X-Claim-SEP': noSep } })
  return unwrapEnvelope(res).data
}

export async function searchCodingMaster(master: CodingMaster, kind: CodingKind | '', q: string, signal: AbortSignal) {
  const res = await apiGet<ApiSuccessEnvelope<{ version: CodingMasterVersion; items: CodingMasterEntry[] }>>(
    '/coding-catalog', { master, kind, q }, { signal },
  )
  return unwrapEnvelope(res).data
}

export async function checkCodingMaster(
  master: CodingMaster,
  codes: CodingCodeInput[],
  signal?: AbortSignal,
  context?: CodingCheckContext | null,
) {
  const payload: { master: CodingMaster; codes: CodingCodeInput[]; context?: CodingCheckContext } = {
    master,
    codes,
  }
  if (context && (context.jenis_rawat || context.umur_hari !== undefined || context.gender)) {
    payload.context = context
  }
  const res = await apiPost<ApiSuccessEnvelope<CodingCheckResult>>('/coding-catalog/check', payload, { signal })
  return unwrapEnvelope(res).data
}

export async function fetchIDRGUngroupables(signal?: AbortSignal): Promise<IDRGUngroupableInfo[]> {
  const res = await apiGet<
    { items: IDRGUngroupableInfo[]; total: number }
    | ApiSuccessEnvelope<{ items: IDRGUngroupableInfo[]; total: number }>
  >('/coding-master/idrg-ungroupables', undefined, { signal })
  const { data } = unwrapEnvelope(res)
  return Array.isArray(data?.items) ? data.items : []
}

export async function getCodingResume(noSep: string, scope: string, signal: AbortSignal) {
  const res = await apiGet<ApiSuccessEnvelope<RIChecklistResume & { read_at: string }>>(
    '/coding-resume', { smf_code: scope }, { signal, headers: { 'X-Claim-SEP': noSep } },
  )
  return unwrapEnvelope(res).data
}

export async function listIdrgParallel(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<IDRGParallelCase[]> {
  const res = await apiGet<unknown>('/idrg-parallel', query)
  return unwrapList<IDRGParallelCase>(res)
}

export async function fetchIdrgParallelDetail(noSep: string, signal: AbortSignal): Promise<IDRGParallelDetail> {
  const res = await apiGet<ApiSuccessEnvelope<IDRGParallelDetail>>('/idrg-parallel/detail', undefined, {
    signal,
    headers: { 'X-Claim-SEP': noSep },
  })
  return unwrapEnvelope(res).data
}

export async function syncIdrgClaim(noSep: string, signal: AbortSignal): Promise<IDRGClaimSyncResult> {
  const res = await apiPost<ApiSuccessEnvelope<IDRGClaimSyncResult>>('/idrg-parallel/sync', undefined, {
    signal,
    headers: { 'X-Claim-SEP': noSep },
  })
  return unwrapEnvelope(res).data
}

export async function createIdrgParallel(
  payload: CreateIDRGParallelPayload,
): Promise<IDRGParallelCase> {
  const res = await apiPost<IDRGParallelCase | ApiSuccessEnvelope<IDRGParallelCase>>(
    '/idrg-parallel',
    payload,
  )
  return unwrapEnvelope(res).data
}

// ---------------------------------------------------------------------------
// Wave 3 Analytics, Workflow & Export APIs (D10, D13, D14, CSV) — Zero PII
// Exact 1:1 mirror of Phase 3 Backend API contracts
// ---------------------------------------------------------------------------

export async function fetchReconciliationDashboard(
  filters: DashboardFilter,
): Promise<ReconciliationDashboardBundle> {
  const res = await apiGet<
    BackendReconciliationDashboardPayload | ApiSuccessEnvelope<BackendReconciliationDashboardPayload>
  >('/dashboard/reconciliation', {
    tahun: filters.tahun,
    bulan: filters.bulan ?? undefined,
  })
  const { data, meta } = unwrapEnvelope(res)
  return {
    d10: {
      total_diajukan: data.d10?.total_diajukan ?? 0,
      total_disetujui_ba: data.d10?.total_disetujui_ba ?? 0,
      total_dibayar: data.d10?.total_dibayar ?? 0,
      total_selisih_ba: data.d10?.total_selisih_ba ?? 0,
      total_piutang: data.d10?.total_piutang ?? 0,
      menunggu_ba_count: data.d10?.menunggu_ba_count ?? 0,
      menunggu_ba_nominal: data.d10?.menunggu_ba_nominal ?? 0,
      belum_jatuh_tempo_nominal: data.d10?.belum_jatuh_tempo_nominal ?? 0,
      total_kelebihan_bayar: data.d10?.total_kelebihan_bayar ?? 0,
      overdue_piutang_count: data.d10?.overdue_piutang_count ?? 0,
      overdue_piutang_nominal: data.d10?.overdue_piutang_nominal ?? 0,
      rasio_realisasi_bayar_pct: data.d10?.rasio_realisasi_bayar_pct ?? null,
      periods: Array.isArray(data.d10?.periods) ? data.d10.periods : [],
    },
    narrative: data.narrative ?? null,
    meta,
  }
}

export async function fetchAuditHrDashboard(filters: DashboardFilter): Promise<AuditHrBundle> {
  const res = await apiGet<BackendAuditHrPayload | ApiSuccessEnvelope<BackendAuditHrPayload>>(
    '/dashboard/audit-hr',
    {
      tahun: filters.tahun,
      bulan: filters.bulan ?? undefined,
    },
  )
  const { data, meta } = unwrapEnvelope(res)
  return {
    d13: {
      total_temuan: data.d13?.total_temuan ?? 0,
      terbuka_count: data.d13?.terbuka_count ?? 0,
      selesai_count: data.d13?.selesai_count ?? 0,
      lewat_tenggat_count: data.d13?.lewat_tenggat_count ?? 0,
      peringatan_dini_count: data.d13?.peringatan_dini_count ?? 0,
      total_nilai_dampak_terbuka: data.d13?.total_nilai_dampak_terbuka ?? 0,
      by_sumber: Array.isArray(data.d13?.by_sumber) ? data.d13.by_sumber : [],
    },
    d14: {
      total_koder: data.d14?.total_koder ?? 0,
      total_berkas_ri: data.d14?.total_berkas_ri ?? 0,
      total_berkas_rj: data.d14?.total_berkas_rj ?? 0,
      total_berkas: data.d14?.total_berkas ?? 0,
      total_pending_dijawab: data.d14?.total_pending_dijawab ?? 0,
      total_jam_lembur: data.d14?.total_jam_lembur ?? 0,
      rata_berkas_per_hari_tim: data.d14?.rata_berkas_per_hari_tim ?? null,
      by_koder: Array.isArray(data.d14?.by_koder) ? data.d14.by_koder : [],
    },
    narrative: data.narrative ?? null,
    meta,
  }
}

export async function fetchEKlaim510xSummary(
  filters: DashboardFilter,
  signal?: AbortSignal,
): Promise<EKlaim510xDashboardSummary> {
  const res = await apiGet<
    EKlaim510xDashboardSummary | ApiSuccessEnvelope<EKlaim510xDashboardSummary>
  >('/dashboard/eklaim-510x-summary', buildFilterQuery(filters), { signal })
  const { data } = unwrapEnvelope(res)
  return {
    total_synced_claims: data?.total_synced_claims ?? 0,
    ungroupable_total: data?.ungroupable_total ?? 0,
    ungroupable_pareto: Array.isArray(data?.ungroupable_pareto) ? data.ungroupable_pareto : [],
    audit_flag_summary: {
      critical_count: data?.audit_flag_summary?.critical_count ?? 0,
      warning_count: data?.audit_flag_summary?.warning_count ?? 0,
      info_count: data?.audit_flag_summary?.info_count ?? 0,
      tb_unvalidated_count: data?.audit_flag_summary?.tb_unvalidated_count ?? 0,
      by_code: Array.isArray(data?.audit_flag_summary?.by_code)
        ? data.audit_flag_summary.by_code
        : [],
    },
    topup_kris_summary: {
      claims_with_topup: data?.topup_kris_summary?.claims_with_topup ?? 0,
      total_topup_tarif: data?.topup_kris_summary?.total_topup_tarif ?? 0,
      avg_cost_weight: data?.topup_kris_summary?.avg_cost_weight ?? null,
      avg_kris_cost_weight: data?.topup_kris_summary?.avg_kris_cost_weight ?? null,
      avg_total_cost_weight: data?.topup_kris_summary?.avg_total_cost_weight ?? null,
      by_smf: Array.isArray(data?.topup_kris_summary?.by_smf)
        ? data.topup_kris_summary.by_smf
        : [],
    },
  }
}

export async function fetchEKlaim510xClaims(
  filters: DashboardFilter,
  query: EKlaim510xClaimQuery = {},
  signal?: AbortSignal,
): Promise<EKlaim510xClaimList> {
  const res = await apiGet<
    EKlaim510xClaimList | ApiSuccessEnvelope<EKlaim510xClaimList>
  >(
    '/dashboard/eklaim-510x-claims',
    {
      ...buildFilterQuery(filters),
      audit_code: query.audit_code || undefined,
      severity: query.severity || undefined,
      ungroupable_code: query.ungroupable_code || undefined,
      limit: query.limit ?? 50,
      offset: query.offset ?? 0,
    },
    { signal },
  )
  const { data } = unwrapEnvelope(res)
  return {
    items: Array.isArray(data?.items) ? data.items : [],
    total: data?.total ?? 0,
    limit: data?.limit ?? (query.limit ?? 50),
    offset: data?.offset ?? (query.offset ?? 0),
  }
}

export async function fetchD10VKlaimSync(tahun: number, bulan: number, signal: AbortSignal): Promise<D10SyncJob | null> {
  const response = await apiGet<ApiSuccessEnvelope<D10SyncJob | null>>(
    '/reconciliations/vklaim-sync', { tahun, bulan }, { signal },
  )
  return response.data
}

export async function startD10VKlaimSync(tahun: number, bulan: number, items: D10PackageSEP[]): Promise<D10SyncJob> {
  const response = await apiPost<ApiSuccessEnvelope<D10SyncJob>>(
    '/reconciliations/vklaim-sync', { tahun, bulan, items },
  )
  return response.data
}

export async function listReconciliations(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<ReconciliationRecord[]> {
  const res = await apiGet<unknown>('/reconciliations', query)
  return unwrapList<ReconciliationRecord>(res)
}

export async function getReconciliation(id: number): Promise<ReconciliationRecord> {
  const res = await apiGet<ReconciliationRecord | ApiSuccessEnvelope<ReconciliationRecord>>(
    `/reconciliations/${id}`,
  )
  return unwrapEnvelope(res).data
}

export async function createReconciliation(
  payload: UpsertReconciliationPayload,
): Promise<ReconciliationRecord> {
  const res = await apiPost<ReconciliationRecord | ApiSuccessEnvelope<ReconciliationRecord>>(
    '/reconciliations',
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function updateReconciliation(
  id: number,
  payload: UpsertReconciliationPayload,
): Promise<ReconciliationRecord> {
  const res = await apiPut<ReconciliationRecord | ApiSuccessEnvelope<ReconciliationRecord>>(
    `/reconciliations/${id}`,
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function submitKeuanganInput(
  id: number,
  payload: KeuanganInputPayload,
): Promise<ReconciliationRecord> {
  const res = await apiPatch<ReconciliationRecord | ApiSuccessEnvelope<ReconciliationRecord>>(
    `/reconciliations/${id}/keuangan-input`,
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function verifyKeuanganReconciliation(id: number): Promise<ReconciliationRecord> {
  const res = await apiPost<ReconciliationRecord | ApiSuccessEnvelope<ReconciliationRecord>>(
    `/reconciliations/${id}/verify-keuangan`,
    {},
  )
  return unwrapEnvelope(res).data
}

export async function approveCasemixReconciliation(id: number): Promise<ReconciliationRecord> {
  const res = await apiPost<ReconciliationRecord | ApiSuccessEnvelope<ReconciliationRecord>>(
    `/reconciliations/${id}/approve-casemix`,
    {},
  )
  return unwrapEnvelope(res).data
}

export async function reopenReconciliation(
  id: number,
  payload: ReopenReconciliationPayload,
): Promise<ReconciliationRecord> {
  const res = await apiPost<ReconciliationRecord | ApiSuccessEnvelope<ReconciliationRecord>>(
    `/reconciliations/${id}/reopen`,
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function listAuditFindings(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<AuditFinding[]> {
  const res = await apiGet<unknown>('/audit-findings', query)
  return unwrapList<AuditFinding>(res)
}

export async function createAuditFinding(
  payload: CreateAuditFindingPayload,
): Promise<AuditFinding> {
  const res = await apiPost<AuditFinding | ApiSuccessEnvelope<AuditFinding>>(
    '/audit-findings',
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function updateAuditFinding(
  id: number,
  payload: UpdateAuditFindingPayload,
): Promise<AuditFinding> {
  const res = await apiPatch<AuditFinding | ApiSuccessEnvelope<AuditFinding>>(
    `/audit-findings/${id}`,
    payload,
  )
  return unwrapEnvelope(res).data
}

export async function listCoderWorkload(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<CoderWorkload[]> {
  const res = await apiGet<unknown>('/coder-workload', query)
  return unwrapList<CoderWorkload>(res)
}

export async function createCoderWorkload(
  payload: CreateCoderWorkloadPayload,
): Promise<CoderWorkload> {
  const res = await apiPost<CoderWorkload | ApiSuccessEnvelope<CoderWorkload>>(
    '/coder-workload',
    payload,
  )
  return unwrapEnvelope(res).data
}

/**
 * Direct CSV Export helper with HttpOnly cookie auth, 401 refresh retry,
 * Blob download trigger, and friendly RBAC/network error handling.
 */
export async function downloadCsvExport(
  endpoint: string,
  filename: string,
  query?: Record<string, string | number | boolean | null | undefined>,
  skipAuthRefresh = false,
): Promise<void> {
  let response: Response
  try {
    response = await fetch(buildUrl(endpoint, query), {
      method: 'GET',
      credentials: 'include',
      headers: {
        Accept: 'text/csv, application/json',
      },
    })
  } catch {
    throw new ApiError(
      0,
      'NETWORK_ERROR',
      'Gagal mengunduh CSV: tidak dapat terhubung ke server Casemix.',
    )
  }

  if (response.status === 401 && !skipAuthRefresh && refreshHandler) {
    const refreshed = await attemptTokenRefresh()
    if (refreshed) {
      return downloadCsvExport(endpoint, filename, query, true)
    }
  }

  if (!response.ok) {
    const contentType = response.headers.get('content-type') ?? ''
    if (contentType.includes('application/json')) {
      const errPayload = (await response.json().catch(() => null)) as ApiErrorEnvelope | null
      if (errPayload?.error) {
        throw new ApiError(
          response.status,
          errPayload.error.code || `HTTP_${response.status}`,
          errPayload.error.message || response.statusText,
          errPayload.error.details,
        )
      }
    }
    if (response.status === 403) {
      throw new ApiError(
        403,
        'FORBIDDEN',
        'Peran akun Anda tidak memiliki izin untuk mengekspor berkas CSV ini.',
      )
    }
    if (response.status === 401) {
      throw new ApiError(
        401,
        'UNAUTHORIZED',
        'Sesi login telah berakhir. Silakan masuk kembali untuk mengekspor CSV.',
      )
    }
    throw new ApiError(
      response.status,
      `HTTP_${response.status}`,
      response.statusText || 'Gagal mengunduh berkas CSV dari server.',
    )
  }

  const blob = await response.blob()
  const objectUrl = URL.createObjectURL(blob)
  try {
    const link = document.createElement('a')
    link.href = objectUrl
    link.download = filename
    link.style.display = 'none'
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
  } finally {
    URL.revokeObjectURL(objectUrl)
  }
}

// ---------------------------------------------------------------------------
// iDRG Coder Toolkit — Reusable Zero-PII Excel (.xlsx) Transfer Helpers
// ---------------------------------------------------------------------------

const XLSX_MIME = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'

function extractFilenameFromDisposition(
  disposition: string | null,
  fallback: string,
): string {
  if (!disposition) return fallback
  const utf8Match = disposition.match(/filename\*=UTF-8''([^;\n]+)/i)
  if (utf8Match?.[1]) {
    try {
      return decodeURIComponent(utf8Match[1].trim())
    } catch {
      // fall through
    }
  }
  const quotedMatch = disposition.match(/filename="?([^";\n]+)"?/i)
  if (quotedMatch?.[1]) {
    return quotedMatch[1].trim()
  }
  return fallback
}

/**
 * Direct .xlsx download helper with HttpOnly cookie auth, 401 refresh retry,
 * Blob download trigger, and friendly RBAC/network error handling.
 */
export async function downloadXlsxFile(
  endpoint: string,
  fallbackFilename: string,
  query?: Record<string, string | number | boolean | null | undefined>,
  skipAuthRefresh = false,
): Promise<void> {
  let response: Response
  try {
    response = await fetch(buildUrl(endpoint, query), {
      method: 'GET',
      credentials: 'include',
      headers: {
        Accept: `${XLSX_MIME}, application/json`,
      },
    })
  } catch {
    throw new ApiError(
      0,
      'NETWORK_ERROR',
      'Gagal mengunduh berkas Excel (.xlsx): tidak dapat terhubung ke server Casemix.',
    )
  }

  if (response.status === 401 && !skipAuthRefresh && refreshHandler) {
    const refreshed = await attemptTokenRefresh()
    if (refreshed) {
      return downloadXlsxFile(endpoint, fallbackFilename, query, true)
    }
  }

  if (!response.ok) {
    const contentType = response.headers.get('content-type') ?? ''
    if (contentType.includes('application/json')) {
      const errPayload = (await response.json().catch(() => null)) as ApiErrorEnvelope | null
      if (errPayload?.error) {
        throw new ApiError(
          response.status,
          errPayload.error.code || `HTTP_${response.status}`,
          errPayload.error.message || response.statusText,
          errPayload.error.details,
        )
      }
    }
    if (response.status === 403) {
      throw new ApiError(
        403,
        'FORBIDDEN',
        'Peran akun Anda tidak memiliki izin untuk mengunduh berkas Excel (.xlsx) ini.',
      )
    }
    if (response.status === 401) {
      throw new ApiError(
        401,
        'UNAUTHORIZED',
        'Sesi login telah berakhir. Silakan masuk kembali untuk mengunduh berkas Excel.',
      )
    }
    throw new ApiError(
      response.status,
      `HTTP_${response.status}`,
      response.statusText || 'Gagal mengunduh berkas Excel (.xlsx) dari server.',
    )
  }

  const blob = await response.blob()
  const filename = extractFilenameFromDisposition(
    response.headers.get('content-disposition'),
    fallbackFilename,
  )
  const objectUrl = URL.createObjectURL(blob)
  try {
    const link = document.createElement('a')
    link.href = objectUrl
    link.download = filename
    link.style.display = 'none'
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
  } finally {
    URL.revokeObjectURL(objectUrl)
  }
}

interface RawXlsxImportResponse {
  imported?: number
  skipped?: number
  pii_columns_stripped?: unknown
  row_errors?: unknown
}

function normalizeRowErrors(raw: unknown): XlsxRowError[] {
  if (!Array.isArray(raw)) return []
  return raw
    .map((entry): XlsxRowError | null => {
      if (typeof entry === 'string') {
        const match = entry.match(/(?:baris|row)\s*#?(\d+)[:\s-]*(.*)/i)
        if (match) {
          return {
            row: Number(match[1]) || 0,
            message: (match[2] || entry).trim(),
          }
        }
        return { row: 0, message: entry }
      }
      if (entry && typeof entry === 'object') {
        const obj = entry as Record<string, unknown>
        const row = Number(obj.row ?? obj.excel_row ?? 0)
        const message = String(obj.message ?? obj.error ?? obj.reason ?? '').trim()
        if (message) {
          return { row: Number.isFinite(row) ? row : 0, message }
        }
      }
      return null
    })
    .filter((item): item is XlsxRowError => item !== null)
}

/**
 * Multipart .xlsx upload helper (auto-attaches X-CSRF-Token & HttpOnly credentials via apiPost).
 */
export async function uploadXlsxImport(
  endpoint: string,
  file: File,
): Promise<XlsxImportResult> {
  const formData = new FormData()
  formData.append('file', file)

  const res = await apiPost<
    RawXlsxImportResponse | ApiSuccessEnvelope<RawXlsxImportResponse>
  >(endpoint, formData)
  const { data } = unwrapEnvelope(res)

  return {
    imported: Number(data?.imported ?? 0),
    skipped: Number(data?.skipped ?? 0),
    pii_columns_stripped: Array.isArray(data?.pii_columns_stripped)
      ? data.pii_columns_stripped.map((col) => String(col))
      : [],
    row_errors: normalizeRowErrors(data?.row_errors),
  }
}

export function downloadPendingsTemplateXlsx(): Promise<void> {
  return downloadXlsxFile(
    '/pendings/template.xlsx',
    'template-tracker-pending-idrg.xlsx',
  )
}

export function exportPendingsXlsx(filters: DashboardFilter): Promise<void> {
  const suffix = filters.bulan
    ? `${filters.tahun}-${String(filters.bulan).padStart(2, '0')}`
    : String(filters.tahun)
  return downloadXlsxFile(
    '/pendings/export.xlsx',
    `tracker-pending-${suffix}.xlsx`,
    buildFilterQuery(filters),
  )
}

export function importPendingsXlsx(file: File): Promise<XlsxImportResult> {
  return uploadXlsxImport('/pendings/import.xlsx', file)
}

// ---------------------------------------------------------------------------
// Modul A — Kit Self-Audit 8 Butir Pre-Submit (Non-Punitif, Zero PII)
// ---------------------------------------------------------------------------

const SELF_AUDIT_ITEM_DEFS: ReadonlyArray<{ key: SelfAuditCheckKey; label: string }> = [
  { key: 'cek_du_konsisten', label: '1. DU konsisten dengan resume & sebab utama dirawat' },
  { key: 'cek_ds_berbukti', label: '2. DS didukung bukti klinis, terapi, atau penunjang' },
  { key: 'cek_ds_tidak_terlewat', label: '3. Tidak ada DS relevan yang terlewat' },
  { key: 'cek_spesifik_query', label: '4. Sudah spesifik atau sudah di-query ke DPJP' },
  { key: 'cek_kamus_im_benar', label: '5. Penggunaan Kamus IM & aturan koding sesuai' },
  { key: 'cek_prosedur_sesuai', label: '6. Prosedur/tindakan sesuai laporan tindakan/OP' },
  { key: 'cek_berkas_lengkap', label: '7. Berkas pendukung utama lengkap' },
  { key: 'cek_grouper_wajar', label: '8. Hasil grouper wajar terhadap gambaran klinis' },
]

function normalizeSelfAuditAnswer(val: unknown): SelfAuditAnswer {
  const upper = String(val ?? 'YA').trim().toUpperCase()
  if (upper === 'TIDAK' || upper === 'NO') return 'TIDAK'
  if (upper === 'NA' || upper === 'N/A') return 'NA'
  return 'YA'
}

function normalizeSelfAuditStatus(val: unknown, jumlahTemuan: number): SelfAuditStatus {
  const upper = String(val ?? '').trim().toUpperCase()
  if (
    upper === 'DRAFT' ||
    upper === 'PERLU_PERBAIKAN' ||
    upper === 'SIAP_KIRIM' ||
    upper === 'PERLU_REVISI' ||
    upper === 'SELESAI_REVISI'
  ) {
    return upper
  }
  return jumlahTemuan > 0 ? 'PERLU_PERBAIKAN' : 'SIAP_KIRIM'
}

function normalizeSelfAuditRecord(raw: CodingSelfAudit): CodingSelfAudit {
  const rec: CodingSelfAudit = {
    ...raw,
    cek_du_konsisten: normalizeSelfAuditAnswer(raw.cek_du_konsisten),
    cek_ds_berbukti: normalizeSelfAuditAnswer(raw.cek_ds_berbukti),
    cek_ds_tidak_terlewat: normalizeSelfAuditAnswer(raw.cek_ds_tidak_terlewat),
    cek_spesifik_query: normalizeSelfAuditAnswer(raw.cek_spesifik_query),
    cek_kamus_im_benar: normalizeSelfAuditAnswer(raw.cek_kamus_im_benar),
    cek_prosedur_sesuai: normalizeSelfAuditAnswer(raw.cek_prosedur_sesuai),
    cek_berkas_lengkap: normalizeSelfAuditAnswer(raw.cek_berkas_lengkap),
    cek_grouper_wajar: normalizeSelfAuditAnswer(raw.cek_grouper_wajar),
    auditor_name: raw.auditor_name ?? null,
    catatan_pembelajaran: raw.catatan_pembelajaran ?? null,
    jumlah_temuan: typeof raw.jumlah_temuan === 'number' ? raw.jumlah_temuan : 0,
    status_pre_submit: 'SIAP_KIRIM',
  }

  if (typeof raw.jumlah_temuan !== 'number') {
    rec.jumlah_temuan = SELF_AUDIT_ITEM_DEFS.reduce(
      (acc, item) => acc + (rec[item.key] === 'TIDAK' ? 1 : 0),
      0,
    )
  }
  rec.status_pre_submit = normalizeSelfAuditStatus(raw.status_pre_submit, rec.jumlah_temuan)
  return rec
}

function computeSelfAuditSummaryFromItems(items: CodingSelfAudit[]): SelfAuditSummary {
  const totalBerkas = items.length
  let siapKirimCount = 0
  let perluPerbaikanCount = 0
  let zeroFindingCount = 0
  let totalTemuan = 0

  const koderMap = new Map<
    string,
    { total_berkas: number; zero_finding_count: number; total_temuan: number }
  >()

  for (const item of items) {
    totalTemuan += item.jumlah_temuan
    if (item.jumlah_temuan === 0) zeroFindingCount += 1
    if (item.status_pre_submit === 'SIAP_KIRIM' || item.status_pre_submit === 'SELESAI_REVISI') {
      siapKirimCount += 1
    } else if (
      item.status_pre_submit === 'PERLU_PERBAIKAN' ||
      item.status_pre_submit === 'PERLU_REVISI'
    ) {
      perluPerbaikanCount += 1
    }

    const koderKey = (item.kode_koder || 'UNKNOWN').trim().toUpperCase()
    const current = koderMap.get(koderKey) ?? {
      total_berkas: 0,
      zero_finding_count: 0,
      total_temuan: 0,
    }
    current.total_berkas += 1
    if (item.jumlah_temuan === 0) current.zero_finding_count += 1
    current.total_temuan += item.jumlah_temuan
    koderMap.set(koderKey, current)
  }

  const byCategory: SelfAuditCategoryMetric[] = SELF_AUDIT_ITEM_DEFS.map((def) => {
    let temuanCount = 0
    let checkedCount = 0
    for (const item of items) {
      const ans = item[def.key]
      if (ans !== 'NA') checkedCount += 1
      if (ans === 'TIDAK') temuanCount += 1
    }
    return {
      item_key: def.key,
      label: def.label,
      temuan_count: temuanCount,
      checked_count: checkedCount,
      temuan_pct:
        checkedCount > 0 ? Number(((temuanCount * 100) / checkedCount).toFixed(2)) : null,
    }
  }).sort((a, b) => (b.temuan_pct ?? -1) - (a.temuan_pct ?? -1))

  const byKoder: SelfAuditKoderMetric[] = Array.from(koderMap.entries())
    .map(([kodeKoder, stat]) => ({
      kode_koder: kodeKoder,
      total_berkas: stat.total_berkas,
      zero_finding_count: stat.zero_finding_count,
      zero_finding_pct:
        stat.total_berkas > 0
          ? Number(((stat.zero_finding_count * 100) / stat.total_berkas).toFixed(2))
          : null,
      total_temuan: stat.total_temuan,
      rata_temuan_per_berkas:
        stat.total_berkas > 0
          ? Number((stat.total_temuan / stat.total_berkas).toFixed(2))
          : null,
    }))
    .sort((a, b) => a.kode_koder.localeCompare(b.kode_koder))

  return {
    total_berkas: totalBerkas,
    siap_kirim_count: siapKirimCount,
    perlu_perbaikan_count: perluPerbaikanCount,
    zero_finding_count: zeroFindingCount,
    zero_finding_pct:
      totalBerkas > 0 ? Number(((zeroFindingCount * 100) / totalBerkas).toFixed(2)) : null,
    total_temuan: totalTemuan,
    rata_temuan_per_berkas:
      totalBerkas > 0 ? Number((totalTemuan / totalBerkas).toFixed(2)) : null,
    by_category: byCategory,
    by_koder: byKoder,
  }
}

function normalizeSelfAuditSummary(raw: Record<string, unknown>): SelfAuditSummary {
  const rawCats = Array.isArray(raw.by_category)
    ? raw.by_category
    : Array.isArray(raw.by_item_8)
      ? raw.by_item_8
      : []

  const byCategory: SelfAuditCategoryMetric[] = rawCats.map((entry) => {
    const obj = (entry ?? {}) as Record<string, unknown>
    const key = String(obj.item_key ?? obj.key ?? obj.field ?? '')
    const def = SELF_AUDIT_ITEM_DEFS.find((d) => d.key === key)
    const temuanCount = Number(obj.temuan_count ?? obj.tidak_count ?? obj.count ?? 0)
    const checkedCount = Number(obj.checked_count ?? obj.applicable_count ?? obj.total ?? 0)
    const rawPct = obj.temuan_pct ?? obj.finding_pct ?? obj.pct
    const temuanPct =
      typeof rawPct === 'number'
        ? rawPct
        : checkedCount > 0
          ? Number(((temuanCount * 100) / checkedCount).toFixed(2))
          : null
    return {
      item_key: key,
      label: String(obj.label ?? def?.label ?? key),
      temuan_count: temuanCount,
      checked_count: checkedCount,
      temuan_pct: temuanPct,
    }
  })

  const rawKoders = Array.isArray(raw.by_koder) ? raw.by_koder : []
  const byKoder: SelfAuditKoderMetric[] = rawKoders.map((entry) => {
    const obj = (entry ?? {}) as Record<string, unknown>
    const totalBerkas = Number(obj.total_berkas ?? obj.berkas_count ?? obj.count ?? 0)
    const zeroCount = Number(obj.zero_finding_count ?? obj.bebas_temuan_count ?? 0)
    const totalTemuan = Number(obj.total_temuan ?? 0)
    return {
      kode_koder: String(obj.kode_koder ?? ''),
      total_berkas: totalBerkas,
      zero_finding_count: zeroCount,
      zero_finding_pct:
        typeof obj.zero_finding_pct === 'number'
          ? obj.zero_finding_pct
          : totalBerkas > 0
            ? Number(((zeroCount * 100) / totalBerkas).toFixed(2))
            : null,
      total_temuan: totalTemuan,
      rata_temuan_per_berkas:
        typeof obj.rata_temuan_per_berkas === 'number'
          ? obj.rata_temuan_per_berkas
          : totalBerkas > 0
            ? Number((totalTemuan / totalBerkas).toFixed(2))
            : null,
    }
  })

  const totalBerkas = Number(raw.total_berkas ?? 0)
  const zeroFindingCount = Number(raw.zero_finding_count ?? 0)
  const totalTemuan = Number(raw.total_temuan ?? 0)

  return {
    total_berkas: totalBerkas,
    siap_kirim_count: Number(raw.siap_kirim_count ?? 0),
    perlu_perbaikan_count: Number(raw.perlu_perbaikan_count ?? raw.perlu_revisi_count ?? 0),
    zero_finding_count: zeroFindingCount,
    zero_finding_pct:
      typeof raw.zero_finding_pct === 'number'
        ? raw.zero_finding_pct
        : totalBerkas > 0
          ? Number(((zeroFindingCount * 100) / totalBerkas).toFixed(2))
          : null,
    total_temuan: totalTemuan,
    rata_temuan_per_berkas:
      typeof raw.rata_temuan_per_berkas === 'number'
        ? raw.rata_temuan_per_berkas
        : totalBerkas > 0
          ? Number((totalTemuan / totalBerkas).toFixed(2))
          : null,
    by_category: byCategory,
    by_koder: byKoder,
  }
}

export async function listSelfAudits(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<CodingSelfAudit[]> {
  const res = await apiGet<unknown>('/coding-self-audits', query)
  return unwrapList<CodingSelfAudit>(res).map(normalizeSelfAuditRecord)
}

export async function fetchSelfAuditSummary(
  filters: DashboardFilter,
): Promise<SelfAuditSummary> {
  const res = await apiGet<unknown>('/coding-self-audits', {
    tahun: filters.tahun,
    bulan: filters.bulan ?? undefined,
    smf_code: filters.smf_code || undefined,
  })
  const { data } = unwrapEnvelope<unknown>(res as ApiSuccessEnvelope<unknown>)
  if (data && typeof data === 'object') {
    const obj = data as Record<string, unknown>
    if (obj.summary && typeof obj.summary === 'object') {
      return normalizeSelfAuditSummary(obj.summary as Record<string, unknown>)
    }
    if ('by_category' in obj || 'by_item_8' in obj) {
      return normalizeSelfAuditSummary(obj)
    }
    if (Array.isArray(obj.items)) {
      return computeSelfAuditSummaryFromItems(
        (obj.items as CodingSelfAudit[]).map(normalizeSelfAuditRecord),
      )
    }
  }
  if (Array.isArray(data)) {
    return computeSelfAuditSummaryFromItems(
      (data as CodingSelfAudit[]).map(normalizeSelfAuditRecord),
    )
  }
  return computeSelfAuditSummaryFromItems([])
}

export async function createSelfAudit(
  payload: CreateSelfAuditPayload,
): Promise<CodingSelfAudit> {
  const res = await apiPost<CodingSelfAudit | ApiSuccessEnvelope<CodingSelfAudit>>(
    '/coding-self-audits',
    payload,
  )
  return normalizeSelfAuditRecord(unwrapEnvelope(res).data)
}

export async function updateSelfAudit(
  id: number,
  payload: UpdateSelfAuditPayload,
): Promise<CodingSelfAudit> {
  try {
    const res = await apiPatch<CodingSelfAudit | ApiSuccessEnvelope<CodingSelfAudit>>(
      `/coding-self-audits/${id}`,
      payload,
    )
    return normalizeSelfAuditRecord(unwrapEnvelope(res).data)
  } catch (err) {
    if (
      err instanceof ApiError &&
      (err.status === 404 || err.status === 405) &&
      payload.no_sep
    ) {
      const res = await apiPost<CodingSelfAudit | ApiSuccessEnvelope<CodingSelfAudit>>(
        '/coding-self-audits',
        payload,
      )
      return normalizeSelfAuditRecord(unwrapEnvelope(res).data)
    }
    throw err
  }
}

export function downloadSelfAuditsTemplateXlsx(): Promise<void> {
  return downloadXlsxFile(
    '/coding-self-audits/template.xlsx',
    'template-self-audit-8-butir-idrg.xlsx',
  )
}

export function exportSelfAuditsXlsx(filters: DashboardFilter): Promise<void> {
  const suffix = filters.bulan
    ? `${filters.tahun}-${String(filters.bulan).padStart(2, '0')}`
    : String(filters.tahun)
  return downloadXlsxFile(
    '/coding-self-audits/export.xlsx',
    `self-audit-8-butir-${suffix}.xlsx`,
    {
      tahun: filters.tahun,
      bulan: filters.bulan ?? undefined,
      smf_code: filters.smf_code || undefined,
    },
  )
}

export function importSelfAuditsXlsx(file: File): Promise<XlsxImportResult> {
  return uploadXlsxImport('/coding-self-audits/import.xlsx', file)
}

// ---------------------------------------------------------------------------
// Modul D: RI Pre-Coding Document Checklist APIs (Bonus 4 -> D12, Zero PII)
// ---------------------------------------------------------------------------

export const RI_CHECKLIST_ITEM_LABELS: Readonly<
  Record<string, { label: string; section: 'A' | 'B1' | 'B2' | 'B3' }>
> = {
  resume_medis_ttd: { label: 'Resume Medis lengkap & bertanda tangan DPJP', section: 'A' },
  diagnosis_jelas: { label: 'Diagnosis Utama & Sekunder jelas & spesifik', section: 'A' },
  hasil_lab: { label: 'Hasil Laboratorium relevan', section: 'A' },
  hasil_radiologi: { label: 'Hasil Radiologi / Penunjang diagnostik', section: 'A' },
  cppt_lengkap: { label: 'CPPT lengkap sesuai perjalanan klinis', section: 'A' },
  daftar_obat: { label: 'Daftar obat / lembar pemberian terapi & alkes', section: 'A' },
  lembar_sep: { label: 'Lembar SEP & kelengkapan administrasi', section: 'A' },
  informed_consent: { label: 'Informed Consent / persetujuan tindakan', section: 'A' },
  surat_rujukan_spri: { label: 'Surat Rujukan / SPRI / Surat Kontrol', section: 'A' },
  b1_laporan_operasi: { label: 'Laporan Operasi / Tindakan bertanda tangan', section: 'B1' },
  b1_laporan_anestesi: { label: 'Laporan Anestesi / Sedasi', section: 'B1' },
  b1_hasil_pa: { label: 'Hasil Patologi Anatomi (PA) / jaringan', section: 'B1' },
  b1_checklist_implant: { label: 'Daftar & bukti implan / BHP bedah khusus', section: 'B1' },
  b2_partograf_persalinan: { label: 'Partograf / Laporan Persalinan', section: 'B2' },
  b2_resume_bayi: { label: 'Resume / catatan medis bayi baru lahir', section: 'B2' },
  b2_indikasi_sc: { label: 'Dokumentasi indikasi medis SC / obstetri', section: 'B2' },
  b3_catatan_icu_ventilator: { label: 'Catatan ICU/NICU/PICU & durasi ventilator', section: 'B3' },
  b3_catatan_alih_rawat: { label: 'Catatan alih rawat / konsultasi multi-SMF & LOS panjang', section: 'B3' },
}

function normalizeRIChecklistItemValue(raw: unknown): RIChecklistItemValue | undefined {
  const val = String(raw ?? '').trim().toUpperCase()
  if (val === 'ADA') return 'ADA'
  if (val === 'KURANG' || val === 'TIDAK' || val === 'MISSING') return 'KURANG'
  if (val === 'NA' || val === 'N/A' || val === 'TIDAK_RELEVAN') return 'NA'
  return undefined
}

function normalizeRIChecklistSpecialCategory(raw: unknown): RIChecklistSpecialCategory | null {
  const val = String(raw ?? '').trim().toUpperCase()
  if (val === 'B1_BEDAH' || val === 'BEDAH' || val === 'B1') return 'B1_BEDAH'
  if (val === 'B2_PERSALINAN' || val === 'PERSALINAN' || val === 'B2') return 'B2_PERSALINAN'
  if (
    val === 'B3_INTENSIF_LOS_PANJANG' ||
    val === 'ICU_LONG_LOS' ||
    val === 'INTENSIF' ||
    val === 'B3'
  ) {
    return 'B3_INTENSIF_LOS_PANJANG'
  }
  return null
}

function normalizeChecklistItemMap(raw: unknown): Record<string, RIChecklistItemValue> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {}
  const result: Record<string, RIChecklistItemValue> = {}
  for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
    const normalized = normalizeRIChecklistItemValue(v)
    if (normalized) result[k] = normalized
  }
  return result
}

function computeDaysBetweenDates(startIso?: string | null, endIso?: string | null): number | null {
  if (!startIso || !endIso) return null
  const start = new Date(`${startIso.slice(0, 10)}T00:00:00Z`)
  const end = new Date(`${endIso.slice(0, 10)}T00:00:00Z`)
  if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) return null
  const diffDays = Math.round((end.getTime() - start.getTime()) / (1000 * 60 * 60 * 24))
  return diffDays >= 0 ? diffDays : null
}

function normalizeRIChecklistRecord(raw: RIDocumentChecklist): RIDocumentChecklist {
  const obj = raw as unknown as Record<string, unknown>
  const bagianA = normalizeChecklistItemMap(obj.bagian_a_items)
  const bagianB = normalizeChecklistItemMap(obj.bagian_b_items)
  const rawCategories = Array.isArray(obj.kategori_khusus) ? obj.kategori_khusus : []
  const kategoriKhusus: RIChecklistSpecialCategory[] = []
  for (const cat of rawCategories) {
    const normalized = normalizeRIChecklistSpecialCategory(cat)
    if (normalized && !kategoriKhusus.includes(normalized)) {
      kategoriKhusus.push(normalized)
    }
  }

  const countedKurang =
    Object.values(bagianA).filter((v) => v === 'KURANG').length +
    Object.values(bagianB).filter((v) => v === 'KURANG').length
  const jumlahKurang = typeof obj.jumlah_kurang === 'number' ? obj.jumlah_kurang : countedKurang
  const rawStatus = String(obj.status_berkas ?? '').trim().toUpperCase()
  const statusBerkas: RIChecklistStatus =
    rawStatus === 'KURANG' || rawStatus === 'LENGKAP' ? rawStatus : 'BELUM_DIPERIKSA'

  const tglDikembalikan =
    typeof obj.tgl_dikembalikan === 'string' && obj.tgl_dikembalikan.trim()
      ? obj.tgl_dikembalikan.slice(0, 10)
      : null
  const rawTglLengkap = obj.tgl_kembali_lengkap ?? obj.tgl_lengkap
  const tglKembaliLengkap =
    typeof rawTglLengkap === 'string' && rawTglLengkap.trim()
      ? rawTglLengkap.slice(0, 10)
      : null
  const lamaKembaliHari =
    typeof obj.lama_kembali_hari === 'number'
      ? obj.lama_kembali_hari
      : computeDaysBetweenDates(tglDikembalikan, tglKembaliLengkap)

  const catatanRaw = obj.catatan ?? obj.catatan_kekurangan

  return {
    id: Number(obj.id ?? 0),
    no_sep: String(obj.no_sep ?? ''),
    smf_code: String(obj.smf_code ?? ''),
    ruangan_jenis_kasus:
      typeof obj.ruangan_jenis_kasus === 'string' ? obj.ruangan_jenis_kasus : null,
    kelompok_kasus: typeof obj.kelompok_kasus === 'string' ? obj.kelompok_kasus : null,
    tgl_pulang:
      typeof obj.tgl_pulang === 'string' && obj.tgl_pulang.trim()
        ? obj.tgl_pulang.slice(0, 10)
        : null,
    tgl_periksa:
      typeof obj.tgl_periksa === 'string' && obj.tgl_periksa.trim()
        ? obj.tgl_periksa.slice(0, 10)
        : '',
    tahun: typeof obj.tahun === 'number' ? obj.tahun : undefined,
    bulan: typeof obj.bulan === 'number' ? obj.bulan : undefined,
    diperiksa_oleh: typeof obj.diperiksa_oleh === 'string' ? obj.diperiksa_oleh : null,
    checked_by: typeof obj.checked_by === 'number' ? obj.checked_by : null,
    bagian_a_items: bagianA,
    kategori_khusus: kategoriKhusus,
    bagian_b_items: bagianB,
    jumlah_kurang: jumlahKurang,
    status_berkas: statusBerkas,
    unit_tujuan_kembali:
      typeof obj.unit_tujuan_kembali === 'string' ? obj.unit_tujuan_kembali : null,
    tgl_dikembalikan: tglDikembalikan,
    tgl_kembali_lengkap: tglKembaliLengkap,
    lama_kembali_hari: lamaKembaliHari,
    catatan: typeof catatanRaw === 'string' ? catatanRaw : null,
    created_at: typeof obj.created_at === 'string' ? obj.created_at : undefined,
    updated_at: typeof obj.updated_at === 'string' ? obj.updated_at : undefined,
  }
}

function computeRIChecklistSummaryFromItems(items: RIDocumentChecklist[]): RIChecklistSummary {
  let lengkapCount = 0
  let kurangCount = 0
  let totalReturnDays = 0
  let returnedWithDaysCount = 0

  const missingMap = new Map<string, { kurang: number; checked: number }>()

  for (const item of items) {
    if (item.status_berkas === 'LENGKAP') {
      lengkapCount += 1
    } else if (item.status_berkas === 'KURANG') {
      kurangCount += 1
    }
    if (typeof item.lama_kembali_hari === 'number' && item.lama_kembali_hari >= 0) {
      totalReturnDays += item.lama_kembali_hari
      returnedWithDaysCount += 1
    }

    const combined = { ...item.bagian_a_items, ...item.bagian_b_items }
    for (const [key, val] of Object.entries(combined)) {
      if (val === 'NA') continue
      const cur = missingMap.get(key) ?? { kurang: 0, checked: 0 }
      cur.checked += 1
      if (val === 'KURANG') cur.kurang += 1
      missingMap.set(key, cur)
    }
  }

  const byMissingItem: RIChecklistMissingItemMetric[] = Array.from(missingMap.entries())
    .filter(([, stat]) => stat.kurang > 0)
    .map(([key, stat]) => {
      const meta = RI_CHECKLIST_ITEM_LABELS[key]
      return {
        item_key: key,
        label: meta?.label ?? key.replace(/_/g, ' '),
        section: meta?.section ?? (key.startsWith('b1_') ? 'B1' : key.startsWith('b2_') ? 'B2' : key.startsWith('b3_') ? 'B3' : 'A'),
        kurang_count: stat.kurang,
        checked_count: stat.checked,
        kurang_pct:
          stat.checked > 0 ? Number(((stat.kurang * 100) / stat.checked).toFixed(2)) : null,
      }
    })
    .sort((a, b) => b.kurang_count - a.kurang_count || (b.kurang_pct ?? 0) - (a.kurang_pct ?? 0))

  const totalChecked = lengkapCount + kurangCount
  return {
    total_checked: totalChecked,
    lengkap_count: lengkapCount,
    kurang_count: kurangCount,
    belum_diperiksa_count: items.length - totalChecked,
    kelengkapan_pct:
      totalChecked > 0 ? Number(((lengkapCount * 100) / totalChecked).toFixed(2)) : null,
    avg_lama_kembali_hari:
      returnedWithDaysCount > 0
        ? Number((totalReturnDays / returnedWithDaysCount).toFixed(2))
        : null,
    by_missing_item: byMissingItem,
  }
}

function normalizeRIChecklistSummary(raw: Record<string, unknown>): RIChecklistSummary {
  const lengkapCount = Number(raw.lengkap_count ?? 0)
  const kurangCount = Number(raw.kurang_count ?? 0)
  const totalChecked = lengkapCount + kurangCount
  const rawMissing = Array.isArray(raw.by_missing_item)
    ? raw.by_missing_item
    : Array.isArray(raw.top_missing_items)
      ? raw.top_missing_items
      : []

  const byMissingItem: RIChecklistMissingItemMetric[] = rawMissing
    .map((entry) => {
      const obj = (entry ?? {}) as Record<string, unknown>
      const key = String(obj.item_key ?? obj.key ?? obj.item ?? '')
      const meta = RI_CHECKLIST_ITEM_LABELS[key]
      const kurang = Number(obj.kurang_count ?? obj.count ?? 0)
      const checked = Number(obj.checked_count ?? obj.total ?? totalChecked)
      const rawPct = obj.kurang_pct ?? obj.pct
      return {
        item_key: key,
        label: String(obj.label ?? meta?.label ?? key),
        section: String(obj.section ?? meta?.section ?? 'A'),
        kurang_count: kurang,
        checked_count: checked,
        kurang_pct:
          typeof rawPct === 'number'
            ? rawPct
            : checked > 0
              ? Number(((kurang * 100) / checked).toFixed(2))
              : null,
      }
    })
    .filter((m) => m.kurang_count > 0)
    .sort((a, b) => b.kurang_count - a.kurang_count)

  return {
    total_checked: totalChecked,
    lengkap_count: lengkapCount,
    kurang_count: kurangCount,
    belum_diperiksa_count: Number(raw.belum_diperiksa_count ?? 0),
    kelengkapan_pct:
      typeof raw.kelengkapan_pct === 'number'
        ? raw.kelengkapan_pct
        : totalChecked > 0
          ? Number(((lengkapCount * 100) / totalChecked).toFixed(2))
          : null,
    avg_lama_kembali_hari:
      typeof raw.avg_lama_kembali_hari === 'number' ? raw.avg_lama_kembali_hari : null,
    by_missing_item: byMissingItem,
  }
}

export async function listRIChecklists(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<RIDocumentChecklist[]> {
  const res = await apiGet<unknown>('/ri-checklists', query)
  return unwrapList<RIDocumentChecklist>(res).map(normalizeRIChecklistRecord)
}

export async function searchRIChecklistClaims(
  filters: DashboardFilter,
  noSep: string,
  signal: AbortSignal,
): Promise<RIChecklistClaimOption[]> {
  const res = await apiGet<unknown>(
    '/ri-checklists/claim-options',
    noSep ? undefined : buildFilterQuery(filters),
    { signal, headers: noSep ? { 'X-Claim-SEP': noSep } : undefined },
  )
  return unwrapList<RIChecklistClaimOption>(res)
}

export async function getRIChecklist(id: number, signal: AbortSignal): Promise<RIDocumentChecklist> {
  const res = await apiGet<ApiSuccessEnvelope<RIDocumentChecklist>>(`/ri-checklists/${id}`, undefined, { signal })
  return normalizeRIChecklistRecord(res.data)
}

export async function getRIChecklistEvidence(noSep: string, signal: AbortSignal): Promise<RIChecklistEvidence> {
  const res = await apiGet<ApiSuccessEnvelope<RIChecklistEvidence>>('/ri-checklists/evidence', undefined, {
    signal,
    headers: { 'X-Claim-SEP': noSep },
  })
  return res.data
}

export async function getRIChecklistResume(noSep: string, signal: AbortSignal): Promise<RIChecklistResume> {
  const res = await apiGet<ApiSuccessEnvelope<RIChecklistResume>>('/ri-checklists/resume', undefined, {
    signal,
    headers: { 'X-Claim-SEP': noSep },
  })
  return res.data
}

export async function fetchRIChecklistSummary(
  filters: DashboardFilter,
): Promise<RIChecklistSummary> {
  const res = await apiGet<unknown>('/ri-checklists', {
    tahun: filters.tahun,
    bulan: filters.bulan ?? undefined,
    smf_code: filters.smf_code || undefined,
  })
  const { data } = unwrapEnvelope<unknown>(res as ApiSuccessEnvelope<unknown>)
  if (data && typeof data === 'object') {
    const obj = data as Record<string, unknown>
    if (obj.summary && typeof obj.summary === 'object') {
      return normalizeRIChecklistSummary(obj.summary as Record<string, unknown>)
    }
    if ('total_checked' in obj || 'kelengkapan_pct' in obj) {
      return normalizeRIChecklistSummary(obj)
    }
    if (Array.isArray(obj.items)) {
      return computeRIChecklistSummaryFromItems(
        (obj.items as RIDocumentChecklist[]).map(normalizeRIChecklistRecord),
      )
    }
  }
  if (Array.isArray(data)) {
    return computeRIChecklistSummaryFromItems(
      (data as RIDocumentChecklist[]).map(normalizeRIChecklistRecord),
    )
  }
  return computeRIChecklistSummaryFromItems([])
}

export async function createRIChecklist(
  payload: CreateRIChecklistPayload,
): Promise<RIDocumentChecklist> {
  const res = await apiPost<RIDocumentChecklist | ApiSuccessEnvelope<RIDocumentChecklist>>(
    '/ri-checklists',
    payload,
  )
  return normalizeRIChecklistRecord(unwrapEnvelope(res).data)
}

export async function updateRIChecklist(
  id: number,
  payload: UpdateRIChecklistPayload,
): Promise<RIDocumentChecklist> {
  const res = await apiPatch<RIDocumentChecklist | ApiSuccessEnvelope<RIDocumentChecklist>>(
    `/ri-checklists/${id}`,
    payload,
  )
  return normalizeRIChecklistRecord(unwrapEnvelope(res).data)
}

// ---------------------------------------------------------------------------
// User Management (ADMIN_IT) & Self-Service Password Change APIs
// ---------------------------------------------------------------------------

function buildFallbackUserSummary(users: UserItem[]): UserListSummary {
  const roleCounts: Record<string, number> = {}
  let active = 0
  let inactive = 0
  for (const u of users) {
    if (u.is_active) active += 1
    else inactive += 1
    if (u.role_code) {
      roleCounts[u.role_code] = (roleCounts[u.role_code] ?? 0) + 1
    }
  }
  return {
    total: users.length,
    active,
    inactive,
    role_counts: roleCounts,
  }
}

export async function listUsers(filter?: UserListFilter): Promise<UserListResponse> {
  const query: Record<string, string | boolean | undefined> = {}
  if (filter?.search && filter.search.trim() !== '') {
    query.search = filter.search.trim()
  }
  if (filter?.role_code) {
    query.role_code = filter.role_code
  }
  if (typeof filter?.is_active === 'boolean') {
    query.is_active = filter.is_active
  }

  const res = await apiGet<UserListResponse | UserItem[] | ApiSuccessEnvelope<UserListResponse | UserItem[]>>(
    '/users',
    query,
  )
  const { data } = unwrapEnvelope(res)

  if (Array.isArray(data)) {
    return {
      users: data,
      summary: buildFallbackUserSummary(data),
    }
  }

  const users = Array.isArray(data?.users) ? data.users : []
  const summary: UserListSummary = data?.summary
    ? {
        total: data.summary.total ?? users.length,
        active: data.summary.active ?? users.filter((u) => u.is_active).length,
        inactive: data.summary.inactive ?? users.filter((u) => !u.is_active).length,
        role_counts: data.summary.role_counts ?? buildFallbackUserSummary(users).role_counts,
      }
    : buildFallbackUserSummary(users)

  return { users, summary }
}

export async function createUser(payload: CreateUserPayload): Promise<UserItem> {
  const res = await apiPost<UserItem | { user: UserItem } | ApiSuccessEnvelope<UserItem | { user: UserItem }>>(
    '/users',
    payload,
  )
  const { data } = unwrapEnvelope(res)
  if (data && typeof data === 'object' && 'user' in data && data.user) {
    return data.user
  }
  return data as UserItem
}

export async function updateUser(id: number, payload: UpdateUserPayload): Promise<UserItem> {
  const res = await apiPatch<UserItem | { user: UserItem } | ApiSuccessEnvelope<UserItem | { user: UserItem }>>(
    `/users/${id}`,
    payload,
  )
  const { data } = unwrapEnvelope(res)
  if (data && typeof data === 'object' && 'user' in data && data.user) {
    return data.user
  }
  return data as UserItem
}

export async function resetUserPassword(id: number, payload: ResetPasswordPayload): Promise<void> {
  await apiPost<unknown>(`/users/${id}/reset-password`, payload)
}

export async function changeOwnPassword(payload: ChangePasswordPayload): Promise<void> {
  await apiPost<unknown>('/auth/change-password', payload)
}
