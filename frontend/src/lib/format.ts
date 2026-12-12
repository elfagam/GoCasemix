import type { RoleCode } from '@/types/casemix'

const idrFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
})

const integerFormatter = new Intl.NumberFormat('id-ID', {
  maximumFractionDigits: 0,
})

const decimalFormatter = new Intl.NumberFormat('id-ID', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

/** Format integer Rupiah (BIGINT) ke format Rupiah Indonesia. Null -> '—'. */
export function formatRupiah(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  return idrFormatter.format(Math.round(value))
}

/** Format Rupiah ringkas untuk label sumbu grafik (Rp 1,2 M / Rp 450 Jt). */
export function formatRupiahCompact(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  const abs = Math.abs(value)
  const sign = value < 0 ? '-' : ''
  if (abs >= 1_000_000_000) {
    return `${sign}Rp ${(abs / 1_000_000_000).toFixed(1).replace('.', ',')} M`
  }
  if (abs >= 1_000_000) {
    return `${sign}Rp ${(abs / 1_000_000).toFixed(1).replace('.', ',')} Jt`
  }
  if (abs >= 1_000) {
    return `${sign}Rp ${(abs / 1_000).toFixed(0)} Rb`
  }
  return `${sign}Rp ${Math.round(abs)}`
}

/** Format persentase 2 desimal. Null -> '—' (sesuai aturan safeDiv metrics_d01_d14.md). */
export function formatPercent(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  return `${decimalFormatter.format(value)}%`
}

/** Format angka bulat dengan pemisah ribuan Indonesia. Null -> '—'. */
export function formatInteger(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  return integerFormatter.format(Math.round(value))
}

/** Format desimal 2 angka (contoh: ALOS dalam hari). Null -> '—'. */
export function formatDecimal(value: number | null | undefined, suffix = ''): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  const formatted = decimalFormatter.format(value)
  return suffix ? `${formatted} ${suffix}` : formatted
}

export const ROLE_LABELS: Record<RoleCode, string> = {
  ADMIN_IT: 'Admin IT',
  DIREKSI: 'Direksi RSAS',
  KEPALA_PENJAMINAN: 'Kepala Penjaminan',
  KETUA_SMF: 'Ketua SMF',
  KODER: 'Koder Klinis',
  VERIFIKATOR: 'Verifikator Internal',
  KEUANGAN: 'Bagian Keuangan',
}

export function formatRoleLabel(role: RoleCode | null | undefined): string {
  if (!role) return '—'
  return ROLE_LABELS[role] ?? role
}

export interface SelectOption<T = string> {
  value: T
  label: string
}

export const MONTH_OPTIONS: SelectOption<number | null>[] = [
  { value: null, label: 'Semua Bulan (YTD)' },
  { value: 1, label: 'Januari' },
  { value: 2, label: 'Februari' },
  { value: 3, label: 'Maret' },
  { value: 4, label: 'April' },
  { value: 5, label: 'Mei' },
  { value: 6, label: 'Juni' },
  { value: 7, label: 'Juli' },
  { value: 8, label: 'Agustus' },
  { value: 9, label: 'September' },
  { value: 10, label: 'Oktober' },
  { value: 11, label: 'November' },
  { value: 12, label: 'Desember' },
]

export const SHORT_MONTH_LABELS = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'Mei',
  'Jun',
  'Jul',
  'Agu',
  'Sep',
  'Okt',
  'Nov',
  'Des',
]

export const DEFAULT_SMF_OPTIONS: SelectOption<string>[] = [
  { value: 'PENYAKIT_DALAM', label: 'Penyakit Dalam' },
  { value: 'BEDAH', label: 'Bedah' },
  { value: 'OBGYN', label: 'Obstetri & Ginekologi' },
  { value: 'ANAK', label: 'Ilmu Kesehatan Anak' },
  { value: 'JANTUNG', label: 'Jantung & Pembuluh Darah' },
  { value: 'SARAF', label: 'Neurologi / Saraf' },
  { value: 'PARU', label: 'Pulmonologi / Paru' },
  { value: 'MATA', label: 'Ilmu Kesehatan Mata' },
  { value: 'THT', label: 'THT-KL' },
  { value: 'ORTOPEDI', label: 'Ortopedi & Traumatologi' },
]

export function formatSmfLabel(code: string | null | undefined): string {
  if (!code) return 'Semua SMF'
  const found = DEFAULT_SMF_OPTIONS.find((item) => item.value === code)
  if (found) return found.label
  return code
    .split('_')
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1).toLowerCase())
    .join(' ')
}
