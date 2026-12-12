import type { RoleCode } from '@/types/casemix'

export const RSAS_TIME_ZONE = 'Asia/Makassar'

const witaInputFormatter = new Intl.DateTimeFormat('sv-SE', {
  timeZone: RSAS_TIME_ZONE, year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
})

export function witaInputDateTime(date = new Date()): string {
  return witaInputFormatter.format(date).replace(' ', 'T')
}

export function formatWitaDateTime(iso?: string | null): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return '—'
  return new Intl.DateTimeFormat('id-ID', {
    timeZone: RSAS_TIME_ZONE, dateStyle: 'medium', timeStyle: 'short', hourCycle: 'h23',
  }).format(date)
}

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
  SPI: 'Satuan Pengawas Internal (SPI)',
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
  { value: 'SARAF', label: 'Neurologi / Saraf' },
  { value: 'JANTUNG', label: 'Jantung & Pembuluh Darah' },
  { value: 'PARU', label: 'Pulmonologi / Paru' },
  { value: 'MATA', label: 'Ilmu Kesehatan Mata' },
  { value: 'THT', label: 'THT-KL' },
  { value: 'ORTHOPEDI', label: 'Orthopedi & Traumatologi' },
  { value: 'BEDAH_ONKOLOGI', label: 'Bedah Onkologi' },
  { value: 'BEDAH_SARAF', label: 'Bedah Saraf' },
  { value: 'BEDAH_VASKULER', label: 'Bedah Vaskuler' },
  { value: 'BTKV', label: 'Bedah Toraks, Kardiak & Vaskuler (BTKV)' },
  { value: 'GIGI_BEDAH_MULUT', label: 'Gigi & Bedah Mulut' },
  { value: 'HEMODIALISA', label: 'Hemodialisa' },
  { value: 'IGD', label: 'Instalasi Gawat Darurat (IGD)' },
  { value: 'JIWA', label: 'Kesehatan Jiwa' },
  { value: 'KULIT_KELAMIN', label: 'Kulit & Kelamin' },
  { value: 'ONKOLOGI_GINEKOLOGI', label: 'Onkologi Ginekologi' },
  { value: 'REHAB_MEDIK', label: 'Rehabilitasi Medik' },
  { value: 'UROLOGI', label: 'Urologi' },
  { value: 'UMUM', label: 'Umum' },
]

// Names verified against the RSAS Khanza poliklinik master.
const KHANZA_POLI_LABELS: Readonly<Record<string, string>> = {
  IGDK: 'IRD — Instalasi Rawat Darurat',
  LY001: 'Poli Mata',
  LY002: 'Poli Interna / Penyakit Dalam',
  LY004: 'Poli Kulit dan Kelamin',
  LY009: 'Poli Bedah',
  LY010: 'Poli THT',
  LY011: 'Poli Ortopedi',
  LY012: 'Poli Jantung — Cardiac Center',
  LY014: 'Poli Obstetri dan Ginekologi',
  LY069: 'Poli Paru dan Saluran Napas',
  LY076: 'Poli Bedah Saraf',
  LY121: 'Poli Bedah Mulut',
  LY131: 'Poli Onkologi',
  U0035: 'Kemoterapi',
  U0037: 'Poli BTKV — Bedah Toraks, Kardiak, dan Vaskuler',
  U0039: 'Poli Bedah Vaskuler',
  U0044: 'Poli Onkologi Ginekologi',
}

export function formatSmfLabel(code: string | null | undefined): string {
  if (!code) return 'Semua SMF'
  const normalized = code.trim().toUpperCase()
  const canonical = normalized === 'ORTOPEDI' ? 'ORTHOPEDI' : normalized
  const found = DEFAULT_SMF_OPTIONS.find((item) => item.value === canonical)
  if (found) return found.label
  const poli = KHANZA_POLI_LABELS[normalized]
  if (poli) return poli
  return code
    .split('_')
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1).toLowerCase())
    .join(' ')
}
