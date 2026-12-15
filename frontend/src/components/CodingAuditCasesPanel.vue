<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ClipboardCheck, Plus } from 'lucide-vue-next'
import ClaimSepField from '@/components/ClaimSepField.vue'
import CodingAuditSuggestionsPanel from '@/components/CodingAuditSuggestionsPanel.vue'
import CodingCheckPanel from '@/components/CodingCheckPanel.vue'
import CodingResumeAnalysisPanel from '@/components/CodingResumeAnalysisPanel.vue'
import { ApiError, getCodingAuditCase, listCodingAuditCases, saveCodingAuditCase } from '@/lib/api'
import type { ResumeCheckFields } from '@/lib/codingResume'
import { formatRupiah, formatSmfLabel } from '@/lib/format'
import type {
  CodingAuditCase, CodingAuditCaseDetail, CodingAuditOutcome, CodingAuditPurpose, OperationalClaimOption,
} from '@/types/casemix'

const props = defineProps<{
  year: number; month: number | null; scope: string; smfOptions: { value: string; label: string }[]
}>()
const emit = defineEmits<{ saved: []; openQuickRef: [] }>()
const items = ref<CodingAuditCase[]>([])
const show = ref(false)
const fixedSep = ref('')
const panelRoot = ref<HTMLElement | null>(null)
const editor = ref<HTMLElement | null>(null)
const requestedPurpose = ref<CodingAuditPurpose>('PRIORITAS')
const revision = ref(0)
const coverage = computed(() => {
  if (detail.value?.sampel_rutin) return 'Sampel rutin D05'
  if (detail.value?.audit?.tujuan === 'RUTIN_MANUAL' && detail.value.audit.hasil !== 'DRAFT') return 'Telaah rutin terdahulu'
  return 'Telaah prioritas'
})
const idrgSnapshot = computed(() => detail.value?.coding?.idrg)
const idrgFromEKlaim = computed(() => {
  const grouping = detail.value?.eklaim
  const snapshot = idrgSnapshot.value
  if (snapshot?.state === 'UNGROUPABLE') return null
  const code = grouping?.idrg_code || snapshot?.code
  if (!code) return null
  const tariff = grouping?.tarif_idrg_simulasi ?? (snapshot?.code === code ? snapshot.tariff : null)
  return { code, tariff }
})
const detail = ref<CodingAuditCaseDetail | null>(null)
const inspection = ref(false)
const resumeFields = ref<ResumeCheckFields | null>(null)
const loading = ref(false)
const opening = ref(false)
const saving = ref(false)
const listError = ref('')
const formError = ref('')
const feedback = ref('')
const koder = ref('')
const outcome = ref<CodingAuditOutcome>('DRAFT')
const note = ref('')
const initialTariff = ref<number | ''>('')
const correctedTariff = ref<number | ''>('')
const grouper = ref('')
let listRequest: AbortController | undefined
let detailRequest: AbortController | undefined

const outcomeLabels: Record<CodingAuditOutcome, string> = {
  DRAFT: 'Draf', BENAR: 'Benar', PERLU_KOREKSI: 'Perlu koreksi',
}
const authorLocked = computed(() => Boolean(detail.value?.kode_koder || (detail.value?.audit && detail.value.audit.hasil !== 'DRAFT')))
const impactLabel = computed(() => {
  if (initialTariff.value === '' || correctedTariff.value === '') return 'Belum diukur'
  return initialTariff.value === correctedTariff.value ? 'Tanpa perubahan tarif' : 'Berdampak tarif'
})

async function loadList(): Promise<void> {
  listRequest?.abort()
  const request = new AbortController()
  listRequest = request
  loading.value = true
  listError.value = ''
  try {
    const rows = await listCodingAuditCases(props.year, props.month, props.scope, request.signal)
    if (!request.signal.aborted) items.value = rows
  } catch (err) {
    if (!request.signal.aborted) {
      items.value = []
      listError.value = err instanceof ApiError ? err.message : 'Gagal memuat telaah SEP.'
    }
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

async function openSEP(noSep: string): Promise<void> {
  detailRequest?.abort()
  detail.value = null
  inspection.value = false
  resumeFields.value = null
  formError.value = ''
  opening.value = Boolean(noSep)
  if (!noSep) return
  const request = new AbortController()
  detailRequest = request
  try {
    const next = await getCodingAuditCase(noSep, props.scope, request.signal)
    if (request.signal.aborted) return
    detail.value = next
    const audit = next.audit
    koder.value = audit && audit.hasil !== 'DRAFT' ? audit.kode_koder : (next.kode_koder || audit?.kode_koder || '')
    outcome.value = audit?.hasil ?? 'DRAFT'
    note.value = audit?.catatan ?? ''
    initialTariff.value = audit?.tarif_awal ?? ''
    correctedTariff.value = audit?.tarif_koreksi ?? ''
    grouper.value = audit?.versi_grouper ?? ''
  } catch (err) {
    if (!request.signal.aborted) formError.value = err instanceof ApiError ? err.message : 'Gagal memuat rincian SEP.'
  } finally {
    if (!request.signal.aborted) opening.value = false
  }
}

function openEditor(noSep = '', purpose: CodingAuditPurpose = 'PRIORITAS'): void {
  if (saving.value) return
  requestedPurpose.value = purpose
  fixedSep.value = noSep
  feedback.value = ''
  show.value = true
  void nextTick(() => editor.value?.scrollIntoView({ block: 'nearest' }))
  void openSEP(noSep)
}

function openForReview(noSep: string): void {
  if (saving.value || !noSep.trim()) return
  requestedPurpose.value = 'PRIORITAS'
  fixedSep.value = noSep.trim()
  feedback.value = ''
  show.value = true
  void nextTick(() => {
    const target = editor.value ?? panelRoot.value
    target?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  })
  void openSEP(noSep.trim())
}

defineExpose({ openForReview })

function selectSEP(claim: OperationalClaimOption | null): void {
  void openSEP(claim?.no_sep ?? '')
}

function useResumeCodes(fields: ResumeCheckFields): void {
  resumeFields.value = { ...fields }
  inspection.value = true
}

function toggleCodingCheck(): void {
  resumeFields.value = null
  inspection.value = !inspection.value
}

function closeEditor(): void {
  detailRequest?.abort()
  show.value = false
}

watch(() => [props.year, props.month, props.scope], () => {
  if (!saving.value) closeEditor()
  void loadList()
}, { immediate: true })
onBeforeUnmount(() => {
  listRequest?.abort()
  detailRequest?.abort()
})

function refreshCoverage(): void {
  revision.value++
  emit('saved')
}

async function save(): Promise<void> {
  const opened = detail.value
  if (!opened || saving.value || !koder.value.trim()) return
  const tariff = (value: number | '') => value === '' ? null : value
  saving.value = true
  formError.value = ''
  try {
    const saved = await saveCodingAuditCase(opened.no_sep, props.scope, {
      tujuan: opened.sampel_rutin ? 'SAMPEL_RUTIN' : requestedPurpose.value,
      kode_koder: koder.value,
      hasil: outcome.value,
      catatan: note.value,
      tarif_awal: outcome.value === 'BENAR' ? null : tariff(initialTariff.value),
      tarif_koreksi: outcome.value === 'BENAR' ? null : tariff(correctedTariff.value),
      versi_grouper: outcome.value === 'BENAR' ? '' : grouper.value,
    })
    feedback.value = saved.hasil === 'DRAFT' ? 'Draf telaah SEP tersimpan.' : saved.masuk_d05
      ? 'Telaah terverifikasi tersimpan dan masuk rekap D05.'
      : 'Telaah prioritas terverifikasi tersimpan. Hasil akan masuk D05 jika SEP terpilih dalam sampel rutin.'
    closeEditor()
    refreshCoverage()
    void loadList()
  } catch (err) {
    formError.value = err instanceof ApiError ? err.message : 'Gagal menyimpan telaah SEP.'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section ref="panelRoot" class="card-surface overflow-hidden" aria-label="Telaah Audit Koding per SEP">
    <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-100 px-4 py-3">
      <div>
        <h3 class="flex items-center gap-2 text-sm font-semibold text-slate-900">
          <ClipboardCheck class="h-4 w-4 text-clinical-700" /> Telaah Audit Koding per SEP
        </h3>
        <p class="mt-1 text-xs text-slate-600">Gunakan daftar saran atau pilih SEP untuk ditelaah.</p>
      </div>
      <button type="button" class="inline-flex items-center gap-1 rounded-lg bg-clinical-600 px-3 py-2 text-xs font-semibold text-white hover:bg-clinical-700"
        @click="openEditor()"><Plus class="h-4 w-4" /> Telaah SEP</button>
    </div>

    <p v-if="feedback" role="status" class="mx-4 mt-3 rounded-lg bg-emerald-50 px-3 py-2 text-xs text-emerald-800">{{ feedback }}</p>

    <div v-if="show" ref="editor" class="space-y-3 border-b border-slate-200 bg-slate-50 p-4 text-xs">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h4 class="font-semibold text-slate-800">{{ fixedSep ? 'Telaah SEP' : 'Pilih SEP untuk ditelaah' }}</h4>
        <button type="button" :disabled="saving" class="font-semibold text-slate-600 underline" @click="closeEditor">Tutup</button>
      </div>
      <ClaimSepField id="coding-audit-sep" :existing-sep="fixedSep || undefined" :disabled="saving" @select="selectSEP" />
      <p v-if="opening" role="status" class="text-slate-600">Memuat rincian SEP…</p>
      <p v-if="formError" role="alert" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">{{ formError }}</p>

      <template v-if="detail">
        <p class="text-slate-600">Pulang {{ detail.tgl_pulang }} · {{ detail.jenis_rawat }} · {{ formatSmfLabel(detail.smf_code) }} · {{ coverage }}</p>
        <div class="flex flex-wrap items-center gap-3 rounded-lg border border-slate-200 bg-white px-3 py-2">
          <span><strong>Hasil Grouper INA-CBG</strong> {{ detail.ina_cbg_code || '—' }} · {{ formatRupiah(detail.tarif_inacbg || null) }}</span>
          <div class="space-y-1">
            <p v-if="idrgFromEKlaim">
              <strong>iDRG E-Klaim</strong> {{ idrgFromEKlaim.code }} ·
              {{ idrgFromEKlaim.tariff == null ? 'Tarif belum tersedia' : formatRupiah(idrgFromEKlaim.tariff) }}
            </p>
            <p v-else-if="idrgSnapshot?.state === 'UNGROUPABLE'" class="text-rose-700">
              <strong>iDRG E-Klaim</strong> Gagal dikelompokkan<span v-if="idrgSnapshot.code"> · {{ idrgSnapshot.code }}</span>
            </p>
            <p v-else><strong>iDRG E-Klaim</strong> Hasil belum tersedia</p>
            <p v-if="detail.record">
              <strong>iDRG paralel</strong>
              <span v-if="detail.record.status === 'DRAFT'"> Draf · </span>
              {{ detail.record.idrg_code || 'Kode belum tersedia' }} ·
              {{ detail.record.tarif_idrg_simulasi == null ? 'Tarif belum tersedia' : formatRupiah(detail.record.tarif_idrg_simulasi) }}
            </p>
          </div>
          <button type="button" :aria-expanded="inspection" class="ml-auto font-semibold text-clinical-700 underline" @click="toggleCodingCheck">
            {{ inspection ? 'Tutup Periksa Koding' : 'Periksa Koding' }}
          </button>
        </div>
        <CodingResumeAnalysisPanel v-if="detail.jenis_rawat === 'RI'" :no-sep="detail.no_sep" :scope="scope"
          :snapshot="detail.coding" :disabled="saving" @use-codes="useResumeCodes" />
        <CodingCheckPanel v-if="inspection" :claim="detail" :no-sep="detail.no_sep"
          :context="{ jenis_rawat: detail.jenis_rawat }" :resume-fields="resumeFields" :disabled="saving"
          @open-quick-ref="emit('openQuickRef')" />
        <form class="space-y-3" @submit.prevent="save">
          <fieldset :disabled="saving" class="grid gap-3 sm:grid-cols-2">
            <label class="block font-semibold text-slate-700">
              Kode koder
              <input v-model="koder" required :readonly="authorLocked" maxlength="32"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono read-only:bg-slate-100" />
            </label>
            <label class="block font-semibold text-slate-700">
              Hasil telaah
              <select v-model="outcome" class="mt-1 w-full rounded-lg border border-slate-300 bg-white px-3 py-2">
                <option v-for="(label, value) in outcomeLabels" :key="value" :value="value">{{ label }}</option>
              </select>
            </label>
            <label class="block font-semibold text-slate-700 sm:col-span-2">
              Catatan telaah
              <textarea v-model="note" :required="outcome === 'PERLU_KOREKSI'" maxlength="1000" rows="2"
                placeholder="Kode awal, koreksi, dan rujukan bukti. Hindari identitas pasien."
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2" />
            </label>
            <template v-if="outcome !== 'BENAR'">
              <label class="block font-semibold text-slate-700">
                Tarif sebelum koreksi (Rp)
                <input v-model.number="initialTariff" type="number" min="1" step="1" class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2" />
              </label>
              <label class="block font-semibold text-slate-700">
                Tarif sesudah koreksi (Rp)
                <input v-model.number="correctedTariff" type="number" min="1" step="1" class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2" />
              </label>
              <label class="block font-semibold text-slate-700 sm:col-span-2">
                Grouper dan versi untuk kedua tarif
                <input v-model="grouper" maxlength="100" class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2" />
              </label>
            </template>
          </fieldset>

          <div class="flex flex-wrap items-center justify-end gap-2">
            <span v-if="outcome === 'PERLU_KOREKSI'" class="mr-auto text-slate-600">{{ impactLabel }}</span>
            <button type="submit" :disabled="saving || !koder.trim()" class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white disabled:opacity-50">
              {{ saving ? 'Menyimpan…' : outcome === 'DRAFT' ? 'Simpan Draf' : 'Simpan Hasil Telaah' }}
            </button>
          </div>
        </form>
      </template>
    </div>

    <CodingAuditSuggestionsPanel :year="year" :month="month" :scope="scope" :smf-options="smfOptions"
      :revision="revision" :disabled="saving" @open="openEditor" @sampled="refreshCoverage" />

    <h4 class="px-4 pt-3 text-xs font-semibold text-slate-800">Riwayat Telaah SEP</h4>
    <p v-if="loading" role="status" class="px-4 py-4 text-xs text-slate-500">Memuat telaah SEP…</p>
    <p v-else-if="listError" role="alert" class="px-4 py-4 text-xs text-rose-700">{{ listError }}</p>
    <p v-else-if="!items.length" class="px-4 py-4 text-xs text-slate-600">Belum ada telaah SEP pada periode dan SMF ini.</p>
    <div v-else class="overflow-x-auto">
      <table class="w-full text-xs">
        <thead class="border-b border-slate-100 bg-slate-50 text-left text-slate-700">
          <tr><th class="px-4 py-2">SEP</th><th class="px-4 py-2">Koder dan SMF</th><th class="px-4 py-2">Hasil</th>
            <th class="px-4 py-2">Dampak Tarif</th><th class="px-4 py-2">Aksi</th></tr>
        </thead>
        <tbody class="divide-y divide-slate-100">
          <tr v-for="row in items" :key="row.id">
            <td class="px-4 py-2"><span class="font-mono">{{ row.no_sep }}</span><span class="block text-slate-500">{{ row.tgl_pulang }} · {{ row.jenis_rawat }}</span></td>
            <td class="px-4 py-2">{{ row.kode_koder }} · {{ formatSmfLabel(row.smf_code) }}</td>
            <td class="px-4 py-2">{{ outcomeLabels[row.hasil] }}
              <span class="block text-slate-600">{{ row.sampel_rutin ? 'Sampel rutin' : row.tujuan === 'RUTIN_MANUAL' ? 'Rutin terdahulu' : 'Prioritas' }}{{ row.masuk_d05 ? ' · D05' : '' }}</span>
            </td>
            <td class="px-4 py-2">
              {{ row.hasil !== 'PERLU_KOREKSI' ? '—' : row.tarif_awal == null || row.tarif_koreksi == null ?
                'Belum diukur' : formatRupiah(row.tarif_koreksi - row.tarif_awal) }}
            </td>
            <td class="px-4 py-2"><button type="button" class="font-semibold text-clinical-700 underline" @click="openEditor(row.no_sep)">Buka</button></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>
