<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  AlertCircle,
  AlertTriangle,
  CheckCircle2,
  ClipboardCheck,
  ClipboardList,
  Clock,
  Copy,
  Edit3,
  Plus,
  RefreshCw,
  Search,
  ShieldCheck,
  X,
} from 'lucide-vue-next'
import KpiCard from '@/components/KpiCard.vue'
import {
  ApiError,
  createRIChecklist,
  fetchRIChecklistSummary,
  listRIChecklists,
  searchPendingClaims,
  updateRIChecklist,
} from '@/lib/api'
import {
  formatInteger,
  formatPercent,
  formatSmfLabel,
  witaInputDateTime,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  KpiTargetStatus,
  PendingClaimOption,
  RIChecklistItemValue,
  RIChecklistSpecialCategory,
  RIChecklistStatus,
  RIChecklistSummary,
  RIDocumentChecklist,
  RoleCode,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const WRITE_ROLES: ReadonlySet<RoleCode> = new Set([
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KODER',
])

const canWrite = computed<boolean>(() =>
  authStore.role ? WRITE_ROLES.has(authStore.role) : false,
)

interface ChecklistItemDef {
  key: string
  number: string
  title: string
  hint: string
}

interface SpecialCategoryDef {
  code: RIChecklistSpecialCategory
  shortBadge: string
  title: string
  subtitle: string
  items: ReadonlyArray<ChecklistItemDef>
}

const BAGIAN_A_ITEMS: ReadonlyArray<ChecklistItemDef> = [
  {
    key: 'resume_medis_ttd',
    number: 'A1',
    title: 'Resume Medis lengkap & ditandatangani DPJP (≤ 24 jam)',
    hint: 'Memuat anamnesis, pemeriksaan fisik, penunjang, terapi, diagnosis akhir, & tanda tangan DPJP.',
  },
  {
    key: 'diagnosis_jelas',
    number: 'A2',
    title: 'Diagnosis Utama & Sekunder tertulis jelas & spesifik',
    hint: 'Tidak menggunakan singkatan ambigu; siap ditelaah untuk spesifikasi ICD-10 / iDRG.',
  },
  {
    key: 'hasil_lab',
    number: 'A3',
    title: 'Hasil pemeriksaan Laboratorium relevan',
    hint: 'Lampirkan hasil lab penunjang diagnosis utama, komorbiditas, atau komplikasi.',
  },
  {
    key: 'hasil_radiologi',
    number: 'A4',
    title: 'Hasil Radiologi / Penunjang Diagnostik',
    hint: 'Bacaan foto toraks, USG, CT-Scan, EKG, atau penunjang lain yang dikerjakan.',
  },
  {
    key: 'cppt_lengkap',
    number: 'A5',
    title: 'CPPT (Catatan Perkembangan Pasien Terintegrasi) lengkap',
    hint: 'Merekam perjalanan klinis harian DPJP, konsultasi, dan respons terapi.',
  },
  {
    key: 'daftar_obat',
    number: 'A6',
    title: 'Daftar obat / lembar pemberian terapi & alkes',
    hint: 'Mendukung pembuktian tatalaksana diagnosis sekunder & obat kronis/khusus.',
  },
  {
    key: 'lembar_sep',
    number: 'A7',
    title: 'Lembar SEP & kelengkapan administrasi kepesertaan',
    hint: 'No. SEP aktif, kelas rawat, tanggal masuk/pulang, dan rujukan sesuai.',
  },
  {
    key: 'informed_consent',
    number: 'A8',
    title: 'Informed Consent / persetujuan tindakan medis',
    hint: 'Wajib ada bila pasien menjalani tindakan invasif/diagnostik tertentu.',
  },
  {
    key: 'surat_rujukan_spri',
    number: 'A9',
    title: 'Surat Rujukan / SPRI / Surat Kontrol relevan',
    hint: 'Bukti alur masuk rawat inap (IGD/Poli/SPRI) sesuai ketentuan penjaminan.',
  },
]

const SPECIAL_CATEGORIES: ReadonlyArray<SpecialCategoryDef> = [
  {
    code: 'B1_BEDAH',
    shortBadge: 'B1 Bedah',
    title: 'B1. Bedah / Tindakan Operatif',
    subtitle: '4 butir khusus kasus operasi atau prosedur invasif',
    items: [
      {
        key: 'b1_laporan_operasi',
        number: 'B1.1',
        title: 'Laporan Operasi / Tindakan ditandatangani operator',
        hint: 'Memuat diagnosis pra/pasca-op, uraian prosedur detail, dan tanda tangan dokter operator.',
      },
      {
        key: 'b1_laporan_anestesi',
        number: 'B1.2',
        title: 'Laporan Anestesi / Sedasi',
        hint: 'Jenis anestesi, durasi tindakan, dan status ASA pasien.',
      },
      {
        key: 'b1_hasil_pa',
        number: 'B1.3',
        title: 'Hasil Patologi Anatomi (PA) / pemeriksaan jaringan',
        hint: 'Pilih N/A bila tidak ada pengambilan spesimen jaringan.',
      },
      {
        key: 'b1_checklist_implant',
        number: 'B1.4',
        title: 'Daftar & stiker/bukti implan atau BHP bedah khusus',
        hint: 'Pilih N/A bila tindakan tidak menggunakan implan/alat khusus.',
      },
    ],
  },
  {
    code: 'B2_PERSALINAN',
    shortBadge: 'B2 Persalinan',
    title: 'B2. Persalinan / Obstetri',
    subtitle: '3 butir khusus kasus persalinan normal maupun operatif',
    items: [
      {
        key: 'b2_partograf_persalinan',
        number: 'B2.1',
        title: 'Partograf / Laporan Persalinan lengkap',
        hint: 'Mencatat kala persalinan, cara lahir, penyulit, dan luaran ibu.',
      },
      {
        key: 'b2_resume_bayi',
        number: 'B2.2',
        title: 'Resume / catatan medis bayi baru lahir (BBL)',
        hint: 'Berat lahir, skor APGAR, kondisi neonatus, dan status rawat gabung/NICU.',
      },
      {
        key: 'b2_indikasi_sc',
        number: 'B2.3',
        title: 'Dokumentasi indikasi medis Sectio Caesarea / tindakan obstetri',
        hint: 'Pilih N/A untuk persalinan spontan tanpa penyulit/indikasi SC.',
      },
    ],
  },
  {
    code: 'B3_INTENSIF_LOS_PANJANG',
    shortBadge: 'B3 Intensif/LOS',
    title: 'B3. Rawat Intensif / LOS Panjang',
    subtitle: '2 butir khusus kasus ICU/NICU/PICU atau lama rawat memanjang',
    items: [
      {
        key: 'b3_catatan_icu_ventilator',
        number: 'B3.1',
        title: 'Catatan harian ICU / NICU / PICU & durasi ventilator',
        hint: 'Wajib mencantumkan tanggal/jam mulai & lepas ventilator mekanik bila digunakan.',
      },
      {
        key: 'b3_catatan_alih_rawat',
        number: 'B3.2',
        title: 'Catatan alih rawat / konsultasi multi-SMF & justifikasi LOS panjang',
        hint: 'Mendukung validasi klinis perawatan kompleks dan pencegahan pending medis.',
      },
    ],
  },
]

const ITEM_VALUE_OPTIONS: ReadonlyArray<{ value: RIChecklistItemValue; label: string }> = [
  { value: 'ADA', label: 'Ada' },
  { value: 'KURANG', label: 'Kurang' },
  { value: 'NA', label: 'NA' },
]

function todayIso(): string {
  return witaInputDateTime().slice(0, 10)
}

function buildDefaultBagianA(): Record<string, RIChecklistItemValue> {
  const map: Record<string, RIChecklistItemValue> = {}
  for (const item of BAGIAN_A_ITEMS) {
    map[item.key] = 'ADA'
  }
  return map
}

function buildDefaultBagianB(): Record<string, RIChecklistItemValue> {
  const map: Record<string, RIChecklistItemValue> = {}
  for (const cat of SPECIAL_CATEGORIES) {
    for (const item of cat.items) {
      map[item.key] = 'ADA'
    }
  }
  return map
}

const loading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)
const copiedSep = ref<string | null>(null)

const records = ref<RIDocumentChecklist[]>([])
const summary = ref<RIChecklistSummary | null>(null)

// Table Filters
const statusFilter = ref<'ALL' | 'LENGKAP' | 'KURANG'>('ALL')
const searchQuery = ref('')

// Modal State
const showModal = ref(false)
const editingRecord = ref<RIDocumentChecklist | null>(null)
const submitting = ref(false)
const quickCompletingId = ref<number | null>(null)
const formError = ref<string | null>(null)

// SEP Lookup state (Zero-PII)
const sepSuggestions = ref<PendingClaimOption[]>([])
const showSepDropdown = ref(false)
const searchingSep = ref(false)
let sepAbortController: AbortController | undefined
let sepDebounceTimer: ReturnType<typeof setTimeout> | undefined

const form = reactive({
  no_sep: '',
  smf_code: '',
  ruangan_jenis_kasus: '',
  tgl_pulang: '',
  tgl_periksa: todayIso(),
  diperiksa_oleh: '',
  bagian_a_items: buildDefaultBagianA() as Record<string, RIChecklistItemValue>,
  kategori_khusus: [] as RIChecklistSpecialCategory[],
  bagian_b_items: buildDefaultBagianB() as Record<string, RIChecklistItemValue>,
  unit_tujuan_kembali: '',
  tgl_dikembalikan: '',
  tgl_kembali_lengkap: '',
  catatan: '',
})

const activeSpecialCategories = computed(() =>
  SPECIAL_CATEGORIES.filter((cat) => form.kategori_khusus.includes(cat.code)),
)

const liveMissingLabels = computed<string[]>(() => {
  const missing: string[] = []
  for (const item of BAGIAN_A_ITEMS) {
    if (form.bagian_a_items[item.key] === 'KURANG') {
      missing.push(`${item.number} ${item.title}`)
    }
  }
  for (const cat of activeSpecialCategories.value) {
    for (const item of cat.items) {
      if (form.bagian_b_items[item.key] === 'KURANG') {
        missing.push(`${item.number} ${item.title}`)
      }
    }
  }
  return missing
})

const liveJumlahKurang = computed<number>(() => liveMissingLabels.value.length)

const liveStatusBerkas = computed<RIChecklistStatus>(() =>
  liveJumlahKurang.value > 0 ? 'KURANG' : 'LENGKAP',
)

watch(liveStatusBerkas, (nextStatus) => {
  if (nextStatus === 'KURANG' && !form.tgl_dikembalikan) {
    form.tgl_dikembalikan = form.tgl_periksa || todayIso()
  }
})

const completenessStatus = computed<KpiTargetStatus>(() => {
  const pct = summary.value?.kelengkapan_pct
  if (pct === null || pct === undefined) return 'NEUTRAL'
  return pct >= 90 ? 'ON_TARGET' : 'BELOW_TARGET'
})

const topMissingItems = computed(() =>
  (summary.value?.by_missing_item ?? []).slice(0, 6),
)

const maxMissingCount = computed(() => {
  const first = topMissingItems.value[0]
  return first ? Math.max(1, first.kurang_count) : 1
})

const filteredRecords = computed<RIDocumentChecklist[]>(() => {
  const q = searchQuery.value.trim().toLowerCase()
  return records.value.filter((row) => {
    if (statusFilter.value !== 'ALL' && row.status_berkas !== statusFilter.value) {
      return false
    }
    if (!q) return true
    const haystack = [
      row.no_sep,
      row.smf_code,
      formatSmfLabel(row.smf_code),
      row.ruangan_jenis_kasus ?? '',
      row.unit_tujuan_kembali ?? '',
      row.diperiksa_oleh ?? '',
      row.catatan ?? '',
    ]
      .join(' ')
      .toLowerCase()
    return haystack.includes(q)
  })
})

async function loadData(): Promise<void> {
  loading.value = true
  errorMessage.value = null
  try {
    const query = {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      smf_code: appStore.filters.smf_code || undefined,
    }
    const [listRes, summaryRes] = await Promise.all([
      listRIChecklists(query),
      fetchRIChecklistSummary(appStore.filters),
    ])
    records.value = listRes
    summary.value = summaryRes
  } catch (err) {
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat Daftar Periksa Kelengkapan Berkas RI dari server.'
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => [
    appStore.filters.tahun,
    appStore.filters.bulan,
    appStore.filters.smf_code,
  ],
  () => {
    void loadData()
  },
)

onMounted(() => {
  void loadData()
})

onBeforeUnmount(() => {
  if (sepDebounceTimer) clearTimeout(sepDebounceTimer)
  sepAbortController?.abort()
})

function onSepInput(): void {
  const q = form.no_sep.trim()
  if (sepDebounceTimer) clearTimeout(sepDebounceTimer)
  if (q.length < 3) {
    sepSuggestions.value = []
    showSepDropdown.value = false
    return
  }
  sepDebounceTimer = setTimeout(async () => {
    sepAbortController?.abort()
    sepAbortController = new AbortController()
    searchingSep.value = true
    try {
      const results = await searchPendingClaims(
        { ...appStore.filters, jenis_rawat: 'RI' },
        q,
        sepAbortController.signal,
      )
      // Prioritize RI claims first
      sepSuggestions.value = [...results].sort((a, b) =>
        a.jenis_rawat === 'RI' && b.jenis_rawat !== 'RI' ? -1 : a.jenis_rawat !== 'RI' && b.jenis_rawat === 'RI' ? 1 : 0,
      )
      showSepDropdown.value = true
    } catch {
      // Ignore abort / transient search errors
    } finally {
      searchingSep.value = false
    }
  }, 250)
}

function selectSepSuggestion(opt: PendingClaimOption): void {
  form.no_sep = opt.no_sep
  if (!authStore.isSmfLocked && opt.smf_code) {
    form.smf_code = opt.smf_code
  }
  if (opt.tgl_pulang) {
    form.tgl_pulang = opt.tgl_pulang.slice(0, 10)
  }
  showSepDropdown.value = false
}

function toggleSpecialCategory(code: RIChecklistSpecialCategory): void {
  const idx = form.kategori_khusus.indexOf(code)
  if (idx >= 0) {
    form.kategori_khusus.splice(idx, 1)
  } else {
    form.kategori_khusus.push(code)
  }
}

function fillNotesFromMissing(): void {
  if (liveMissingLabels.value.length === 0) return
  form.catatan = `Berkas belum lengkap (${liveMissingLabels.value.length} butir): ${liveMissingLabels.value.join('; ')}.`
}

function openCreateModal(): void {
  editingRecord.value = null
  formError.value = null
  form.no_sep = ''
  form.smf_code = authStore.isSmfLocked
    ? authStore.lockedSmfCode
    : appStore.filters.smf_code || appStore.smfOptions[0]?.value || 'PENYAKIT_DALAM'
  form.ruangan_jenis_kasus = ''
  form.tgl_pulang = ''
  form.tgl_periksa = todayIso()
  form.diperiksa_oleh = authStore.user?.kode_koder || authStore.user?.display_name || ''
  form.bagian_a_items = buildDefaultBagianA()
  form.kategori_khusus = []
  form.bagian_b_items = buildDefaultBagianB()
  form.unit_tujuan_kembali = ''
  form.tgl_dikembalikan = ''
  form.tgl_kembali_lengkap = ''
  form.catatan = ''
  sepSuggestions.value = []
  showSepDropdown.value = false
  showModal.value = true
}

function openEditModal(row: RIDocumentChecklist): void {
  editingRecord.value = row
  formError.value = null
  form.no_sep = row.no_sep
  form.smf_code = row.smf_code || (authStore.isSmfLocked ? authStore.lockedSmfCode : 'PENYAKIT_DALAM')
  form.ruangan_jenis_kasus = row.ruangan_jenis_kasus ?? ''
  form.tgl_pulang = row.tgl_pulang ? row.tgl_pulang.slice(0, 10) : ''
  form.tgl_periksa = row.tgl_periksa ? row.tgl_periksa.slice(0, 10) : todayIso()
  form.diperiksa_oleh = row.diperiksa_oleh ?? authStore.user?.kode_koder ?? authStore.user?.display_name ?? ''
  form.bagian_a_items = {
    ...buildDefaultBagianA(),
    ...row.bagian_a_items,
  }
  form.kategori_khusus = [...row.kategori_khusus]
  form.bagian_b_items = {
    ...buildDefaultBagianB(),
    ...row.bagian_b_items,
  }
  form.unit_tujuan_kembali = row.unit_tujuan_kembali ?? ''
  form.tgl_dikembalikan = row.tgl_dikembalikan ? row.tgl_dikembalikan.slice(0, 10) : ''
  form.tgl_kembali_lengkap = row.tgl_kembali_lengkap ? row.tgl_kembali_lengkap.slice(0, 10) : ''
  form.catatan = row.catatan ?? ''
  sepSuggestions.value = []
  showSepDropdown.value = false
  showModal.value = true
}

function buildFilteredBagianBPayload(): Record<string, RIChecklistItemValue> {
  const out: Record<string, RIChecklistItemValue> = {}
  for (const cat of activeSpecialCategories.value) {
    for (const item of cat.items) {
      out[item.key] = form.bagian_b_items[item.key] ?? 'ADA'
    }
  }
  return out
}

async function submitChecklist(): Promise<void> {
  formError.value = null
  const noSep = form.no_sep.trim()
  if (!noSep) {
    formError.value = 'No. SEP Rawat Inap wajib diisi.'
    return
  }
  if (!form.tgl_periksa) {
    formError.value = 'Tanggal periksa wajib diisi.'
    return
  }
  if (liveStatusBerkas.value === 'KURANG') {
    if (!form.unit_tujuan_kembali.trim()) {
      formError.value =
        'Unit tujuan pengembalian wajib diisi jika status berkas KURANG (dikembalikan via jalur resmi).'
      return
    }
    if (!form.tgl_dikembalikan) {
      formError.value = 'Tanggal dikembalikan wajib diisi jika status berkas KURANG.'
      return
    }
  }
  if (
    form.tgl_dikembalikan &&
    form.tgl_kembali_lengkap &&
    form.tgl_kembali_lengkap < form.tgl_dikembalikan
  ) {
    formError.value = 'Tanggal kembali lengkap tidak boleh lebih awal dari tanggal dikembalikan.'
    return
  }

  submitting.value = true
  try {
    const payload = {
      no_sep: noSep,
      smf_code: form.smf_code || undefined,
      ruangan_jenis_kasus: form.ruangan_jenis_kasus.trim() || null,
      tgl_pulang: form.tgl_pulang || null,
      tgl_periksa: form.tgl_periksa,
      diperiksa_oleh: form.diperiksa_oleh.trim() || null,
      bagian_a_items: { ...form.bagian_a_items },
      kategori_khusus: [...form.kategori_khusus],
      bagian_b_items: buildFilteredBagianBPayload(),
      status_berkas: liveStatusBerkas.value,
      unit_tujuan_kembali: form.unit_tujuan_kembali.trim() || null,
      tgl_dikembalikan: form.tgl_dikembalikan || null,
      tgl_kembali_lengkap: form.tgl_kembali_lengkap || null,
      catatan: form.catatan.trim() || null,
    }

    if (editingRecord.value) {
      await updateRIChecklist(editingRecord.value.id, payload)
      feedbackMessage.value = `Checklist berkas RI ${noSep} berhasil diperbarui (${liveStatusBerkas.value}).`
    } else {
      await createRIChecklist(payload)
      feedbackMessage.value = `Checklist berkas RI ${noSep} berhasil disimpan (${liveStatusBerkas.value}).`
    }
    showModal.value = false
    await loadData()
  } catch (err) {
    formError.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal menyimpan checklist kelengkapan berkas RI.'
  } finally {
    submitting.value = false
  }
}

async function markCompleteNow(row: RIDocumentChecklist): Promise<void> {
  quickCompletingId.value = row.id
  errorMessage.value = null
  try {
    const updatedBagianA: Record<string, RIChecklistItemValue> = {}
    for (const [k, v] of Object.entries(row.bagian_a_items)) {
      updatedBagianA[k] = v === 'KURANG' ? 'ADA' : v
    }
    const updatedBagianB: Record<string, RIChecklistItemValue> = {}
    for (const [k, v] of Object.entries(row.bagian_b_items)) {
      updatedBagianB[k] = v === 'KURANG' ? 'ADA' : v
    }
    const today = todayIso()
    const tglLengkap =
      row.tgl_dikembalikan && today < row.tgl_dikembalikan ? row.tgl_dikembalikan : today

    await updateRIChecklist(row.id, {
      bagian_a_items: updatedBagianA,
      bagian_b_items: updatedBagianB,
      status_berkas: 'LENGKAP',
      tgl_kembali_lengkap: tglLengkap,
    })
    feedbackMessage.value = `Berkas RI ${row.no_sep} ditandai LENGKAP (${tglLengkap}) → siap lanjut koding.`
    await loadData()
  } catch (err) {
    errorMessage.value =
      err instanceof ApiError
        ? `${err.message} (${err.code})`
        : 'Gagal menandai berkas RI sebagai lengkap.'
  } finally {
    quickCompletingId.value = null
  }
}

function getCategoryShortLabel(code: RIChecklistSpecialCategory): string {
  const found = SPECIAL_CATEGORIES.find((c) => c.code === code)
  return found ? found.shortBadge : code
}

function getMissingItemsForRow(row: RIDocumentChecklist): string[] {
  const list: string[] = []
  for (const item of BAGIAN_A_ITEMS) {
    if (row.bagian_a_items[item.key] === 'KURANG') {
      list.push(`${item.number} ${item.title}`)
    }
  }
  for (const cat of SPECIAL_CATEGORIES) {
    if (!row.kategori_khusus.includes(cat.code)) continue
    for (const item of cat.items) {
      if (row.bagian_b_items[item.key] === 'KURANG') {
        list.push(`${item.number} ${item.title}`)
      }
    }
  }
  return list
}

async function copyMissingChecklistText(row: RIDocumentChecklist): Promise<void> {
  const missing = getMissingItemsForRow(row)
  const lines = [
    'DAFTAR KEKURANGAN BERKAS KLAIM RAWAT INAP (PRE-KODING · BONUS 4)',
    `No. SEP       : ${row.no_sep}`,
    'No. RM        : ________________ (isi manual di RME/berkas fisik)',
    `SMF           : ${formatSmfLabel(row.smf_code)}`,
    `Ruangan/Kasus : ${row.ruangan_jenis_kasus || '—'}`,
    `Tgl Periksa   : ${row.tgl_periksa || '—'}`,
    `Unit Tujuan   : ${row.unit_tujuan_kembali || '—'}`,
    `Status Berkas : ${row.status_berkas === 'KURANG' ? 'KURANG → dikembalikan via jalur resmi' : 'LENGKAP → lanjut koding'}`,
    '',
    'Butir Dokumen Kurang:',
    ...(missing.length > 0 ? missing.map((m, idx) => `${idx + 1}. ${m}`) : ['- Tidak ada butir kurang']),
  ]
  if (row.catatan) {
    lines.push('', `Catatan: ${row.catatan}`)
  }

  try {
    await navigator.clipboard.writeText(lines.join('\n'))
    copiedSep.value = row.no_sep
    feedbackMessage.value = `Daftar kekurangan berkas ${row.no_sep} (Zero-PII) disalin ke clipboard.`
    setTimeout(() => {
      if (copiedSep.value === row.no_sep) copiedSep.value = null
    }, 2500)
  } catch {
    errorMessage.value = 'Gagal menyalin teks ke clipboard browser.'
  }
}

function toggleButtonClass(
  current: RIChecklistItemValue | undefined,
  option: RIChecklistItemValue,
): string {
  const isActive = (current ?? 'ADA') === option
  if (!isActive) {
    return 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
  }
  if (option === 'ADA') {
    return 'border-emerald-500 bg-emerald-600 text-white shadow-sm'
  }
  if (option === 'KURANG') {
    return 'border-rose-500 bg-rose-600 text-white shadow-sm'
  }
  return 'border-slate-500 bg-slate-600 text-white shadow-sm'
}
</script>

<template>
  <section class="space-y-5">
    <!-- Section Header -->
    <div class="card-surface flex flex-wrap items-center justify-between gap-3 px-5 py-4">
      <div class="flex items-start gap-3">
        <div class="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-clinical-50 text-clinical-700">
          <ClipboardList class="h-5 w-5" />
        </div>
        <div>
          <div class="flex flex-wrap items-center gap-2">
            <h2 class="text-sm font-bold text-slate-900">
              Pre-Coding Gate — Daftar Periksa Kelengkapan Berkas Rawat Inap (Bonus 4)
            </h2>
            <span class="badge-pill border border-clinical-200 bg-clinical-50 text-[10px] font-semibold text-clinical-700">
              Pendamping D12 · Zero PII
            </span>
          </div>
          <p class="mt-0.5 text-xs text-slate-500">
            Verifikasi 9 butir umum RI (Bagian A) &amp; kategori khusus (B1 Bedah, B2 Persalinan, B3 Intensif/LOS Panjang) sebelum koding dimulai.
          </p>
        </div>
      </div>

      <div class="no-print flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          :disabled="loading"
          @click="loadData()"
        >
          <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': loading }" />
          Muat Ulang
        </button>
        <button
          v-if="canWrite"
          type="button"
          class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3.5 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
          @click="openCreateModal()"
        >
          <Plus class="h-3.5 w-3.5" />
          Periksa Berkas RI
        </button>
      </div>
    </div>

    <!-- Error / Feedback Alerts -->
    <div
      v-if="errorMessage"
      role="alert"
      class="no-print flex flex-wrap items-center justify-between gap-3 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-800"
    >
      <div class="flex items-center gap-2">
        <AlertCircle class="h-4 w-4 shrink-0 text-rose-600" />
        <span>{{ errorMessage }}</span>
      </div>
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded-md border border-rose-300 bg-white px-2.5 py-1 font-semibold text-rose-700 hover:bg-rose-100"
        @click="loadData()"
      >
        <RefreshCw class="h-3 w-3" />
        Coba Lagi
      </button>
    </div>

    <div
      v-if="feedbackMessage"
      class="no-print flex items-center justify-between gap-3 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-xs text-emerald-800"
    >
      <div class="flex items-center gap-2">
        <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-600" />
        <span>{{ feedbackMessage }}</span>
      </div>
      <button type="button" class="text-emerald-700 hover:text-emerald-900" @click="feedbackMessage = null">
        <X class="h-3.5 w-3.5" />
      </button>
    </div>

    <!-- 4 Summary KPI Cards -->
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <KpiCard
        code="RI-PRE"
        label="Total Berkas RI Diperiksa"
        :value="summary?.total_checked ?? null"
        format="integer"
        target-label="Periode &amp; SMF terpilih"
        :loading="loading"
      />
      <KpiCard
        code="RI-PRE"
        label="Berkas Lengkap (%)"
        :value="summary?.kelengkapan_pct ?? null"
        format="percent"
        target-label="Target ≥ 90,00% siap koding"
        :status="completenessStatus"
        :delta-text="
          summary ? `${formatInteger(summary.lengkap_count)} dari ${formatInteger(summary.total_checked)} lengkap` : null
        "
        :loading="loading"
      />
      <KpiCard
        code="RI-PRE"
        label="Dikembalikan / Kurang"
        :value="summary?.kurang_count ?? null"
        format="integer"
        target-label="Menunggu kelengkapan via jalur resmi"
        :status="
          !summary || summary.total_checked === 0
            ? 'NEUTRAL'
            : summary.kurang_count === 0
              ? 'ON_TARGET'
              : 'BELOW_TARGET'
        "
        :delta-tone="(summary?.kurang_count ?? 0) > 0 ? 'negative' : 'positive'"
        :loading="loading"
      />
      <KpiCard
        code="RI-PRE"
        label="Rata-rata Lama Kembali (Hari)"
        :value="summary?.avg_lama_kembali_hari ?? null"
        format="decimal"
        unit-suffix="hari"
        target-label="Dari tgl dikembalikan ke tgl lengkap"
        :loading="loading"
      />
    </div>

    <!-- Top Kekurangan Dokumen Bar / List -->
    <div class="card-surface print-avoid-break p-5">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-sm font-bold text-slate-900">
            Top Kekurangan Dokumen Pre-Koding RI
          </h3>
          <p class="text-xs text-slate-500">
            Butir dokumen yang paling sering belum lengkap saat pemeriksaan awal berkas RI (fokus perbaikan hulu bersama ruangan &amp; SMF).
          </p>
        </div>
        <span class="badge-pill bg-slate-100 text-[10px] font-semibold text-slate-600">
          {{ formatInteger(summary?.by_missing_item.length ?? 0) }} jenis butir kurang
        </span>
      </div>

      <div
        v-if="topMissingItems.length === 0"
        class="rounded-xl border border-dashed border-slate-200 bg-slate-50/70 px-4 py-6 text-center text-xs text-slate-500"
      >
        Belum ada catatan kekurangan dokumen pada periode filter ini.
      </div>

      <div v-else class="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div
          v-for="item in topMissingItems"
          :key="item.item_key"
          class="rounded-xl border border-slate-200/80 bg-slate-50/50 p-3"
        >
          <div class="flex items-start justify-between gap-2 text-xs">
            <div class="min-w-0">
              <span class="mr-1.5 inline-block rounded bg-rose-100 px-1.5 py-0.5 text-[10px] font-bold text-rose-700">
                Bagian {{ item.section }}
              </span>
              <span class="font-semibold text-slate-800">{{ item.label }}</span>
            </div>
            <div class="shrink-0 text-right tabular-nums">
              <span class="font-bold text-rose-700">{{ formatInteger(item.kurang_count) }}</span>
              <span class="ml-1 text-[10px] text-slate-500">
                ({{ formatPercent(item.kurang_pct) }})
              </span>
            </div>
          </div>
          <div class="mt-2 h-2 w-full overflow-hidden rounded-full bg-slate-200/80">
            <div
              class="h-full rounded-full bg-rose-500 transition-all duration-300"
              :style="{ width: `${Math.max(6, Math.round((item.kurang_count / maxMissingCount) * 100))}%` }"
            />
          </div>
        </div>
      </div>
    </div>

    <!-- Register Table -->
    <div class="card-surface overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5">
        <div>
          <h3 class="text-sm font-bold text-slate-900">
            Register Pemeriksaan Kelengkapan Berkas RI Pre-Koding
          </h3>
          <p class="text-xs text-slate-500">
            Menampilkan {{ formatInteger(filteredRecords.length) }} dari {{ formatInteger(records.length) }} berkas RI.
          </p>
        </div>

        <div class="no-print flex flex-wrap items-center gap-2">
          <!-- Status Filter Pills -->
          <div class="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-xs">
            <button
              v-for="tab in ([
                { value: 'ALL', label: 'Semua' },
                { value: 'LENGKAP', label: 'Lengkap' },
                { value: 'KURANG', label: 'Kurang' },
              ] as const)"
              :key="tab.value"
              type="button"
              class="rounded-md px-2.5 py-1 text-xs font-semibold transition"
              :class="
                statusFilter === tab.value
                  ? 'bg-white text-slate-900 shadow-sm'
                  : 'text-slate-600 hover:text-slate-900'
              "
              @click="statusFilter = tab.value"
            >
              {{ tab.label }}
            </button>
          </div>

          <!-- Search Box -->
          <div class="relative">
            <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
            <input
              v-model="searchQuery"
              type="text"
              placeholder="Cari No. SEP / SMF / Ruangan..."
              class="w-52 rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-3 text-xs focus:border-clinical-500 focus:outline-none focus:ring-1 focus:ring-clinical-500"
            />
          </div>
        </div>
      </div>

      <div class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">No. SEP</th>
              <th class="px-4 py-3">SMF / Ruangan</th>
              <th class="px-4 py-3">Tgl Periksa / Pulang</th>
              <th class="px-4 py-3">Kategori Khusus</th>
              <th class="px-4 py-3">Status Berkas</th>
              <th class="px-4 py-3">Pengembalian &amp; Lama Kembali</th>
              <th class="no-print px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="loading && records.length === 0">
              <td colspan="7" class="px-4 py-6 text-center text-slate-500">
                Memuat register checklist kelengkapan berkas RI...
              </td>
            </tr>
            <tr v-else-if="filteredRecords.length === 0">
              <td colspan="7" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan pemeriksaan kelengkapan berkas RI untuk filter ini.
              </td>
            </tr>
            <tr v-for="row in filteredRecords" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5">
                <div class="font-mono text-[11px] font-semibold text-slate-900">{{ row.no_sep }}</div>
                <div v-if="row.diperiksa_oleh" class="text-[10px] text-slate-500">
                  Pemeriksa: {{ row.diperiksa_oleh }}
                </div>
              </td>
              <td class="px-4 py-2.5">
                <div class="font-semibold text-slate-900">{{ formatSmfLabel(row.smf_code) }}</div>
                <div class="text-[10px] text-slate-500">
                  {{ row.ruangan_jenis_kasus || 'Rawat Inap Umum' }}
                </div>
              </td>
              <td class="px-4 py-2.5 tabular-nums text-[11px]">
                <div>Periksa: <span class="font-medium text-slate-900">{{ row.tgl_periksa || '—' }}</span></div>
                <div class="text-[10px] text-slate-500">
                  Pulang: {{ row.tgl_pulang || '—' }}
                </div>
              </td>
              <td class="px-4 py-2.5">
                <div v-if="row.kategori_khusus.length > 0" class="flex flex-wrap gap-1">
                  <span
                    v-for="cat in row.kategori_khusus"
                    :key="cat"
                    class="badge-pill border border-indigo-200 bg-indigo-50 text-[10px] font-semibold text-indigo-700"
                  >
                    {{ getCategoryShortLabel(cat) }}
                  </span>
                </div>
                <span v-else class="text-[11px] text-slate-400">Umum (Bagian A)</span>
              </td>
              <td class="px-4 py-2.5">
                <span
                  v-if="row.status_berkas === 'LENGKAP'"
                  class="badge-pill border border-emerald-200 bg-emerald-50 text-[10px] font-semibold text-emerald-700"
                >
                  LENGKAP → Lanjut Koding
                </span>
                <div v-else class="space-y-1">
                  <span class="badge-pill border border-rose-200 bg-rose-50 text-[10px] font-semibold text-rose-700">
                    KURANG ({{ formatInteger(row.jumlah_kurang) }} butir)
                  </span>
                  <div v-if="row.catatan" class="max-w-xs line-clamp-2 text-[10px] text-slate-500">
                    {{ row.catatan }}
                  </div>
                </div>
              </td>
              <td class="px-4 py-2.5 text-[11px]">
                <div v-if="row.unit_tujuan_kembali" class="font-medium text-slate-800">
                  Tujuan: {{ row.unit_tujuan_kembali }}
                </div>
                <div class="mt-0.5 flex flex-wrap items-center gap-1.5 text-[10px] text-slate-500 tabular-nums">
                  <span v-if="row.tgl_dikembalikan">Kembali: {{ row.tgl_dikembalikan }}</span>
                  <span v-if="row.tgl_kembali_lengkap">· Lengkap: {{ row.tgl_kembali_lengkap }}</span>
                </div>
                <div v-if="row.lama_kembali_hari !== null && row.lama_kembali_hari !== undefined" class="mt-1">
                  <span
                    class="badge-pill inline-flex items-center gap-1 border text-[10px] font-semibold tabular-nums"
                    :class="
                      row.lama_kembali_hari <= 2
                        ? 'border-emerald-200 bg-emerald-50 text-emerald-700'
                        : row.lama_kembali_hari <= 4
                          ? 'border-amber-200 bg-amber-50 text-amber-800'
                          : 'border-rose-200 bg-rose-50 text-rose-700'
                    "
                  >
                    <Clock class="h-3 w-3" />
                    {{ formatInteger(row.lama_kembali_hari) }} hari kembali
                  </span>
                </div>
                <span v-else-if="row.status_berkas === 'KURANG'" class="mt-1 inline-block text-[10px] font-medium text-amber-700">
                  Menunggu kembali lengkap
                </span>
                <span v-else class="text-slate-400">—</span>
              </td>
              <td class="no-print px-4 py-2.5 text-right">
                <div class="inline-flex flex-wrap items-center justify-end gap-1.5">
                  <button
                    v-if="row.status_berkas === 'KURANG'"
                    type="button"
                    class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-50"
                    title="Salin daftar kekurangan berkas (Zero-PII) untuk dikirim ke unit asal"
                    @click="copyMissingChecklistText(row)"
                  >
                    <Copy class="h-3 w-3 text-slate-500" />
                    <span>{{ copiedSep === row.no_sep ? 'Tersalin' : 'Salin Kurang' }}</span>
                  </button>
                  <button
                    v-if="canWrite && row.status_berkas === 'KURANG'"
                    type="button"
                    :disabled="quickCompletingId === row.id"
                    class="inline-flex items-center gap-1 rounded-md border border-emerald-300 bg-emerald-50 px-2 py-1 text-[11px] font-semibold text-emerald-800 hover:bg-emerald-100 disabled:opacity-60"
                    @click="markCompleteNow(row)"
                  >
                    <ClipboardCheck class="h-3 w-3" />
                    <span>{{ quickCompletingId === row.id ? 'Memproses...' : 'Tandai Lengkap' }}</span>
                  </button>
                  <button
                    v-if="canWrite"
                    type="button"
                    class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-clinical-700 hover:bg-clinical-50"
                    @click="openEditModal(row)"
                  >
                    <Edit3 class="h-3 w-3" />
                    <span>Perbarui</span>
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Interactive Modal: Checklist Berkas RI (Bonus 4 · Zero-PII) -->
    <div
      v-if="showModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="flex max-h-[92vh] w-full max-w-3xl flex-col overflow-hidden rounded-xl bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
          <div>
            <h3 class="text-sm font-bold text-slate-900">
              {{ editingRecord ? 'Perbarui Daftar Periksa Berkas RI' : 'Daftar Periksa Kelengkapan Berkas RI Pre-Koding (Bonus 4)' }}
            </h3>
            <p class="text-[11px] text-slate-500">
              Zero-PII Gate: Pencocokan hanya menggunakan No. SEP Rawat Inap — tanpa No. RM atau nama pasien.
            </p>
          </div>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="showModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="flex-1 space-y-5 overflow-y-auto px-5 py-4 text-xs" @submit.prevent="submitChecklist">
          <div v-if="formError" class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>

          <!-- Header Metadata Grid -->
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
            <!-- No. SEP Lookup -->
            <div class="relative sm:col-span-2 lg:col-span-1">
              <label class="block font-semibold text-slate-700">No. SEP Rawat Inap *</label>
              <input
                v-model="form.no_sep"
                type="text"
                required
                :readonly="Boolean(editingRecord)"
                placeholder="Ketik min. 3 karakter SEP..."
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs read-only:bg-slate-100"
                @input="onSepInput"
                @focus="showSepDropdown = sepSuggestions.length > 0"
              />
              <div
                v-if="showSepDropdown && !editingRecord"
                class="absolute left-0 right-0 z-20 mt-1 max-h-48 overflow-y-auto rounded-lg border border-slate-200 bg-white shadow-lg"
              >
                <div v-if="searchingSep" class="px-3 py-2 text-[11px] text-slate-500">
                  Mencari No. SEP...
                </div>
                <div v-else-if="sepSuggestions.length === 0" class="px-3 py-2 text-[11px] text-slate-500">
                  Tidak ada SEP cocok di database klaim.
                </div>
                <button
                  v-for="opt in sepSuggestions"
                  :key="opt.no_sep"
                  type="button"
                  class="flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-[11px] hover:bg-clinical-50"
                  @click="selectSepSuggestion(opt)"
                >
                  <div>
                    <div class="font-mono font-bold text-slate-900">{{ opt.no_sep }}</div>
                    <div class="text-[10px] text-slate-500">
                      {{ formatSmfLabel(opt.smf_code) }} · Pulang {{ opt.tgl_pulang?.slice(0, 10) || '—' }}
                    </div>
                  </div>
                  <span
                    class="rounded px-1.5 py-0.5 text-[10px] font-bold"
                    :class="
                      opt.jenis_rawat === 'RI'
                        ? 'bg-emerald-50 text-emerald-700'
                        : 'bg-amber-50 text-amber-700'
                    "
                  >
                    {{ opt.jenis_rawat }}
                  </span>
                </button>
              </div>
            </div>

            <div>
              <label class="block font-semibold text-slate-700">SMF *</label>
              <select
                v-model="form.smf_code"
                required
                :disabled="authStore.isSmfLocked"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                  {{ smf.label }}
                </option>
              </select>
            </div>

            <div>
              <label class="block font-semibold text-slate-700">Ruangan / Jenis Kasus</label>
              <input
                v-model="form.ruangan_jenis_kasus"
                type="text"
                placeholder="Contoh: Ruang G2A / Bedah Digestif"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>

            <div>
              <label class="block font-semibold text-slate-700">Tgl Pulang</label>
              <input
                v-model="form.tgl_pulang"
                type="date"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>

            <div>
              <label class="block font-semibold text-slate-700">Tgl Periksa *</label>
              <input
                v-model="form.tgl_periksa"
                type="date"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>

            <div>
              <label class="block font-semibold text-slate-700">Diperiksa Oleh</label>
              <input
                v-model="form.diperiksa_oleh"
                type="text"
                placeholder="Kode / Nama Koder"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>

          <!-- Bagian A: Semua Berkas Rawat Inap (9 Butir) -->
          <div class="rounded-xl border border-slate-200 bg-slate-50/40 p-4">
            <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h4 class="text-xs font-bold text-slate-900">
                  Bagian A — Semua Berkas Rawat Inap (9 Butir Wajib)
                </h4>
                <p class="text-[11px] text-slate-500">
                  Tandai setiap dokumen: <strong>Ada</strong>, <strong>Kurang</strong>, atau <strong>NA</strong> (tidak relevan pada kasus ini).
                </p>
              </div>
              <span class="badge-pill bg-white text-[10px] font-semibold text-slate-600 border border-slate-200">
                9 Butir Standar
              </span>
            </div>

            <div class="divide-y divide-slate-200/80 rounded-lg border border-slate-200 bg-white">
              <div
                v-for="item in BAGIAN_A_ITEMS"
                :key="item.key"
                class="flex flex-col gap-2 px-3.5 py-2.5 sm:flex-row sm:items-center sm:justify-between"
                :class="form.bagian_a_items[item.key] === 'KURANG' ? 'bg-rose-50/50' : ''"
              >
                <div class="min-w-0 pr-2">
                  <div class="font-semibold text-slate-800">
                    <span class="mr-1.5 font-mono text-[11px] text-clinical-700">{{ item.number }}.</span>
                    {{ item.title }}
                  </div>
                  <p class="text-[10px] text-slate-500">{{ item.hint }}</p>
                </div>
                <div class="inline-flex shrink-0 items-center gap-1" role="group" :aria-label="item.title">
                  <button
                    v-for="opt in ITEM_VALUE_OPTIONS"
                    :key="opt.value"
                    type="button"
                    class="rounded-md border px-2.5 py-1 text-[11px] font-semibold transition"
                    :class="toggleButtonClass(form.bagian_a_items[item.key], opt.value)"
                    @click="form.bagian_a_items[item.key] = opt.value"
                  >
                    {{ opt.label }}
                  </button>
                </div>
              </div>
            </div>
          </div>

          <!-- Bagian B: Kategori Khusus -->
          <div class="rounded-xl border border-slate-200 bg-slate-50/40 p-4 space-y-3">
            <div>
              <h4 class="text-xs font-bold text-slate-900">
                Bagian B — Kategori Khusus (Centang jika sesuai kasus)
              </h4>
              <p class="text-[11px] text-slate-500">
                Memilih kategori khusus akan menampilkan butir periksa tambahan secara otomatis.
              </p>
            </div>

            <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <label
                v-for="cat in SPECIAL_CATEGORIES"
                :key="cat.code"
                class="flex cursor-pointer items-start gap-2 rounded-lg border px-3 py-2.5 transition"
                :class="
                  form.kategori_khusus.includes(cat.code)
                    ? 'border-indigo-400 bg-indigo-50/70 ring-1 ring-indigo-400'
                    : 'border-slate-200 bg-white hover:bg-slate-50'
                "
              >
                <input
                  type="checkbox"
                  :checked="form.kategori_khusus.includes(cat.code)"
                  class="mt-0.5 h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                  @change="toggleSpecialCategory(cat.code)"
                />
                <div class="min-w-0">
                  <div class="font-bold text-slate-900">{{ cat.title }}</div>
                  <div class="text-[10px] text-slate-500">{{ cat.subtitle }}</div>
                </div>
              </label>
            </div>

            <!-- Dynamic Special Category Checklists -->
            <div v-if="activeSpecialCategories.length > 0" class="space-y-3 pt-1">
              <div
                v-for="cat in activeSpecialCategories"
                :key="cat.code"
                class="overflow-hidden rounded-lg border border-indigo-200 bg-white"
              >
                <div class="border-b border-indigo-100 bg-indigo-50/70 px-3.5 py-2 text-[11px] font-bold text-indigo-900">
                  {{ cat.title }}
                </div>
                <div class="divide-y divide-slate-100">
                  <div
                    v-for="item in cat.items"
                    :key="item.key"
                    class="flex flex-col gap-2 px-3.5 py-2.5 sm:flex-row sm:items-center sm:justify-between"
                    :class="form.bagian_b_items[item.key] === 'KURANG' ? 'bg-rose-50/50' : ''"
                  >
                    <div class="min-w-0 pr-2">
                      <div class="font-semibold text-slate-800">
                        <span class="mr-1.5 font-mono text-[11px] text-indigo-700">{{ item.number }}.</span>
                        {{ item.title }}
                      </div>
                      <p class="text-[10px] text-slate-500">{{ item.hint }}</p>
                    </div>
                    <div class="inline-flex shrink-0 items-center gap-1" role="group" :aria-label="item.title">
                      <button
                        v-for="opt in ITEM_VALUE_OPTIONS"
                        :key="opt.value"
                        type="button"
                        class="rounded-md border px-2.5 py-1 text-[11px] font-semibold transition"
                        :class="toggleButtonClass(form.bagian_b_items[item.key], opt.value)"
                        @click="form.bagian_b_items[item.key] = opt.value"
                      >
                        {{ opt.label }}
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <!-- Live Auto-Computed Status Gate Banner -->
          <div
            class="flex flex-wrap items-center justify-between gap-3 rounded-xl border px-4 py-3"
            :class="
              liveStatusBerkas === 'LENGKAP'
                ? 'border-emerald-300 bg-emerald-50/80 text-emerald-950'
                : 'border-rose-300 bg-rose-50/80 text-rose-950'
            "
          >
            <div class="flex items-center gap-2.5">
              <ShieldCheck v-if="liveStatusBerkas === 'LENGKAP'" class="h-5 w-5 shrink-0 text-emerald-600" />
              <AlertTriangle v-else class="h-5 w-5 shrink-0 text-rose-600" />
              <div>
                <div class="text-xs font-bold">
                  Status Berkas Otomatis:
                  <span v-if="liveStatusBerkas === 'LENGKAP'">Lengkap → lanjut koding</span>
                  <span v-else>Kurang → dikembalikan via jalur resmi</span>
                </div>
                <p class="text-[11px] opacity-85">
                  Jumlah butir <strong>Kurang</strong>:
                  <strong class="tabular-nums">{{ formatInteger(liveJumlahKurang) }}</strong> butir.
                </p>
              </div>
            </div>
            <span
              class="badge-pill border text-[11px] font-bold tabular-nums"
              :class="
                liveStatusBerkas === 'LENGKAP'
                  ? 'border-emerald-300 bg-white text-emerald-700'
                  : 'border-rose-300 bg-white text-rose-700'
              "
            >
              {{ liveJumlahKurang === 0 ? '0 Kurang' : `${liveJumlahKurang} Kurang` }}
            </span>
          </div>

          <!-- Return Tracking & Notes -->
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <div>
              <label class="block font-semibold text-slate-700">
                Unit Tujuan Pengembalian
                <span v-if="liveStatusBerkas === 'KURANG'" class="text-rose-600">*</span>
              </label>
              <input
                v-model="form.unit_tujuan_kembali"
                type="text"
                :required="liveStatusBerkas === 'KURANG'"
                placeholder="Contoh: Ruang Rawat Inap / RM / SMF"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">
                Tgl Dikembalikan
                <span v-if="liveStatusBerkas === 'KURANG'" class="text-rose-600">*</span>
              </label>
              <input
                v-model="form.tgl_dikembalikan"
                type="date"
                :required="liveStatusBerkas === 'KURANG'"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Tgl Lengkap</label>
              <input
                v-model="form.tgl_kembali_lengkap"
                type="date"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>

          <div>
            <div class="flex items-center justify-between gap-2">
              <label class="block font-semibold text-slate-700">
                Catatan Kekurangan Spesifik (Tanpa PII)
              </label>
              <button
                v-if="liveJumlahKurang > 0"
                type="button"
                class="text-[11px] font-semibold text-clinical-700 hover:underline"
                @click="fillNotesFromMissing()"
              >
                Isi Otomatis dari Butir Kurang
              </button>
            </div>
            <textarea
              v-model="form.catatan"
              rows="2"
              placeholder="Tuliskan rincian dokumen yang perlu dilengkapi (jangan mencantumkan nama pasien / No. RM)..."
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>

          <!-- Footer Actions -->
          <div class="flex items-center justify-between gap-2 border-t border-slate-200 pt-3">
            <span class="text-[10px] text-slate-500">
              Bonus 4 Pre-Coding Gate · Zero-PII Compliant
            </span>
            <div class="flex gap-2">
              <button
                type="button"
                class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
                @click="showModal = false"
              >
                Batal
              </button>
              <button
                type="submit"
                :disabled="submitting"
                class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:cursor-not-allowed disabled:opacity-60"
              >
                {{ submitting ? 'Menyimpan...' : editingRecord ? 'Simpan Perubahan' : 'Simpan Checklist RI' }}
              </button>
            </div>
          </div>
        </form>
      </div>
    </div>
  </section>
</template>
