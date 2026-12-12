import { formatSmfLabel, formatWitaDateTime } from '@/lib/format'
import type { DPJPQuery, DPJPQueryFormat } from '@/types/casemix'

export interface DpjpQueryFormatTemplate {
  code: DPJPQueryFormat
  shortLabel: string
  pillTitle: string
  fullTitle: string
  description: string
  badgeClass: string
  starterIsu: string
  starterFakta: string
  starterOpsi: readonly string[]
}

export const LOCKED_NEUTRAL_OPTIONS = [
  'Lainnya (mohon sebutkan)',
  'Tidak dapat ditentukan secara klinis',
] as const

export const DPJP_QUERY_FORMATS: readonly DpjpQueryFormatTemplate[] = [
  {
    code: 'FORMAT_A_TIDAK_SPESIFIK',
    shortLabel: 'Format A',
    pillTitle: 'Format A · Tidak Spesifik',
    fullTitle: 'Format A — Diagnosis Tidak Spesifik',
    description:
      'Diagnosis sudah tertulis pada resume, namun memerlukan klarifikasi spesifikasi klinis (akut/kronis, tipe, derajat, atau etiologi).',
    badgeClass: 'border-sky-200 bg-sky-50 text-sky-800',
    starterIsu:
      'Mohon klarifikasi spesifikasi klinis diagnosis yang tercatat pada resume medis untuk ketepatan koding klinis.',
    starterFakta:
      'Pada resume medis tercatat diagnosis [sebutkan diagnosis] disertai hasil penunjang / terapi [sebutkan fakta klinis objektif dari rekam medis].',
    starterOpsi: [
      'Spesifikasi tipe / derajat / stadium klinis: [isi opsi klinis 1]',
      'Spesifikasi akut / kronis / etiologi: [isi opsi klinis 2]',
    ],
  },
  {
    code: 'FORMAT_B_TEMUAN_TANPA_DIAGNOSIS',
    shortLabel: 'Format B',
    pillTitle: 'Format B · Temuan Tanpa Diagnosis',
    fullTitle: 'Format B — Temuan / Terapi Tanpa Diagnosis',
    description:
      'Terdapat hasil penunjang abnormal atau terapi spesifik di rekam medis, namun belum ada diagnosis klinis terkait yang tertulis.',
    badgeClass: 'border-violet-200 bg-violet-50 text-violet-800',
    starterIsu:
      'Mohon klarifikasi apakah temuan penunjang dan/atau terapi pada rekam medis merupakan kondisi/diagnosis klinis yang bermakna.',
    starterFakta:
      'Terdapat temuan objektif [hasil lab / radiologi / tanda vital] dan pasien menerima terapi [nama obat / tindakan], namun belum tercantum diagnosis terkait di resume.',
    starterOpsi: [
      'Ya, merupakan diagnosis klinis: [sebutkan diagnosis]',
      'Temuan insidental / tidak bermakna secara klinis (bukan diagnosis terpisah)',
    ],
  },
  {
    code: 'FORMAT_C_BERTENTANGAN',
    shortLabel: 'Format C',
    pillTitle: 'Format C · Bertentangan',
    fullTitle: 'Format C — Dokumentasi Bertentangan',
    description:
      'Terdapat perbedaan pencatatan diagnosis/tindakan antar dokumen rekam medis (Resume, CPPT, Laporan Operasi, atau PA).',
    badgeClass: 'border-amber-200 bg-amber-50 text-amber-800',
    starterIsu:
      'Mohon klarifikasi diagnosis/tindakan akhir yang berlaku karena terdapat perbedaan pencatatan antar dokumen rekam medis.',
    starterFakta:
      'Pada [dokumen A, mis. Resume Medis] tercatat [X], sedangkan pada [dokumen B, mis. CPPT / Laporan Operasi / PA] tercatat [Y].',
    starterOpsi: [
      'Mengacu pada pencatatan dokumen A: [X]',
      'Mengacu pada pencatatan dokumen B: [Y]',
    ],
  },
] as const

const FORMAT_MAP: Record<DPJPQueryFormat, DpjpQueryFormatTemplate> = {
  FORMAT_A_TIDAK_SPESIFIK: DPJP_QUERY_FORMATS[0]!,
  FORMAT_B_TEMUAN_TANPA_DIAGNOSIS: DPJP_QUERY_FORMATS[1]!,
  FORMAT_C_BERTENTANGAN: DPJP_QUERY_FORMATS[2]!,
}

export function getDpjpFormatMeta(
  format?: DPJPQueryFormat | string | null,
): DpjpQueryFormatTemplate | null {
  if (!format) return null
  if (format in FORMAT_MAP) {
    return FORMAT_MAP[format as DPJPQueryFormat]
  }
  return null
}

function isLockedOptionText(text: string): boolean {
  const normalized = text.trim().toLowerCase()
  if (!normalized) return false
  return (
    normalized.startsWith('lainnya') ||
    normalized.includes('tidak dapat ditentukan secara klinis')
  )
}

/**
 * Ensures the option list always contains the two locked open/neutral options
 * ("Lainnya (mohon sebutkan)" and "Tidak dapat ditentukan secara klinis").
 */
export function ensureLockedNeutralOptions(options?: readonly string[] | null): string[] {
  const cleaned: string[] = []
  const seen = new Set<string>()

  for (const raw of options ?? []) {
    const trimmed = raw.trim()
    if (!trimmed) continue
    if (isLockedOptionText(trimmed)) continue
    const key = trimmed.toLowerCase()
    if (!seen.has(key)) {
      seen.add(key)
      cleaned.push(trimmed)
    }
  }

  return [...cleaned, ...LOCKED_NEUTRAL_OPTIONS]
}

export interface EthicsLintWarning {
  term: string
  message: string
}

interface EthicsRule {
  label: string
  pattern: RegExp
  message: string
}

const ETHICS_RULES: readonly EthicsRule[] = [
  {
    label: 'tarif',
    pattern: /\btarif\b/i,
    message: 'Hindari menyebut kata "tarif" — query harus murni berbasis fakta klinis.',
  },
  {
    label: 'rupiah / nominal',
    pattern: /\b(rupiah|rp\.?\s?\d|nominal\s+klaim|biaya\s+naik|biaya\s+klaim)\b/i,
    message: 'Hindari menyebut nilai rupiah/nominal biaya dalam query klarifikasi DPJP.',
  },
  {
    label: 'severity',
    pattern: /\b(severity|keparahan\s+tinggi|severity\s+level)\b/i,
    message: 'Hindari menyebut "severity" — biarkan DPJP menentukan kondisi klinis secara independen.',
  },
  {
    label: 'klaim lebih tinggi / upgrade',
    pattern:
      /\b(klaim\s+lebih\s+tinggi|klaim\s+tinggi|nilai\s+klaim|naik\s+kelas|naik\s+tarif|upgrade|upcoding|cbg\s+lebih\s+tinggi|idrg\s+lebih\s+tinggi|grup\s+lebih\s+tinggi)\b/i,
    message:
      'Frasa mengarah ke peningkatan klaim/grouping terdeteksi (leading query). Hapus referensi dampak klaim.',
  },
  {
    label: 'CC / MCC',
    pattern: /\b(cc\s*\/\s*mcc|mcc)\b/i,
    message: 'Hindari menyebut "CC/MCC" — gunakan istilah klinis objektif dari rekam medis.',
  },
  {
    label: 'tekanan pencairan / finansial',
    pattern: /\b(agar\s+cair|biar\s+cair|rugi\s+rs|defisit|menambah\s+klaim|menaikkan\s+klaim)\b/i,
    message: 'Hindari narasi tekanan finansial RS dalam klarifikasi klinis ke DPJP.',
  },
]

/**
 * Real-time client-side Guardrail Etika Netral linter.
 * Scans isu, fakta_klinis, and opsi_jawaban for non-neutral / leading financial/severity terms.
 */
export function lintQueryNeutrality(
  isu: string,
  faktaKlinis: string,
  opsiJawaban: readonly string[],
): EthicsLintWarning[] {
  const combined = [isu, faktaKlinis, ...opsiJawaban].join('\n')
  if (!combined.trim()) return []

  const warnings: EthicsLintWarning[] = []
  for (const rule of ETHICS_RULES) {
    if (rule.pattern.test(combined)) {
      warnings.push({ term: rule.label, message: rule.message })
    }
  }
  return warnings
}

/**
 * Formats a DPJPQuery into clean Zero-PII plain text ready to paste into hospital RME.
 */
export function formatDpjpQueryForRme(query: DPJPQuery): string {
  const formatMeta = getDpjpFormatMeta(query.format_query)
  const options = ensureLockedNeutralOptions(query.opsi_jawaban)
  const smfLabel = formatSmfLabel(query.smf_code)
  const waktuLabel = formatWitaDateTime(query.waktu_query)

  const optionLines = options.map((opt) => {
    if (opt.toLowerCase().startsWith('lainnya')) {
      return `[ ] ${opt}: ________________________`
    }
    return `[ ] ${opt}`
  })

  const lines: string[] = [
    'LEMBAR QUERY KLARIFIKASI KODER KE DPJP (FRM-003 · ZERO-PII)',
    '============================================================',
    `Format Query     : ${formatMeta ? formatMeta.fullTitle : 'Query Klarifikasi Klinis'}`,
    `No. SEP          : ${query.no_sep}`,
    'No. RM / Nama    : ________________________ (diisi manual di RME)',
    `SMF / Kode DPJP  : ${smfLabel} / ${query.kode_dpjp}`,
    `Waktu Query      : ${waktuLabel} WITA`,
    '',
    '1. FAKTA KLINIS DARI REKAM MEDIS:',
    query.fakta_klinis?.trim()
      ? query.fakta_klinis.trim()
      : '(Lihat catatan rekam medis / resume medis terkait No. SEP di atas)',
    '',
    '2. PERTANYAAN KLARIFIKASI (NETRAL):',
    query.isu.trim(),
    '',
    '3. OPSI JAWABAN KLINIS DPJP (pilih / lengkapi sesuai penilaian klinis):',
    ...optionLines,
    '',
    '------------------------------------------------------------',
    `Jawaban / Klarifikasi DPJP : ${query.jawaban_dpjp?.trim() || '________________________________'}`,
    'Nama & Tanda Tangan DPJP   : ________________________________',
    'Tanggal & Jam Jawaban      : ________________________________',
    '============================================================',
    'Catatan Etika: Query ini bersifat netral, berbasis fakta klinis',
    'rekam medis, dan tidak merujuk pada tarif, severity, atau nilai klaim.',
  ]

  return lines.join('\n')
}
