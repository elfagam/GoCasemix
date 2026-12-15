<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { AlertCircle, BookOpen, MessageSquarePlus, Plus, RefreshCw, Search, ShieldAlert, Sparkles } from 'lucide-vue-next'
import { ApiError, checkCodingMaster, searchCodingMaster } from '@/lib/api'
import {
  buildProcedureCodeInputs,
  codingProcedureCode,
  groupingSystem,
  parseProcedureToken,
  readDiagnosisSlots,
  splitCodingCodes,
} from '@/lib/codingResume'
import type { ResumeCheckFields } from '@/lib/codingResume'
import { formatWitaDateTime } from '@/lib/format'
import type {
  CodingAssistSeverity,
  CodingAssistSuggestion,
  CodingCheckContext,
  CodingCheckResult,
  CodingCodeInput,
  CodingKind,
  CodingMaster,
  CodingMasterEntry,
  EKlaimAuditFlag,
  EKlaimAuditSeverity,
  IDRGParallelDetail,
} from '@/types/casemix'

const props = defineProps<{
  claim?: Pick<IDRGParallelDetail, 'coding' | 'eklaim' | 'audit_flags'>
  resumeFields?: ResumeCheckFields | null
  noSep?: string
  context?: CodingCheckContext | null
  disabled?: boolean
}>()
const emit = defineEmits<{ openQuickRef: [] }>()
const router = useRouter()

const master = ref<CodingMaster>('IDRG')
const primary = ref('')
const secondary = ref('')
const procedures = ref('')
const loadedFromResume = ref(false)
const result = ref<CodingCheckResult | null>(null)
const checkError = ref('')
const checking = ref(false)
const stale = ref(false)
const dismissedIds = ref<Set<string>>(new Set())
const keyword = ref('')
const kind = ref<CodingKind | ''>('')
const found = ref<CodingMasterEntry[]>([])
const searchError = ref('')
const searching = ref(false)
let checkRequest: AbortController | undefined
let searchRequest: AbortController | undefined
let debounceTimer: ReturnType<typeof setTimeout> | undefined

const snapshot = computed(() => props.claim?.coding)
const masterLabel = computed(() => master.value === 'IDRG' ? 'iDRG' : 'INA-CBG')
const idrgGroupCode = computed(() => snapshot.value?.idrg?.code || props.claim?.eklaim?.idrg_code)
const sourceGrouping = (code: string) => groupingSystem(code, idrgGroupCode.value)

const sourceFields = computed(() => {
  const coding = snapshot.value
  const diagnoses = master.value === 'IDRG' ? coding?.idrg_diagnoses : coding?.ina_cbg_diagnoses
  const procedureText = master.value === 'IDRG' ? coding?.idrg_procedures : coding?.ina_cbg_procedures
  const [first, others] = readDiagnosisSlots(diagnoses)
  const procedureTokens = splitCodingCodes(procedureText ?? '')
  const clinicalProcedures = procedureTokens.filter(code => !sourceGrouping(codingProcedureCode(code)))
  const filteredProcedures = clinicalProcedures.length === procedureTokens.length ? procedureText?.trim() : clinicalProcedures.join('#')
  return {
    primary: sourceGrouping(first) ? '' : first,
    secondary: others.filter(code => !sourceGrouping(code)).join(' '),
    procedures: clinicalProcedures.length ? (filteredProcedures ?? '') : '',
  }
})
const canLoad = computed(() => Boolean(sourceFields.value.primary || sourceFields.value.secondary || sourceFields.value.procedures))
const codes = computed<CodingCodeInput[]>(() => [
  ...splitCodingCodes(primary.value).map((code) => ({ code, kind: 'DIAGNOSIS' as const, primary: true })),
  ...splitCodingCodes(secondary.value).map((code) => ({ code, kind: 'DIAGNOSIS' as const, primary: false })),
  ...buildProcedureCodeInputs(splitCodingCodes(procedures.value)),
])
const activeAuditFlags = computed<EKlaimAuditFlag[]>(() => {
  const fromCoding = snapshot.value?.audit_flags
  if (fromCoding && fromCoding.length > 0) return fromCoding
  return props.claim?.audit_flags ?? []
})
const groupingWarning = computed(() => {
  for (const input of codes.value) {
    const checkCode = input.kind === 'PROCEDURE' ? parseProcedureToken(input.code).base : input.code
    const system = sourceGrouping(checkCode)
    if (!system) continue
    const guidance = input.kind === 'PROCEDURE'
      ? 'Isi kolom tindakan dengan kode ICD-9-CM dari E-Klaim atau resume medis.'
      : 'Isi kolom diagnosis dengan kode ICD-10 dari E-Klaim atau resume medis.'
    return `${checkCode.toUpperCase()} adalah kode kelompok ${system}. ${guidance}`
  }
  return ''
})

function findingMultiplicity(input: CodingCodeInput): number {
  if (input.kind !== 'PROCEDURE') return 1
  const parsed = parseProcedureToken(input.code).multiplicity
  return Math.max(input.multiplicity ?? 1, parsed)
}

function findingSettingCount(input: CodingCodeInput): number {
  if (input.kind !== 'PROCEDURE') return 1
  return input.setting_count ?? 1
}

function auditBadgeClass(severity: EKlaimAuditSeverity): string {
  switch (severity) {
    case 'CRITICAL':
      return 'bg-rose-700 text-white'
    case 'WARNING':
      return 'bg-amber-700 text-white'
    default:
      return 'bg-slate-700 text-white'
  }
}

function loadSource(): void {
  loadedFromResume.value = false
  primary.value = sourceFields.value.primary
  secondary.value = sourceFields.value.secondary
  procedures.value = sourceFields.value.procedures
}

watch(sourceFields, (_, previous) => {
  if (loadedFromResume.value) return
  const empty = !primary.value && !secondary.value && !procedures.value
  const fromPreviousSource = previous && primary.value === previous.primary
    && secondary.value === previous.secondary && procedures.value === previous.procedures
  if (empty || fromPreviousSource) loadSource()
}, { immediate: true })

watch(() => props.resumeFields, fields => {
  if (!fields) return
  loadedFromResume.value = true
  master.value = 'IDRG'
  primary.value = fields.primary
  secondary.value = fields.secondary
  procedures.value = fields.procedures
}, { immediate: true })

const SEVERITY_RANK: Record<CodingAssistSeverity, number> = {
  BLOCKER: 0,
  REVIEW: 1,
  INFO: 2,
}

const sortedSuggestions = computed<CodingAssistSuggestion[]>(() => {
  const list = result.value?.suggestions ?? []
  return [...list].sort((a, b) => (SEVERITY_RANK[a.severity] ?? 3) - (SEVERITY_RANK[b.severity] ?? 3))
})

const visibleSuggestions = computed<CodingAssistSuggestion[]>(() =>
  sortedSuggestions.value.filter((item) => !dismissedIds.value.has(item.id)),
)

const dismissedCount = computed<number>(
  () => sortedSuggestions.value.length - visibleSuggestions.value.length,
)

const blockerCount = computed<number>(
  () => visibleSuggestions.value.filter((item) => item.severity === 'BLOCKER').length,
)

const reviewCount = computed<number>(
  () => visibleSuggestions.value.filter((item) => item.severity === 'REVIEW').length,
)

function suggestionCardStyle(severity: CodingAssistSeverity): { card: string; badge: string; label: string } {
  switch (severity) {
    case 'BLOCKER':
      return {
        card: 'border-rose-300 bg-rose-50/90 text-rose-950',
        badge: 'bg-rose-700 text-white',
        label: 'BLOCKER',
      }
    case 'REVIEW':
      return {
        card: 'border-amber-300 bg-amber-50/90 text-amber-950',
        badge: 'bg-amber-700 text-white',
        label: 'TINJAU',
      }
    default:
      return {
        card: 'border-slate-200 bg-slate-50 text-slate-900',
        badge: 'bg-slate-700 text-white',
        label: 'INFO',
      }
  }
}

function dismissSuggestion(id: string): void {
  const next = new Set(dismissedIds.value)
  next.add(id)
  dismissedIds.value = next
}

function restoreDismissed(): void {
  dismissedIds.value = new Set()
}

function applyAddCode(targetKind: 'DIAGNOSIS' | 'PROCEDURE' | undefined, rawCode: string): void {
  const code = rawCode.trim().toUpperCase()
  if (!code || props.disabled) return
  if (targetKind === 'PROCEDURE') {
    const existing = splitCodingCodes(procedures.value).map((tok) => parseProcedureToken(tok).base)
    if (existing.includes(parseProcedureToken(code).base)) return
    const sep = procedures.value.includes('#') ? '#' : ' '
    procedures.value = procedures.value.trim() ? `${procedures.value.trim()}${sep}${code}` : code
    return
  }
  const existingDiag = [
    ...splitCodingCodes(primary.value),
    ...splitCodingCodes(secondary.value),
  ].map((tok) => tok.trim().toUpperCase())
  if (existingDiag.includes(code)) return
  if (!primary.value.trim()) {
    primary.value = code
  } else {
    secondary.value = secondary.value.trim() ? `${secondary.value.trim()} ${code}` : code
  }
}

function applyConvertMultiplicity(baseCode?: string, targetToken?: string): void {
  if (!baseCode || !targetToken || props.disabled) return
  const normalizedBase = baseCode.trim().toUpperCase()
  const tokens = splitCodingCodes(procedures.value)
  if (tokens.length === 0) return
  const sep = procedures.value.includes('#') ? '#' : ' '
  const next: string[] = []
  let replaced = false
  for (const tok of tokens) {
    if (parseProcedureToken(tok).base === normalizedBase) {
      if (!replaced) {
        next.push(targetToken.trim().toUpperCase())
        replaced = true
      }
    } else {
      next.push(tok)
    }
  }
  procedures.value = next.join(sep)
}

function openQuickRefAction(): void {
  emit('openQuickRef')
}

function createDpjpQueryAction(suggestion: CodingAssistSuggestion): void {
  const query: Record<string, string> = { new_query: '1' }
  if (props.noSep?.trim()) query.no_sep = props.noSep.trim()
  if (suggestion.action_payload?.format) query.format = suggestion.action_payload.format
  if (suggestion.action_payload?.fakta) query.fakta = suggestion.action_payload.fakta
  void router.push({ path: '/query-dpjp', query })
}

watch(() => props.noSep, () => {
  dismissedIds.value = new Set()
})

watch([primary, secondary, procedures, master], () => {
  if (debounceTimer) {
    clearTimeout(debounceTimer)
    debounceTimer = undefined
  }
  checkRequest?.abort()
  checkError.value = ''

  if (codes.value.length === 0) {
    checking.value = false
    stale.value = false
    result.value = null
    return
  }
  if (
    props.disabled ||
    groupingWarning.value ||
    splitCodingCodes(primary.value).length > 1 ||
    codes.value.length > 250
  ) {
    checking.value = false
    stale.value = false
    return
  }

  stale.value = Boolean(result.value)
  debounceTimer = setTimeout(() => {
    debounceTimer = undefined
    void check(true)
  }, 350)
}, { immediate: true })

watch([keyword, kind, master], () => {
  searchRequest?.abort()
  searching.value = false
  found.value = []
  searchError.value = ''
})

onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
  checkRequest?.abort()
  searchRequest?.abort()
})

function addCode(entry: CodingMasterEntry): void {
  if (entry.kind === 'PROCEDURE') procedures.value = [procedures.value, entry.code].filter(Boolean).join(' ')
  if (entry.kind === 'DIAGNOSIS') {
    if (primary.value || entry.primary === false) secondary.value = [secondary.value, entry.code].filter(Boolean).join(' ')
    else primary.value = entry.code
  }
}

async function search(): Promise<void> {
  if (props.disabled || searching.value || keyword.value.trim().length < 2) return
  searchRequest = new AbortController()
  const { signal } = searchRequest
  searching.value = true
  searchError.value = ''
  try {
    const data = await searchCodingMaster(master.value, kind.value, keyword.value.trim(), signal)
    if (signal.aborted) return
    found.value = data.items ?? []
    if (found.value.length === 0) searchError.value = 'Kode atau deskripsi belum ditemukan.'
  } catch (err) {
    if (!signal.aborted) searchError.value = err instanceof ApiError ? err.message : 'Gagal mencari kode.'
  } finally {
    if (!signal.aborted) searching.value = false
  }
}

async function check(isAuto = false): Promise<void> {
  if (debounceTimer) {
    clearTimeout(debounceTimer)
    debounceTimer = undefined
  }
  if (props.disabled || groupingWarning.value || codes.value.length === 0) return
  if (splitCodingCodes(primary.value).length > 1 || codes.value.length > 250) {
    checkError.value = 'Masukkan paling banyak satu diagnosis utama dan 250 kode per pemeriksaan.'
    return
  }
  checkRequest?.abort()
  checkError.value = ''
  if (!isAuto) result.value = null
  const request = new AbortController()
  checkRequest = request
  const { signal } = request
  checking.value = true
  try {
    const data = await checkCodingMaster(master.value, codes.value, signal, props.context)
    if (!signal.aborted) {
      result.value = data
      stale.value = false
    }
  } catch (err) {
    if (!signal.aborted) {
      stale.value = false
      checkError.value = err instanceof ApiError ? err.message : 'Gagal memeriksa kode.'
    }
  } finally {
    if (!signal.aborted) checking.value = false
  }
}

function label(entry: CodingMasterEntry | null, system: CodingMaster): string {
  if (!result.value?.versions[system]) return 'Master belum aktif'
  if (!entry) return 'Kode belum ditemukan di master'
  return [entry.valid ? 'Valid' : 'Tidak valid', entry.asterisk ? 'Asterisk' : '', entry.im ? 'IM' : '']
    .filter(Boolean).join(' · ')
}
</script>

<template>
  <section class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs" aria-label="Periksa Koding">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="flex items-center gap-2 text-sm font-bold text-slate-900"><BookOpen class="h-4 w-4 text-clinical-700" />Periksa Koding</h3>
      <button v-if="claim && canLoad" type="button" :disabled="disabled" class="font-semibold text-clinical-700 underline" @click="loadSource">
        Muat Diagnosis dan Tindakan {{ masterLabel }} dari E-Klaim
      </button>
    </div>
    <p v-if="snapshot" class="text-slate-500">Pembacaan E-Klaim {{ formatWitaDateTime(snapshot.read_at) }} WITA</p>
    <p v-if="loadedFromResume" role="status" class="text-clinical-800">Isian dimuat dari resume SIMRS untuk diperiksa.</p>
    <p v-if="claim && !sourceFields.primary" class="text-amber-900" role="status">
      Diagnosis utama {{ masterLabel }} belum terbaca dari E-Klaim.
    </p>
    <fieldset :disabled="disabled" class="grid gap-3 sm:grid-cols-2">
      <label class="block font-semibold text-slate-700">
        Sistem koding yang diperiksa
        <select v-model="master" class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2">
          <option value="IDRG">iDRG</option>
          <option value="INA_CBG">INA-CBG</option>
        </select>
      </label>
      <label class="block font-semibold text-slate-700">
        Diagnosis utama
        <input v-model="primary" type="text" maxlength="32" autocomplete="off" placeholder="A16.2"
          class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono" @keydown.enter.prevent="check()" />
      </label>
      <label class="block font-semibold text-slate-700">
        Diagnosis sekunder berurutan
        <textarea v-model="secondary" rows="2" maxlength="8000" autocomplete="off" aria-label="Diagnosis sekunder berurutan"
          class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono" />
      </label>
      <label class="block font-semibold text-slate-700">
        Kode tindakan
        <textarea v-model="procedures" rows="2" maxlength="8000" autocomplete="off" placeholder="86.22+2#86.22"
          class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono" />
      </label>
    </fieldset>
    <details class="rounded-lg border border-slate-200 p-3">
      <summary class="cursor-pointer font-semibold text-slate-700">Cari kode atau deskripsi</summary>
      <fieldset :disabled="disabled" class="mt-2 flex flex-wrap gap-2">
        <input v-model="keyword" aria-label="Cari di master kode" placeholder="Kode atau deskripsi" maxlength="100"
          class="min-w-[8rem] flex-1 rounded border border-slate-300 px-2 py-1.5" @keydown.enter.prevent="search" />
        <select v-model="kind" aria-label="Jenis kode" class="rounded border border-slate-300 px-2 py-1.5">
          <option value="">Semua jenis</option>
          <option value="DIAGNOSIS">Diagnosis</option>
          <option value="PROCEDURE">Tindakan</option>
          <option value="MORPHOLOGY">Morfologi</option>
        </select>
        <button type="button" :disabled="searching || keyword.trim().length < 2"
          class="inline-flex items-center gap-1 rounded border border-clinical-200 px-2 py-1.5 font-semibold text-clinical-700 disabled:opacity-50"
          @click="search"><Search class="h-3 w-3" />{{ searching ? 'Mencari…' : 'Cari' }}</button>
      </fieldset>
      <p v-if="searchError" role="status" class="mt-2 text-slate-600">{{ searchError }}</p>
      <ul v-if="found.length" class="mt-2 max-h-48 divide-y divide-slate-100 overflow-auto">
        <li v-for="entry in found" :key="entry.kind + entry.code" class="flex items-start justify-between gap-3 py-2">
          <span><strong class="font-mono">{{ entry.code }}</strong> · {{ entry.label }} · {{ entry.valid ? 'Valid' : 'Tidak valid' }}</span>
          <button v-if="entry.kind !== 'MORPHOLOGY'" type="button" :disabled="disabled"
            class="shrink-0 font-semibold text-clinical-700 underline" @click="addCode(entry)">Masukkan</button>
        </li>
      </ul>
    </details>
    <p v-if="groupingWarning" role="alert" class="text-amber-900">{{ groupingWarning }}</p>
    <div class="flex flex-wrap items-center justify-between gap-2">
      <p class="text-[11px] text-slate-500">
        <span v-if="checking || stale" class="inline-flex items-center gap-1.5 font-medium text-clinical-700">
          <RefreshCw class="h-3 w-3 animate-spin" aria-hidden="true" />
          Menganalisis kaidah 5.10.x…
        </span>
        <span v-else-if="result">Evaluasi otomatis aktif (debounce 350ms)</span>
      </p>
      <button type="button" :disabled="disabled || checking || Boolean(groupingWarning) || codes.length === 0"
        class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
        @click="check()">{{ checking ? 'Memeriksa…' : 'Periksa Koding' }}</button>
    </div>
    <p v-if="checkError" role="alert" class="text-rose-700">{{ checkError }}</p>

    <div v-if="result" role="status" class="space-y-2.5" :class="{ 'opacity-75 transition-opacity': stale || checking }">
      <p class="text-slate-500">Versi master · iDRG {{ result.versions.IDRG?.version ?? '—' }} · INA-CBG {{ result.versions.INA_CBG?.version ?? '—' }}</p>

      <!-- Live Co-Pilot 5.10.x Suggestions (Traffic-Light + 1-Click Actions, directly below Versi master and above findings) -->
      <section
        v-if="visibleSuggestions.length > 0 || dismissedCount > 0"
        aria-label="Asisten Koding 5.10.x Co-Pilot"
        class="space-y-2 rounded-xl border border-clinical-200 bg-clinical-50/40 p-3"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-center gap-1.5">
            <Sparkles class="h-3.5 w-3.5 text-clinical-700" aria-hidden="true" />
            <h4 class="text-xs font-bold text-slate-900">Asisten Koding 5.10.x (Co-Pilot)</h4>
            <span
              v-if="blockerCount > 0"
              class="rounded bg-rose-700 px-1.5 py-0.5 text-[10px] font-bold text-white tabular-nums"
            >
              {{ blockerCount }} Blocker
            </span>
            <span
              v-if="reviewCount > 0"
              class="rounded bg-amber-700 px-1.5 py-0.5 text-[10px] font-bold text-white tabular-nums"
            >
              {{ reviewCount }} Tinjau
            </span>
          </div>
          <button
            v-if="dismissedCount > 0"
            type="button"
            class="text-[11px] font-semibold text-clinical-700 underline hover:text-clinical-900"
            @click="restoreDismissed"
          >
            Tampilkan lagi ({{ dismissedCount }})
          </button>
        </div>

        <ul v-if="visibleSuggestions.length > 0" class="space-y-2">
          <li
            v-for="item in visibleSuggestions"
            :key="item.id"
            class="rounded-lg border px-3 py-2.5 text-xs"
            :class="suggestionCardStyle(item.severity).card"
          >
            <div class="flex flex-wrap items-start justify-between gap-2">
              <div class="flex flex-wrap items-center gap-1.5">
                <AlertCircle v-if="item.severity === 'BLOCKER'" class="h-3.5 w-3.5 shrink-0 text-rose-700" aria-hidden="true" />
                <span
                  class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wide"
                  :class="suggestionCardStyle(item.severity).badge"
                >
                  {{ suggestionCardStyle(item.severity).label }}
                </span>
                <span class="font-bold">{{ item.title }}</span>
              </div>
              <button
                type="button"
                class="shrink-0 text-[11px] font-semibold underline opacity-80 hover:opacity-100"
                @click="dismissSuggestion(item.id)"
              >
                {{ item.severity === 'BLOCKER' ? 'Tandai Sudah Dicek' : 'Abaikan' }}
              </button>
            </div>
            <p class="mt-1 leading-relaxed">{{ item.message }}</p>

            <!-- 1-Click Actions -->
            <div
              v-if="item.action_type && item.action_type !== 'NONE'"
              class="mt-2 flex flex-wrap items-center gap-1.5"
            >
              <template v-if="item.action_type === 'ADD_CODE' && item.action_payload?.codes?.length">
                <button
                  v-for="cand in item.action_payload.codes"
                  :key="cand"
                  type="button"
                  :disabled="disabled"
                  class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 font-mono text-[11px] font-semibold text-slate-900 shadow-sm hover:border-clinical-400 hover:bg-clinical-50 disabled:opacity-50"
                  @click="applyAddCode(item.action_payload?.kind, cand)"
                >
                  <Plus class="h-3 w-3 text-clinical-700" aria-hidden="true" />
                  <span>Tambah {{ cand }}</span>
                </button>
              </template>

              <button
                v-else-if="item.action_type === 'CONVERT_MULTIPLICITY' && item.action_payload?.target_token"
                type="button"
                :disabled="disabled"
                class="inline-flex items-center gap-1 rounded-md border border-amber-400 bg-white px-2.5 py-1 font-mono text-[11px] font-semibold text-amber-950 shadow-sm hover:bg-amber-100 disabled:opacity-50"
                @click="applyConvertMultiplicity(item.action_payload?.base_code, item.action_payload?.target_token)"
              >
                <span>Ubah ke {{ item.action_payload.target_token }}</span>
              </button>

              <button
                v-else-if="item.action_type === 'OPEN_QUICK_REF'"
                type="button"
                class="inline-flex items-center gap-1 rounded-md border border-clinical-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-800 shadow-sm hover:bg-clinical-50"
                @click="openQuickRefAction"
              >
                <BookOpen class="h-3 w-3" aria-hidden="true" />
                <span>Buka Referensi Cepat</span>
              </button>

              <button
                v-else-if="item.action_type === 'CREATE_DPJP_QUERY'"
                type="button"
                class="inline-flex items-center gap-1 rounded-md border border-clinical-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-clinical-800 shadow-sm hover:bg-clinical-50"
                @click="createDpjpQueryAction(item)"
              >
                <MessageSquarePlus class="h-3 w-3" aria-hidden="true" />
                <span>Buat Query DPJP</span>
              </button>
            </div>
          </li>
        </ul>
      </section>

      <article v-for="(finding, idx) in result.findings" :key="idx" class="rounded-lg border border-slate-200 px-3 py-2">
        <div class="flex flex-wrap items-center gap-1.5 font-semibold text-slate-800">
          <span class="font-mono">{{ finding.input.code }}</span>
          <span
            v-if="findingMultiplicity(finding.input) > 1"
            class="inline-flex items-center rounded bg-clinical-100 px-1.5 py-0.5 font-mono text-[10px] font-bold text-clinical-900"
            :title="`Multiplicity +${findingMultiplicity(finding.input)} dalam 1 setting`"
          >
            ×{{ findingMultiplicity(finding.input) }}
          </span>
          <span
            v-if="findingSettingCount(finding.input) > 1"
            class="inline-flex items-center rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-900"
            title="Tindakan tercatat pada beberapa setting terpisah (#)"
          >
            {{ findingSettingCount(finding.input) }} setting (#)
          </span>
          <span>· {{ finding.input.primary ? 'Diagnosis utama' : finding.input.kind === 'DIAGNOSIS' ? 'Diagnosis sekunder' : 'Tindakan' }}</span>
          <span v-if="finding.idrg || finding.ina_cbg" class="font-normal text-slate-700">· {{ finding.idrg?.label || finding.ina_cbg?.label }}</span>
        </div>
        <p class="mt-1 text-slate-600">iDRG {{ label(finding.idrg, 'IDRG') }} · INA-CBG {{ label(finding.ina_cbg, 'INA_CBG') }}</p>
        <ul v-if="finding.advice.length" class="mt-1 list-disc space-y-1 pl-4 text-amber-900">
          <li v-for="advice in finding.advice" :key="advice">{{ advice }}</li>
        </ul>
      </article>
      <div
        v-if="activeAuditFlags.length > 0"
        class="space-y-1.5 rounded-lg border border-amber-200 bg-amber-50/70 px-3 py-2 text-slate-900"
      >
        <p class="flex items-center gap-1.5 font-semibold text-amber-950">
          <ShieldAlert class="h-3.5 w-3.5 text-amber-700" aria-hidden="true" />
          Catatan Audit Klinis Aktif ({{ activeAuditFlags.length }})
        </p>
        <ul class="space-y-1">
          <li v-for="(flag, idx) in activeAuditFlags" :key="`${flag.code}-${idx}`" class="leading-snug">
            <span
              class="mr-1.5 inline-block rounded px-1.5 py-0.5 text-[10px] font-bold uppercase"
              :class="auditBadgeClass(flag.severity)"
            >
              {{ flag.severity }}
            </span>
            <span class="font-medium">{{ flag.message }}</span>
            <span v-if="flag.action_hint" class="block pl-1 text-[11px] text-slate-700">
              → {{ flag.action_hint }}
            </span>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>
