<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Download,
  FileSpreadsheet,
  ShieldCheck,
  Upload,
  X,
} from 'lucide-vue-next'
import { ApiError } from '@/lib/api'
import { formatInteger } from '@/lib/format'
import type { XlsxImportResult } from '@/types/casemix'

interface Props {
  open: boolean
  title: string
  subtitle?: string
  templateLabel?: string
  maxSizeMb?: number
  onDownloadTemplate: () => Promise<void>
  onUpload: (file: File) => Promise<XlsxImportResult>
}

const props = withDefaults(defineProps<Props>(), {
  subtitle: 'Unggah berkas .xlsx sesuai template resmi (maksimal 5 MB, 1.000 baris).',
  templateLabel: 'Unduh Template .xlsx',
  maxSizeMb: 5,
})

const emit = defineEmits<{
  close: []
  imported: [result: XlsxImportResult]
}>()

const fileInputRef = ref<HTMLInputElement | null>(null)
const selectedFile = ref<File | null>(null)
const isDragging = ref(false)
const downloadingTemplate = ref(false)
const uploading = ref(false)
const errorMessage = ref<string | null>(null)
const importResult = ref<XlsxImportResult | null>(null)
const showRowErrors = ref(false)

const maxSizeBytes = computed(() => props.maxSizeMb * 1024 * 1024)

function resetState(): void {
  selectedFile.value = null
  isDragging.value = false
  errorMessage.value = null
  importResult.value = null
  showRowErrors.value = false
  if (fileInputRef.value) {
    fileInputRef.value.value = ''
  }
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && props.open && !uploading.value) {
    emit('close')
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      resetState()
      window.addEventListener('keydown', handleKeydown)
    } else {
      window.removeEventListener('keydown', handleKeydown)
    }
  },
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
})

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

function validateAndSelectFile(file: File | null): void {
  errorMessage.value = null
  importResult.value = null
  showRowErrors.value = false

  if (!file) {
    selectedFile.value = null
    return
  }

  const lowerName = file.name.toLowerCase()
  if (!lowerName.endsWith('.xlsx')) {
    selectedFile.value = null
    errorMessage.value = 'Format berkas tidak didukung. Gunakan file Excel berekstensi .xlsx.'
    return
  }

  if (file.size === 0) {
    selectedFile.value = null
    errorMessage.value = 'Berkas Excel kosong. Pilih file .xlsx yang berisi data.'
    return
  }

  if (file.size > maxSizeBytes.value) {
    selectedFile.value = null
    errorMessage.value = `Ukuran berkas melebihi batas ${props.maxSizeMb} MB (${formatFileSize(file.size)}).`
    return
  }

  selectedFile.value = file
}

function onFileInputChange(event: Event): void {
  const target = event.target as HTMLInputElement
  const file = target.files?.[0] ?? null
  validateAndSelectFile(file)
}

function onDropFile(event: DragEvent): void {
  isDragging.value = false
  if (uploading.value) return
  const file = event.dataTransfer?.files?.[0] ?? null
  validateAndSelectFile(file)
}

function clearSelectedFile(): void {
  selectedFile.value = null
  errorMessage.value = null
  if (fileInputRef.value) {
    fileInputRef.value.value = ''
  }
}

async function handleDownloadTemplate(): Promise<void> {
  errorMessage.value = null
  downloadingTemplate.value = true
  try {
    await props.onDownloadTemplate()
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError
        ? err.message
        : 'Gagal mengunduh template Excel (.xlsx). Silakan coba lagi.'
  } finally {
    downloadingTemplate.value = false
  }
}

async function handleUpload(): Promise<void> {
  if (!selectedFile.value || uploading.value) return
  errorMessage.value = null
  uploading.value = true
  try {
    const result = await props.onUpload(selectedFile.value)
    importResult.value = result
    showRowErrors.value = result.row_errors.length > 0 && result.row_errors.length <= 5
    emit('imported', result)
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError
        ? `${err.message}${err.code ? ` (${err.code})` : ''}`
        : 'Gagal mengimpor berkas Excel (.xlsx). Periksa format berkas dan coba lagi.'
  } finally {
    uploading.value = false
  }
}

function closeModal(): void {
  if (uploading.value) return
  emit('close')
}
</script>

<template>
  <div
    v-if="open"
    class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    @click.self="closeModal"
  >
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="xlsx-import-modal-title"
      class="flex max-h-[90vh] w-full max-w-xl flex-col overflow-hidden rounded-xl bg-white shadow-xl"
    >
      <!-- Header -->
      <div class="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-4">
        <div class="flex items-start gap-2.5">
          <div class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-emerald-50 text-emerald-700 ring-1 ring-emerald-200">
            <FileSpreadsheet class="h-4 w-4" />
          </div>
          <div>
            <h3 id="xlsx-import-modal-title" class="text-sm font-bold text-slate-900">
              {{ title }}
            </h3>
            <p class="mt-0.5 text-xs text-slate-500">{{ subtitle }}</p>
          </div>
        </div>
        <button
          type="button"
          aria-label="Tutup modal impor"
          :disabled="uploading"
          class="rounded-md p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-50"
          @click="closeModal"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <!-- Body -->
      <div class="flex-1 space-y-4 overflow-y-auto px-5 py-4 text-xs">
        <!-- Zero-PII Compliance Banner -->
        <div class="flex items-start gap-2.5 rounded-lg border border-emerald-200 bg-emerald-50/80 px-3.5 py-2.5 text-emerald-900">
          <ShieldCheck class="mt-0.5 h-4 w-4 shrink-0 text-emerald-700" />
          <div class="leading-relaxed">
            <p class="font-semibold text-emerald-900">Kepatuhan Zero-PII (CKL-026)</p>
            <p class="mt-0.5 text-[11px] text-emerald-800">
              Gunakan <strong>No. SEP</strong> sebagai kunci klaim. Kolom PII seperti
              <em>No. RM</em>, <em>Nama Pasien</em>, <em>NIK</em>, atau <em>Tgl Lahir</em> akan
              <strong>otomatis dibuang oleh server</strong> sebelum data diproses atau dicatat.
            </p>
          </div>
        </div>

        <!-- Template Download Row -->
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3.5 py-2.5">
          <div>
            <p class="font-semibold text-slate-800">Belum punya format Excel resmi?</p>
            <p class="text-[11px] text-slate-500">
              Unduh template dengan dropdown validasi dan header Zero-PII.
            </p>
          </div>
          <button
            type="button"
            :disabled="downloadingTemplate || uploading"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-slate-700 shadow-sm hover:bg-slate-100 disabled:opacity-60"
            @click="handleDownloadTemplate"
          >
            <Download class="h-3.5 w-3.5 text-clinical-600" />
            {{ downloadingTemplate ? 'Mengunduh…' : templateLabel }}
          </button>
        </div>

        <!-- Inline Error Alert -->
        <div
          v-if="errorMessage"
          role="alert"
          class="flex items-start gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-rose-800"
        >
          <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
          <span>{{ errorMessage }}</span>
        </div>

        <!-- File Dropzone (hidden when import result is displayed unless user resets) -->
        <div v-if="!importResult">
          <input
            ref="fileInputRef"
            type="file"
            accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            class="sr-only"
            @change="onFileInputChange"
          />
          <div
            class="flex flex-col items-center justify-center rounded-xl border-2 border-dashed px-5 py-7 text-center transition-colors"
            :class="
              isDragging
                ? 'border-clinical-500 bg-clinical-50/60'
                : selectedFile
                  ? 'border-emerald-300 bg-emerald-50/40'
                  : 'border-slate-300 bg-slate-50/50 hover:border-slate-400'
            "
            @dragover.prevent="isDragging = true"
            @dragleave.prevent="isDragging = false"
            @drop.prevent="onDropFile"
          >
            <template v-if="!selectedFile">
              <div class="flex h-10 w-10 items-center justify-center rounded-full bg-white text-clinical-600 shadow-sm ring-1 ring-slate-200">
                <Upload class="h-5 w-5" />
              </div>
              <p class="mt-3 font-semibold text-slate-800">
                Tarik &amp; lepaskan file <span class="font-mono">.xlsx</span> ke sini
              </p>
              <p class="mt-1 text-[11px] text-slate-500">
                atau klik tombol di bawah untuk memilih berkas (maksimal {{ maxSizeMb }} MB)
              </p>
              <button
                type="button"
                :disabled="uploading"
                class="mt-3 rounded-lg border border-slate-300 bg-white px-3.5 py-1.5 font-semibold text-slate-700 shadow-sm hover:bg-slate-50 disabled:opacity-60"
                @click="fileInputRef?.click()"
              >
                Pilih Berkas .xlsx
              </button>
            </template>

            <template v-else>
              <div class="flex h-10 w-10 items-center justify-center rounded-full bg-emerald-100 text-emerald-700">
                <FileSpreadsheet class="h-5 w-5" />
              </div>
              <p class="mt-2.5 max-w-full truncate font-semibold text-slate-900">
                {{ selectedFile.name }}
              </p>
              <p class="mt-0.5 text-[11px] tabular-nums text-slate-500">
                {{ formatFileSize(selectedFile.size) }} · Siap diunggah
              </p>
              <div class="mt-3 flex items-center gap-2">
                <button
                  type="button"
                  :disabled="uploading"
                  class="rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-60"
                  @click="fileInputRef?.click()"
                >
                  Ganti Berkas
                </button>
                <button
                  type="button"
                  :disabled="uploading"
                  class="rounded-md border border-rose-200 bg-white px-2.5 py-1 text-[11px] font-semibold text-rose-700 hover:bg-rose-50 disabled:opacity-60"
                  @click="clearSelectedFile"
                >
                  Hapus
                </button>
              </div>
            </template>
          </div>
        </div>

        <!-- Import Result Summary -->
        <div v-else class="space-y-3">
          <div class="flex items-center gap-2 rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-emerald-900">
            <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-600" />
            <span class="font-semibold">
              Proses impor selesai. Data register &amp; analitik telah diperbarui.
            </span>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <div class="rounded-lg border border-emerald-200 bg-emerald-50/60 p-3">
              <p class="text-[11px] font-semibold uppercase tracking-wide text-emerald-700">
                Berhasil Diimpor
              </p>
              <p class="mt-1 text-2xl font-bold tabular-nums text-emerald-900">
                {{ formatInteger(importResult.imported) }}
              </p>
              <p class="text-[11px] text-emerald-700">baris tersimpan</p>
            </div>
            <div
              class="rounded-lg border p-3"
              :class="
                importResult.skipped > 0
                  ? 'border-amber-200 bg-amber-50/70'
                  : 'border-slate-200 bg-slate-50/70'
              "
            >
              <p
                class="text-[11px] font-semibold uppercase tracking-wide"
                :class="importResult.skipped > 0 ? 'text-amber-800' : 'text-slate-600'"
              >
                Dilewati / Ditolak
              </p>
              <p
                class="mt-1 text-2xl font-bold tabular-nums"
                :class="importResult.skipped > 0 ? 'text-amber-900' : 'text-slate-900'"
              >
                {{ formatInteger(importResult.skipped) }}
              </p>
              <p
                class="text-[11px]"
                :class="importResult.skipped > 0 ? 'text-amber-800' : 'text-slate-500'"
              >
                baris tidak valid
              </p>
            </div>
          </div>

          <!-- Stripped PII Columns Alert Badge -->
          <div
            v-if="importResult.pii_columns_stripped.length > 0"
            class="rounded-lg border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-amber-950"
          >
            <div class="flex items-start gap-2">
              <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 text-amber-700" />
              <div class="space-y-1.5">
                <p class="font-semibold">
                  Kolom PII otomatis diabaikan demi kepatuhan Zero-PII
                </p>
                <p class="text-[11px] text-amber-900">
                  Pencocokan klaim tetap menggunakan <strong>No. SEP</strong>. Kolom berikut dibuang sebelum penyimpanan:
                </p>
                <div class="flex flex-wrap gap-1.5 pt-0.5">
                  <span
                    v-for="col in importResult.pii_columns_stripped"
                    :key="col"
                    class="inline-flex items-center rounded-full bg-amber-100 px-2 py-0.5 font-mono text-[10px] font-semibold text-amber-900 ring-1 ring-amber-300"
                  >
                    {{ col }}
                  </span>
                </div>
              </div>
            </div>
          </div>

          <!-- Expandable Row Errors -->
          <div
            v-if="importResult.row_errors.length > 0"
            class="overflow-hidden rounded-lg border border-rose-200 bg-white"
          >
            <button
              type="button"
              class="flex w-full items-center justify-between gap-2 bg-rose-50/80 px-3.5 py-2.5 text-left font-semibold text-rose-800 hover:bg-rose-50"
              @click="showRowErrors = !showRowErrors"
            >
              <span class="flex items-center gap-1.5">
                <AlertCircle class="h-3.5 w-3.5 text-rose-600" />
                Detail Baris Gagal ({{ formatInteger(importResult.row_errors.length) }})
              </span>
              <ChevronUp v-if="showRowErrors" class="h-4 w-4 text-rose-600" />
              <ChevronDown v-else class="h-4 w-4 text-rose-600" />
            </button>
            <ul
              v-if="showRowErrors"
              class="max-h-48 divide-y divide-rose-100 overflow-y-auto px-3.5 py-1 text-[11px] text-slate-700"
            >
              <li
                v-for="(err, idx) in importResult.row_errors"
                :key="`${err.row}-${idx}`"
                class="flex items-start gap-2 py-2"
              >
                <span
                  v-if="err.row > 0"
                  class="shrink-0 rounded bg-rose-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-rose-800"
                >
                  Baris {{ err.row }}
                </span>
                <span class="leading-relaxed">{{ err.message }}</span>
              </li>
            </ul>
          </div>
        </div>
      </div>

      <!-- Footer -->
      <div class="flex items-center justify-end gap-2 border-t border-slate-200 bg-slate-50/70 px-5 py-3 text-xs">
        <template v-if="!importResult">
          <button
            type="button"
            :disabled="uploading"
            class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-60"
            @click="closeModal"
          >
            Batal
          </button>
          <button
            type="button"
            :disabled="!selectedFile || uploading"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white shadow-sm hover:bg-clinical-700 disabled:opacity-60"
            @click="handleUpload"
          >
            <Upload class="h-3.5 w-3.5" />
            {{ uploading ? 'Mengimpor…' : 'Impor Berkas .xlsx' }}
          </button>
        </template>
        <template v-else>
          <button
            type="button"
            class="rounded-lg border border-slate-300 bg-white px-3.5 py-2 font-semibold text-slate-700 hover:bg-slate-50"
            @click="resetState"
          >
            Unggah Berkas Lain
          </button>
          <button
            type="button"
            class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white shadow-sm hover:bg-clinical-700"
            @click="closeModal"
          >
            Selesai
          </button>
        </template>
      </div>
    </div>
  </div>
</template>
