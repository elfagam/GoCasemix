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

export type KelasRawat = 'KELAS_1' | 'KELAS_2' | 'KELAS_3' | 'NON_KELAS'

/**
 * D04 Aging buckets (calendar days, configurable via system_settings):
 * Default thresholds: 0-30 (HIJAU), 31-60 (KUNING), 61-120 (ORANYE),
 * 121-180 (MERAH), >180 (KEDALUWARSA).
 */
export type AgingBucket = 'HIJAU' | 'KUNING' | 'ORANYE' | 'MERAH' | 'KEDALUWARSA'

export type ReconciliationStatus = 'DRAFT' | 'VERIFIED_KEU' | 'APPROVED_CMX'

export type WatchlistSeverity = 'INFO' | 'WARNING' | 'CRITICAL'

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
  version?: string
  enable_idrg?: boolean
  timestamp?: string
  database?: string
}

export interface UserProfile {
  id: string
  username: string
  display_name: string
  role: RoleCode
  smf_code: string | null
  enable_idrg: boolean
}

export interface DashboardFilter {
  tahun: number
  bulan: number | null
  jenis_rawat: JenisRawat | ''
  smf_code: string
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
