<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import {
  AlertCircle,
  CheckCircle2,
  Circle,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  Pencil,
  Power,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  ShieldCheck,
  UserPlus,
  Users,
  X,
} from 'lucide-vue-next'
import KpiCard from '@/components/KpiCard.vue'
import {
  ApiError,
  createUser,
  listUsers,
  resetUserPassword,
  updateUser,
} from '@/lib/api'
import {
  formatRoleLabel,
  formatSmfLabel,
  formatWitaDateTime,
  ROLE_LABELS,
} from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { ALL_ROLES, useAuthStore } from '@/stores/auth'
import type {
  CreateUserPayload,
  RoleCode,
  UpdateUserPayload,
  UserItem,
  UserListSummary,
} from '@/types/casemix'

const appStore = useAppStore()
const authStore = useAuthStore()

// ---------------------------------------------------------------------------
// List & Filter State
// ---------------------------------------------------------------------------

const users = ref<UserItem[]>([])
const summary = ref<UserListSummary>({
  total: 0,
  active: 0,
  inactive: 0,
  role_counts: {},
})

const loading = ref(false)
const loadError = ref<string | null>(null)
const actionBanner = ref<{ tone: 'success' | 'error'; message: string } | null>(null)
const togglingUserId = ref<number | null>(null)

const searchQuery = ref('')
const filterRole = ref<RoleCode | ''>('')
const filterStatus = ref<'' | 'active' | 'inactive'>('')

let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null

const roleOptions = computed(() =>
  ALL_ROLES.map((code) => ({
    value: code,
    label: ROLE_LABELS[code] ?? code,
  })),
)

const activeRoleCount = computed<number>(() => {
  const counts = summary.value.role_counts ?? {}
  return Object.values(counts).filter((n) => n > 0).length
})

const activeRatePct = computed<number | null>(() => {
  if (summary.value.total <= 0) return null
  return Number(((summary.value.active * 100) / summary.value.total).toFixed(1))
})

const hasActiveFilters = computed<boolean>(
  () => Boolean(searchQuery.value.trim() || filterRole.value || filterStatus.value),
)

function isSelfUser(user: UserItem): boolean {
  if (!authStore.user) return false
  return (
    String(user.id) === String(authStore.user.id) ||
    user.username.toLowerCase() === authStore.user.username.toLowerCase()
  )
}

function roleBadgeClass(role: RoleCode): string {
  switch (role) {
    case 'ADMIN_IT':
      return 'border-indigo-200 bg-indigo-50 text-indigo-800'
    case 'DIREKSI':
      return 'border-purple-200 bg-purple-50 text-purple-800'
    case 'KEPALA_PENJAMINAN':
      return 'border-clinical-200 bg-clinical-50 text-clinical-800'
    case 'KETUA_SMF':
      return 'border-amber-200 bg-amber-50 text-amber-800'
    case 'KODER':
      return 'border-tealcare-200 bg-tealcare-50 text-tealcare-800'
    case 'VERIFIKATOR':
      return 'border-sky-200 bg-sky-50 text-sky-800'
    case 'KEUANGAN':
      return 'border-emerald-200 bg-emerald-50 text-emerald-800'
    case 'SPI':
      return 'border-rose-200 bg-rose-50 text-rose-800'
    default:
      return 'border-slate-200 bg-slate-100 text-slate-700'
  }
}

function showBanner(tone: 'success' | 'error', message: string): void {
  actionBanner.value = { tone, message }
}

async function fetchUsers(): Promise<void> {
  loading.value = true
  loadError.value = null
  try {
    const isActiveParam =
      filterStatus.value === 'active'
        ? true
        : filterStatus.value === 'inactive'
          ? false
          : ''
    const res = await listUsers({
      search: searchQuery.value.trim() || undefined,
      role_code: filterRole.value || undefined,
      is_active: isActiveParam,
    })
    users.value = res.users
    summary.value = res.summary
  } catch (err) {
    if (err instanceof ApiError) {
      loadError.value = err.message || 'Gagal memuat daftar pengguna.'
    } else {
      loadError.value = 'Tidak dapat terhubung ke layanan manajemen pengguna.'
    }
  } finally {
    loading.value = false
  }
}

function resetFilters(): void {
  searchQuery.value = ''
  filterRole.value = ''
  filterStatus.value = ''
  void fetchUsers()
}

watch([filterRole, filterStatus], () => {
  void fetchUsers()
})

watch(searchQuery, () => {
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer)
  searchDebounceTimer = setTimeout(() => {
    void fetchUsers()
  }, 250)
})

// ---------------------------------------------------------------------------
// Password Policy Helper
// ---------------------------------------------------------------------------

interface PolicyCheckItem {
  key: string
  label: string
  passed: boolean
}

function evaluatePasswordPolicy(pwd: string): PolicyCheckItem[] {
  return [
    { key: 'length', label: 'Minimal 10 karakter', passed: pwd.length >= 10 },
    { key: 'upper', label: 'Min. 1 huruf besar (A–Z)', passed: /[A-Z]/.test(pwd) },
    { key: 'lower', label: 'Min. 1 huruf kecil (a–z)', passed: /[a-z]/.test(pwd) },
    { key: 'digit', label: 'Min. 1 angka (0–9)', passed: /[0-9]/.test(pwd) },
  ]
}

const USERNAME_PATTERN = /^[a-zA-Z0-9._-]{3,64}$/

// ---------------------------------------------------------------------------
// Create User Modal
// ---------------------------------------------------------------------------

const createModalOpen = ref(false)
const createSubmitting = ref(false)
const createError = ref<string | null>(null)
const showCreatePassword = ref(false)
const showCreateConfirm = ref(false)

const createForm = reactive({
  username: '',
  full_name: '',
  employee_code: '',
  role_code: 'KODER' as RoleCode,
  smf_code: '',
  kode_koder: '',
  frm024_ref: '',
  password: '',
  confirm_password: '',
  is_active: true,
})

const createPolicyChecks = computed(() => evaluatePasswordPolicy(createForm.password))
const createPolicyValid = computed(() => createPolicyChecks.value.every((c) => c.passed))
const createConfirmMatches = computed(
  () => createForm.confirm_password.length > 0 && createForm.password === createForm.confirm_password,
)
const createUsernameValid = computed(() => USERNAME_PATTERN.test(createForm.username.trim()))

function openCreateModal(): void {
  createForm.username = ''
  createForm.full_name = ''
  createForm.employee_code = ''
  createForm.role_code = 'KODER'
  createForm.smf_code = ''
  createForm.kode_koder = ''
  createForm.frm024_ref = ''
  createForm.password = ''
  createForm.confirm_password = ''
  createForm.is_active = true
  showCreatePassword.value = false
  showCreateConfirm.value = false
  createError.value = null
  createModalOpen.value = true
}

function closeCreateModal(): void {
  if (createSubmitting.value) return
  createModalOpen.value = false
}

watch(
  () => createForm.role_code,
  (role) => {
    if (role !== 'KETUA_SMF') {
      createForm.smf_code = ''
    }
    if (role !== 'KODER') {
      createForm.kode_koder = ''
    }
  },
)

async function submitCreateUser(): Promise<void> {
  createError.value = null
  const username = createForm.username.trim()
  const fullName = createForm.full_name.trim()

  if (!USERNAME_PATTERN.test(username)) {
    createError.value = 'Username harus 3–64 karakter (huruf, angka, titik, garis bawah, atau tanda hubung).'
    return
  }
  if (!fullName) {
    createError.value = 'Nama lengkap wajib diisi.'
    return
  }
  if (createForm.role_code === 'KETUA_SMF' && !createForm.smf_code) {
    createError.value = 'SMF wajib dipilih untuk peran Ketua SMF.'
    return
  }
  if (!createPolicyValid.value) {
    createError.value = 'Sandi awal belum memenuhi seluruh kebijakan keamanan.'
    return
  }
  if (!createConfirmMatches.value) {
    createError.value = 'Konfirmasi sandi awal tidak cocok.'
    return
  }

  const payload: CreateUserPayload = {
    username,
    full_name: fullName,
    password: createForm.password,
    role_code: createForm.role_code,
    employee_code: createForm.employee_code.trim() || null,
    smf_code: createForm.role_code === 'KETUA_SMF' ? createForm.smf_code : null,
    kode_koder: createForm.role_code === 'KODER' ? (createForm.kode_koder.trim() || null) : null,
    frm024_ref: createForm.frm024_ref.trim() || null,
    is_active: createForm.is_active,
  }

  createSubmitting.value = true
  try {
    const created = await createUser(payload)
    createModalOpen.value = false
    showBanner('success', `Akun @${created.username} (${created.full_name}) berhasil ditambahkan.`)
    await fetchUsers()
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.status === 409 || err.code === 'CONFLICT') {
        createError.value = `Username "${username}" sudah terdaftar. Gunakan username lain.`
      } else {
        createError.value = err.message || 'Gagal menambahkan user baru.'
      }
    } else {
      createError.value = 'Terjadi gangguan koneksi saat menambahkan user.'
    }
  } finally {
    createSubmitting.value = false
  }
}

// ---------------------------------------------------------------------------
// Edit User Modal
// ---------------------------------------------------------------------------

const editModalOpen = ref(false)
const editSubmitting = ref(false)
const editError = ref<string | null>(null)
const editingUser = ref<UserItem | null>(null)

const editForm = reactive({
  full_name: '',
  employee_code: '',
  role_code: 'KODER' as RoleCode,
  smf_code: '',
  kode_koder: '',
  frm024_ref: '',
  is_active: true,
})

const editingSelf = computed<boolean>(() =>
  editingUser.value ? isSelfUser(editingUser.value) : false,
)

function openEditModal(user: UserItem): void {
  editingUser.value = user
  editForm.full_name = user.full_name
  editForm.employee_code = user.employee_code ?? ''
  editForm.role_code = user.role_code
  editForm.smf_code = user.smf_code ?? ''
  editForm.kode_koder = user.kode_koder ?? ''
  editForm.frm024_ref = user.frm024_ref ?? ''
  editForm.is_active = user.is_active
  editError.value = null
  editModalOpen.value = true
}

function closeEditModal(): void {
  if (editSubmitting.value) return
  editModalOpen.value = false
  editingUser.value = null
}

watch(
  () => editForm.role_code,
  (role) => {
    if (role !== 'KETUA_SMF') {
      editForm.smf_code = ''
    }
    if (role !== 'KODER') {
      editForm.kode_koder = ''
    }
  },
)

async function submitEditUser(): Promise<void> {
  if (!editingUser.value) return
  editError.value = null

  const fullName = editForm.full_name.trim()
  if (!fullName) {
    editError.value = 'Nama lengkap wajib diisi.'
    return
  }
  if (editForm.role_code === 'KETUA_SMF' && !editForm.smf_code) {
    editError.value = 'SMF wajib dipilih untuk peran Ketua SMF.'
    return
  }

  const payload: UpdateUserPayload = {
    full_name: fullName,
    employee_code: editForm.employee_code.trim() || null,
    role_code: editForm.role_code,
    smf_code: editForm.role_code === 'KETUA_SMF' ? editForm.smf_code : null,
    kode_koder: editForm.role_code === 'KODER' ? (editForm.kode_koder.trim() || null) : null,
    frm024_ref: editForm.frm024_ref.trim() || null,
    is_active: editingSelf.value ? true : editForm.is_active,
  }

  editSubmitting.value = true
  try {
    const updated = await updateUser(editingUser.value.id, payload)
    editModalOpen.value = false
    editingUser.value = null
    showBanner('success', `Data akun @${updated.username} berhasil diperbarui.`)
    await fetchUsers()
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.code === 'CANNOT_DEACTIVATE_SELF') {
        editError.value = 'Anda tidak dapat menonaktifkan akun Anda sendiri.'
      } else if (err.code === 'LAST_ADMIN_PROTECTED') {
        editError.value =
          'Tidak dapat menurunkan role atau menonaktifkan Admin IT terakhir yang aktif.'
      } else {
        editError.value = err.message || 'Gagal memperbarui data pengguna.'
      }
    } else {
      editError.value = 'Terjadi gangguan koneksi saat memperbarui pengguna.'
    }
  } finally {
    editSubmitting.value = false
  }
}

// ---------------------------------------------------------------------------
// Quick Toggle Active / Deactivate
// ---------------------------------------------------------------------------

async function toggleUserActive(user: UserItem): Promise<void> {
  if (isSelfUser(user) && user.is_active) {
    showBanner('error', 'Akun Anda sendiri tidak dapat dinonaktifkan (Anti-Lockout).')
    return
  }

  const nextState = !user.is_active
  togglingUserId.value = user.id
  try {
    await updateUser(user.id, { is_active: nextState })
    showBanner(
      'success',
      nextState
        ? `Akun @${user.username} berhasil diaktifkan kembali.`
        : `Akun @${user.username} dinonaktifkan dan seluruh sesi aktifnya telah dicabut.`,
    )
    await fetchUsers()
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.code === 'LAST_ADMIN_PROTECTED') {
        showBanner('error', 'Admin IT aktif terakhir tidak dapat dinonaktifkan.')
      } else if (err.code === 'CANNOT_DEACTIVATE_SELF') {
        showBanner('error', 'Akun Anda sendiri tidak dapat dinonaktifkan.')
      } else {
        showBanner('error', err.message || 'Gagal mengubah status akun.')
      }
    } else {
      showBanner('error', 'Terjadi gangguan koneksi saat mengubah status akun.')
    }
  } finally {
    togglingUserId.value = null
  }
}

// ---------------------------------------------------------------------------
// Reset Password Modal
// ---------------------------------------------------------------------------

const resetModalOpen = ref(false)
const resetSubmitting = ref(false)
const resetError = ref<string | null>(null)
const resettingUser = ref<UserItem | null>(null)
const resetNewPassword = ref('')
const resetConfirmPassword = ref('')
const showResetNew = ref(false)
const showResetConfirm = ref(false)

const resetPolicyChecks = computed(() => evaluatePasswordPolicy(resetNewPassword.value))
const resetPolicyValid = computed(() => resetPolicyChecks.value.every((c) => c.passed))
const resetConfirmMatches = computed(
  () => resetConfirmPassword.value.length > 0 && resetNewPassword.value === resetConfirmPassword.value,
)

function openResetModal(user: UserItem): void {
  resettingUser.value = user
  resetNewPassword.value = ''
  resetConfirmPassword.value = ''
  showResetNew.value = false
  showResetConfirm.value = false
  resetError.value = null
  resetModalOpen.value = true
}

function closeResetModal(): void {
  if (resetSubmitting.value) return
  resetModalOpen.value = false
  resettingUser.value = null
}

async function submitResetPassword(): Promise<void> {
  if (!resettingUser.value) return
  resetError.value = null

  if (!resetPolicyValid.value) {
    resetError.value = 'Sandi baru belum memenuhi seluruh kebijakan keamanan.'
    return
  }
  if (!resetConfirmMatches.value) {
    resetError.value = 'Konfirmasi sandi baru tidak cocok.'
    return
  }

  resetSubmitting.value = true
  try {
    const target = resettingUser.value
    await resetUserPassword(target.id, { new_password: resetNewPassword.value })
    resetModalOpen.value = false
    resettingUser.value = null
    showBanner(
      'success',
      `Sandi akun @${target.username} berhasil direset. Seluruh sesi aktif pengguna tersebut telah dicabut.`,
    )
  } catch (err) {
    if (err instanceof ApiError) {
      resetError.value = err.message || 'Gagal mereset sandi pengguna.'
    } else {
      resetError.value = 'Terjadi gangguan koneksi saat mereset sandi.'
    }
  } finally {
    resetSubmitting.value = false
  }
}

// ---------------------------------------------------------------------------
// Lifecycle & Escape Key
// ---------------------------------------------------------------------------

function handleKeydown(event: KeyboardEvent): void {
  if (event.key !== 'Escape') return
  if (resetModalOpen.value) closeResetModal()
  else if (editModalOpen.value) closeEditModal()
  else if (createModalOpen.value) closeCreateModal()
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
  void appStore.loadReferenceData()
  void fetchUsers()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
  if (searchDebounceTimer) clearTimeout(searchDebounceTimer)
})
</script>

<template>
  <div class="space-y-5">
    <!-- Action Feedback Banner -->
    <div
      v-if="actionBanner"
      class="flex items-start justify-between gap-3 rounded-xl border px-4 py-3 text-xs shadow-sm"
      :class="
        actionBanner.tone === 'success'
          ? 'border-emerald-200 bg-emerald-50 text-emerald-900'
          : 'border-rose-200 bg-rose-50 text-rose-900'
      "
      role="status"
    >
      <div class="flex items-start gap-2.5">
        <ShieldCheck
          v-if="actionBanner.tone === 'success'"
          class="mt-0.5 h-4 w-4 shrink-0 text-emerald-600"
        />
        <AlertCircle v-else class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
        <p class="font-medium leading-relaxed">{{ actionBanner.message }}</p>
      </div>
      <button
        type="button"
        class="rounded-md p-1 opacity-70 transition-opacity hover:opacity-100"
        aria-label="Tutup notifikasi"
        @click="actionBanner = null"
      >
        <X class="h-3.5 w-3.5" />
      </button>
    </div>

    <!-- 4 KPI Cards -->
    <section class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4" aria-label="Ringkasan Akun Pengguna">
      <KpiCard
        code="USR-01"
        label="Total User"
        :value="summary.total"
        format="integer"
        :loading="loading && users.length === 0"
        target-label="Akun Sistem FRM-024"
        delta-text="Zero PII · Argon2id"
      />
      <KpiCard
        code="USR-02"
        label="Aktif"
        :value="summary.active"
        format="integer"
        :loading="loading && users.length === 0"
        :status="summary.active > 0 ? 'ON_TARGET' : 'NEUTRAL'"
        :progress-pct="activeRatePct"
        progress-tone="positive"
        target-label="Akses Aktif"
        :delta-text="activeRatePct !== null ? `${activeRatePct}% dari total` : '—'"
        delta-tone="positive"
      />
      <KpiCard
        code="USR-03"
        label="Nonaktif"
        :value="summary.inactive"
        format="integer"
        :loading="loading && users.length === 0"
        target-label="Token Sesi Dicabut"
        :delta-text="summary.inactive > 0 ? 'Tidak dapat masuk' : 'Semua aktif'"
        :delta-tone="summary.inactive > 0 ? 'negative' : 'neutral'"
      />
      <KpiCard
        code="USR-04"
        label="Jumlah Role"
        :value="activeRoleCount"
        format="integer"
        :sub-value="`dari ${ALL_ROLES.length} role RBAC RSAS`"
        :loading="loading && users.length === 0"
        target-label="Termasuk SPI & Admin IT"
        delta-text="RBAC Matriks 8 Role"
      />
    </section>

    <!-- Search, Filter & Primary CTA Bar -->
    <section class="card-surface p-4">
      <div class="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
        <div class="grid flex-1 grid-cols-1 gap-3 sm:grid-cols-3">
          <!-- Search Input -->
          <div class="relative">
            <Search class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
            <input
              v-model="searchQuery"
              type="search"
              placeholder="Cari username atau nama lengkap..."
              aria-label="Cari username atau nama lengkap"
              class="w-full rounded-lg border border-slate-200 bg-white py-2 pl-9 pr-3 text-xs text-slate-900 placeholder:text-slate-400 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
            />
          </div>

          <!-- Role Filter -->
          <select
            v-model="filterRole"
            aria-label="Filter berdasarkan role"
            class="w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
          >
            <option value="">Semua Role (8 Role)</option>
            <option v-for="opt in roleOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>

          <!-- Status Filter -->
          <select
            v-model="filterStatus"
            aria-label="Filter berdasarkan status akun"
            class="w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-700 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
          >
            <option value="">Semua Status</option>
            <option value="active">Aktif</option>
            <option value="inactive">Nonaktif</option>
          </select>
        </div>

        <!-- Action Buttons -->
        <div class="flex flex-wrap items-center gap-2">
          <button
            v-if="hasActiveFilters"
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-600 transition-colors hover:bg-slate-50"
            @click="resetFilters()"
          >
            <RotateCcw class="h-3.5 w-3.5" />
            <span>Reset</span>
          </button>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-semibold text-slate-700 transition-colors hover:bg-slate-50 disabled:opacity-50"
            :disabled="loading"
            @click="fetchUsers()"
          >
            <RefreshCw class="h-3.5 w-3.5" :class="loading ? 'animate-spin' : ''" />
            <span>Muat Ulang</span>
          </button>
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3.5 py-2 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700"
            @click="openCreateModal()"
          >
            <UserPlus class="h-3.5 w-3.5" />
            <span>Tambah User</span>
          </button>
        </div>
      </div>
    </section>

    <!-- User Table -->
    <section class="card-surface overflow-hidden">
      <div class="flex items-center justify-between border-b border-slate-200 bg-slate-50/70 px-4 py-3 sm:px-5">
        <div class="flex items-center gap-2">
          <Users class="h-4 w-4 text-clinical-600" />
          <h2 class="text-sm font-bold text-slate-900">Daftar Akun Pengguna Casemix</h2>
        </div>
        <span class="text-xs font-medium text-slate-500 tabular-nums">
          Menampilkan {{ users.length }} akun
        </span>
      </div>

      <!-- Error State -->
      <div v-if="loadError" class="flex flex-col items-center justify-center px-6 py-12 text-center">
        <div class="flex h-11 w-11 items-center justify-center rounded-full bg-rose-50 text-rose-600">
          <AlertCircle class="h-5 w-5" />
        </div>
        <p class="mt-3 text-sm font-semibold text-slate-900">Gagal Memuat Daftar User</p>
        <p class="mt-1 max-w-md text-xs text-slate-500">{{ loadError }}</p>
        <button
          type="button"
          class="mt-4 inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-3.5 py-2 text-xs font-semibold text-white hover:bg-clinical-700"
          @click="fetchUsers()"
        >
          <RefreshCw class="h-3.5 w-3.5" />
          <span>Coba Lagi</span>
        </button>
      </div>

      <!-- Table Content -->
      <div v-else class="overflow-x-auto">
        <table class="min-w-full divide-y divide-slate-200 text-left text-xs">
          <thead class="border-b border-slate-200/80 bg-slate-50/80 table-th">
            <tr>
              <th scope="col" class="px-4 py-3 sm:px-5">Username</th>
              <th scope="col" class="px-4 py-3">Nama Lengkap &amp; NIP</th>
              <th scope="col" class="px-4 py-3">Role</th>
              <th scope="col" class="px-4 py-3">SMF / Kode Koder</th>
              <th scope="col" class="px-4 py-3">Ref FRM-024</th>
              <th scope="col" class="px-4 py-3">Login Terakhir</th>
              <th scope="col" class="px-4 py-3">Status</th>
              <th scope="col" class="px-4 py-3 text-right sm:px-5">Aksi</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-100 bg-white">
            <!-- Loading Rows -->
            <template v-if="loading && users.length === 0">
              <tr v-for="n in 5" :key="n">
                <td v-for="col in 8" :key="col" class="px-4 py-3.5">
                  <div class="h-4 w-24 animate-pulse rounded bg-slate-100" />
                </td>
              </tr>
            </template>

            <!-- Empty State -->
            <tr v-else-if="users.length === 0">
              <td colspan="8" class="px-6 py-12 text-center">
                <p class="text-sm font-semibold text-slate-700">Tidak ada akun yang cocok</p>
                <p class="mt-1 text-xs text-slate-500">
                  Ubah kata kunci pencarian atau reset filter untuk melihat seluruh akun.
                </p>
              </td>
            </tr>

            <!-- Data Rows -->
            <tr
              v-for="item in users"
              :key="item.id"
              class="transition-colors hover:bg-slate-50/80"
              :class="!item.is_active ? 'bg-slate-50/40' : ''"
            >
              <!-- Username -->
              <td class="whitespace-nowrap px-4 py-3.5 sm:px-5">
                <div class="flex items-center gap-1.5">
                  <span class="font-mono text-xs font-semibold text-slate-900">
                    @{{ item.username }}
                  </span>
                  <span
                    v-if="isSelfUser(item)"
                    class="rounded-full border border-clinical-200 bg-clinical-50 px-1.5 py-0.5 text-[10px] font-semibold text-clinical-700"
                  >
                    Anda
                  </span>
                </div>
              </td>

              <!-- Nama Lengkap & NIP -->
              <td class="px-4 py-3.5">
                <p class="font-semibold text-slate-900">{{ item.full_name }}</p>
                <p class="mt-0.5 font-mono text-[11px] text-slate-500">
                  {{ item.employee_code ? `NIP/ID: ${item.employee_code}` : '—' }}
                </p>
              </td>

              <!-- Role -->
              <td class="whitespace-nowrap px-4 py-3.5">
                <span class="badge-pill border text-[11px]" :class="roleBadgeClass(item.role_code)">
                  {{ formatRoleLabel(item.role_code) }}
                </span>
              </td>

              <!-- SMF / Kode Koder -->
              <td class="whitespace-nowrap px-4 py-3.5">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span
                    v-if="item.smf_code"
                    class="rounded-md border border-amber-200 bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-800"
                  >
                    SMF: {{ formatSmfLabel(item.smf_code) }}
                  </span>
                  <span
                    v-if="item.kode_koder"
                    class="rounded-md border border-tealcare-200 bg-tealcare-50 px-2 py-0.5 font-mono text-[11px] font-medium text-tealcare-800"
                  >
                    {{ item.kode_koder }}
                  </span>
                  <span v-if="!item.smf_code && !item.kode_koder" class="text-slate-400">—</span>
                </div>
              </td>

              <!-- Ref FRM-024 -->
              <td class="whitespace-nowrap px-4 py-3.5 font-mono text-[11px] text-slate-600">
                {{ item.frm024_ref || '—' }}
              </td>

              <!-- Login Terakhir -->
              <td class="whitespace-nowrap px-4 py-3.5 text-slate-600 tabular-nums">
                {{ item.last_login_at ? formatWitaDateTime(item.last_login_at) : 'Belum pernah' }}
              </td>

              <!-- Status -->
              <td class="whitespace-nowrap px-4 py-3.5">
                <span
                  class="badge-pill border text-[11px]"
                  :class="
                    item.is_active
                      ? 'border-emerald-200 bg-emerald-50 text-emerald-700'
                      : 'border-slate-200 bg-slate-100 text-slate-600'
                  "
                >
                  <span
                    class="h-1.5 w-1.5 rounded-full"
                    :class="item.is_active ? 'bg-emerald-500' : 'bg-slate-400'"
                  />
                  <span>{{ item.is_active ? 'Aktif' : 'Nonaktif' }}</span>
                </span>
              </td>

              <!-- Actions -->
              <td class="whitespace-nowrap px-4 py-3.5 text-right sm:px-5">
                <div class="inline-flex items-center justify-end gap-1.5">
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-[11px] font-semibold text-slate-700 transition-colors hover:border-clinical-200 hover:bg-clinical-50 hover:text-clinical-700"
                    @click="openEditModal(item)"
                  >
                    <Pencil class="h-3 w-3" />
                    <span>Edit</span>
                  </button>
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-[11px] font-semibold text-slate-700 transition-colors hover:border-amber-200 hover:bg-amber-50 hover:text-amber-800"
                    @click="openResetModal(item)"
                  >
                    <KeyRound class="h-3 w-3" />
                    <span>Reset Sandi</span>
                  </button>
                  <button
                    type="button"
                    class="inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-[11px] font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-45"
                    :class="
                      item.is_active
                        ? 'border-rose-200 bg-white text-rose-700 hover:bg-rose-50'
                        : 'border-emerald-200 bg-white text-emerald-700 hover:bg-emerald-50'
                    "
                    :disabled="
                      togglingUserId === item.id || (isSelfUser(item) && item.is_active)
                    "
                    :title="
                      isSelfUser(item) && item.is_active
                        ? 'Akun Anda sendiri tidak dapat dinonaktifkan (Anti-Lockout)'
                        : item.is_active
                          ? 'Nonaktifkan akun dan cabut seluruh sesi aktif'
                          : 'Aktifkan kembali akun ini'
                    "
                    @click="toggleUserActive(item)"
                  >
                    <Loader2 v-if="togglingUserId === item.id" class="h-3 w-3 animate-spin" />
                    <Power v-else class="h-3 w-3" />
                    <span>{{ item.is_active ? 'Nonaktifkan' : 'Aktifkan' }}</span>
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>

    <!-- =================================================================== -->
    <!-- Modal 1: Tambah User                                                -->
    <!-- =================================================================== -->
    <Teleport to="body">
      <div
        v-if="createModalOpen"
        class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
        role="dialog"
        aria-modal="true"
        aria-labelledby="create-user-title"
        @click.self="closeCreateModal()"
      >
        <div class="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-slate-200/80 bg-white shadow-xl">
          <div class="sticky top-0 z-10 flex items-start justify-between gap-3 border-b border-slate-200 bg-slate-50/95 px-5 py-4 backdrop-blur">
            <div class="flex items-center gap-3">
              <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-clinical-100 text-clinical-700">
                <UserPlus class="h-4.5 w-4.5" />
              </div>
              <div>
                <h2 id="create-user-title" class="text-sm font-bold text-slate-900">
                  Tambah User Baru
                </h2>
                <p class="text-xs text-slate-500">
                  Registrasi akun sistem FRM-024 dengan enkripsi sandi Argon2id
                </p>
              </div>
            </div>
            <button
              type="button"
              class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-200/70 hover:text-slate-600 disabled:opacity-50"
              aria-label="Tutup modal tambah user"
              :disabled="createSubmitting"
              @click="closeCreateModal()"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <form class="space-y-4 px-5 py-5" @submit.prevent="submitCreateUser()">
            <div
              v-if="createError"
              class="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-xs text-rose-800"
              role="alert"
            >
              <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
              <p>{{ createError }}</p>
            </div>

            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <!-- Username -->
              <div>
                <label for="cu-username" class="block text-xs font-semibold text-slate-700">
                  Username <span class="text-rose-600">*</span>
                </label>
                <input
                  id="cu-username"
                  v-model="createForm.username"
                  type="text"
                  required
                  autocomplete="off"
                  placeholder="mis. koder_02"
                  class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                />
                <p
                  v-if="createForm.username && !createUsernameValid"
                  class="mt-1 text-[11px] text-rose-600"
                >
                  3–64 karakter: huruf, angka, <code>.</code>, <code>_</code>, <code>-</code>
                </p>
              </div>

              <!-- NIP / Employee Code -->
              <div>
                <label for="cu-nip" class="block text-xs font-semibold text-slate-700">
                  NIP / Kode Pegawai
                </label>
                <input
                  id="cu-nip"
                  v-model="createForm.employee_code"
                  type="text"
                  placeholder="Opsional"
                  class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                />
              </div>
            </div>

            <!-- Full Name -->
            <div>
              <label for="cu-fullname" class="block text-xs font-semibold text-slate-700">
                Nama Lengkap <span class="text-rose-600">*</span>
              </label>
              <input
                id="cu-fullname"
                v-model="createForm.full_name"
                type="text"
                required
                placeholder="Nama lengkap & gelar petugas"
                class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
              />
            </div>

            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <!-- Role -->
              <div>
                <label for="cu-role" class="block text-xs font-semibold text-slate-700">
                  Role RBAC <span class="text-rose-600">*</span>
                </label>
                <select
                  id="cu-role"
                  v-model="createForm.role_code"
                  required
                  class="mt-1.5 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-medium text-slate-800 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                >
                  <option v-for="opt in roleOptions" :key="opt.value" :value="opt.value">
                    {{ opt.label }}
                  </option>
                </select>
              </div>

              <!-- Ref FRM-024 -->
              <div>
                <label for="cu-frm024" class="block text-xs font-semibold text-slate-700">
                  Referensi FRM-024
                </label>
                <input
                  id="cu-frm024"
                  v-model="createForm.frm024_ref"
                  type="text"
                  placeholder="mis. FRM-024/2026/001"
                  class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                />
              </div>
            </div>

            <!-- Conditional SMF (Required for KETUA_SMF) -->
            <div v-if="createForm.role_code === 'KETUA_SMF'">
              <label for="cu-smf" class="block text-xs font-semibold text-slate-700">
                SMF Pengampu <span class="text-rose-600">*</span>
              </label>
              <select
                id="cu-smf"
                v-model="createForm.smf_code"
                required
                class="mt-1.5 w-full rounded-lg border border-amber-300 bg-amber-50/30 px-3 py-2 text-xs font-medium text-slate-800 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
              >
                <option value="">-- Pilih SMF (Wajib untuk Ketua SMF) --</option>
                <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                  {{ smf.label }} ({{ smf.value }})
                </option>
              </select>
              <p class="mt-1 text-[11px] text-amber-700">
                Akses data Ketua SMF akan dikunci otomatis hanya pada SMF ini (Row-Level Enforcement).
              </p>
            </div>

            <!-- Conditional Kode Koder (Shown for KODER) -->
            <div v-if="createForm.role_code === 'KODER'">
              <label for="cu-koder" class="block text-xs font-semibold text-slate-700">
                Kode Koder
              </label>
              <input
                id="cu-koder"
                v-model="createForm.kode_koder"
                type="text"
                placeholder="mis. KDR-01"
                class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
              />
            </div>

            <!-- Initial Password -->
            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <div>
                <label for="cu-password" class="block text-xs font-semibold text-slate-700">
                  Sandi Awal <span class="text-rose-600">*</span>
                </label>
                <div class="relative mt-1.5">
                  <input
                    id="cu-password"
                    v-model="createForm.password"
                    :type="showCreatePassword ? 'text' : 'password'"
                    required
                    autocomplete="new-password"
                    placeholder="Min. 10 karakter"
                    class="w-full rounded-lg border border-slate-300 py-2 pl-3 pr-9 text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                  />
                  <button
                    type="button"
                    class="absolute inset-y-0 right-0 flex items-center px-2.5 text-slate-400 hover:text-slate-600"
                    :aria-label="showCreatePassword ? 'Sembunyikan sandi' : 'Tampilkan sandi'"
                    @click="showCreatePassword = !showCreatePassword"
                  >
                    <EyeOff v-if="showCreatePassword" class="h-3.5 w-3.5" />
                    <Eye v-else class="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>

              <div>
                <label for="cu-confirm" class="block text-xs font-semibold text-slate-700">
                  Konfirmasi Sandi <span class="text-rose-600">*</span>
                </label>
                <div class="relative mt-1.5">
                  <input
                    id="cu-confirm"
                    v-model="createForm.confirm_password"
                    :type="showCreateConfirm ? 'text' : 'password'"
                    required
                    autocomplete="new-password"
                    placeholder="Ulangi sandi awal"
                    class="w-full rounded-lg border py-2 pl-3 pr-9 text-xs text-slate-900 focus:outline-none focus:ring-2"
                    :class="
                      createForm.confirm_password && !createConfirmMatches
                        ? 'border-rose-300 focus:border-rose-500 focus:ring-rose-500/20'
                        : 'border-slate-300 focus:border-clinical-500 focus:ring-clinical-500/20'
                    "
                  />
                  <button
                    type="button"
                    class="absolute inset-y-0 right-0 flex items-center px-2.5 text-slate-400 hover:text-slate-600"
                    :aria-label="showCreateConfirm ? 'Sembunyikan konfirmasi' : 'Tampilkan konfirmasi'"
                    @click="showCreateConfirm = !showCreateConfirm"
                  >
                    <EyeOff v-if="showCreateConfirm" class="h-3.5 w-3.5" />
                    <Eye v-else class="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            </div>

            <!-- Password Policy Checklist -->
            <div class="rounded-lg border border-slate-200 bg-slate-50/80 p-3">
              <ul class="grid grid-cols-2 gap-1.5">
                <li
                  v-for="rule in createPolicyChecks"
                  :key="rule.key"
                  class="flex items-center gap-1.5 text-[11px]"
                  :class="rule.passed ? 'font-medium text-emerald-700' : 'text-slate-500'"
                >
                  <CheckCircle2 v-if="rule.passed" class="h-3.5 w-3.5 shrink-0 text-emerald-600" />
                  <Circle v-else class="h-3.5 w-3.5 shrink-0 text-slate-300" />
                  <span>{{ rule.label }}</span>
                </li>
              </ul>
            </div>

            <!-- Active Toggle -->
            <label class="flex items-center gap-2 text-xs font-medium text-slate-700">
              <input
                v-model="createForm.is_active"
                type="checkbox"
                class="h-4 w-4 rounded border-slate-300 text-clinical-600 focus:ring-clinical-500"
              />
              <span>Aktifkan akun segera setelah dibuat</span>
            </label>

            <div class="flex items-center justify-end gap-2.5 border-t border-slate-200 pt-4">
              <button
                type="button"
                class="rounded-lg border border-slate-200 bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                :disabled="createSubmitting"
                @click="closeCreateModal()"
              >
                Batal
              </button>
              <button
                type="submit"
                class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-4 py-2 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700 disabled:cursor-not-allowed disabled:opacity-50"
                :disabled="createSubmitting"
              >
                <Loader2 v-if="createSubmitting" class="h-3.5 w-3.5 animate-spin" />
                <span>{{ createSubmitting ? 'Menyimpan...' : 'Simpan User Baru' }}</span>
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>

    <!-- =================================================================== -->
    <!-- Modal 2: Edit User                                                  -->
    <!-- =================================================================== -->
    <Teleport to="body">
      <div
        v-if="editModalOpen && editingUser"
        class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
        role="dialog"
        aria-modal="true"
        aria-labelledby="edit-user-title"
        @click.self="closeEditModal()"
      >
        <div class="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-slate-200/80 bg-white shadow-xl">
          <div class="sticky top-0 z-10 flex items-start justify-between gap-3 border-b border-slate-200 bg-slate-50/95 px-5 py-4 backdrop-blur">
            <div class="flex items-center gap-3">
              <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-clinical-100 text-clinical-700">
                <Pencil class="h-4 w-4" />
              </div>
              <div>
                <h2 id="edit-user-title" class="text-sm font-bold text-slate-900">
                  Edit User · <span class="font-mono">@{{ editingUser.username }}</span>
                </h2>
                <p class="text-xs text-slate-500">
                  Perbarui profil, hak akses role, dan status akun
                </p>
              </div>
            </div>
            <button
              type="button"
              class="rounded-lg p-1.5 text-slate-400 hover:bg-slate-200/70 hover:text-slate-600 disabled:opacity-50"
              aria-label="Tutup modal edit user"
              :disabled="editSubmitting"
              @click="closeEditModal()"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <form class="space-y-4 px-5 py-5" @submit.prevent="submitEditUser()">
            <div
              v-if="editError"
              class="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-xs text-rose-800"
              role="alert"
            >
              <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
              <p>{{ editError }}</p>
            </div>

            <!-- Full Name -->
            <div>
              <label for="eu-fullname" class="block text-xs font-semibold text-slate-700">
                Nama Lengkap <span class="text-rose-600">*</span>
              </label>
              <input
                id="eu-fullname"
                v-model="editForm.full_name"
                type="text"
                required
                class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
              />
            </div>

            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
              <!-- NIP -->
              <div>
                <label for="eu-nip" class="block text-xs font-semibold text-slate-700">
                  NIP / Kode Pegawai
                </label>
                <input
                  id="eu-nip"
                  v-model="editForm.employee_code"
                  type="text"
                  placeholder="Opsional"
                  class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                />
              </div>

              <!-- Ref FRM-024 -->
              <div>
                <label for="eu-frm024" class="block text-xs font-semibold text-slate-700">
                  Referensi FRM-024
                </label>
                <input
                  id="eu-frm024"
                  v-model="editForm.frm024_ref"
                  type="text"
                  placeholder="mis. FRM-024/2026/001"
                  class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                />
              </div>
            </div>

            <!-- Role -->
            <div>
              <label for="eu-role" class="block text-xs font-semibold text-slate-700">
                Role RBAC <span class="text-rose-600">*</span>
              </label>
              <select
                id="eu-role"
                v-model="editForm.role_code"
                required
                class="mt-1.5 w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-medium text-slate-800 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
              >
                <option v-for="opt in roleOptions" :key="opt.value" :value="opt.value">
                  {{ opt.label }}
                </option>
              </select>
            </div>

            <!-- Conditional SMF (Required for KETUA_SMF) -->
            <div v-if="editForm.role_code === 'KETUA_SMF'">
              <label for="eu-smf" class="block text-xs font-semibold text-slate-700">
                SMF Pengampu <span class="text-rose-600">*</span>
              </label>
              <select
                id="eu-smf"
                v-model="editForm.smf_code"
                required
                class="mt-1.5 w-full rounded-lg border border-amber-300 bg-amber-50/30 px-3 py-2 text-xs font-medium text-slate-800 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
              >
                <option value="">-- Pilih SMF (Wajib untuk Ketua SMF) --</option>
                <option v-for="smf in appStore.smfOptions" :key="smf.value" :value="smf.value">
                  {{ smf.label }} ({{ smf.value }})
                </option>
              </select>
            </div>

            <!-- Conditional Kode Koder (Shown for KODER) -->
            <div v-if="editForm.role_code === 'KODER'">
              <label for="eu-koder" class="block text-xs font-semibold text-slate-700">
                Kode Koder
              </label>
              <input
                id="eu-koder"
                v-model="editForm.kode_koder"
                type="text"
                placeholder="mis. KDR-01"
                class="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
              />
            </div>

            <!-- Status Active -->
            <div class="rounded-lg border border-slate-200 bg-slate-50/80 p-3">
              <label class="flex items-center gap-2 text-xs font-medium text-slate-700">
                <input
                  v-model="editForm.is_active"
                  type="checkbox"
                  :disabled="editingSelf"
                  class="h-4 w-4 rounded border-slate-300 text-clinical-600 focus:ring-clinical-500 disabled:opacity-50"
                />
                <span>Akun Aktif</span>
              </label>
              <p v-if="editingSelf" class="mt-1.5 text-[11px] text-amber-700">
                Perlindungan Anti-Lockout: status aktif akun Anda sendiri tidak dapat dimatikan.
              </p>
            </div>

            <div class="flex items-center justify-end gap-2.5 border-t border-slate-200 pt-4">
              <button
                type="button"
                class="rounded-lg border border-slate-200 bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                :disabled="editSubmitting"
                @click="closeEditModal()"
              >
                Batal
              </button>
              <button
                type="submit"
                class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-4 py-2 text-xs font-semibold text-white shadow-sm hover:bg-clinical-700 disabled:cursor-not-allowed disabled:opacity-50"
                :disabled="editSubmitting"
              >
                <Loader2 v-if="editSubmitting" class="h-3.5 w-3.5 animate-spin" />
                <span>{{ editSubmitting ? 'Menyimpan...' : 'Simpan Perubahan' }}</span>
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>

    <!-- =================================================================== -->
    <!-- Modal 3: Reset Sandi                                                -->
    <!-- =================================================================== -->
    <Teleport to="body">
      <div
        v-if="resetModalOpen && resettingUser"
        class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
        role="dialog"
        aria-modal="true"
        aria-labelledby="reset-password-title"
        @click.self="closeResetModal()"
      >
        <div class="w-full max-w-md overflow-hidden rounded-2xl border border-slate-200/80 bg-white shadow-xl">
          <div class="flex items-start justify-between gap-3 border-b border-slate-200 bg-amber-50/70 px-5 py-4">
            <div class="flex items-center gap-3">
              <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-amber-100 text-amber-800">
                <KeyRound class="h-4.5 w-4.5" />
              </div>
              <div>
                <h2 id="reset-password-title" class="text-sm font-bold text-slate-900">
                  Reset Sandi Pengguna
                </h2>
                <p class="text-xs text-slate-600">
                  {{ resettingUser.full_name }} (<span class="font-mono">@{{ resettingUser.username }}</span>)
                </p>
              </div>
            </div>
            <button
              type="button"
              class="rounded-lg p-1.5 text-slate-400 hover:bg-amber-200/50 hover:text-slate-600 disabled:opacity-50"
              aria-label="Tutup modal reset sandi"
              :disabled="resetSubmitting"
              @click="closeResetModal()"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <form class="space-y-4 px-5 py-5" @submit.prevent="submitResetPassword()">
            <div class="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 p-3 text-xs text-amber-900">
              <ShieldAlert class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
              <p class="leading-relaxed">
                Mereset sandi akan otomatis mencabut seluruh sesi login aktif pengguna ini dan mencatat aksi ke audit trail.
              </p>
            </div>

            <div
              v-if="resetError"
              class="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-xs text-rose-800"
              role="alert"
            >
              <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
              <p>{{ resetError }}</p>
            </div>

            <!-- New Password -->
            <div>
              <label for="rp-new" class="block text-xs font-semibold text-slate-700">
                Sandi Baru <span class="text-rose-600">*</span>
              </label>
              <div class="relative mt-1.5">
                <input
                  id="rp-new"
                  v-model="resetNewPassword"
                  :type="showResetNew ? 'text' : 'password'"
                  required
                  autocomplete="new-password"
                  placeholder="Minimal 10 karakter (huruf besar, kecil & angka)"
                  class="w-full rounded-lg border border-slate-300 py-2 pl-3 pr-10 text-xs text-slate-900 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20"
                />
                <button
                  type="button"
                  class="absolute inset-y-0 right-0 flex items-center px-3 text-slate-400 hover:text-slate-600"
                  :aria-label="showResetNew ? 'Sembunyikan sandi baru' : 'Tampilkan sandi baru'"
                  @click="showResetNew = !showResetNew"
                >
                  <EyeOff v-if="showResetNew" class="h-4 w-4" />
                  <Eye v-else class="h-4 w-4" />
                </button>
              </div>
            </div>

            <!-- Policy Checklist -->
            <div class="rounded-lg border border-slate-200 bg-slate-50/80 p-3">
              <ul class="grid grid-cols-2 gap-1.5">
                <li
                  v-for="rule in resetPolicyChecks"
                  :key="rule.key"
                  class="flex items-center gap-1.5 text-[11px]"
                  :class="rule.passed ? 'font-medium text-emerald-700' : 'text-slate-500'"
                >
                  <CheckCircle2 v-if="rule.passed" class="h-3.5 w-3.5 shrink-0 text-emerald-600" />
                  <Circle v-else class="h-3.5 w-3.5 shrink-0 text-slate-300" />
                  <span>{{ rule.label }}</span>
                </li>
              </ul>
            </div>

            <!-- Confirm New Password -->
            <div>
              <label for="rp-confirm" class="block text-xs font-semibold text-slate-700">
                Konfirmasi Sandi Baru <span class="text-rose-600">*</span>
              </label>
              <div class="relative mt-1.5">
                <input
                  id="rp-confirm"
                  v-model="resetConfirmPassword"
                  :type="showResetConfirm ? 'text' : 'password'"
                  required
                  autocomplete="new-password"
                  placeholder="Ulangi sandi baru"
                  class="w-full rounded-lg border py-2 pl-3 pr-10 text-xs text-slate-900 focus:outline-none focus:ring-2"
                  :class="
                    resetConfirmPassword && !resetConfirmMatches
                      ? 'border-rose-300 focus:border-rose-500 focus:ring-rose-500/20'
                      : 'border-slate-300 focus:border-clinical-500 focus:ring-clinical-500/20'
                  "
                />
                <button
                  type="button"
                  class="absolute inset-y-0 right-0 flex items-center px-3 text-slate-400 hover:text-slate-600"
                  :aria-label="showResetConfirm ? 'Sembunyikan konfirmasi' : 'Tampilkan konfirmasi'"
                  @click="showResetConfirm = !showResetConfirm"
                >
                  <EyeOff v-if="showResetConfirm" class="h-4 w-4" />
                  <Eye v-else class="h-4 w-4" />
                </button>
              </div>
              <p
                v-if="resetConfirmPassword && !resetConfirmMatches"
                class="mt-1 text-xs font-medium text-rose-600"
              >
                Konfirmasi sandi baru belum cocok.
              </p>
            </div>

            <div class="flex items-center justify-end gap-2.5 border-t border-slate-200 pt-4">
              <button
                type="button"
                class="rounded-lg border border-slate-200 bg-white px-4 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                :disabled="resetSubmitting"
                @click="closeResetModal()"
              >
                Batal
              </button>
              <button
                type="submit"
                class="inline-flex items-center gap-1.5 rounded-lg bg-amber-600 px-4 py-2 text-xs font-semibold text-white shadow-sm hover:bg-amber-700 disabled:cursor-not-allowed disabled:opacity-50"
                :disabled="resetSubmitting || !resetPolicyValid || !resetConfirmMatches"
              >
                <Loader2 v-if="resetSubmitting" class="h-3.5 w-3.5 animate-spin" />
                <span>{{ resetSubmitting ? 'Mereset...' : 'Reset Sandi Sekarang' }}</span>
              </button>
            </div>
          </form>
        </div>
      </div>
    </Teleport>
  </div>
</template>
