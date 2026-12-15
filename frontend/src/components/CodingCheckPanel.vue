<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { BookOpen, Search, ShieldAlert } from 'lucide-vue-next'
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
  disabled?: boolean
}>()
const master = ref<CodingMaster>('IDRG')
const primary = ref('')
const secondary = ref('')
const procedures = ref('')
const loadedFromResume = ref(false)
const result = ref<CodingCheckResult | null>(null)
const checkError = ref('')
const checking = ref(false)
const keyword = ref('')
const kind = ref<CodingKind | ''>('')
const found = ref<CodingMasterEntry[]>([])
const searchError = ref('')
const searching = ref(false)
let checkRequest: AbortController | undefined
let searchRequest: AbortController | undefined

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

watch([primary, secondary, procedures, master], () => {
  checkRequest?.abort()
  checking.value = false
  result.value = null
  checkError.value = ''
})

watch([keyword, kind, master], () => {
  searchRequest?.abort()
  searching.value = false
  found.value = []
  searchError.value = ''
})

onBeforeUnmount(() => {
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

async function check(): Promise<void> {
  if (props.disabled || checking.value || groupingWarning.value || codes.value.length === 0) return
  checkError.value = ''
  result.value = null
  if (splitCodingCodes(primary.value).length > 1 || codes.value.length > 250) {
    checkError.value = 'Masukkan paling banyak satu diagnosis utama dan 250 kode per pemeriksaan.'
    return
  }
  checkRequest = new AbortController()
  const { signal } = checkRequest
  checking.value = true
  try {
    const data = await checkCodingMaster(master.value, codes.value, signal)
    if (!signal.aborted) result.value = data
  } catch (err) {
    if (!signal.aborted) checkError.value = err instanceof ApiError ? err.message : 'Gagal memeriksa kode.'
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
          class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono" @keydown.enter.prevent="check" />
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
    <div class="flex justify-end">
      <button type="button" :disabled="disabled || checking || Boolean(groupingWarning) || codes.length === 0"
        class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
        @click="check">{{ checking ? 'Memeriksa…' : 'Periksa Koding' }}</button>
    </div>
    <p v-if="checkError" role="alert" class="text-rose-700">{{ checkError }}</p>
    <div v-if="result" role="status" class="space-y-2">
      <p class="text-slate-500">Versi master · iDRG {{ result.versions.IDRG?.version ?? '—' }} · INA-CBG {{ result.versions.INA_CBG?.version ?? '—' }}</p>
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
