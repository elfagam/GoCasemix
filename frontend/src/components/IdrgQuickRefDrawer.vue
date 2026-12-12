<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import {
  AlertTriangle,
  BookOpen,
  CalendarClock,
  CheckCircle2,
  FileText,
  Scale,
  ShieldAlert,
  Sparkles,
  X,
} from 'lucide-vue-next'
import { useAppStore } from '@/stores/app'

interface Props {
  open: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  close: []
}>()

const appStore = useAppStore()

type SectionTab = 'all' | 'comparison' | 'habits' | 'prohibitions'
const activeSection = ref<SectionTab>('all')

const DEFAULT_GUIDELINE_VERSION = 'Pedoman Koding iDRG RS v1.0 (Adaptasi Kemenkes)'
const DEFAULT_GUIDELINE_UPDATED_AT = '2026-01-01'
const DEFAULT_GUIDELINE_NOTES =
  'Gunakan Kamus IM & kesepakatan komite medik RS sebagai acuan harian.'

const guidelineVersion = computed<string>(() => {
  const raw = appStore.settings.idrg_guideline_version
  return typeof raw === 'string' && raw.trim() !== '' ? raw.trim() : DEFAULT_GUIDELINE_VERSION
})

const guidelineUpdatedAt = computed<string>(() => {
  const raw = appStore.settings.idrg_guideline_updated_at
  return typeof raw === 'string' && raw.trim() !== '' ? raw.trim() : DEFAULT_GUIDELINE_UPDATED_AT
})

const guidelineNotes = computed<string>(() => {
  const raw = appStore.settings.idrg_guideline_notes
  return typeof raw === 'string' && raw.trim() !== '' ? raw.trim() : DEFAULT_GUIDELINE_NOTES
})

const hasConfiguredGuideline = computed<boolean>(() => {
  const ver = appStore.settings.idrg_guideline_version
  const dt = appStore.settings.idrg_guideline_updated_at
  return (
    (typeof ver === 'string' && ver.trim() !== '') ||
    (typeof dt === 'string' && dt.trim() !== '')
  )
})

interface ComparisonRow {
  aspect: string
  inacbg: string
  idrg: string
  coderAction: string
}

const COMPARISON_ROWS: readonly ComparisonRow[] = [
  {
    aspect: 'Status',
    inacbg: 'Sistem pengelompokan & tarif klaim JKN yang berlaku aktif saat ini.',
    idrg: 'Sistem casemix nasional baru pada fase transisi bertahap menuju implementasi penuh.',
    coderAction:
      'Hasilkan kode INA-CBG akurat untuk klaim aktif sambil menjalankan koding paralel/simulasi iDRG sesuai jadwal RS.',
  },
  {
    aspect: 'Format kode kelompok',
    inacbg: 'Kode alfanumerik 4 segmen (contoh: I-4-10-II — CMG, tipe kasus, grup, severity).',
    idrg: 'Struktur pengelompokan iDRG baru berbasis MDC/DRG dan stratifikasi keparahan klinis.',
    coderAction:
      'Catat kode & severity simulasi iDRG pada form paralel; jangan menyamakan grup atau tarif secara asumsi.',
  },
  {
    aspect: 'Kamus kode',
    inacbg: 'ICD-10 (diagnosis) dan ICD-9-CM (prosedur) sesuai kaidah pengkodean JKN berjalan.',
    idrg: 'ICD-10 & ICD-9-CM dengan Indonesia Modification (Kamus IM) dan tuntutan spesifisitas lebih ketat.',
    coderAction:
      'Selalu verifikasi kode terhadap Kamus IM resmi; pilih kode spesifik bila fakta klinis tersedia di rekam medis.',
  },
  {
    aspect: 'Tingkat keparahan',
    inacbg: 'Severity 0 (RJ/non-severity), I (ringan), II (sedang), dan III (berat).',
    idrg: 'Lebih sensitif terhadap spesifisitas diagnosis sekunder, bukti terapi/penunjang, dan risiko Severity Drop.',
    coderAction:
      'Pastikan tiap diagnosis sekunder punya bukti klinis/terapi jelas di resume & CPPT, lalu pantau Severity Drop di D07.',
  },
  {
    aspect: 'Daftar CC/MCC',
    inacbg: 'Mengacu pada daftar komorbid/komplikasi (CC/MCC) resmi dalam grouper INA-CBG Kemenkes.',
    idrg: 'Kriteria inklusi/eksklusi CC/MCC diperbarui sesuai algoritma grouper iDRG resmi.',
    coderAction:
      'Hanya gunakan pedoman & grouper resmi Kemenkes/RS; hindari daftar CC/MCC tidak resmi dari sumber luar.',
  },
  {
    aspect: 'Masa transisi',
    inacbg: 'Tetap menjadi dasar penagihan utama sampai regulasi pemberlakuan penuh ditetapkan.',
    idrg: 'Tahap uji coba, koding paralel, dan pemetaan dampak tarif/severity lintas SMF.',
    coderAction:
      'Lakukan koding paralel pada kasus prioritas dan catat penyebab beda (D Dokumentasi, S Spesifikasi, A Algoritma).',
  },
  {
    aspect: 'Pedoman',
    inacbg: 'Permenkes, Pedoman Koding INA-CBG resmi Kemenkes, dan berita acara kesepakatan.',
    idrg: 'Pedoman Pengkodean iDRG/ICS resmi Kemenkes, Kamus IM, serta panduan teknis internal RS.',
    coderAction:
      'Cocokkan setiap keraguan koding dengan pedoman resmi versi terbaru di RS dan dokumentasikan klarifikasi DPJP.',
  },
]

interface DailyHabit {
  number: number
  title: string
  detail: string
}

const DAILY_HABITS: readonly DailyHabit[] = [
  {
    number: 1,
    title: 'Periksa kelengkapan berkas sebelum mulai mengkode',
    detail:
      'Pastikan resume medis bertanda tangan, CPPT, hasil lab/radiologi, serta laporan tindakan/operasi sudah lengkap sebelum menentukan kode.',
  },
  {
    number: 2,
    title: 'Tetapkan Diagnosis Utama (DU) dari sebab utama dirawat',
    detail:
      'Cocokkan DU dengan alasan utama perawatan setelah evaluasi akhir di resume medis, bukan sekadar keluhan awal saat masuk.',
  },
  {
    number: 3,
    title: 'Pastikan setiap Diagnosis Sekunder (DS) berbukti klinis',
    detail:
      'Setiap DS wajib didukung bukti evaluasi, terapi, pemantauan, atau penunjang di rekam medis—tidak melewatkan komorbid relevan dan tidak mengkode tanpa dasar.',
  },
  {
    number: 4,
    title: 'Ajukan Query DPJP secara netral & berbasis fakta klinis',
    detail:
      'Jika dokumentasi kurang spesifik atau bertentangan, kirim klarifikasi tertulis netral tanpa mengarahkan ke tarif, severity, atau nilai klaim.',
  },
  {
    number: 5,
    title: 'Lakukan self-audit cepat & cek kewajaran grouper sebelum kirim',
    detail:
      'Tinjau ulang kesesuaian Kamus IM, tindakan/prosedur, serta kewajaran hasil grup dan severity terhadap gambaran klinis sebelum klaim dikirim.',
  },
]

interface AbsoluteProhibition {
  title: string
  detail: string
}

const ABSOLUTE_PROHIBITIONS: readonly AbsoluteProhibition[] = [
  {
    title: 'Dilarang melakukan upcoding atau manipulasi kode',
    detail:
      'Menambahkan diagnosis/prosedur tanpa dukungan bukti klinis atau memilih kode semata demi menaikkan severity/tarif merupakan pelanggaran etik dan regulasi.',
  },
  {
    title: 'Dilarang menggunakan daftar CC/MCC tidak resmi',
    detail:
      'Jangan memakai contekan, tabel beredar di luar, atau daftar CC/MCC yang tidak diterbitkan resmi oleh Kemenkes maupun Tim Casemix RS.',
  },
  {
    title: 'Dilarang mengubah klaim yang sudah terkirim secara sepihak',
    detail:
      'Setiap revisi kode pasca-pengiriman wajib mengikuti mekanisme resmi (umpan balik verifikator, klarifikasi DPJP, dan jejak audit yang sah).',
  },
]

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && props.open) {
    event.preventDefault()
    emit('close')
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      if (!appStore.settingsLoaded) {
        void appStore.loadReferenceData()
      }
      window.addEventListener('keydown', handleKeydown)
      document.body.style.overflow = 'hidden'
    } else {
      window.removeEventListener('keydown', handleKeydown)
      document.body.style.overflow = ''
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
  document.body.style.overflow = ''
})
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition-opacity duration-200 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition-opacity duration-150 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-if="open"
        class="no-print fixed inset-0 z-50 flex justify-end bg-slate-900/50 backdrop-blur-[1px]"
        role="dialog"
        aria-modal="true"
        aria-labelledby="idrg-quickref-title"
        @click.self="emit('close')"
      >
        <Transition
          appear
          enter-active-class="transition-transform duration-200 ease-out"
          enter-from-class="translate-x-full"
          enter-to-class="translate-x-0"
          leave-active-class="transition-transform duration-150 ease-in"
          leave-from-class="translate-x-0"
          leave-to-class="translate-x-full"
        >
          <aside
            class="flex h-full w-full max-w-3xl flex-col bg-white shadow-2xl ring-1 ring-slate-200"
          >
            <!-- Drawer Header -->
            <header class="shrink-0 border-b border-slate-200 bg-slate-50/90 px-5 py-4">
              <div class="flex items-start justify-between gap-3">
                <div class="flex items-start gap-3">
                  <div
                    class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-clinical-600 text-white shadow-sm"
                  >
                    <BookOpen class="h-5 w-5" />
                  </div>
                  <div>
                    <div class="flex flex-wrap items-center gap-2">
                      <h2 id="idrg-quickref-title" class="text-base font-bold text-slate-900">
                        Referensi Cepat INA-CBG vs iDRG
                      </h2>
                      <span
                        class="inline-flex items-center rounded-full bg-clinical-100 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-clinical-700"
                      >
                        Modul E · Koder RS
                      </span>
                    </div>
                    <p class="mt-0.5 text-xs text-slate-600">
                      Ringkasan operasional 7 aspek perbandingan, 5 kebiasaan harian koder, dan 3
                      larangan mutlak.
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  aria-label="Tutup Referensi Cepat INA-CBG vs iDRG"
                  class="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-200/80 hover:text-slate-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
                  @click="emit('close')"
                >
                  <X class="h-4 w-4" />
                </button>
              </div>

              <!-- RS Guideline Metadata Bar -->
              <div
                class="mt-3.5 rounded-lg border border-clinical-200/80 bg-clinical-50/70 px-3.5 py-2.5 text-xs"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex items-center gap-1.5 font-semibold text-clinical-900">
                    <FileText class="h-3.5 w-3.5 shrink-0 text-clinical-600" />
                    <span>{{ guidelineVersion }}</span>
                  </div>
                  <div class="flex items-center gap-1.5 text-[11px] font-medium text-clinical-700">
                    <CalendarClock class="h-3.5 w-3.5 shrink-0 text-clinical-600" />
                    <span>Berlaku sejak: <strong class="tabular-nums">{{ guidelineUpdatedAt }}</strong></span>
                    <span
                      v-if="!hasConfiguredGuideline"
                      class="rounded bg-white/80 px-1.5 py-0.5 text-[10px] font-semibold text-slate-600 ring-1 ring-slate-200"
                    >
                      Default
                    </span>
                  </div>
                </div>
                <p class="mt-1 text-[11px] leading-relaxed text-clinical-800/90">
                  {{ guidelineNotes }}
                </p>
              </div>

              <!-- Section Filter Tabs -->
              <nav
                aria-label="Navigasi bagian referensi cepat"
                class="mt-3 flex flex-wrap items-center gap-1.5"
              >
                <button
                  type="button"
                  class="rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
                  :class="
                    activeSection === 'all'
                      ? 'bg-clinical-600 text-white shadow-sm'
                      : 'bg-white text-slate-600 ring-1 ring-slate-200 hover:bg-slate-100'
                  "
                  @click="activeSection = 'all'"
                >
                  Semua Bagian
                </button>
                <button
                  type="button"
                  class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
                  :class="
                    activeSection === 'comparison'
                      ? 'bg-clinical-600 text-white shadow-sm'
                      : 'bg-white text-slate-600 ring-1 ring-slate-200 hover:bg-slate-100'
                  "
                  @click="activeSection = 'comparison'"
                >
                  <Scale class="h-3.5 w-3.5" />
                  7 Aspek Perbandingan
                </button>
                <button
                  type="button"
                  class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
                  :class="
                    activeSection === 'habits'
                      ? 'bg-tealcare-600 text-white shadow-sm'
                      : 'bg-white text-slate-600 ring-1 ring-slate-200 hover:bg-slate-100'
                  "
                  @click="activeSection = 'habits'"
                >
                  <Sparkles class="h-3.5 w-3.5" />
                  5 Kebiasaan Harian
                </button>
                <button
                  type="button"
                  class="inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-rose-500"
                  :class="
                    activeSection === 'prohibitions'
                      ? 'bg-rose-600 text-white shadow-sm'
                      : 'bg-white text-rose-700 ring-1 ring-rose-200 hover:bg-rose-50'
                  "
                  @click="activeSection = 'prohibitions'"
                >
                  <ShieldAlert class="h-3.5 w-3.5" />
                  3 Larangan Mutlak
                </button>
              </nav>
            </header>

            <!-- Scrollable Body -->
            <div class="flex-1 space-y-6 overflow-y-auto px-5 py-5">
              <!-- Section 1: 7-Aspect Comparison Table -->
              <section v-if="activeSection === 'all' || activeSection === 'comparison'">
                <div class="mb-2.5 flex items-center justify-between gap-2">
                  <div class="flex items-center gap-2">
                    <Scale class="h-4 w-4 text-clinical-600" />
                    <h3 class="text-sm font-bold text-slate-900">
                      Perbandingan 7 Aspek: INA-CBG vs iDRG
                    </h3>
                  </div>
                  <span class="text-[11px] font-medium text-slate-500">7 aspek inti</span>
                </div>

                <div class="overflow-x-auto rounded-xl border border-slate-200">
                  <table class="min-w-full divide-y divide-slate-200 text-left text-xs">
                    <thead class="bg-slate-50 text-[11px] font-semibold uppercase tracking-wide text-slate-600">
                      <tr>
                        <th scope="col" class="w-32 px-3 py-2.5">Aspek</th>
                        <th scope="col" class="px-3 py-2.5">INA-CBG</th>
                        <th scope="col" class="bg-clinical-50/60 px-3 py-2.5 text-clinical-800">
                          iDRG
                        </th>
                        <th scope="col" class="bg-tealcare-50/60 px-3 py-2.5 text-tealcare-700">
                          Yang Perlu Dilakukan Koder
                        </th>
                      </tr>
                    </thead>
                    <tbody class="divide-y divide-slate-100 bg-white align-top text-slate-700">
                      <tr
                        v-for="row in COMPARISON_ROWS"
                        :key="row.aspect"
                        class="hover:bg-slate-50/70"
                      >
                        <th scope="row" class="px-3 py-2.5 font-semibold text-slate-900">
                          {{ row.aspect }}
                        </th>
                        <td class="px-3 py-2.5 leading-relaxed text-slate-600">
                          {{ row.inacbg }}
                        </td>
                        <td class="bg-clinical-50/25 px-3 py-2.5 leading-relaxed text-slate-800">
                          {{ row.idrg }}
                        </td>
                        <td class="bg-tealcare-50/25 px-3 py-2.5 font-medium leading-relaxed text-slate-800">
                          {{ row.coderAction }}
                        </td>
                      </tr>
                    </tbody>
                  </table>
                </div>
              </section>

              <!-- Section 2: 5 Kebiasaan Harian Koder -->
              <section v-if="activeSection === 'all' || activeSection === 'habits'">
                <div class="mb-2.5 flex items-center justify-between gap-2">
                  <div class="flex items-center gap-2">
                    <CheckCircle2 class="h-4 w-4 text-tealcare-600" />
                    <h3 class="text-sm font-bold text-slate-900">5 Kebiasaan Harian Koder</h3>
                  </div>
                  <span class="text-[11px] font-medium text-slate-500">Rutinitas mutu koding</span>
                </div>

                <ol class="space-y-2.5">
                  <li
                    v-for="habit in DAILY_HABITS"
                    :key="habit.number"
                    class="flex items-start gap-3 rounded-xl border border-slate-200 bg-slate-50/60 p-3.5 transition-colors hover:border-tealcare-500/40 hover:bg-tealcare-50/30"
                  >
                    <span
                      class="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-tealcare-600 text-xs font-bold tabular-nums text-white"
                    >
                      {{ habit.number }}
                    </span>
                    <div class="min-w-0">
                      <p class="text-xs font-bold text-slate-900">{{ habit.title }}</p>
                      <p class="mt-0.5 text-xs leading-relaxed text-slate-600">
                        {{ habit.detail }}
                      </p>
                    </div>
                  </li>
                </ol>
              </section>

              <!-- Section 3: 3 Larangan Mutlak -->
              <section v-if="activeSection === 'all' || activeSection === 'prohibitions'">
                <div class="rounded-xl border border-rose-200 bg-rose-50/80 p-4">
                  <div class="mb-3 flex items-center gap-2">
                    <div
                      class="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-rose-600 text-white"
                    >
                      <ShieldAlert class="h-4 w-4" />
                    </div>
                    <div>
                      <h3 class="text-sm font-bold text-rose-900">3 Larangan Mutlak</h3>
                      <p class="text-[11px] text-rose-700">
                        Batas kepatuhan etik &amp; integritas koding yang tidak boleh dilanggar.
                      </p>
                    </div>
                  </div>

                  <ul class="space-y-2.5">
                    <li
                      v-for="(item, idx) in ABSOLUTE_PROHIBITIONS"
                      :key="item.title"
                      class="flex items-start gap-2.5 rounded-lg border border-rose-200/80 bg-white/90 p-3"
                    >
                      <span
                        class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-rose-100 text-[11px] font-bold tabular-nums text-rose-700"
                      >
                        {{ idx + 1 }}
                      </span>
                      <div class="min-w-0">
                        <p class="text-xs font-bold text-rose-900">{{ item.title }}</p>
                        <p class="mt-0.5 text-xs leading-relaxed text-rose-800/90">
                          {{ item.detail }}
                        </p>
                      </div>
                    </li>
                  </ul>
                </div>
              </section>
            </div>

            <!-- Official Disclaimer Footer -->
            <footer
              class="shrink-0 border-t border-slate-200 bg-amber-50/70 px-5 py-3 text-[11px] text-amber-900"
            >
              <div class="flex items-start justify-between gap-3">
                <div class="flex items-start gap-2">
                  <AlertTriangle class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
                  <p class="leading-relaxed">
                    <strong>Disclaimer:</strong> Alat bantu kerja, bukan pedoman resmi; cocokkan
                    dengan <strong>Pedoman Pengkodean iDRG/ICS resmi</strong> dan kebijakan Komite
                    Medik/Casemix rumah sakit yang berlaku.
                  </p>
                </div>
                <button
                  type="button"
                  class="shrink-0 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition-colors hover:bg-slate-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
                  @click="emit('close')"
                >
                  Tutup
                </button>
              </div>
            </footer>
          </aside>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>
