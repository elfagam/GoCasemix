/**
 * Core Domain Types — Casemix Data Hub (RSUD Prof. dr. H. Aloei Saboe)
 *
 * ZERO PII INVARIANT (CKL-026):
 * Never define patient-identifying fields (nama_pasien, nik, no_rkm_medis,
 * no_kartu, alamat, tgl_lahir, no_telp) in any frontend contract.
 * Monetary fields in IDR are integer numbers representing whole Rupiah (BIGINT).
 */

export type RoleCode =
  | 'ADMIN_IT'
  | 'DIREKSI'
  | 'KEPALA_PENJAMINAN'
  | 'KETUA_SMF'
  | 'KODER'
  | 'VERIFIKATOR'
  | 'KEUANGAN'

export type ClaimStatus =
  | 'BELUM_KIRIM'
  | 'TERKIRIM'
  | 'LAYAK'
  | 'PENDING'
  | 'DISPUTE'
  | 'TIDAK_LAYAK'

export type JenisRawat = 'RI' | 'RJ'

export type JenisRawatFilter = 'ALL' | JenisRawat

export type KelasRawat = 'KELAS_1' | 'KELAS_2' | 'KELAS_3' | 'NON_KELAS'

/**
 * D04 Aging buckets (calendar days, configurable via system_settings):
 * Default thresholds: 0-30 (HIJAU), 31-60 (KUNING), 61-120 (ORANYE),
 * 121-180 (MERAH), >180 (KEDALUWARSA).
 */
export type AgingBucket = 'HIJAU' | 'KUNING' | 'ORANYE' | 'MERAH' | 'KEDALUWARSA'

export type ReconciliationStatus = 'DRAFT' | 'VERIFIED_KEU' | 'APPROVED_CMX'

export type WatchlistSeverity = 'INFO' | 'WARNING' | 'CRITICAL'

export type NarrativeSeverity = 'OK' | 'WARNING' | 'CRITICAL'

export type MetricTargetStatus = 'ON_TARGET' | 'OFF_TARGET' | 'NO_DATA'

export type KpiTargetStatus = 'ON_TARGET' | 'BELOW_TARGET' | 'NEUTRAL'

export type TabRouteName =
  | 'ringkasan'
  | 'pending-umur'
  | 'koding-idrg'
  | 'query-dpjp'
  | 'biaya-rekonsiliasi'
  | 'audit-sdm'

export interface ApiMeta {
  generated_at: string
  enable_idrg: boolean
  smf_scope: string
}

export interface ApiSuccessEnvelope<T> {
  data: T
  meta?: ApiMeta
}

export interface ApiErrorDetail {
  code: string
  message: string
  details?: Record<string, unknown>
}

export interface ApiErrorEnvelope {
  error: ApiErrorDetail
}

export interface HealthResponse {
  status: 'ok' | 'degraded' | 'error' | string
  service?: string
  env?: string
  version?: string
  enable_idrg?: boolean
  timestamp?: string
  db_status?: string
  database?: string
}

/** Raw AuthUser returned by backend `/api/v1/auth/*` */
export interface BackendAuthUser {
  user_id?: number | string
  id?: number | string
  username: string
  full_name?: string
  display_name?: string
  role: RoleCode
  smf_code?: string | null
  kode_koder?: string | null
  enable_idrg?: boolean
  allowed_routes?: TabRouteName[]
}

/** Normalized UserProfile used across Vue stores & views */
export interface UserProfile {
  id: string
  username: string
  display_name: string
  role: RoleCode
  smf_code: string | null
  kode_koder: string | null
  enable_idrg: boolean
  permissions?: string[]
  allowed_routes?: TabRouteName[]
}

export interface LoginRequest {
  username: string
  password: string
}

export interface AuthSessionResponse {
  user: BackendAuthUser
  permissions?: string[]
  enable_idrg?: boolean
  csrf_token?: string
}

export interface DashboardFilter {
  tahun: number
  bulan: number | null
  jenis_rawat: JenisRawatFilter
  smf_code: string
}

export interface NarrativePayload {
  headline: string
  bullets: string[]
  severity: NarrativeSeverity
}

export interface SystemSettingItem {
  key: string
  value: string
  value_type: string
  category: string
  description: string
  updated_at: string
}

export interface SystemSettingsMap {
  d04_green_max_days?: number
  d04_yellow_max_days?: number
  d04_orange_max_days?: number
  d04_red_max_days?: number
  target_pending_ratio_max_pct?: number
  target_coding_accuracy_min_pct?: number
  target_resume_24h_min_pct?: number
  long_los_threshold_days?: number
  sla_dpjp_query_hours?: number
  payment_due_days_after_ba?: number
  [key: string]: number | string | boolean | undefined
}

export interface MasterListItem {
  category: string
  code: string
  label: string
  is_active: boolean
  sort_order?: number
}

// ---------------------------------------------------------------------------
// Backend Raw DTOs — Exact Mirror of Go JSON Tags (internal/metrics/*.go)
// ---------------------------------------------------------------------------

export interface BackendD01Result {
  total_sep: number
  submitted_sep: number
  pending_sep: number
  total_tarif_diajukan: number
  total_nilai_disetujui: number
  rasio_persetujuan_pct: number | null
  rasio_pending_pct: number | null
  rasio_pending_status: MetricTargetStatus
  akurasi_koding_tim_pct: number | null
  akurasi_koding_status: MetricTargetStatus
  target_pending_max_pct: number
  target_coding_acc_min_pct: number
}

export interface BackendD02StatusBucket {
  status: string
  count: number
  nominal: number
  proporsi_pct: number | null
}

export interface BackendD02MonthSeries {
  tahun: number
  bulan: number
  total_sep: number
  statuses: Record<string, BackendD02StatusBucket>
}

export interface BackendD02Result {
  months: BackendD02MonthSeries[]
}

export interface BackendSummaryPayload {
  d01: BackendD01Result
  d02: BackendD02Result
  narrative: NarrativePayload | null
}

export interface BackendD09GroupMetric {
  smf_code: string
  kelompok_kasus?: string
  total_sep: number
  sum_tarif_inacbg: number
  sum_biaya_riil: number
  cost_gap: number
  cost_coverage_ratio_pct: number | null
  cost_gap_per_kasus: number | null
}

export interface BackendD09Result {
  total_sep: number
  total_tarif_inacbg: number
  total_biaya_riil: number
  total_cost_gap: number
  cost_coverage_ratio_pct: number | null
  cost_gap_per_kasus: number | null
  by_smf: BackendD09GroupMetric[]
  by_case_group?: BackendD09GroupMetric[]
}

export interface BackendD11SMFMetric {
  smf_code: string
  total_ri: number
  alos: number | null
  count_los_panjang: number
  proporsi_los_panjang_pct: number | null
  count_readmisi_30_hari: number
  tingkat_readmisi_30_hari_pct: number | null
}

export interface BackendD11Result {
  long_los_threshold_days: number
  total_ri: number
  alos: number | null
  proporsi_los_panjang_pct: number | null
  tingkat_readmisi_30_hari_pct: number | null
  by_smf: BackendD11SMFMetric[]
}

export interface BackendCostAnalysisPayload {
  d09: BackendD09Result
  d11: BackendD11Result
  narrative: NarrativePayload | null
}

export interface BackendD12SMFMetric {
  smf_code: string
  resume_24h_count: number
  eligible_count: number
  kepatuhan_resume_24_jam_pct: number | null
  status: MetricTargetStatus
}

export interface BackendD12Result {
  target_min_pct: number
  resume_24h_count: number
  eligible_count: number
  kepatuhan_resume_24_jam_pct: number | null
  status: MetricTargetStatus
  by_smf: BackendD12SMFMetric[]
}

export interface BackendDocumentationPayload {
  d12: BackendD12Result
  narrative: NarrativePayload | null
}

// ---------------------------------------------------------------------------
// Normalized Frontend View Models (D01, D02, D09, D11, D12) — Zero PII
// ---------------------------------------------------------------------------

/** D01 — Ringkasan Kinerja Klaim JKN */
export interface D01SummaryData {
  total_sep: number
  total_sep_terkirim: number
  total_sep_belum_kirim: number
  total_sep_pending: number
  total_sep_layak: number
  total_sep_dispute: number
  total_tarif_diajukan: number
  total_nilai_disetujui: number
  rasio_persetujuan_pct: number | null
  rasio_pending_pct: number | null
  rasio_pending_status: MetricTargetStatus
  akurasi_koding_tim_pct: number | null
  akurasi_koding_status: MetricTargetStatus
  target_pending_pct: number
  target_akurasi_koding_pct: number
}

/** D02 — Tren Status Klaim Bulanan */
export interface D02MonthlyPoint {
  tahun: number
  bulan: number
  label: string
  total_sep: number
  layak_count: number
  pending_count: number
  dispute_count: number
  terkirim_count: number
  belum_kirim_count: number
  tidak_layak_count: number
  total_tarif_diajukan: number
  total_nilai_disetujui: number
}

export interface D02TrendData {
  tahun: number
  points: D02MonthlyPoint[]
}

export interface DashboardSummaryBundle {
  d01: D01SummaryData
  d02: D02TrendData
  narrative: NarrativePayload | null
  meta?: ApiMeta
}

/** D09 — Cost Gap per SMF & Kelompok Kasus */
export interface D09SmfCostRow {
  smf_code: string
  smf_label: string
  total_sep: number
  total_tarif_inacbg: number
  total_biaya_riil_rs: number
  cost_gap: number
  cost_coverage_ratio_pct: number | null
  cost_gap_per_kasus: number | null
}

export interface D09CostGapData {
  total_sep: number
  total_tarif_inacbg: number
  total_biaya_riil_rs: number
  total_cost_gap: number
  cost_coverage_ratio_pct: number | null
  cost_gap_per_kasus: number | null
  by_smf: D09SmfCostRow[]
}

/** D11 — ALOS, LOS Panjang (> 10 Hari) & Readmisi <= 30 Hari (RI) */
export interface D11SmfLosRow {
  smf_code: string
  smf_label: string
  total_ri: number
  alos: number | null
  long_los_count: number
  proporsi_los_panjang_pct: number | null
  readmisi_30_count: number
  tingkat_readmisi_30_pct: number | null
}

export interface D11LosReadmisiData {
  total_ri: number
  long_los_threshold_days: number
  alos: number | null
  long_los_count: number
  proporsi_los_panjang_pct: number | null
  readmisi_30_count: number
  tingkat_readmisi_30_pct: number | null
  by_smf: D11SmfLosRow[]
}

export interface CostAnalysisBundle {
  d09: D09CostGapData
  d11: D11LosReadmisiData
  narrative: NarrativePayload | null
  meta?: ApiMeta
}

/** D12 — Kelengkapan & Ketepatan Resume Medis RI <= 24 Jam */
export interface D12SmfResumeRow {
  smf_code: string
  smf_label: string
  total_ri: number
  resume_tepat_24_jam: number
  resume_terlambat: number
  kepatuhan_pct: number | null
  status: MetricTargetStatus
}

export interface D12DocumentationData {
  total_ri: number
  resume_tepat_24_jam: number
  resume_terlambat: number
  kepatuhan_resume_24_jam_pct: number | null
  target_kepatuhan_pct: number
  status: MetricTargetStatus
  by_smf: D12SmfResumeRow[]
  narrative: NarrativePayload | null
  meta?: ApiMeta
}

export interface ClaimSummary {
  no_sep: string
  tgl_pulang: string
  jenis_rawat: JenisRawat
  smf_code: string
  kelas_rawat: KelasRawat
  kode_dpjp: string
  kode_koder: string | null
  status_klaim: ClaimStatus
  biaya_riil_rs: number
  tarif_inacbg: number | null
  nilai_disetujui: number | null
  los_hari: number
  is_resume_24_jam: boolean | null
  is_readmisi_30_hari: boolean
  idrg_code: string | null
  severity_idrg: number | null
  tarif_idrg_simulasi: number | null
}
