<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import type { EChartsCoreOption } from 'echarts'
import { AlertCircle, BookOpen, CheckCircle2, Info, Plus, RefreshCw, X } from 'lucide-vue-next'
import BaseChart from '@/components/BaseChart.vue'
import FilterBar from '@/components/FilterBar.vue'
import IdrgQuickRefDrawer from '@/components/IdrgQuickRefDrawer.vue'
import KpiCard from '@/components/KpiCard.vue'
import NarrativeCard from '@/components/NarrativeCard.vue'
import SelfAuditPreSubmitPanel from '@/components/SelfAuditPreSubmitPanel.vue'
import {
  ApiError,
  createCodingAudit,
  createIdrgParallel,
  fetchCodingIdrg,
  listCodingAudits,
  listIdrgParallel,
} from '@/lib/api'
import {
  formatInteger,
  formatPercent,
  formatRupiah,
  formatRupiahCompact,
  formatSmfLabel,
  SHORT_MONTH_LABELS,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type {
  CodingAudit,
  D05Result,
  D06Result,
  D07Result,
  IDRGParallelCase,
  KpiTargetStatus,
  NarrativePayload,
  PenyebabBedaIDRG,
  RoleCode,
  SeverityLevel,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

const AUDIT_ROLES: ReadonlySet<RoleCode> = new Set(['KEPALA_PENJAMINAN', 'VERIFIKATOR'])
const PARALLEL_ROLES: ReadonlySet<RoleCode> = new Set(['KEPALA_PENJAMINAN', 'VERIFIKATOR', 'KODER'])

const canInputAudit = computed<boolean>(() =>
  authStore.role ? AUDIT_ROLES.has(authStore.role) : false,
)
const canInputParallel = computed<boolean>(() =>
  authStore.role ? PARALLEL_ROLES.has(authStore.role) : false,
)

const loading = ref(false)
const listLoading = ref(false)
const errorMessage = ref<string | null>(null)
const feedbackMessage = ref<string | null>(null)

const enableIdrg = ref(false)
const d05 = ref<D05Result | null>(null)
const d06 = ref<D06Result | null>(null)
const d07 = ref<D07Result | null>(null)
const apiNarrative = ref<NarrativePayload | null>(null)

const activeOpsTab = ref<'audit' | 'parallel'>('audit')
const codingAudits = ref<CodingAudit[]>([])
const parallelCases = ref<IDRGParallelCase[]>([])

const showAuditModal = ref(false)
const showParallelModal = ref(false)
const showQuickRefDrawer = ref(false)
const submitting = ref(false)
const formError = ref<string | null>(null)

const auditForm = reactive({
  tahun: new Date().getFullYear(),
  bulan: new Date().getMonth() + 1,
  kode_koder: '',
  smf_code: '',
  sampel: 30,
  benar: 29,
  salah_berdampak_tarif: 0,
  kesalahan_utama: '',
})

const parallelForm = reactive({
  no_sep: '',
  idrg_code: '',
  severity_idrg: 'I' as SeverityLevel,
  tarif_idrg_simulasi: 0,
  penyebab_beda: '' as '' | PenyebabBedaIDRG,
  catatan: '',
})

async function loadAnalytics(): Promise<void> {
  loading.value = true
  errorMessage.value = null
  try {
    const bundle = await fetchCodingIdrg(appStore.filters)
    enableIdrg.value = bundle.enable_idrg
    appStore.enableIdrg = bundle.enable_idrg
    d05.value = bundle.d05
    d06.value = bundle.d06
    d07.value = bundle.d07
    apiNarrative.value = bundle.narrative
  } catch (err) {
    if (err instanceof ApiError) {
      errorMessage.value = `${err.message} (${err.code})`
    } else {
      errorMessage.value = 'Gagal memuat data Koding & Simulasi iDRG (D05–D07) dari server.'
    }
  } finally {
    loading.value = false
  }
}

async function loadOperationalLists(): Promise<void> {
  listLoading.value = true
  try {
    const query = {
      tahun: appStore.filters.tahun,
      bulan: appStore.filters.bulan ?? undefined,
      smf_code: appStore.filters.smf_code || undefined,
    }
    const [auditRes, parallelRes] = await Promise.allSettled([
      listCodingAudits(query),
      listIdrgParallel(query),
    ])
    if (auditRes.status === 'fulfilled') {
      codingAudits.value = auditRes.value
    }
    if (parallelRes.status === 'fulfilled') {
      parallelCases.value = parallelRes.value
    }
  } finally {
    listLoading.value = false
  }
}

async function loadAll(): Promise<void> {
  await Promise.all([loadAnalytics(), loadOperationalLists()])
}

watch(
  () => [
    appStore.filters.tahun,
    appStore.filters.bulan,
    appStore.filters.jenis_rawat,
    appStore.filters.smf_code,
  ],
  () => {
    void loadAll()
  },
)

onMounted(() => {
  void loadAll()
})

const isIdrgFallback = computed<boolean>(
  () => !enableIdrg.value && (d06.value?.paralel_count ?? 0) === 0,
)

const targetAccPct = computed<number>(() => d05.value?.target_min_pct ?? 95)

const d05Status = computed<KpiTargetStatus>(() => {
  const val = d05.value?.akurasi_koding_tim_pct
  if (val === null || val === undefined) return 'NEUTRAL'
  return val >= targetAccPct.value ? 'ON_TARGET' : 'BELOW_TARGET'
})

const cakupanParalelPct = computed<number | null>(() => {
  const total = d06.value?.total_sep ?? 0
  if (total <= 0) return null
  return Number((((d06.value?.paralel_count ?? 0) * 100) / total).toFixed(2))
})

const effectiveNarrative = computed<NarrativePayload | null>(() => {
  if (apiNarrative.value) return apiNarrative.value
  if (!d05.value && !d06.value) return null

  const acc = d05.value?.akurasi_koding_tim_pct ?? null
  const belowCount = (d05.value?.by_koder ?? []).filter(
    (k) => k.akurasi_pct !== null && k.akurasi_pct < targetAccPct.value,
  ).length

  const bullets: string[] = [
    `Akurasi koding tim: ${formatPercent(acc)} dari ${formatInteger(d05.value?.total_sampel ?? 0)} sampel (${formatInteger(belowCount)} koder di bawah target ${formatPercent(targetAccPct.value)}).`,
  ]
  if (isIdrgFallback.value) {
    bullets.push(
      'Simulasi iDRG belum aktif (ENABLE_IDRG=false) dan belum ada data koding paralel — sistem menampilkan baseline INA-CBG secara graceful tanpa error.',
    )
  } else {
    bullets.push(
      `Simulasi tarif iDRG (${formatInteger(d06.value?.paralel_count ?? 0)} kasus paralel): selisih ${formatRupiah(d06.value?.selisih_tarif_idrg ?? null)} (${formatPercent(d06.value?.dampak_persentase_pct ?? null)}).`,
    )
    bullets.push(
      `Deteksi Severity Drop: ${formatInteger(d07.value?.severity_drop_count ?? 0)} kasus (${formatPercent(d07.value?.severity_drop_pct ?? null)}).`,
    )
  }

  const severity =
    acc !== null && acc < targetAccPct.value
      ? 'WARNING'
      : (d07.value?.severity_drop_pct ?? 0) > 20
        ? 'WARNING'
        : 'OK'

  return {
    severity,
    headline: `Akurasi koding tim mencapai ${formatPercent(acc)} (target ≥ ${formatPercent(targetAccPct.value)}) dengan ${formatInteger(d05.value?.salah_berdampak_tarif ?? 0)} kesalahan berdampak tarif.`,
    bullets,
  }
})

/** D05 Chart: Akurasi Koding per Koder vs Target 95% */
const d05ChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = [...(d05.value?.by_koder ?? [])].sort(
    (a, b) => (a.akurasi_pct ?? -1) - (b.akurasi_pct ?? -1),
  )
  if (rows.length === 0) return null

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = rows[first?.dataIndex ?? 0]
        if (!row) return ''
        return [
          `<div style="font-weight:700;margin-bottom:4px">${row.kode_koder} (${formatSmfLabel(row.smf_code)})</div>`,
          `<div>Sampel: <strong>${formatInteger(row.sampel)}</strong> · Benar: <strong>${formatInteger(row.benar)}</strong></div>`,
          `<div>Salah Berdampak Tarif: <strong style="color:#be123c">${formatInteger(row.salah_berdampak_tarif)}</strong></div>`,
          `<div>Akurasi: <strong>${formatPercent(row.akurasi_pct)}</strong></div>`,
        ].join('')
      },
    },
    grid: { top: 24, left: 48, right: 24, bottom: 44 },
    xAxis: {
      type: 'category',
      data: rows.map((r) => r.kode_koder),
      axisLabel: { color: '#475569', fontSize: 11, rotate: rows.length > 6 ? 20 : 0 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      min: 0,
      max: 100,
      axisLabel: { color: '#64748b', fontSize: 11, formatter: '{value}%' },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: 'Akurasi (%)',
        type: 'bar',
        barMaxWidth: 32,
        data: rows.map((r) => {
          const val = r.akurasi_pct ?? 0
          const color = val >= targetAccPct.value ? '#0d9488' : val >= 85 ? '#f59e0b' : '#e11d48'
          return {
            value: val,
            itemStyle: { color, borderRadius: [4, 4, 0, 0] },
          }
        }),
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { color: '#0284c7', type: 'dashed', width: 1.5 },
          label: {
            formatter: `Target ${targetAccPct.value}%`,
            color: '#0369a1',
            fontSize: 11,
          },
          data: [{ yAxis: targetAccPct.value }],
        },
      },
    ],
  }
})

/** D06 Chart: Simulasi Tarif INA-CBG vs iDRG per SMF */
const d06ChartOption = computed<EChartsCoreOption | null>(() => {
  const rows = d06.value?.by_smf ?? []
  if (rows.length === 0) return null

  return {
    tooltip: {
      trigger: 'axis',
      axisPointer: { type: 'shadow' },
      formatter: (params: unknown) => {
        const list = Array.isArray(params) ? params : []
        const first = list[0] as { dataIndex?: number } | undefined
        const row = rows[first?.dataIndex ?? 0]
        if (!row) return ''
        const selisihColor =
          row.selisih_tarif_idrg === null
            ? '#64748b'
            : row.selisih_tarif_idrg < 0
              ? '#be123c'
              : '#0f766e'
        return [
          `<div style="font-weight:700;margin-bottom:4px">${formatSmfLabel(row.smf_code)}</div>`,
          `<div>Kasus Paralel: <strong>${formatInteger(row.paralel_count)}</strong></div>`,
          `<div>Tarif INA-CBG: <strong>${formatRupiah(row.sum_tarif_inacbg_paralel)}</strong></div>`,
          `<div>Simulasi iDRG: <strong>${formatRupiah(row.sum_tarif_idrg_simulasi)}</strong></div>`,
          `<div>Selisih: <strong style="color:${selisihColor}">${formatRupiah(row.selisih_tarif_idrg)} (${formatPercent(row.dampak_persentase_pct)})</strong></div>`,
        ].join('')
      },
    },
    legend: { bottom: 0, textStyle: { color: '#475569', fontSize: 11 } },
    grid: { top: 20, left: 68, right: 20, bottom: 48 },
    xAxis: {
      type: 'category',
      data: rows.map((r) => formatSmfLabel(r.smf_code)),
      axisLabel: { color: '#475569', fontSize: 10, rotate: rows.length > 4 ? 18 : 0 },
      axisLine: { lineStyle: { color: '#cbd5e1' } },
    },
    yAxis: {
      type: 'value',
      axisLabel: {
        color: '#64748b',
        fontSize: 10,
        formatter: (val: number) => formatRupiahCompact(val),
      },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
    },
    series: [
      {
        name: 'INA-CBG Paralel',
        type: 'bar',
        barMaxWidth: 24,
        itemStyle: { color: '#0284c7', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.sum_tarif_inacbg_paralel),
      },
      {
        name: 'Simulasi iDRG',
        type: 'bar',
        barMaxWidth: 24,
        itemStyle: { color: '#0d9488', borderRadius: [4, 4, 0, 0] },
        data: rows.map((r) => r.sum_tarif_idrg_simulasi),
      },
    ],
  }
})

/** D07 Chart: Heatmap Matrix Severity INA-CBG (Y) vs iDRG (X) */
const SEVERITY_LEVELS: SeverityLevel[] = ['0', 'I', 'II', 'III']

const d07HeatmapOption = computed<EChartsCoreOption | null>(() => {
  const cells = d07.value?.matrix ?? []
  if (cells.length === 0) return null

  const countMap = new Map<string, number>()
  let maxVal = 1
  for (const c of cells) {
    const key = `${c.severity_inacbg}|${c.severity_idrg}`
    countMap.set(key, (countMap.get(key) ?? 0) + (c.count ?? 0))
    if (c.count > maxVal) maxVal = c.count
  }

  const heatmapData: [number, number, number][] = []
  for (let y = 0; y < SEVERITY_LEVELS.length; y += 1) {
    for (let x = 0; x < SEVERITY_LEVELS.length; x += 1) {
      const inacbg = SEVERITY_LEVELS[y]
      const idrg = SEVERITY_LEVELS[x]
      const cnt = countMap.get(`${inacbg}|${idrg}`) ?? 0
      heatmapData.push([x, y, cnt])
    }
  }

  return {
    tooltip: {
      position: 'top',
      formatter: (params: unknown) => {
        const p = params as { value?: [number, number, number] }
        if (!p.value) return ''
        const [x, y, val] = p.value
        const inacbg = SEVERITY_LEVELS[y]
        const idrg = SEVERITY_LEVELS[x]
        const note = x < y ? ' <span style="color:#be123c;font-weight:700">(Severity Drop)</span>' : x > y ? ' <span style="color:#0f766e">(Naik)</span>' : ' (Tetap)'
        return `INA-CBG <strong>${inacbg}</strong> → iDRG <strong>${idrg}</strong>${note}<br/>Jumlah: <strong>${formatInteger(val)} kasus</strong>`
      },
    },
    grid: { top: 20, left: 74, right: 24, bottom: 48 },
    xAxis: {
      type: 'category',
      name: 'Severity iDRG',
      nameLocation: 'middle',
      nameGap: 28,
      nameTextStyle: { color: '#475569', fontSize: 11, fontWeight: 600 },
      data: SEVERITY_LEVELS.map((s) => `iDRG ${s}`),
      splitArea: { show: true },
      axisLabel: { color: '#334155', fontSize: 11 },
    },
    yAxis: {
      type: 'category',
      name: 'INA-CBG',
      nameTextStyle: { color: '#475569', fontSize: 11, fontWeight: 600 },
      data: SEVERITY_LEVELS.map((s) => `CBG ${s}`),
      splitArea: { show: true },
      axisLabel: { color: '#334155', fontSize: 11 },
    },
    visualMap: {
      min: 0,
      max: maxVal,
      show: false,
      inRange: {
        color: ['#f8fafc', '#bae6fd', '#38bdf8', '#0284c7', '#0f766e'],
      },
    },
    series: [
      {
        name: 'Matriks Severity',
        type: 'heatmap',
        data: heatmapData,
        label: {
          show: true,
          fontSize: 12,
          fontWeight: 700,
          formatter: (params: unknown) => {
            const p = params as { value?: [number, number, number] }
            const val = p.value?.[2] ?? 0
            return val > 0 ? formatInteger(val) : '0'
          },
        },
        emphasis: {
          itemStyle: {
            shadowBlur: 8,
            shadowColor: 'rgba(15, 23, 42, 0.25)',
          },
        },
      },
    ],
  }
})

// ---------------------------------------------------------------------------
// CRUD Handlers
// ---------------------------------------------------------------------------

function openCreateAudit(): void {
  formError.value = null
  auditForm.tahun = appStore.filters.tahun
  auditForm.bulan = appStore.filters.bulan ?? new Date().getMonth() + 1
  auditForm.kode_koder = ''
  auditForm.smf_code = authStore.isSmfLocked
    ? authStore.lockedSmfCode
    : appStore.filters.smf_code || appStore.smfOptions[0]?.value || 'PENYAKIT_DALAM'
  auditForm.sampel = 30
  auditForm.benar = 29
  auditForm.salah_berdampak_tarif = 0
  auditForm.kesalahan_utama = ''
  showAuditModal.value = true
}

async function submitCreateAudit(): Promise<void> {
  formError.value = null
  const sampel = Math.round(Number(auditForm.sampel) || 0)
  const benar = Math.round(Number(auditForm.benar) || 0)
  const salahTarif = Math.round(Number(auditForm.salah_berdampak_tarif) || 0)

  if (!auditForm.kode_koder.trim() || !auditForm.smf_code) {
    formError.value = 'Kode Koder dan SMF (smf_code) wajib diisi.'
    return
  }
  if (sampel <= 0 || benar < 0 || benar > sampel) {
    formError.value = 'Jumlah sampel harus > 0 dan jumlah benar tidak boleh melebihi sampel.'
    return
  }
  if (salahTarif < 0 || salahTarif > sampel - benar) {
    formError.value = 'Salah berdampak tarif tidak boleh melebihi jumlah kasus salah (sampel - benar).'
    return
  }

  submitting.value = true
  try {
    await createCodingAudit({
      tahun: auditForm.tahun,
      bulan: auditForm.bulan,
      kode_koder: auditForm.kode_koder.trim().toUpperCase(),
      smf_code: auditForm.smf_code,
      sampel,
      benar,
      salah_berdampak_tarif: salahTarif,
      kesalahan_utama: auditForm.kesalahan_utama.trim() || undefined,
    })
    showAuditModal.value = false
    feedbackMessage.value = 'Hasil audit koding bulanan berhasil disimpan.'
    await loadAll()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal menyimpan data audit koding.'
  } finally {
    submitting.value = false
  }
}

function openCreateParallel(): void {
  formError.value = null
  parallelForm.no_sep = ''
  parallelForm.idrg_code = ''
  parallelForm.severity_idrg = 'I'
  parallelForm.tarif_idrg_simulasi = 0
  parallelForm.penyebab_beda = ''
  parallelForm.catatan = ''
  showParallelModal.value = true
}

async function submitCreateParallel(): Promise<void> {
  formError.value = null
  if (!parallelForm.no_sep.trim() || !parallelForm.idrg_code.trim()) {
    formError.value = 'No. SEP dan Kode iDRG wajib diisi.'
    return
  }
  submitting.value = true
  try {
    await createIdrgParallel({
      no_sep: parallelForm.no_sep.trim(),
      idrg_code: parallelForm.idrg_code.trim().toUpperCase(),
      severity_idrg: parallelForm.severity_idrg,
      tarif_idrg_simulasi: Math.max(0, Math.round(Number(parallelForm.tarif_idrg_simulasi) || 0)),
      penyebab_beda: parallelForm.penyebab_beda || null,
      catatan: parallelForm.catatan.trim() || undefined,
    })
    showParallelModal.value = false
    feedbackMessage.value = 'Data koding paralel iDRG berhasil disimpan.'
    await loadAll()
  } catch (err) {
    formError.value =
      err instanceof ApiError ? err.message : 'Gagal menyimpan data koding paralel iDRG.'
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <!-- Global Filter Bar -->
    <FilterBar :loading="loading" @refresh="loadAll()" />

    <!-- Alerts -->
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
        @click="loadAll()"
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

    <!-- Feature Flag / Graceful Fallback Banner -->
    <section
      class="card-surface flex flex-wrap items-start justify-between gap-3 border-l-4 p-4"
      :class="isIdrgFallback ? 'border-l-amber-500 bg-amber-50/40' : 'border-l-clinical-600'"
    >
      <div class="flex items-start gap-2.5">
        <Info class="mt-0.5 h-4 w-4 shrink-0" :class="isIdrgFallback ? 'text-amber-600' : 'text-clinical-600'" />
        <div>
          <p class="text-sm font-bold text-slate-900">
            Status Transisi iDRG Q1 2027:
            <span :class="enableIdrg ? 'text-clinical-700' : 'text-amber-800'">
              {{ enableIdrg ? 'ENABLE_IDRG=true (Aktif)' : 'ENABLE_IDRG=false (Mode Fallback INA-CBG)' }}
            </span>
          </p>
          <p v-if="isIdrgFallback" class="mt-0.5 text-xs text-slate-600">
            Simulasi iDRG belum diaktifkan dan belum terdapat sampel koding paralel pada filter ini.
            Panel D06 &amp; D07 berjalan pada mode <strong>graceful fallback</strong> tanpa error. Anda tetap dapat
            mencatat sampel koding paralel melalui form <code class="font-mono">FRM-006</code> di bawah.
          </p>
          <p v-else class="mt-0.5 text-xs text-slate-600">
            Menampilkan perbandingan simulasi tarif iDRG vs INA-CBG dan matriks pergeseran severity dari
            <strong>{{ formatInteger(d06?.paralel_count ?? 0) }}</strong> kasus koding paralel.
          </p>
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="no-print inline-flex items-center gap-1.5 rounded-lg border border-clinical-200 bg-white px-3 py-1.5 text-xs font-semibold text-clinical-700 shadow-sm transition-colors hover:bg-clinical-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-clinical-500"
          @click="showQuickRefDrawer = true"
        >
          <BookOpen class="h-3.5 w-3.5" />
          Referensi INA-CBG vs iDRG
        </button>
        <span
          class="badge-pill text-[11px] font-semibold"
          :class="enableIdrg ? 'bg-clinical-50 text-clinical-700' : 'bg-amber-100 text-amber-800'"
        >
          {{ isIdrgFallback ? 'INACTIVE_FALLBACK' : 'IDRG_SIMULATION' }}
        </span>
      </div>
    </section>

    <!-- Jawaban Singkat -->
    <NarrativeCard
      :narrative="effectiveNarrative"
      title="Jawaban Singkat — Mutu Koding & Kesiapan iDRG (D05–D07)"
      subtitle="Ringkasan akurasi koding tim terhadap target 95%, dampak simulasi tarif iDRG, dan Severity Drop"
      :loading="loading"
    />

    <!-- D05–D07 KPI Summary -->
    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-5">
      <KpiCard
        code="D05"
        label="Akurasi Koding Tim"
        :value="d05?.akurasi_koding_tim_pct ?? null"
        format="percent"
        :target-label="`Target ≥ ${formatPercent(targetAccPct)}`"
        :status="d05Status"
        :delta-text="d05 ? `${formatInteger(d05.total_benar)} / ${formatInteger(d05.total_sampel)} sampel` : null"
        :loading="loading"
      />
      <KpiCard
        code="D05"
        label="Salah Berdampak Tarif"
        :value="d05?.salah_berdampak_tarif ?? null"
        format="integer"
        target-label="Kasus audit berdampak rupiah"
        :delta-tone="(d05?.salah_berdampak_tarif ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
      <KpiCard
        code="D06"
        label="Cakupan Koding Paralel"
        :value="cakupanParalelPct"
        format="percent"
        target-label="Target kesiapan CKL-027 ≥ 95%"
        :delta-text="d06 ? `${formatInteger(d06.paralel_count)} / ${formatInteger(d06.total_sep)} SEP` : null"
        :loading="loading"
      />
      <KpiCard
        code="D06"
        label="Selisih Tarif iDRG"
        :value="isIdrgFallback ? null : (d06?.selisih_tarif_idrg ?? null)"
        format="rupiah"
        target-label="iDRG Simulasi − INA-CBG"
        :delta-text="!isIdrgFallback && d06 ? `Dampak ${formatPercent(d06.dampak_persentase_pct)}` : 'Mode fallback'"
        :delta-tone="(d06?.selisih_tarif_idrg ?? 0) < 0 ? 'negative' : 'positive'"
        :loading="loading"
      />
      <KpiCard
        code="D07"
        label="Severity Drop Rate"
        :value="isIdrgFallback ? null : (d07?.severity_drop_pct ?? null)"
        format="percent"
        target-label="iDRG lebih rendah dari INA-CBG"
        :delta-text="!isIdrgFallback && d07 ? `${formatInteger(d07.severity_drop_count)} / ${formatInteger(d07.total_paralel)} paralel` : 'Mode fallback'"
        :delta-tone="(d07?.severity_drop_count ?? 0) > 0 ? 'negative' : 'neutral'"
        :loading="loading"
      />
    </section>

    <!-- D05: Akurasi Koding Chart & Table -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-5">
      <div class="card-surface print-avoid-break p-5 lg:col-span-3">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D05 — Akurasi Koding per Koder vs Target 95%</h2>
          <p class="text-xs text-slate-500">
            Audit bulanan per koder &amp; SMF (<code class="font-mono">FRM-020</code>). Diurutkan dari akurasi terendah.
          </p>
        </div>
        <BaseChart
          :option="d05ChartOption"
          :loading="loading"
          height="270px"
          empty-text="Belum ada data audit koding (D05) untuk filter ini."
          aria-label="Grafik D05 Akurasi Koding per Koder"
        />
      </div>

      <div class="card-surface print-avoid-break overflow-hidden lg:col-span-2">
        <div class="border-b border-slate-200 px-4 py-3">
          <h3 class="text-sm font-bold text-slate-900">Rincian Akurasi per Koder</h3>
        </div>
        <div class="max-h-[310px] overflow-auto">
          <table class="min-w-full divide-y divide-slate-200 text-xs">
            <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-3 py-2.5">Koder / SMF</th>
                <th class="px-3 py-2.5 text-right">Benar/Sampel</th>
                <th class="px-3 py-2.5 text-right">Dampak Tarif</th>
                <th class="px-3 py-2.5 text-right">Akurasi</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
              <tr v-if="(d05?.by_koder ?? []).length === 0">
                <td colspan="4" class="px-3 py-6 text-center text-slate-500">
                  Belum ada hasil audit koding.
                </td>
              </tr>
              <tr
                v-for="row in d05?.by_koder ?? []"
                :key="`${row.kode_koder}-${row.smf_code}`"
                class="hover:bg-slate-50/70"
              >
                <td class="px-3 py-2">
                  <div class="font-mono text-[11px] font-bold text-slate-900">{{ row.kode_koder }}</div>
                  <div class="text-[10px] text-slate-500">{{ formatSmfLabel(row.smf_code) }}</div>
                </td>
                <td class="px-3 py-2 text-right tabular-nums">
                  {{ formatInteger(row.benar) }}/{{ formatInteger(row.sampel) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-semibold tabular-nums"
                  :class="row.salah_berdampak_tarif > 0 ? 'text-rose-700' : 'text-slate-500'"
                >
                  {{ formatInteger(row.salah_berdampak_tarif) }}
                </td>
                <td
                  class="px-3 py-2 text-right font-bold tabular-nums"
                  :class="
                    row.akurasi_pct !== null && row.akurasi_pct >= targetAccPct
                      ? 'text-emerald-700'
                      : 'text-rose-700'
                  "
                >
                  {{ formatPercent(row.akurasi_pct) }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- D06 & D07 Charts -->
    <section class="grid grid-cols-1 gap-6 lg:grid-cols-2">
      <div class="card-surface print-avoid-break p-5">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D06 — Simulasi Tarif INA-CBG vs iDRG per SMF</h2>
          <p class="text-xs text-slate-500">
            Hanya membandingkan SEP yang sudah memiliki tarif iDRG simulasi (tidak tercampur SEP non-paralel).
          </p>
        </div>
        <BaseChart
          :option="d06ChartOption"
          :loading="loading"
          height="270px"
          :empty-text="
            isIdrgFallback
              ? 'Mode Fallback aktif: belum ada data simulasi iDRG per SMF.'
              : 'Belum ada data simulasi tarif iDRG untuk filter yang dipilih.'
          "
          aria-label="Grafik D06 Simulasi Tarif INA-CBG vs iDRG"
        />
      </div>

      <div class="card-surface print-avoid-break p-5">
        <div class="mb-3">
          <h2 class="text-sm font-bold text-slate-900">D07 — Matriks Pergeseran Severity (INA-CBG → iDRG)</h2>
          <p class="text-xs text-slate-500">
            Sel di sebelah kiri diagonal utama menandakan <strong>Severity Drop</strong> (tingkat keparahan iDRG lebih rendah).
          </p>
        </div>
        <BaseChart
          :option="d07HeatmapOption"
          :loading="loading"
          height="270px"
          :empty-text="
            isIdrgFallback
              ? 'Mode Fallback aktif: matriks Severity Drop akan terisi saat data koding paralel tersedia.'
              : 'Belum ada data matriks severity untuk filter ini.'
          "
          aria-label="Heatmap D07 Matriks Severity INA-CBG vs iDRG"
        />
      </div>
    </section>

    <!-- Modul A: Kit Self-Audit 8 Butir Pre-Submit (Non-Punitif, Terpisah dari D05 FRM-020) -->
    <SelfAuditPreSubmitPanel />

    <!-- Operational Forms & Lists: Coding Audits & iDRG Parallel -->
    <section class="card-surface overflow-hidden">
      <div class="flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 px-5 py-3.5">
        <div class="flex items-center gap-2">
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="
              activeOpsTab === 'audit'
                ? 'bg-clinical-600 text-white'
                : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
            "
            @click="activeOpsTab = 'audit'"
          >
            Audit Koding Bulanan ({{ formatInteger(codingAudits.length) }})
          </button>
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="
              activeOpsTab === 'parallel'
                ? 'bg-clinical-600 text-white'
                : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
            "
            @click="activeOpsTab = 'parallel'"
          >
            Koding Paralel iDRG ({{ formatInteger(parallelCases.length) }})
          </button>
        </div>

        <div class="no-print flex items-center gap-2">
          <button
            v-if="activeOpsTab === 'audit' && canInputAudit"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
            @click="openCreateAudit()"
          >
            <Plus class="h-3.5 w-3.5" />
            Input Audit Koding
          </button>
          <button
            v-if="activeOpsTab === 'parallel' && canInputParallel"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3 py-1.5 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700"
            @click="openCreateParallel()"
          >
            <Plus class="h-3.5 w-3.5" />
            Input Koding Paralel iDRG
          </button>
        </div>
      </div>

      <!-- Coding Audits Table -->
      <div v-if="activeOpsTab === 'audit'" class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">Periode</th>
              <th class="px-4 py-3">Kode Koder</th>
              <th class="px-4 py-3">SMF</th>
              <th class="px-4 py-3 text-right">Sampel</th>
              <th class="px-4 py-3 text-right">Benar</th>
              <th class="px-4 py-3 text-right">Salah Tarif</th>
              <th class="px-4 py-3">Kesalahan Utama</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="listLoading && codingAudits.length === 0">
              <td colspan="7" class="px-4 py-6 text-center text-slate-500">Memuat data audit koding...</td>
            </tr>
            <tr v-else-if="codingAudits.length === 0">
              <td colspan="7" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan audit koding untuk filter ini.
              </td>
            </tr>
            <tr v-for="row in codingAudits" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5 tabular-nums">
                {{ SHORT_MONTH_LABELS[(row.bulan - 1 + 12) % 12] }} {{ row.tahun }}
              </td>
              <td class="px-4 py-2.5 font-mono text-[11px] font-bold text-slate-900">{{ row.kode_koder }}</td>
              <td class="px-4 py-2.5">{{ formatSmfLabel(row.smf_code) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums">{{ formatInteger(row.sampel) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums text-emerald-700">{{ formatInteger(row.benar) }}</td>
              <td class="px-4 py-2.5 text-right tabular-nums text-rose-700">
                {{ formatInteger(row.salah_berdampak_tarif) }}
              </td>
              <td class="px-4 py-2.5 text-slate-600">{{ row.kesalahan_utama || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>

      <!-- iDRG Parallel Cases Table -->
      <div v-else class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-xs">
          <thead class="bg-slate-50 text-left font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th class="px-4 py-3">No. SEP</th>
              <th class="px-4 py-3">Kode iDRG</th>
              <th class="px-4 py-3 text-center">Severity iDRG</th>
              <th class="px-4 py-3 text-right">Tarif Simulasi iDRG</th>
              <th class="px-4 py-3 text-center">Penyebab Beda</th>
              <th class="px-4 py-3">Catatan</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white text-slate-700">
            <tr v-if="listLoading && parallelCases.length === 0">
              <td colspan="6" class="px-4 py-6 text-center text-slate-500">Memuat data koding paralel iDRG...</td>
            </tr>
            <tr v-else-if="parallelCases.length === 0">
              <td colspan="6" class="px-4 py-6 text-center text-slate-500">
                Belum ada catatan koding paralel iDRG untuk filter ini.
              </td>
            </tr>
            <tr v-for="row in parallelCases" :key="row.id" class="hover:bg-slate-50/70">
              <td class="px-4 py-2.5 font-mono text-[11px] font-semibold text-slate-900">{{ row.no_sep }}</td>
              <td class="px-4 py-2.5 font-mono text-[11px] font-semibold text-clinical-700">{{ row.idrg_code }}</td>
              <td class="px-4 py-2.5 text-center">
                <span class="badge-pill bg-slate-100 text-[10px] font-bold text-slate-800">
                  {{ row.severity_idrg }}
                </span>
              </td>
              <td class="px-4 py-2.5 text-right font-semibold tabular-nums">
                {{ formatRupiah(row.tarif_idrg_simulasi) }}
              </td>
              <td class="px-4 py-2.5 text-center font-mono text-[11px]">{{ row.penyebab_beda || '—' }}</td>
              <td class="px-4 py-2.5 text-slate-600">{{ row.catatan || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- Modal: Input Coding Audit -->
    <div
      v-if="showAuditModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">Input Audit Koding Bulanan (FRM-020)</h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="showAuditModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreateAudit">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="block font-semibold text-slate-700">Tahun *</label>
              <input
                v-model.number="auditForm.tahun"
                type="number"
                min="2024"
                max="2035"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Bulan *</label>
              <select
                v-model.number="auditForm.bulan"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option v-for="(label, idx) in SHORT_MONTH_LABELS" :key="label" :value="idx + 1">
                  {{ idx + 1 }} — {{ label }}
                </option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Kode Koder *</label>
              <input
                v-model="auditForm.kode_koder"
                type="text"
                required
                placeholder="KDR-01"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">SMF (<code class="font-mono">smf_code</code>) *</label>
              <select
                v-model="auditForm.smf_code"
                required
                :disabled="authStore.isSmfLocked"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option value="" disabled>Pilih SMF</option>
                <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                  {{ smf.label }}
                </option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Jumlah Sampel *</label>
              <input
                v-model.number="auditForm.sampel"
                type="number"
                min="1"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Jumlah Benar *</label>
              <input
                v-model.number="auditForm.benar"
                type="number"
                min="0"
                :max="auditForm.sampel"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div class="sm:col-span-2">
              <label class="block font-semibold text-slate-700">Salah Berdampak Tarif</label>
              <input
                v-model.number="auditForm.salah_berdampak_tarif"
                type="number"
                min="0"
                :max="Math.max(0, auditForm.sampel - auditForm.benar)"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Kesalahan Utama (Zero PII)</label>
            <input
              v-model="auditForm.kesalahan_utama"
              type="text"
              placeholder="Contoh: Diagnosis sekunder komorbid belum dikode"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showAuditModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Audit' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Modal: Input iDRG Parallel Case -->
    <div
      v-if="showParallelModal"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    >
      <div class="w-full max-w-lg rounded-xl bg-white p-5 shadow-xl">
        <div class="flex items-center justify-between border-b border-slate-200 pb-3">
          <h3 class="text-sm font-bold text-slate-900">Input Koding Paralel iDRG (FRM-006 · Zero PII)</h3>
          <button type="button" class="text-slate-400 hover:text-slate-700" @click="showParallelModal = false">
            <X class="h-4 w-4" />
          </button>
        </div>

        <form class="mt-4 space-y-3 text-xs" @submit.prevent="submitCreateParallel">
          <div v-if="formError" class="rounded-lg bg-rose-50 px-3 py-2 text-rose-700">
            {{ formError }}
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="block font-semibold text-slate-700">No. SEP *</label>
              <input
                v-model="parallelForm.no_sep"
                type="text"
                required
                placeholder="1801R001..."
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Kode iDRG *</label>
              <input
                v-model="parallelForm.idrg_code"
                type="text"
                required
                placeholder="I-4-10-II"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs"
              />
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Severity iDRG *</label>
              <select
                v-model="parallelForm.severity_idrg"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option value="0">0 (Rawat Jalan / Non-Severity)</option>
                <option value="I">I (Ringan)</option>
                <option value="II">II (Sedang)</option>
                <option value="III">III (Berat)</option>
              </select>
            </div>
            <div>
              <label class="block font-semibold text-slate-700">Tarif Simulasi iDRG (Rp) *</label>
              <input
                v-model.number="parallelForm.tarif_idrg_simulasi"
                type="number"
                min="0"
                step="1"
                required
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              />
            </div>
            <div class="sm:col-span-2">
              <label class="block font-semibold text-slate-700">Penyebab Perbedaan (opsional)</label>
              <select
                v-model="parallelForm.penyebab_beda"
                class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
              >
                <option value="">Tidak ada / Sama</option>
                <option value="D">D — Dokumentasi Klinis</option>
                <option value="S">S — Spesifikasi Kode ICD/iDRG</option>
                <option value="A">A — Aturan Grouping / Algoritma</option>
              </select>
            </div>
          </div>
          <div>
            <label class="block font-semibold text-slate-700">Catatan (Tanpa Identitas Pasien)</label>
            <textarea
              v-model="parallelForm.catatan"
              rows="2"
              class="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs"
            />
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <button
              type="button"
              class="rounded-lg border border-slate-300 px-3 py-2 font-semibold text-slate-700 hover:bg-slate-50"
              @click="showParallelModal = false"
            >
              Batal
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="rounded-lg bg-clinical-600 px-4 py-2 font-semibold text-white hover:bg-clinical-700 disabled:opacity-60"
            >
              {{ submitting ? 'Menyimpan...' : 'Simpan Koding Paralel' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- Slide-over Drawer: Referensi Cepat INA-CBG vs iDRG (Modul E) -->
    <IdrgQuickRefDrawer
      :open="showQuickRefDrawer"
      @close="showQuickRefDrawer = false"
    />
  </div>
</template>
