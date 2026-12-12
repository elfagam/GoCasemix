import { formatSmfLabel, SHORT_MONTH_LABELS } from '@/lib/format'
import type {
  ApiErrorEnvelope,
  ApiMeta,
  ApiSuccessEnvelope,
  AuthSessionResponse,
  BackendAuthUser,
  BackendCostAnalysisPayload,
  BackendD01Result,
  BackendD02MonthSeries,
  BackendD09Result,
  BackendD11Result,
  BackendD12Result,
  BackendDocumentationPayload,
  BackendSummaryPayload,
  CostAnalysisBundle,
  D01SummaryData,
  D02MonthlyPoint,
  D09CostGapData,
  D11LosReadmisiData,
  D12DocumentationData,
  DashboardFilter,
  DashboardSummaryBundle,
  HealthResponse,
  LoginRequest,
  MasterListItem,
  SystemSettingItem,
  SystemSettingsMap,
  UserProfile,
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
