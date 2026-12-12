<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Check, Copy, FileText, Printer, ShieldCheck, X } from 'lucide-vue-next'
import {
  ensureLockedNeutralOptions,
  formatDpjpQueryForRme,
  getDpjpFormatMeta,
} from '@/lib/dpjpQueryToolkit'
import { formatSmfLabel, formatWitaDateTime } from '@/lib/format'
import type { DPJPQuery } from '@/types/casemix'

interface Props {
  query: DPJPQuery | null
}

const props = defineProps<Props>()

const emit = defineEmits<{
  close: []
}>()

const copied = ref(false)
const copyError = ref<string | null>(null)
let copyTimer: number | null = null
let printCleanupTimer: number | null = null

const formatMeta = computed(() => getDpjpFormatMeta(props.query?.format_query))

const printableOptions = computed<string[]>(() =>
  ensureLockedNeutralOptions(props.query?.opsi_jawaban),
)

const smfLabel = computed<string>(() =>
  props.query ? formatSmfLabel(props.query.smf_code) : '',
)

const waktuQueryLabel = computed<string>(() =>
  props.query ? `${formatWitaDateTime(props.query.waktu_query)} WITA` : '',
)

const waktuJawabLabel = computed<string>(() =>
  props.query?.waktu_jawab ? `${formatWitaDateTime(props.query.waktu_jawab)} WITA` : '',
)

function clearCopyTimer(): void {
  if (copyTimer !== null) {
    window.clearTimeout(copyTimer)
    copyTimer = null
  }
}

function cleanupPrintMode(): void {
  document.body.classList.remove('printing-dpjp-query')
  window.removeEventListener('afterprint', cleanupPrintMode)
  if (printCleanupTimer !== null) {
    window.clearTimeout(printCleanupTimer)
    printCleanupTimer = null
  }
}

async function copyForRme(): Promise<void> {
  if (!props.query) return
  copyError.value = null
  const text = formatDpjpQueryForRme(props.query)

  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      await navigator.clipboard.writeText(text)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.setAttribute('readonly', '')
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      const ok = document.execCommand('copy')
      document.body.removeChild(textarea)
      if (!ok) {
        throw new Error('Clipboard fallback failed')
      }
    }
    copied.value = true
    clearCopyTimer()
    copyTimer = window.setTimeout(() => {
      copied.value = false
    }, 3000)
  } catch {
    copyError.value = 'Gagal menyalin otomatis. Silakan cetak lembar atau salin manual.'
  }
}

function handlePrint(): void {
  if (!props.query) return
  document.body.classList.add('printing-dpjp-query')
  window.addEventListener('afterprint', cleanupPrintMode, { once: true })
  if (printCleanupTimer !== null) {
    window.clearTimeout(printCleanupTimer)
  }
  printCleanupTimer = window.setTimeout(cleanupPrintMode, 15000)
  window.print()
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && props.query) {
    emit('close')
  }
}

watch(
  () => props.query,
  (val) => {
    copied.value = false
    copyError.value = null
    if (val) {
      window.addEventListener('keydown', handleKeydown)
    } else {
      window.removeEventListener('keydown', handleKeydown)
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  clearCopyTimer()
  cleanupPrintMode()
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="query"
      class="dpjp-query-print-portal fixed inset-0 z-50 flex items-center justify-center bg-slate-900/60 p-4 backdrop-blur-[1px]"
      @click.self="emit('close')"
    >
      <div
        class="dpjp-query-print-card flex max-h-[92vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl bg-white shadow-2xl"
      >
        <!-- Modal Action Toolbar (Hidden when printing) -->
        <div
          class="no-print flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-slate-50 px-5 py-3.5"
        >
          <div class="flex items-center gap-2.5">
            <div class="flex h-8 w-8 items-center justify-center rounded-lg bg-clinical-100 text-clinical-700">
              <FileText class="h-4 w-4" />
            </div>
            <div>
              <h3 class="text-sm font-bold text-slate-900">
                Lembar Query Koder ke DPJP (FRM-003)
              </h3>
              <p class="text-[11px] text-slate-500">
                Siap cetak A4 atau salin ke RME · Zero-PII (tanpa data identitas pasien)
              </p>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg border border-clinical-300 bg-white px-3 py-1.5 text-xs font-semibold text-clinical-700 shadow-sm transition hover:bg-clinical-50"
              @click="copyForRme()"
            >
              <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-600" />
              <Copy v-else class="h-3.5 w-3.5" />
              <span>{{ copied ? 'Tersalin ke Clipboard!' : 'Salin Teks untuk RME' }}</span>
            </button>
            <button
              type="button"
              class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm transition hover:bg-clinical-700"
              @click="handlePrint()"
            >
              <Printer class="h-3.5 w-3.5" />
              <span>Cetak Lembar Query</span>
            </button>
            <button
              type="button"
              aria-label="Tutup modal lembar query"
              class="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-200/70 hover:text-slate-700"
              @click="emit('close')"
            >
              <X class="h-4 w-4" />
            </button>
          </div>
        </div>

        <!-- Copy Toast / Feedback Banner -->
        <div
          v-if="copied"
          class="no-print flex items-center gap-2 border-b border-emerald-200 bg-emerald-50 px-5 py-2 text-xs font-medium text-emerald-800"
        >
          <Check class="h-3.5 w-3.5 shrink-0 text-emerald-600" />
          <span>Teks Lembar Query (Zero-PII) berhasil disalin. Silakan tempel (Ctrl+V / Cmd+V) ke catatan RME.</span>
        </div>
        <div
          v-else-if="copyError"
          class="no-print border-b border-rose-200 bg-rose-50 px-5 py-2 text-xs font-medium text-rose-800"
        >
          {{ copyError }}
        </div>

        <!-- Printable Official Hospital Sheet -->
        <div class="dpjp-query-sheet-body overflow-y-auto p-6 text-slate-900">
          <article class="rounded-xl border border-slate-300 bg-white p-6">
            <!-- Hospital Header -->
            <header class="flex flex-wrap items-start justify-between gap-4 border-b-2 border-slate-800 pb-4">
              <div>
                <p class="text-[10px] font-bold uppercase tracking-wider text-slate-500">
                  RSUD Prof. dr. H. Aloei Saboe · Unit Casemix &amp; Rekam Medis
                </p>
                <h1 class="mt-0.5 text-base font-extrabold tracking-tight text-slate-950">
                  LEMBAR QUERY KLARIFIKASI KODER KE DPJP
                </h1>
                <p class="mt-0.5 text-[11px] text-slate-600">
                  Formulir Resmi FRM-003 · Standar Etika Koding Netral &amp; Kepatuhan Zero-PII
                </p>
              </div>
              <div class="text-right">
                <span
                  class="inline-flex items-center rounded-md border px-2.5 py-1 text-[11px] font-bold"
                  :class="
                    formatMeta
                      ? formatMeta.badgeClass
                      : 'border-slate-300 bg-slate-100 text-slate-700'
                  "
                >
                  {{ formatMeta ? formatMeta.fullTitle : 'Query Klarifikasi Klinis' }}
                </span>
                <p class="mt-1 text-[10px] font-medium text-slate-500">
                  Target Respons SLA: ≤ 48 Jam
                </p>
              </div>
            </header>

            <!-- Zero-PII Metadata Table -->
            <section class="mt-4 grid grid-cols-1 gap-x-6 gap-y-2.5 rounded-lg border border-slate-200 bg-slate-50/70 p-4 text-xs sm:grid-cols-2">
              <div class="flex items-baseline justify-between gap-2 border-b border-dotted border-slate-300 pb-1">
                <span class="font-semibold text-slate-600">No. SEP</span>
                <span class="font-mono font-bold text-slate-950">{{ query.no_sep }}</span>
              </div>
              <div class="flex items-baseline justify-between gap-2 border-b border-dotted border-slate-300 pb-1">
                <span class="font-semibold text-slate-600">No. RM / Nama Pasien</span>
                <span class="font-mono text-slate-700">________________________</span>
              </div>
              <div class="flex items-baseline justify-between gap-2 border-b border-dotted border-slate-300 pb-1">
                <span class="font-semibold text-slate-600">SMF</span>
                <span class="font-semibold text-slate-900">{{ smfLabel }}</span>
              </div>
              <div class="flex items-baseline justify-between gap-2 border-b border-dotted border-slate-300 pb-1">
                <span class="font-semibold text-slate-600">Kode DPJP</span>
                <span class="font-mono font-bold text-slate-900">{{ query.kode_dpjp }}</span>
              </div>
              <div class="flex items-baseline justify-between gap-2 border-b border-dotted border-slate-300 pb-1">
                <span class="font-semibold text-slate-600">Waktu Kirim Query</span>
                <span class="tabular-nums text-slate-900">{{ waktuQueryLabel }}</span>
              </div>
              <div class="flex items-baseline justify-between gap-2 border-b border-dotted border-slate-300 pb-1">
                <span class="font-semibold text-slate-600">Status Respons</span>
                <span class="font-semibold text-slate-900">
                  {{ waktuJawabLabel ? `Dijawab (${waktuJawabLabel})` : 'Menunggu Klarifikasi DPJP' }}
                </span>
              </div>
              <p class="sm:col-span-2 text-[10px] italic text-slate-500">
                * Kolom No. RM / Nama Pasien sengaja dikosongkan oleh sistem (Zero-PII) untuk dilengkapi secara manual pada berkas fisik atau RME rumah sakit.
              </p>
            </section>

            <!-- Section 1: Fakta Klinis -->
            <section class="mt-5">
              <h2 class="text-xs font-bold uppercase tracking-wide text-slate-700">
                1. Fakta Klinis Objektif dari Rekam Medis
              </h2>
              <div class="mt-1.5 rounded-lg border border-slate-200 bg-white p-3.5 text-xs leading-relaxed text-slate-800 whitespace-pre-line">
                {{
                  query.fakta_klinis?.trim()
                    ? query.fakta_klinis.trim()
                    : 'Merujuk pada catatan klinis, hasil pemeriksaan penunjang, dan resume medis pada episode pelayanan No. SEP tersebut di atas.'
                }}
              </div>
            </section>

            <!-- Section 2: Pertanyaan Netral -->
            <section class="mt-4">
              <h2 class="text-xs font-bold uppercase tracking-wide text-slate-700">
                2. Pertanyaan Klarifikasi Klinis (Netral)
              </h2>
              <div class="mt-1.5 rounded-lg border border-slate-200 bg-white p-3.5 text-xs font-medium leading-relaxed text-slate-900 whitespace-pre-line">
                {{ query.isu }}
              </div>
            </section>

            <!-- Section 3: Opsi Jawaban Klinis -->
            <section class="mt-4">
              <h2 class="text-xs font-bold uppercase tracking-wide text-slate-700">
                3. Opsi Jawaban Klinis DPJP (Beri Tanda Centang ✓ atau Lengkapi)
              </h2>
              <ul class="mt-2 space-y-2 rounded-lg border border-slate-200 bg-white p-3.5 text-xs text-slate-800">
                <li
                  v-for="(option, idx) in printableOptions"
                  :key="idx"
                  class="flex items-start gap-2.5"
                >
                  <span
                    class="mt-0.5 inline-block h-3.5 w-3.5 shrink-0 rounded-[2px] border border-slate-600 bg-white"
                    aria-hidden="true"
                  />
                  <span class="leading-snug">
                    {{ option }}
                    <span
                      v-if="option.toLowerCase().startsWith('lainnya')"
                      class="ml-1 inline-block min-w-[180px] border-b border-dotted border-slate-500"
                    >
                      &nbsp;
                    </span>
                  </span>
                </li>
              </ul>
            </section>

            <!-- Recorded Answer (if already answered) -->
            <section v-if="query.jawaban_dpjp?.trim()" class="mt-4">
              <h2 class="text-xs font-bold uppercase tracking-wide text-slate-700">
                Ringkasan Jawaban DPJP Tercatat
              </h2>
              <div class="mt-1.5 rounded-lg border border-emerald-200 bg-emerald-50/50 p-3 text-xs leading-relaxed text-slate-900 whitespace-pre-line">
                {{ query.jawaban_dpjp.trim() }}
              </div>
            </section>

            <!-- Section 4: Signature Block -->
            <section class="mt-6 grid grid-cols-1 gap-6 border-t border-slate-300 pt-5 sm:grid-cols-2">
              <div class="rounded-lg border border-slate-200 p-3.5 text-xs">
                <p class="font-bold text-slate-700">Tanggal &amp; Jam Jawaban DPJP</p>
                <div class="mt-5 border-b border-dotted border-slate-400 pb-1 text-slate-600">
                  {{ waktuJawabLabel || 'Tanggal: ____ / ____ / 20____   Jam: ____ : ____ WITA' }}
                </div>
                <p class="mt-3 text-[10px] text-slate-500">
                  Mohon lengkapi klarifikasi ini ke dalam Resume Medis / CPPT / Addendum RME.
                </p>
              </div>

              <div class="rounded-lg border border-slate-200 p-3.5 text-center text-xs">
                <p class="font-bold text-slate-700">Nama &amp; Tanda Tangan DPJP</p>
                <div class="h-16" />
                <div class="mx-auto w-4/5 border-t border-slate-500 pt-1 text-[11px] font-semibold text-slate-800">
                  ( ____________________________________ )
                </div>
                <p class="mt-0.5 font-mono text-[10px] text-slate-500">
                  Kode DPJP: {{ query.kode_dpjp }}
                </p>
              </div>
            </section>

            <!-- Ethics Footer -->
            <footer class="mt-5 flex items-start gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-[10px] text-slate-600">
              <ShieldCheck class="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-700" />
              <p>
                <strong>Pernyataan Etika Koding Netral:</strong> Query ini disusun secara objektif berdasarkan bukti klinis dalam rekam medis tanpa mengarahkan diagnosis/tindakan tertentu dan tanpa merujuk pada tarif, severity, ataupun besaran klaim.
              </p>
            </footer>
          </article>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style>
@media print {
  .dpjp-query-print-portal {
    display: none !important;
  }

  body.printing-dpjp-query #app {
    display: none !important;
  }

  body.printing-dpjp-query .dpjp-query-print-portal {
    display: block !important;
    position: static !important;
    inset: auto !important;
    background: #ffffff !important;
    padding: 0 !important;
    backdrop-filter: none !important;
  }

  body.printing-dpjp-query .dpjp-query-print-card {
    display: block !important;
    max-width: 100% !important;
    max-height: none !important;
    overflow: visible !important;
    border-radius: 0 !important;
    box-shadow: none !important;
  }

  body.printing-dpjp-query .dpjp-query-sheet-body {
    overflow: visible !important;
    padding: 0 !important;
  }
}
</style>
