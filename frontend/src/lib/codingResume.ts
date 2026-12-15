import type {
  CodingCheckResult,
  CodingCodeInput,
  EKlaimCodingDetail,
  IDRGUngroupableInfo,
  RIChecklistResume,
} from '@/types/casemix'

type ResumeCode = RIChecklistResume['diagnoses'][number]
type ClinicalKind = 'DIAGNOSIS' | 'PROCEDURE'
type FieldState = 'UNREAD' | 'EMPTY' | 'AVAILABLE' | 'UNUSABLE'
type CodeField = { state: FieldState; codes: string[] }

export interface ResumeCheckFields {
  primary: string
  secondary: string
  procedures: string
}

export interface ParsedProcedureToken {
  raw: string
  base: string
  multiplicity: number
}

export function splitCodingCodes(text: string): string[] {
  return text.trim().split(/[\s,#]+/).filter(Boolean)
}

/**
 * Parses an E-Klaim 5.10.x iDRG procedure token such as "86.22+2" into its
 * normalized raw token, base ICD-9-CM code, and positive multiplicity.
 * Preserves +N semantics instead of silently discarding them.
 */
export function parseProcedureToken(token: string): ParsedProcedureToken {
  const raw = token.trim().toUpperCase()
  const match = raw.match(/^(.+)\+(\d+)$/)
  if (!match) {
    return { raw, base: raw, multiplicity: 1 }
  }
  const mult = Number.parseInt(match[2]!, 10)
  if (!Number.isFinite(mult) || mult < 1) {
    return { raw, base: raw, multiplicity: 1 }
  }
  return { raw, base: match[1]!, multiplicity: mult }
}

export function codingProcedureCode(code: string): string {
  return parseProcedureToken(code).base
}

/**
 * Builds CodingCodeInput[] for procedures while preserving +N multiplicity
 * and counting separate-setting (#) occurrences per base procedure code.
 */
export function buildProcedureCodeInputs(tokens: readonly string[]): CodingCodeInput[] {
  const parsed = tokens
    .map(token => parseProcedureToken(token))
    .filter(item => Boolean(item.raw))
  const settingCounts = new Map<string, number>()
  for (const item of parsed) {
    settingCounts.set(item.base, (settingCounts.get(item.base) ?? 0) + 1)
  }
  return parsed.map(item => ({
    code: item.raw,
    kind: 'PROCEDURE' as const,
    primary: false,
    multiplicity: item.multiplicity,
    setting_count: settingCounts.get(item.base) ?? 1,
  }))
}

/**
 * Matches a 7-digit iDRG 36xxxxx ungroupable code against the 17-entry official catalog
 * (exact match first, then 3612011/3612031 pair, then 36000.9–36003.9 family patterns).
 */
export function matchIDRGUngroupable(
  rawCode: string | null | undefined,
  catalog: readonly IDRGUngroupableInfo[],
): IDRGUngroupableInfo | null {
  const code = (rawCode ?? '').trim()
  if (!/^36\d{5}$/.test(code) || catalog.length === 0) return null
  for (const entry of catalog) {
    if (entry.code === code) return entry
    if (entry.code.includes('/')) {
      const parts = entry.code.split('/').map(p => p.trim())
      if (parts.includes(code)) return { ...entry, code }
    }
  }
  if (code.endsWith('9')) {
    const prefix = code.slice(0, 5)
    for (const entry of catalog) {
      if (entry.family && entry.family.startsWith(prefix)) {
        return { ...entry, code }
      }
    }
  }
  return null
}

export function groupingSystem(raw: string, idrgGroupCode?: string): string | null {
  const code = raw.trim().toUpperCase()
  if (/^[A-Z]-[0-9]-[0-9]{2}-(?:0|I{1,3}|X)$/.test(code)) return 'INA-CBG'
  if (/^\d{5,}$/.test(code) && code === idrgGroupCode) return 'iDRG'
  return null
}

function clinicalCode(raw: string, kind: ClinicalKind, idrgGroupCode?: string): string {
  const code = raw.trim().toUpperCase()
  const base = kind === 'PROCEDURE' ? codingProcedureCode(code) : code
  const format = kind === 'DIAGNOSIS' ? /^[A-Z]\d{2}[A-Z0-9]*(?:\.[A-Z0-9]+)?$/ : /^\d{2}[A-Z0-9]*(?:\.[A-Z0-9]+)?$/
  return base.length <= 32 && format.test(base) && !groupingSystem(base, idrgGroupCode) ? code : ''
}

export function readDiagnosisSlots(text: string | null | undefined): [primary: string, secondary: string[]] {
  const next = splitCodingCodes(text ?? '')
  // An empty leading position must never promote a later diagnosis to primary.
  if (/^[#,]/.test(text?.trim() ?? '')) return ['', next]
  return [next[0] ?? '', next.slice(1)]
}

function readField(text: string | null | undefined, tokens: string[], kind: ClinicalKind, idrgGroupCode?: string): CodeField {
  if (text == null) return { state: 'UNREAD', codes: [] }
  if (!text.trim()) return { state: 'EMPTY', codes: [] }
  const codes = tokens.map(code => clinicalCode(code, kind, idrgGroupCode)).filter(Boolean)
  if (codes.length !== tokens.length || (!tokens.length && /^[#,\s]+$/.test(text))) {
    return { state: 'UNUSABLE', codes }
  }
  return { state: codes.length ? 'AVAILABLE' : 'EMPTY', codes }
}

function resumeEntries(entries: readonly ResumeCode[], kind: ClinicalKind, idrgGroupCode?: string): string[] {
  return entries.map(entry => clinicalCode(entry.code, kind, idrgGroupCode)).filter(Boolean)
}

export function buildResumeComparison(resume: RIChecklistResume, snapshot: EKlaimCodingDetail | null) {
  const diagnosisText = snapshot?.idrg_diagnoses
  const procedureText = snapshot?.idrg_procedures
  const groupCode = snapshot?.idrg?.code
  const [primary = { code: '', name: '' }, ...secondary] = resume.diagnoses ?? []
  const procedures = resume.procedures ?? []
  const [idrgPrimary, idrgSecondary] = readDiagnosisSlots(diagnosisText)
  const primaryField = readField(diagnosisText, idrgPrimary ? [idrgPrimary] : [], 'DIAGNOSIS')
  if (diagnosisText?.trim() && !idrgPrimary) primaryField.state = 'UNUSABLE'
  const sources = [
    {
      id: 'primary', label: 'Diagnosis utama', kind: 'DIAGNOSIS',
      khanza: [primary], eKlaim: primaryField,
    },
    {
      id: 'secondary', label: 'Diagnosis sekunder', kind: 'DIAGNOSIS',
      khanza: secondary, eKlaim: readField(diagnosisText, idrgSecondary, 'DIAGNOSIS'),
    },
    {
      id: 'procedures', label: 'Tindakan', kind: 'PROCEDURE', khanza: procedures,
      eKlaim: readField(procedureText, splitCodingCodes(procedureText ?? ''), 'PROCEDURE', groupCode),
    },
  ] as const
  const rows = sources.map(row => ({ ...row, khanzaCodes: resumeEntries(row.khanza, row.kind, groupCode) }))
  const inputs = new Map<string, CodingCodeInput>()
  for (const row of rows) {
    const codes = [...row.khanzaCodes, ...row.eKlaim.codes]
    if (row.kind === 'PROCEDURE') {
      const settingCounts = new Map<string, number>()
      for (const token of row.eKlaim.codes) {
        const { base } = parseProcedureToken(token)
        settingCounts.set(base, (settingCounts.get(base) ?? 0) + 1)
      }
      for (const token of codes) {
        const parsed = parseProcedureToken(token)
        const key = `${row.kind}:${parsed.raw}`
        if (!inputs.has(key)) {
          inputs.set(key, {
            code: parsed.raw,
            kind: row.kind,
            primary: false,
            multiplicity: parsed.multiplicity,
            setting_count: settingCounts.get(parsed.base) ?? 1,
          })
        }
      }
    } else {
      for (const token of codes) {
        inputs.set(`${row.kind}:${token}`, { code: token, kind: row.kind, primary: false })
      }
    }
  }
  return {
    rows,
    inputs: [...inputs.values()],
    loadable: {
      primary: clinicalCode(primary.code, 'DIAGNOSIS'),
      secondary: resumeEntries(secondary, 'DIAGNOSIS').join(' '),
      procedures: resumeEntries(procedures, 'PROCEDURE', groupCode).join(' '),
    },
  }
}

type Comparison = ReturnType<typeof buildResumeComparison>
type ComparisonRow = Comparison['rows'][number]

export function indexIDRGMaster(result: CodingCheckResult | null) {
  const map = new Map<string, NonNullable<CodingCheckResult['findings'][number]['idrg']> | null>()
  for (const finding of result?.findings ?? []) {
    map.set(`${finding.input.kind}:${finding.input.code}`, finding.idrg)
    if (finding.input.kind === 'PROCEDURE') {
      const base = parseProcedureToken(finding.input.code).base
      if (!map.has(`PROCEDURE:${base}`)) {
        map.set(`PROCEDURE:${base}`, finding.idrg)
      }
    }
  }
  return map
}

export function comparisonStatus(row: ComparisonRow, master: ReturnType<typeof indexIDRGMaster>): string {
  if (row.eKlaim.state === 'UNREAD') return 'Data iDRG belum terbaca'
  if (row.eKlaim.state === 'UNUSABLE') return 'Format data iDRG perlu diverifikasi'
  const khanzaCodes = row.khanzaCodes
  const definedEntries = row.khanza.filter(entry => entry.code?.trim() || entry.name?.trim())
  if (definedEntries.length > khanzaCodes.length) return 'Kode pada resume perlu diverifikasi'
  if (row.eKlaim.state === 'EMPTY') return khanzaCodes.length ? 'Kode belum terisi di iDRG' : 'Kedua sumber kosong'
  if (!khanzaCodes.length) return 'Kode belum tercatat pada resume'
  const canonical = (codes: string[]) => {
    const bases = codes.map((token) => {
      const base = row.kind === 'PROCEDURE' ? codingProcedureCode(token) : token
      const entry = master.get(`${row.kind}:${base}`)
      return entry?.valid ? entry.code : base
    })
    return row.kind === 'PROCEDURE' ? [...new Set(bases)].sort() : bases
  }
  const left = canonical(khanzaCodes)
  const right = canonical(row.eKlaim.codes)
  return left.length === right.length && left.every((code, index) => code === right[index])
    ? 'Kode sama' : 'Tinjau perbedaan kode'
}

export function primaryResumeAdvice(comparison: Comparison, master: ReturnType<typeof indexIDRGMaster>): string {
  const { primary } = comparison.loadable
  const row = comparison.rows[0]!
  if (!primary) {
    return row.khanza[0].name?.trim() || row.khanza[0].code?.trim()
      ? 'Verifikasi kode diagnosis utama pada resume sebelum memilih kode iDRG.'
      : 'Periksa narasi resume untuk diagnosis akhir. Jika diagnosis belum jelas, simpan draf dan minta klarifikasi DPJP.'
  }
  if (row.eKlaim.state === 'UNREAD' || row.eKlaim.state === 'UNUSABLE') {
    return 'Cocokkan diagnosis utama pada SEP ini di E-Klaim atau gunakan Sinkronkan iDRG di Register Koding Paralel.'
  }
  const entry = master.get(`DIAGNOSIS:${primary}`)
  if (master.has(`DIAGNOSIS:${primary}`) && (!entry?.valid || entry.primary === false)) {
    return `Tinjau ${primary} pada master iDRG sebelum menggunakannya sebagai diagnosis utama.`
  }
  if (row.eKlaim.state === 'EMPTY') {
    return entry?.valid
      ? `Resume mencatat ${primary} dan kolom diagnosis utama iDRG terbaca kosong. Verifikasi kode dengan resume sebelum melengkapi isian di E-Klaim.`
      : `Resume mencatat ${primary} dan kolom diagnosis utama iDRG terbaca kosong. Periksa kode di master iDRG sebelum mengusulkan pengisian.`
  }
  return comparisonStatus(row, master) === 'Kode sama'
    ? 'Kode diagnosis utama pada kedua sumber sama. Periksa dokumentasi klinis sebelum menetapkan hasil telaah.'
    : 'Cocokkan kedua kode diagnosis utama dengan dokumentasi klinis sebelum mengusulkan koreksi.'
}
