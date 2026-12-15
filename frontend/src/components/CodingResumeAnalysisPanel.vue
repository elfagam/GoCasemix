<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { FileText, MessageSquarePlus } from 'lucide-vue-next'
import { ApiError, checkCodingMaster, getCodingResume } from '@/lib/api'
import { buildResumeComparison, comparisonStatus, indexIDRGMaster, primaryResumeAdvice } from '@/lib/codingResume'
import type { ResumeCheckFields } from '@/lib/codingResume'
import { formatWitaDateTime } from '@/lib/format'
import type { CodingCheckResult, EKlaimCodingDetail, RIChecklistResume } from '@/types/casemix'

const props = defineProps<{
  noSep: string
  scope: string
  snapshot: EKlaimCodingDetail | null
  disabled?: boolean
}>()
const emit = defineEmits<{ useCodes: [fields: ResumeCheckFields] }>()
const router = useRouter()
const open = ref(false)
const resume = ref<(RIChecklistResume & { read_at: string }) | null>(null)
const result = ref<CodingCheckResult | null>(null)
const loading = ref(false)
const checking = ref(false)
const resumeError = ref('')
const canRetry = ref(false)
const masterError = ref('')
let resumeRequest: AbortController | undefined

const comparison = computed(() => resume.value ? buildResumeComparison(resume.value, props.snapshot) : null)
const master = computed(() => indexIDRGMaster(result.value))
const sourceNotes = computed(() => resume.value?.fields?.filter(field => field.text) ?? [])
const advice = computed(() => comparison.value ? primaryResumeAdvice(comparison.value, master.value) : '')
const noDiagnosis = computed(() => {
  const grouping = props.snapshot?.idrg
  return grouping?.state === 'UNGROUPABLE' &&
    (grouping.code === '3610799' || /\bno diagnosis found\b/i.test(grouping.description ?? ''))
})

const dpjpQueryDraft = computed<{ format: 'A' | 'B' | 'C'; fakta: string } | null>(() => {
  const comp = comparison.value
  if (!comp) return null
  const primaryCode = comp.loadable.primary
  if (!primaryCode) {
    return {
      format: 'B',
      fakta: 'Diagnosis utama pada resume medis SIMRS belum tercatat spesifik. Mohon klarifikasi diagnosis utama sesuai dokumentasi klinis.',
    }
  }
  if (primaryCode.endsWith('.9')) {
    return {
      format: 'A',
      fakta: `Diagnosis utama pada resume tercatat ${primaryCode} (tidak spesifik). Mohon klarifikasi spesifikasi klinis sesuai hasil pemeriksaan pada resume medis.`,
    }
  }
  const mismatchedRow = comp.rows.find((row) => comparisonStatus(row, master.value) === 'Tinjau perbedaan kode')
  if (mismatchedRow) {
    return {
      format: 'C',
      fakta: `Terdapat perbedaan pencatatan kode pada bagian ${mismatchedRow.label.toLowerCase()} antara resume SIMRS dan isian E-Klaim. Mohon konfirmasi sesuai dokumentasi klinis.`,
    }
  }
  return null
})

function openDpjpQueryFromResume(): void {
  const draft = dpjpQueryDraft.value
  if (!draft) return
  void router.push({
    path: '/query-dpjp',
    query: {
      new_query: '1',
      no_sep: props.noSep,
      format: draft.format,
      fakta: draft.fakta,
    },
  })
}

function reset(): void {
  resumeRequest?.abort()
  resume.value = null
  resumeError.value = ''
  loading.value = false
  canRetry.value = false
  open.value = false
}

async function loadResume(): Promise<void> {
  if (props.disabled || loading.value) return
  resumeRequest?.abort()
  const request = new AbortController()
  resumeRequest = request
  resume.value = null
  resumeError.value = ''
  canRetry.value = false
  loading.value = true
  try {
    const data = await getCodingResume(props.noSep, props.scope, request.signal)
    if (!request.signal.aborted) resume.value = data
  } catch (err) {
    if (!request.signal.aborted) {
      const apiError = err instanceof ApiError ? err : null
      resumeError.value = apiError?.message ?? 'Resume SIMRS gagal dimuat.'
      canRetry.value = !apiError || apiError.status >= 500 && apiError.code !== 'RESUME_SOURCE_UNAVAILABLE'
    }
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

function toggle(): void {
  if (open.value) {
    reset()
    return
  }
  open.value = true
  void loadResume()
}

watch(() => [props.noSep, props.scope], reset)
onBeforeUnmount(reset)

watch(comparison, async (analysis, _, onCleanup) => {
  result.value = null
  masterError.value = ''
  checking.value = false
  if (!analysis?.inputs.length) return
  if (analysis.inputs.length > 250) {
    masterError.value = 'Validasi master otomatis memerlukan paling banyak 250 kode per pemeriksaan.'
    return
  }
  const request = new AbortController()
  onCleanup(() => request.abort())
  checking.value = true
  try {
    const data = await checkCodingMaster('IDRG', analysis.inputs, request.signal)
    if (!request.signal.aborted) result.value = data
  } catch (err) {
    if (!request.signal.aborted) masterError.value = err instanceof ApiError ? err.message : 'Master iDRG belum dapat diperiksa.'
  } finally {
    if (!request.signal.aborted) checking.value = false
  }
})
</script>

<template>
  <section class="no-print space-y-3 rounded-lg border border-slate-200 bg-white px-3 py-2.5 text-xs" aria-label="Analisis Resume SIMRS">
    <button type="button" :disabled="disabled" :aria-expanded="open"
      class="inline-flex items-center gap-2 font-semibold text-clinical-700 underline underline-offset-2 disabled:opacity-50" @click="toggle">
      <FileText class="h-4 w-4" aria-hidden="true" />{{ open ? 'Tutup Analisis Resume SIMRS' : 'Analisis Resume SIMRS' }}
    </button>

    <template v-if="open">
      <p v-if="loading" role="status" class="text-slate-600">Membaca resume rawat inap dari Khanza…</p>
      <div v-else-if="resumeError" class="space-y-2 text-rose-700">
        <p role="alert">{{ resumeError }}</p>
        <button v-if="canRetry" type="button" :disabled="disabled" class="font-semibold underline" @click="loadResume">Coba lagi</button>
      </div>
      <template v-else-if="resume && comparison">
        <p class="text-slate-600">
          Khanza dibaca {{ formatWitaDateTime(resume.read_at) }} WITA
          <span v-if="snapshot"> · E-Klaim dibaca {{ formatWitaDateTime(snapshot.read_at) }} WITA</span>
          <span v-else> · Data iDRG belum terbaca</span>
        </p>
        <p v-if="noDiagnosis" class="font-semibold text-rose-700">Grouper iDRG melaporkan diagnosis tidak ditemukan.</p>
        <div class="overflow-x-auto rounded-lg border border-slate-200">
          <table class="w-full min-w-[340px] text-left">
            <thead class="bg-slate-50 text-slate-700">
              <tr><th scope="col" class="px-2 py-2">Kode</th><th scope="col" class="px-2 py-2">Resume Khanza</th><th scope="col" class="px-2 py-2">iDRG E-Klaim</th></tr>
            </thead>
            <tbody class="divide-y divide-slate-100">
              <tr v-for="row in comparison.rows" :key="row.id" class="align-top">
                <th scope="row" class="w-1/4 px-2 py-2 font-semibold text-slate-800">{{ row.label }}</th>
                <td class="px-2 py-2">
                  <ul v-if="row.khanza.some(entry => entry.code || entry.name)" class="space-y-1">
                    <template v-for="(entry, index) in row.khanza" :key="index">
                      <li v-if="entry.code || entry.name" class="break-words"><span class="font-mono">{{ entry.code }}</span><template v-if="entry.code && entry.name"> · </template>{{ entry.name }}</li>
                    </template>
                  </ul>
                  <span v-else class="text-slate-600">Belum tercatat</span>
                </td>
                <td class="px-2 py-2">
                  <p v-if="row.eKlaim.codes.length" class="break-words font-mono">{{ row.eKlaim.codes.join(' · ') }}</p>
                  <p class="text-slate-600">{{ comparisonStatus(row, master) }}</p>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="checking" role="status" class="text-slate-600">Memeriksa kode pada master iDRG…</p>
        <p v-else-if="masterError" role="status" class="text-amber-900">{{ masterError }}</p>
        <p v-else-if="result?.versions.IDRG" class="text-slate-600">Master iDRG {{ result.versions.IDRG.version }}</p>
        <p v-if="comparison.rows[2]?.eKlaim.codes.some(code => code.includes('+'))" class="text-slate-600">Perbandingan tindakan memakai daftar kode. Periksa kuantitas pada E-Klaim.</p>
        <p class="rounded-md bg-clinical-50 px-2.5 py-2 font-medium text-clinical-900">{{ advice }}</p>
        <details v-if="sourceNotes.length" class="rounded-md border border-slate-200 px-2.5 py-2">
          <summary class="cursor-pointer font-semibold text-slate-700">Isi resume SIMRS</summary>
          <dl class="mt-2 divide-y divide-slate-100">
            <div v-for="field in sourceNotes" :key="field.label" class="py-2">
              <dt class="font-semibold text-slate-800">{{ field.label }}</dt>
              <dd class="whitespace-pre-wrap break-words text-slate-700">{{ field.text }}</dd>
            </div>
          </dl>
        </details>
        <div class="flex flex-wrap items-center gap-3">
          <button v-if="comparison.loadable.primary || comparison.loadable.secondary || comparison.loadable.procedures"
            type="button" :disabled="disabled" class="font-semibold text-clinical-700 underline disabled:opacity-50"
            @click="emit('useCodes', comparison.loadable)">Gunakan untuk Periksa Koding</button>
          <button v-if="dpjpQueryDraft" type="button" :disabled="disabled"
            class="inline-flex items-center gap-1 rounded-md border border-clinical-200 bg-white px-2.5 py-1 font-semibold text-clinical-800 hover:bg-clinical-50 disabled:opacity-50"
            @click="openDpjpQueryFromResume">
            <MessageSquarePlus class="h-3.5 w-3.5" aria-hidden="true" />
            <span>Buat Query DPJP</span>
          </button>
        </div>
      </template>
    </template>
  </section>
</template>
