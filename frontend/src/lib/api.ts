import { formatSmfLabel, SHORT_MONTH_LABELS } from '@/lib/format'
import type {
  ApiErrorEnvelope,
  ApiMeta,
  ApiSuccessEnvelope,
  AuthSessionResponse,
  BackendAuthUser,
  BackendCodingIdrgPayload,
  BackendCostAnalysisPayload,
  BackendD01Result,
  BackendD02MonthSeries,
  BackendD09Result,
  BackendD11Result,
  BackendD12Result,
  BackendDocumentationPayload,
  BackendDpjpQueriesPayload,
  BackendPendingAgingPayload,
  BackendSummaryPayload,
  ClaimDispute,
  ClaimPending,
  CodingAudit,
  CodingIdrgBundle,
  CostAnalysisBundle,
  CreateCodingAuditPayload,
  CreateDisputePayload,
  CreateDPJPQueryPayload,
  CreateIDRGParallelPayload,
  CreatePendingPayload,
  D01SummaryData,
  D02MonthlyPoint,
  D09CostGapData,
  D11LosReadmisiData,
  D12DocumentationData,
  DashboardFilter,
  DashboardSummaryBundle,
  DPJPQuery,
  DpjpQueriesBundle,
  HealthResponse,
  IDRGParallelCase,
  LoginRequest,
  MasterListItem,
  PendingAgingBundle,
  SystemSettingItem,
  SystemSettingsMap,
  UpdateDisputePayload,
  UpdateDPJPQueryPayload,
  UpdatePendingPayload,
  UserProfile,
  WatchlistData,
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
    const getNominal = (key: string): number => statuses[key]?.nominal ?? 0

    let submittedNominal = 0
    for (const [statusKey, bucket] of Object.entries(statuses)) {
      if (statusKey !== 'BELUM_KIRIM') {
        submittedNominal += bucket?.nominal ?? 0
      }
    }

    return {
      tahun: m.tahun,
      bulan: m.bulan,
      label: SHORT_MONTH_LABELS[(m.bulan - 1 + 12) % 12] ?? `Bln ${m.bulan}`,
      total_sep: m.total_sep ?? 0,
      layak_count: getCount('LAYAK'),
      pending_count: getCount('PENDING'),
      dispute_count: getCount('DISPUTE'),
      terkirim_count: getCount('TERKIRIM'),
      belum_kirim_count: getCount('BELUM_KIRIM'),
      tidak_layak_count: getCount('TIDAK_LAYAK'),
      total_tarif_diajukan: submittedNominal,
      total_nilai_disetujui: getNominal('LAYAK'),
    }
  })
}

function mapD01(raw: BackendD01Result, points: D02MonthlyPoint[]): D01SummaryData {
  const totalSep = raw.total_sep ?? 0
  const submittedSep = raw.submitted_sep ?? 0
  const belumKirimSep = Math.max(0, totalSep - submittedSep)
  const layakSep = points.reduce((acc, p) => acc + p.layak_count, 0)
  const disputeSep = points.reduce((acc, p) => acc + p.dispute_count, 0)

  return {
    total_sep: totalSep,
    total_sep_terkirim: submittedSep,
    total_sep_belum_kirim: belumKirimSep,
    total_sep_pending: raw.pending_sep ?? 0,
    total_sep_layak: layakSep,
    total_sep_dispute: disputeSep,
    total_tarif_diajukan: raw.total_tarif_diajukan ?? 0,
    total_nilai_disetujui: raw.total_nilai_disetujui ?? 0,
    rasio_persetujuan_pct: raw.rasio_persetujuan_pct ?? null,
    rasio_pending_pct: raw.rasio_pending_pct ?? null,
    rasio_pending_status: raw.rasio_pending_status ?? 'NO_DATA',
    akurasi_koding_tim_pct: raw.akurasi_koding_tim_pct ?? null,
    akurasi_koding_status: raw.akurasi_koding_status ?? 'NO_DATA',
    target_pending_pct: raw.target_pending_max_pct ?? 5,
    target_akurasi_koding_pct: raw.target_coding_acc_min_pct ?? 95,
  }
}

function mapD09(raw: BackendD09Result): D09CostGapData {
  const rows = Array.isArray(raw.by_smf) ? raw.by_smf : []
  return {
    total_sep: raw.total_sep ?? 0,
    total_tarif_inacbg: raw.total_tarif_inacbg ?? 0,
    total_biaya_riil_rs: raw.total_biaya_riil ?? 0,
    total_cost_gap: raw.total_cost_gap ?? 0,
    cost_coverage_ratio_pct: raw.cost_coverage_ratio_pct ?? null,
    cost_gap_per_kasus: raw.cost_gap_per_kasus ?? null,
    by_smf: rows.map((row) => ({
      smf_code: row.smf_code,
      smf_label: formatSmfLabel(row.smf_code),
      total_sep: row.total_sep ?? 0,
      total_tarif_inacbg: row.sum_tarif_inacbg ?? 0,
      total_biaya_riil_rs: row.sum_biaya_riil ?? 0,
      cost_gap: row.cost_gap ?? 0,
      cost_coverage_ratio_pct: row.cost_coverage_ratio_pct ?? null,
      cost_gap_per_kasus: row.cost_gap_per_kasus ?? null,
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
  const res = await apiGet<MasterListItem[] | ApiSuccessEnvelope<MasterListItem[]>>(
    '/master-lists',
    category ? { category } : undefined,
  )
  const { data } = unwrapEnvelope(res)
  return Array.isArray(data) ? data : []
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
    d09: mapD09(data.d09),
    d11: mapD11(data.d11),
    narrative: data.narrative ?? null,
    meta,
  }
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

export async function fetchPendingAging(filters: DashboardFilter): Promise<PendingAgingBundle> {
  const res = await apiGet<
    BackendPendingAgingPayload | ApiSuccessEnvelope<BackendPendingAgingPayload>
  >('/dashboard/pending-aging', buildFilterQuery(filters))
  const { data, meta } = unwrapEnvelope(res)
  return {
    d03: {
      total_pending_count: data.d03?.total_pending_count ?? 0,
      total_pending_nominal: data.d03?.total_pending_nominal ?? 0,
      overdue_pending_count: data.d03?.overdue_pending_count ?? 0,
      open_pending_count: data.d03?.open_pending_count ?? 0,
      by_category: Array.isArray(data.d03?.by_category) ? data.d03.by_category : [],
      top_causes: Array.isArray(data.d03?.top_causes) ? data.d03.top_causes : [],
      total_dispute_count: data.d03?.total_dispute_count ?? 0,
      open_dispute_over_60d_count: data.d03?.open_dispute_over_60d_count ?? 0,
    },
    d04: {
      total_unsent_count: data.d04?.total_unsent_count ?? 0,
      total_unsent_nominal: data.d04?.total_unsent_nominal ?? 0,
      over_60d_count: data.d04?.over_60d_count ?? 0,
      over_60d_nominal: data.d04?.over_60d_nominal ?? 0,
      buckets: Array.isArray(data.d04?.buckets) ? data.d04.buckets : [],
      by_smf: Array.isArray(data.d04?.by_smf) ? data.d04.by_smf : [],
    },
    narrative: data.narrative ?? null,
    meta,
  }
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
      sla_hours: data.d08?.sla_hours ?? 48,
      total_query: data.d08?.total_query ?? 0,
      terjawab_count: data.d08?.terjawab_count ?? 0,
      tepat_waktu_sla_count: data.d08?.tepat_waktu_sla_count ?? 0,
      kepatuhan_sla_pct: data.d08?.kepatuhan_sla_pct ?? null,
      rata_durasi_jam: data.d08?.rata_durasi_jam ?? null,
      terbuka_lewat_48j_count: data.d08?.terbuka_lewat_48j_count ?? 0,
      kode_berubah_count: data.d08?.kode_berubah_count ?? 0,
      by_dpjp: Array.isArray(data.d08?.by_dpjp) ? data.d08.by_dpjp : [],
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

export async function listDpjpQueries(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<DPJPQuery[]> {
  const res = await apiGet<unknown>('/dpjp-queries', query)
  return unwrapList<DPJPQuery>(res)
}

export async function createDpjpQuery(payload: CreateDPJPQueryPayload): Promise<DPJPQuery> {
  const res = await apiPost<DPJPQuery | ApiSuccessEnvelope<DPJPQuery>>('/dpjp-queries', payload)
  return unwrapEnvelope(res).data
}

export async function updateDpjpQuery(
  id: number,
  payload: UpdateDPJPQueryPayload,
): Promise<DPJPQuery> {
  const res = await apiPatch<DPJPQuery | ApiSuccessEnvelope<DPJPQuery>>(
    `/dpjp-queries/${id}`,
    payload,
  )
  return unwrapEnvelope(res).data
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

export async function listIdrgParallel(
  query?: Record<string, string | number | boolean | null | undefined>,
): Promise<IDRGParallelCase[]> {
  const res = await apiGet<unknown>('/idrg-parallel', query)
  return unwrapList<IDRGParallelCase>(res)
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
