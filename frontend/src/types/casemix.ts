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
  | 'SPI'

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
  | 'users'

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
  idrg_guideline_version?: string
  idrg_guideline_updated_at?: string
  idrg_guideline_notes?: string
  [key: string]: number | string | boolean | undefined
}

export interface MasterListItem {
  category?: string
  list_type?: string
  code: string
  label: string
  is_active?: boolean
  sort_order?: number
}

// ---------------------------------------------------------------------------
// Backend Raw DTOs — Exact Mirror of Go JSON Tags (internal/metrics/*.go)
// ---------------------------------------------------------------------------

export interface BackendD01Result {
  total_sep: number
  submitted_sep: number
  pending_sep: number
  ever_pending_sep: number
  ever_pending_pct: number | null
  ever_pending_status: MetricTargetStatus
  pending_nominal: number
  pending_nominal_count: number
  submitted_amount_count: number
  total_tarif_diajukan: number
  total_nilai_disetujui: number
  rasio_persetujuan_pct: number | null
  rasio_pending_pct: number | null
  rasio_pending_status: MetricTargetStatus
  akurasi_koding_tim_pct: number | null
  akurasi_koding_status: MetricTargetStatus
  target_pending_max_pct: number
  target_coding_acc_min_pct: number
  audit_sampel: number
  audit_benar: number
  inpatient_count: number
  resume_eligible: number
  resume_on_time: number
  resume_pct: number | null
  resume_status: MetricTargetStatus
  target_resume_min_pct: number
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
  submitted_sep: number
  submitted_amount_count: number
  submitted_nominal: number
  approved_nominal: number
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
  ever_pending_sep: number
  ever_pending_pct: number | null
  ever_pending_status: MetricTargetStatus
  pending_nominal: number
  pending_nominal_count: number
  submitted_amount_count: number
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
  audit_sampel: number
  audit_benar: number
  inpatient_count: number
  resume_eligible: number
  resume_on_time: number
  resume_pct: number | null
  resume_status: MetricTargetStatus
  target_resume_min_pct: number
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
  submitted_sep: number
  submitted_amount_count: number
  total_tarif_diajukan: number | null
  total_nilai_disetujui: number | null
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

// ---------------------------------------------------------------------------
// Wave 2 Analytics DTOs (D03, D04, D05, D06, D07, D08, Watchlist) — Zero PII
// Exact 1:1 mirror of Phase 2 Backend API contracts
// ---------------------------------------------------------------------------

/** D03 — Klaim Pending per Kategori/Penyebab & Ringkasan Dispute */
export type PendingKategori = 'ADMINISTRASI' | 'KODING' | 'MEDIS'

export type PendingJenis =
  | 'KEKURANGAN_DOKUMEN'
  | 'DIAGNOSIS'
  | 'PROSEDUR'
  | 'ADMINISTRASI'
  | 'BEDA_TAFSIR'

export type PendingSumberPenyebab = 'INTERNAL' | 'EKSTERNAL'

export type PendingTitikPencegahan =
  | 'CEK_KELENGKAPAN_BERKAS'
  | 'PEMILIHAN_DIAGNOSIS'
  | 'QUERY_DPJP'
  | 'KESEPAKATAN_TIM'
  | 'INPUT_SISTEM'
  | 'LAINNYA'

export type PendingHasil =
  | 'TERBUKA'
  | 'LAYAK_PENUH'
  | 'LAYAK_SEBAGIAN'
  | 'DISPUTE'
  | 'TIDAK_LAYAK'

export type DisputeTingkat = 'TKMKB_CABANG' | 'TKMKB_PROVINSI' | 'TKMKB_PUSAT' | 'KEMENKES'

export type DisputeStatus =
  | 'PROSES'
  | 'DISETUJUI_PENUH'
  | 'DISETUJUI_SEBAGIAN'
  | 'DITOLAK'
  | 'DICABUT'

export type SeverityLevel = '0' | 'I' | 'II' | 'III'

export type PenyebabBedaIDRG = 'D' | 'S' | 'A'

export interface D03CategoryMetric {
  kategori: PendingKategori | string
  count: number
  nominal: number
  overdue_count: number
}

export interface D03TopCause {
  penyebab: string
  count: number
  nominal: number
}

export interface D03TitikPencegahanMetric {
  titik_pencegahan: PendingTitikPencegahan | string
  count: number
  nominal: number
}

export interface D03SumberPenyebabMetric {
  sumber_penyebab: PendingSumberPenyebab | string
  count: number
  nominal: number
}

export interface D03JenisPendingMetric {
  jenis_pending: PendingJenis | string
  count: number
  nominal: number
}

export interface D03Result {
  as_of_date: string
  total_pending_count: number
  total_pending_nominal: number
  pending_without_nominal_count: number
  overdue_pending_count: number
  open_pending_count: number
  by_category: D03CategoryMetric[]
  top_causes: D03TopCause[]
  by_titik_pencegahan?: D03TitikPencegahanMetric[]
  by_sumber_penyebab?: D03SumberPenyebabMetric[]
  by_jenis_pending?: D03JenisPendingMetric[]
  avg_lama_penyelesaian_hari?: number | null
  total_dispute_count: number
  open_dispute_over_60d_count: number
}

export interface D03RegistrationCoverage {
  pending_sep: number
  without_register_sep: number
}

/** D04 — Umur Klaim Belum Terkirim (5 Bucket Warna) */
export interface D04BucketMetric {
  bucket: AgingBucket
  label: string
  min_days: number
  max_days: number | null
  count: number
  nominal: number
}

export interface D04SMFMetric {
  smf_code: string
  count: number
  nominal: number
  over_60d_count: number
}

export interface D04Result {
  as_of_date: string
  future_discharge_count: number
  risk_after_days: number
  total_unsent_count: number
  total_unsent_nominal: number
  over_60d_count: number
  over_60d_nominal: number
  buckets: D04BucketMetric[]
  by_smf: D04SMFMetric[]
}

export type D04BPJSFilter = '' | 'RECORDED' | 'UNMATCHED'

export interface D04ClaimDetail {
  no_sep: string
  tgl_pulang: string
  jenis_rawat: string
  smf_code: string
  status_klaim: ClaimStatus
  nilai_disetujui: number
  tgl_verifikasi_bpjs: string | null
  vklaim_synced_at: string | null
}

export interface D04DetailPage {
  items: D04ClaimDetail[]
  recorded: number
  unmatched: number
  page: number
  page_size: number
}

export interface BackendPendingAgingPayload {
  d03: D03Result
  d03_registration_coverage?: D03RegistrationCoverage
  d04: D04Result
  narrative: NarrativePayload | null
  pending_calendar: PendingCalendar
}

export interface PendingAgingBundle {
  d03: D03Result
  d03_registration_coverage: D03RegistrationCoverage | null
  d04: D04Result
  narrative: NarrativePayload | null
  pending_calendar: PendingCalendar
  meta?: ApiMeta
}

export interface PendingCalendar {
  administration_days: number
  medical_days: number
  review_days: number
  holiday_count: number | null
}

export interface D04Snapshot {
  captured_at: string
  d04: D04Result
}

/** D05 — Akurasi Koding per Koder */
export interface D05KoderMetric {
  kode_koder: string
  smf_code: string
  sampel: number
  benar: number
  salah_berdampak_tarif: number
  akurasi_pct: number | null
  status: MetricTargetStatus
}

export interface D05Result {
  target_min_pct: number
  total_sampel: number
  total_benar: number
  salah_berdampak_tarif: number
  akurasi_koding_tim_pct: number | null
  status: MetricTargetStatus
  by_koder: D05KoderMetric[]
}

/** D06 — Simulasi Tarif iDRG vs INA-CBG */
export interface D06SMFMetric {
  smf_code: string
  paralel_count: number
  sum_tarif_inacbg_paralel: number
  sum_tarif_idrg_simulasi: number
  selisih_tarif_idrg: number | null
  dampak_persentase_pct: number | null
}

export interface D06Result {
  enable_idrg: boolean
  paralel_count: number
  total_sep: number
  sum_tarif_inacbg_paralel: number
  sum_tarif_idrg_simulasi: number
  selisih_tarif_idrg: number | null
  dampak_persentase_pct: number | null
  by_smf: D06SMFMetric[]
}

/** D07 — Distribusi Severity & Deteksi Severity Drop */
export interface D07MatrixCell {
  severity_inacbg: SeverityLevel | string
  severity_idrg: SeverityLevel | string
  count: number
}

export interface D07Result {
  enable_idrg: boolean
  total_paralel: number
  severity_drop_count: number
  severity_drop_pct: number | null
  matrix: D07MatrixCell[]
}

export interface BackendCodingIdrgPayload {
  enable_idrg: boolean
  d05: D05Result
  d06: D06Result
  d07: D07Result
  narrative: NarrativePayload | null
}

export interface CodingIdrgBundle {
  enable_idrg: boolean
  d05: D05Result
  d06: D06Result
  d07: D07Result
  narrative: NarrativePayload | null
  meta?: ApiMeta
}

/** D08 — Ketepatan Respons Query DPJP <= 48 Jam */
export interface D08DPJPMetric {
  kode_dpjp: string
  smf_code: string
  total_query: number
  terjawab_count: number
  kepatuhan_sla_pct: number | null
  rata_durasi_jam: number | null
  terbuka_lewat_48j_count: number
}

export type DPJPQueryFormat =
  | 'FORMAT_A_TIDAK_SPESIFIK'
  | 'FORMAT_B_TEMUAN_TANPA_DIAGNOSIS'
  | 'FORMAT_C_BERTENTANGAN'

export interface D08FormatMetric {
  format_query: DPJPQueryFormat | string
  count: number
}

export interface D08Result {
  backlog_as_of: string
  open_backlog_count: number
  sla_hours: number
  total_query: number
  terjawab_count: number
  tepat_waktu_sla_count: number
  kepatuhan_sla_pct: number | null
  rata_durasi_jam: number | null
  terbuka_lewat_48j_count: number
  kode_berubah_count: number
  by_dpjp: D08DPJPMetric[]
  by_format?: D08FormatMetric[]
}

export interface BackendDpjpQueriesPayload {
  d08: D08Result
  narrative: NarrativePayload | null
}

export interface DpjpQueriesBundle {
  d08: D08Result
  narrative: NarrativePayload | null
  meta?: ApiMeta
}

/** Watchlist Prioritas (Ringkasan Eksekutif) */
export type WatchlistItemSeverity = 'CRITICAL' | 'WARNING' | 'OK'

export interface WatchlistItem {
  rule_code: string
  title: string
  severity: WatchlistItemSeverity
  metric_value: number
  threshold_value: number
  unit: string
  description: string
  action_tab: TabRouteName | string
}

export interface WatchlistData {
  total_critical: number
  total_warning: number
  items: WatchlistItem[]
  meta?: ApiMeta
}

// ---------------------------------------------------------------------------
// Operational CRUD Entities (Phase 2 — 100% Zero PII)
// ---------------------------------------------------------------------------

export interface ClaimPending {
  id: number
  no_sep: string
  tgl_umpan_balik: string
  kategori: PendingKategori
  penyebab: string
  unit_asal: string
  nilai_klaim: number | null
  pic_user_id?: number | null
  pic_name: string
  tenggat_internal: string
  tenggat_telaah_dpjp?: string | null
  tgl_selesai?: string | null
  hasil: PendingHasil
  catatan?: string | null
  jenis_pending?: PendingJenis | null
  sumber_penyebab?: PendingSumberPenyebab | null
  titik_pencegahan?: PendingTitikPencegahan | null
  pelajaran_untuk_tim?: string | null
  lama_penyelesaian_hari?: number | null
  is_overdue?: boolean
  created_at?: string
  updated_at?: string
}

export interface PendingClaimOption {
  no_sep: string
  tgl_pulang: string
  jenis_rawat: 'RI' | 'RJ'
  smf_code: string
  status_klaim: string
  nilai_diajukan: number | null
}

export interface CreatePendingPayload {
  no_sep: string
  tgl_umpan_balik: string
  kategori: PendingKategori
  penyebab: string
  unit_asal: string
  nilai_klaim?: number
  pic_user_id?: number
  pic_name: string
  catatan?: string
  jenis_pending?: PendingJenis | null
  sumber_penyebab?: PendingSumberPenyebab | null
  titik_pencegahan?: PendingTitikPencegahan | null
  pelajaran_untuk_tim?: string
}

export interface UpdatePendingPayload {
  hasil?: PendingHasil
  tgl_selesai?: string | null
  penyebab?: string
  unit_asal?: string
  pic_name?: string
  catatan?: string
  jenis_pending?: PendingJenis | null
  sumber_penyebab?: PendingSumberPenyebab | null
  titik_pencegahan?: PendingTitikPencegahan | null
  pelajaran_untuk_tim?: string | null
}

export interface XlsxRowError {
  row: number
  message: string
}

export interface XlsxImportResult {
  imported: number
  skipped: number
  pii_columns_stripped: string[]
  row_errors: XlsxRowError[]
}

export interface ClaimDispute {
  id: number
  no_sep?: string | null
  tgl_ajukan: string
  pokok_perbedaan: string
  smf_code: string
  jumlah_kasus: number
  nilai_diajukan: number
  tingkat: DisputeTingkat
  status: DisputeStatus
  nilai_disetujui: number
  tgl_keputusan?: string | null
  created_at?: string
  updated_at?: string
}

export interface CreateDisputePayload {
  no_sep?: string
  tgl_ajukan: string
  pokok_perbedaan: string
  smf_code: string
  jumlah_kasus: number
  nilai_diajukan: number
  tingkat: DisputeTingkat
}

export interface UpdateDisputePayload {
  status?: DisputeStatus
  nilai_disetujui?: number
  tgl_keputusan?: string | null
  tingkat?: DisputeTingkat
}

export interface DPJPQuery {
  id: number
  no_sep: string
  waktu_query: string
  smf_code: string
  kode_dpjp: string
  isu: string
  format_query?: DPJPQueryFormat | null
  fakta_klinis?: string | null
  opsi_jawaban?: string[] | null
  jawaban_dpjp?: string | null
  etika_netral_confirmed?: boolean
  ethics_warnings?: string[]
  waktu_jawab?: string | null
  kode_berubah?: boolean | null
  durasi_jam?: number | null
  tepat_waktu_48j?: boolean | null
  outside_period?: boolean
  created_at?: string
  updated_at?: string
}

export interface CreateDPJPQueryPayload {
  no_sep: string
  waktu_query: string
  smf_code: string
  kode_dpjp: string
  isu: string
  format_query?: DPJPQueryFormat | null
  fakta_klinis?: string | null
  opsi_jawaban?: string[]
  etika_netral_confirmed?: boolean
}

export interface UpdateDPJPQueryPayload {
  waktu_jawab: string
  kode_berubah: boolean
  jawaban_dpjp?: string | null
}

export interface CodingAudit {
  id: number
  tahun: number
  bulan: number
  kode_koder: string
  smf_code: string
  sampel: number
  benar: number
  salah_berdampak_tarif: number
  kesalahan_utama?: string | null
  created_at?: string
  updated_at?: string
}

export interface CreateCodingAuditPayload {
  tahun: number
  bulan: number
  kode_koder: string
  smf_code: string
  sampel: number
  benar: number
  salah_berdampak_tarif: number
  kesalahan_utama?: string
}

export interface IDRGParallelCase {
  id: number
  no_sep: string
  idrg_code: string
  severity_idrg: SeverityLevel
  tarif_idrg_simulasi: number
  penyebab_beda?: PenyebabBedaIDRG | null
  catatan?: string | null
  created_at?: string
  updated_at?: string
}

export interface CreateIDRGParallelPayload {
  no_sep: string
  idrg_code: string
  severity_idrg: SeverityLevel
  tarif_idrg_simulasi: number
  penyebab_beda?: PenyebabBedaIDRG | null
  catatan?: string
}

/** Modul A — Kit Self-Audit 8 Butir Pre-Submit (Non-Punitif, Zero PII) */
export type SelfAuditAnswer = 'YA' | 'TIDAK' | 'NA'

export type SelfAuditStatus =
  | 'DRAFT'
  | 'PERLU_PERBAIKAN'
  | 'SIAP_KIRIM'
  | 'PERLU_REVISI'
  | 'SELESAI_REVISI'

export type SelfAuditCheckKey =
  | 'cek_du_konsisten'
  | 'cek_ds_berbukti'
  | 'cek_ds_tidak_terlewat'
  | 'cek_spesifik_query'
  | 'cek_kamus_im_benar'
  | 'cek_prosedur_sesuai'
  | 'cek_berkas_lengkap'
  | 'cek_grouper_wajar'

export interface CodingSelfAudit {
  id: number
  no_sep: string
  tgl_audit: string
  tahun?: number
  bulan?: number
  smf_code: string
  kode_koder: string
  auditor_name?: string | null
  cek_du_konsisten: SelfAuditAnswer
  cek_ds_berbukti: SelfAuditAnswer
  cek_ds_tidak_terlewat: SelfAuditAnswer
  cek_spesifik_query: SelfAuditAnswer
  cek_kamus_im_benar: SelfAuditAnswer
  cek_prosedur_sesuai: SelfAuditAnswer
  cek_berkas_lengkap: SelfAuditAnswer
  cek_grouper_wajar: SelfAuditAnswer
  jumlah_temuan: number
  catatan_pembelajaran?: string | null
  status_pre_submit: SelfAuditStatus
  audited_by?: number | null
  created_at?: string
  updated_at?: string
}

export interface CreateSelfAuditPayload {
  no_sep: string
  tgl_audit: string
  smf_code?: string
  kode_koder: string
  auditor_name?: string | null
  cek_du_konsisten: SelfAuditAnswer
  cek_ds_berbukti: SelfAuditAnswer
  cek_ds_tidak_terlewat: SelfAuditAnswer
  cek_spesifik_query: SelfAuditAnswer
  cek_kamus_im_benar: SelfAuditAnswer
  cek_prosedur_sesuai: SelfAuditAnswer
  cek_berkas_lengkap: SelfAuditAnswer
  cek_grouper_wajar: SelfAuditAnswer
  catatan_pembelajaran?: string | null
  status_pre_submit?: SelfAuditStatus
}

export interface UpdateSelfAuditPayload {
  no_sep?: string
  tgl_audit?: string
  smf_code?: string
  kode_koder?: string
  auditor_name?: string | null
  cek_du_konsisten?: SelfAuditAnswer
  cek_ds_berbukti?: SelfAuditAnswer
  cek_ds_tidak_terlewat?: SelfAuditAnswer
  cek_spesifik_query?: SelfAuditAnswer
  cek_kamus_im_benar?: SelfAuditAnswer
  cek_prosedur_sesuai?: SelfAuditAnswer
  cek_berkas_lengkap?: SelfAuditAnswer
  cek_grouper_wajar?: SelfAuditAnswer
  catatan_pembelajaran?: string | null
  status_pre_submit?: SelfAuditStatus
}

export interface SelfAuditCategoryMetric {
  item_key: SelfAuditCheckKey | string
  label: string
  temuan_count: number
  checked_count: number
  temuan_pct: number | null
}

export interface SelfAuditKoderMetric {
  kode_koder: string
  total_berkas: number
  zero_finding_count: number
  zero_finding_pct: number | null
  total_temuan: number
  rata_temuan_per_berkas: number | null
}

export interface SelfAuditSummary {
  total_berkas: number
  siap_kirim_count: number
  perlu_perbaikan_count: number
  zero_finding_count: number
  zero_finding_pct: number | null
  total_temuan: number
  rata_temuan_per_berkas: number | null
  by_category: SelfAuditCategoryMetric[]
  by_koder: SelfAuditKoderMetric[]
}

/** Modul D — Daftar Periksa Kelengkapan Berkas RI Pre-Koding (Bonus 4 -> D12, Zero PII) */
export type RIChecklistItemValue = 'ADA' | 'KURANG' | 'NA'

export type RIChecklistSpecialCategory =
  | 'B1_BEDAH'
  | 'B2_PERSALINAN'
  | 'B3_INTENSIF_LOS_PANJANG'

export type RIChecklistStatus = 'LENGKAP' | 'KURANG' | 'BELUM_DIPERIKSA'

export interface RIChecklistClaimOption {
  no_sep: string
  smf_code: string
  tgl_pulang: string
  los_hari: number
  kelompok_kasus?: string
  is_resume_24_jam: boolean | null
  resume_signed_at: string | null
  checklist_id?: number
}

export interface RIDocumentChecklist {
  id: number
  no_sep: string
  smf_code: string
  ruangan_jenis_kasus?: string | null
  kelompok_kasus?: string | null
  tgl_pulang?: string | null
  tgl_periksa: string
  tahun?: number
  bulan?: number
  diperiksa_oleh?: string | null
  checked_by?: number | null
  bagian_a_items: Record<string, RIChecklistItemValue>
  kategori_khusus: RIChecklistSpecialCategory[]
  bagian_b_items: Record<string, RIChecklistItemValue>
  jumlah_kurang: number
  status_berkas: RIChecklistStatus
  unit_tujuan_kembali?: string | null
  tgl_dikembalikan?: string | null
  tgl_kembali_lengkap?: string | null
  lama_kembali_hari?: number | null
  catatan?: string | null
  created_at?: string
  updated_at?: string
}

export interface CreateRIChecklistPayload {
  no_sep: string
  smf_code?: string
  ruangan_jenis_kasus?: string | null
  tgl_pulang?: string | null
  tgl_periksa: string
  diperiksa_oleh?: string | null
  bagian_a_items: Record<string, RIChecklistItemValue>
  kategori_khusus: RIChecklistSpecialCategory[]
  bagian_b_items: Record<string, RIChecklistItemValue>
  status_berkas?: RIChecklistStatus
  unit_tujuan_kembali?: string | null
  tgl_dikembalikan?: string | null
  tgl_kembali_lengkap?: string | null
  catatan?: string | null
}

export interface UpdateRIChecklistPayload {
  no_sep?: string
  smf_code?: string
  ruangan_jenis_kasus?: string | null
  tgl_pulang?: string | null
  tgl_periksa?: string
  diperiksa_oleh?: string | null
  bagian_a_items?: Record<string, RIChecklistItemValue>
  kategori_khusus?: RIChecklistSpecialCategory[]
  bagian_b_items?: Record<string, RIChecklistItemValue>
  status_berkas?: RIChecklistStatus
  unit_tujuan_kembali?: string | null
  tgl_dikembalikan?: string | null
  tgl_kembali_lengkap?: string | null
  catatan?: string | null
}

export interface RIChecklistMissingItemMetric {
  item_key: string
  label: string
  section: 'A' | 'B1' | 'B2' | 'B3' | string
  kurang_count: number
  checked_count: number
  kurang_pct: number | null
}

export interface RIChecklistSummary {
  total_checked: number
  lengkap_count: number
  kurang_count: number
  belum_diperiksa_count: number
  kelengkapan_pct: number | null
  avg_lama_kembali_hari: number | null
  by_missing_item: RIChecklistMissingItemMetric[]
}

// ---------------------------------------------------------------------------
// Wave 3 Analytics & Operational DTOs (D10, D13, D14) — 100% Zero PII
// Exact 1:1 mirror of Phase 3 Backend API contracts
// ---------------------------------------------------------------------------

/** D10 — Rekonsiliasi & Piutang Klaim */
export type D10PaymentStatus = 'MENUNGGU_BA' | 'BELUM_JATUH_TEMPO' | 'LEWAT_JATUH_TEMPO' | 'LUNAS'

export interface D10PeriodMetric {
  id: number
  tahun: number
  bulan: number
  status: ReconciliationStatus
  tgl_kirim: string | null
  tgl_ba: string | null
  tgl_jatuh_tempo: string | null
  tgl_bayar: string | null
  total_diajukan: number
  total_disetujui_ba: number
  total_dibayar: number
  selisih_ba: number
  piutang: number
  kelebihan_bayar: number
  status_jatuh_tempo: D10PaymentStatus
  hari_terlambat: number
  is_overdue: boolean
  penjelasan_selisih: string | null
}

export interface D10Result {
  total_diajukan: number
  total_disetujui_ba: number
  total_dibayar: number
  total_selisih_ba: number
  total_piutang: number
  menunggu_ba_count: number
  menunggu_ba_nominal: number
  belum_jatuh_tempo_nominal: number
  total_kelebihan_bayar: number
  overdue_piutang_count: number
  overdue_piutang_nominal: number
  rasio_realisasi_bayar_pct: number | null
  periods: D10PeriodMetric[]
}

export interface BackendReconciliationDashboardPayload {
  d10: D10Result
  narrative: NarrativePayload | null
}

export interface ReconciliationDashboardBundle {
  d10: D10Result
  narrative: NarrativePayload | null
  meta?: ApiMeta
}

export interface ReconciliationItem {
  id?: number
  reconciliation_id?: number
  jenis_rawat: JenisRawat
  nomor_ba?: string | null
  jumlah_berkas: number
  nilai_diajukan: number
  nilai_disetujui_ba: number
  nilai_dibayar: number
  penjelasan_selisih?: string | null
}

export interface ReconciliationRecord {
  id: number
  tahun: number
  bulan?: number
  bulan_pelayanan?: number
  status: ReconciliationStatus
  total_diajukan: number
  total_disetujui_ba: number
  total_dibayar: number
  selisih_ba?: number
  piutang?: number
  is_overdue?: boolean
  tgl_kirim?: string | null
  tgl_ba?: string | null
  tgl_jatuh_tempo?: string | null
  tgl_bayar?: string | null
  penjelasan_selisih?: string | null
  verified_keu_by?: number | null
  verified_keu_at?: string | null
  approved_cmx_by?: number | null
  approved_cmx_at?: string | null
  items?: ReconciliationItem[]
  created_at?: string
  updated_at?: string
}

export interface ReconciliationDraftItemInput {
  id?: number
  jenis_rawat: JenisRawat
  nomor_ba?: string
  jumlah_berkas?: number
  nilai_diajukan: number
  nilai_disetujui_ba: number
  penjelasan_selisih?: string
}

export interface UpsertReconciliationPayload {
  tahun: number
  bulan_pelayanan: number
  bulan?: number
  tgl_kirim?: string | null
  tgl_ba?: string | null
  penjelasan_selisih?: string
  total_diajukan?: number
  total_disetujui_ba?: number
  items?: ReconciliationDraftItemInput[]
}

export interface KeuanganItemPaymentInput {
  id?: number
  jenis_rawat: JenisRawat
  nilai_dibayar: number
}

export interface KeuanganInputPayload {
  tgl_bayar: string | null
  total_dibayar?: number
  nilai_dibayar?: number
  items?: KeuanganItemPaymentInput[]
}

export interface ReopenReconciliationPayload {
  reason: string
}

/** D13 — Temuan Audit & Sinyal Potensi Kecurangan */
export type AuditFindingSumber = 'INTERNAL' | 'BPJS' | 'SPI' | 'RED_FLAG'

export type AuditFindingKategori =
  | 'KODING'
  | 'ADMINISTRASI'
  | 'DOKUMENTASI'
  | 'SINYAL_FRAUD'
  | 'KEUANGAN'

export type AuditFindingStatus = 'TERBUKA' | 'PROSES' | 'SELESAI' | 'ESKALASI'

export interface D13SumberMetric {
  sumber: string
  total: number
  terbuka: number
  nilai_dampak_terbuka: number
}

export interface D13Result {
  total_temuan: number
  terbuka_count: number
  selesai_count: number
  lewat_tenggat_count: number
  peringatan_dini_count: number
  total_nilai_dampak_terbuka: number
  by_sumber: D13SumberMetric[]
}

export interface AuditFinding {
  id: number
  kode_temuan: string
  tanggal: string
  sumber: AuditFindingSumber | string
  temuan: string
  kategori: AuditFindingKategori | string
  nilai_dampak: number
  pic: string
  tenggat: string
  status: AuditFindingStatus
  tgl_selesai?: string | null
  is_overdue?: boolean
  created_at?: string
  updated_at?: string
}

export interface CreateAuditFindingPayload {
  kode_temuan: string
  tanggal: string
  sumber: AuditFindingSumber | string
  temuan: string
  kategori: AuditFindingKategori
  nilai_dampak: number
  pic: string
  tenggat: string
  status?: AuditFindingStatus
}

export interface UpdateAuditFindingPayload {
  status?: AuditFindingStatus
  tgl_selesai?: string | null
  pic?: string
  tenggat?: string
  nilai_dampak?: number
  temuan?: string
}

/** D14 — Produktivitas & Beban Kerja Koder */
export type CoderJenjang = 'JUNIOR' | 'MADYA' | 'SENIOR' | 'KOORDINATOR'

export interface D14KoderMetric {
  kode_koder: string
  jenjang: string
  hari_kerja: number
  berkas_ri: number
  berkas_rj: number
  total_berkas: number
  pending_dijawab: number
  jam_lembur: number
  rata_berkas_ri_per_hari: number | null
  rata_berkas_rj_per_hari: number | null
  rata_total_berkas_per_hari: number | null
}

export interface D14Result {
  total_koder: number
  total_berkas_ri: number
  total_berkas_rj: number
  total_berkas: number
  total_pending_dijawab: number
  total_jam_lembur: number
  rata_berkas_per_hari_tim: number | null
  by_koder: D14KoderMetric[]
}

export interface CoderWorkload {
  id: number
  tahun: number
  bulan: number
  kode_koder: string
  jenjang: CoderJenjang | string
  hari_kerja: number
  berkas_ri: number
  berkas_rj: number
  pending_dijawab: number
  jam_lembur: number
  created_at?: string
  updated_at?: string
}

export interface CreateCoderWorkloadPayload {
  tahun: number
  bulan: number
  kode_koder: string
  jenjang: CoderJenjang
  hari_kerja: number
  berkas_ri: number
  berkas_rj: number
  pending_dijawab: number
  jam_lembur: number
}

export interface BackendAuditHrPayload {
  d13: D13Result
  d14: D14Result
  narrative: NarrativePayload | null
}

export interface AuditHrBundle {
  d13: D13Result
  d14: D14Result
  narrative: NarrativePayload | null
  meta?: ApiMeta
}

// ---------------------------------------------------------------------------
// User Management & Self-Service Password DTOs (Zero PII, Zero password_hash)
// ---------------------------------------------------------------------------

export interface UserItem {
  id: number
  username: string
  full_name: string
  employee_code: string | null
  role_code: RoleCode
  smf_code: string | null
  kode_koder: string | null
  is_active: boolean
  frm024_ref: string | null
  last_login_at: string | null
  last_access_review_at: string | null
  created_at: string
  updated_at: string
}

export type ManagedUser = UserItem

export interface UserListSummary {
  total: number
  active: number
  inactive: number
  role_counts: Record<string, number>
}

export interface UserListResponse {
  users: UserItem[]
  summary: UserListSummary
}

export interface UserListFilter {
  search?: string
  role_code?: RoleCode | ''
  is_active?: boolean | ''
}

export interface CreateUserPayload {
  username: string
  full_name: string
  password: string
  role_code: RoleCode
  employee_code?: string | null
  smf_code?: string | null
  kode_koder?: string | null
  frm024_ref?: string | null
  is_active?: boolean
}

export interface UpdateUserPayload {
  full_name?: string
  employee_code?: string | null
  role_code?: RoleCode
  smf_code?: string | null
  kode_koder?: string | null
  is_active?: boolean
  frm024_ref?: string | null
  last_access_review_at?: string | null
}

export interface ResetPasswordPayload {
  new_password: string
}

export interface ChangePasswordPayload {
  current_password: string
  new_password: string
}
