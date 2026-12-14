<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  AlertCircle,
  CheckCircle2,
  Circle,
  Eye,
  EyeOff,
  KeyRound,
  Loader2,
  ShieldCheck,
  X,
} from 'lucide-vue-next'
import { ApiError, changeOwnPassword } from '@/lib/api'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const currentPassword = ref('')
const newPassword = ref('')
const confirmPassword = ref('')

const showCurrent = ref(false)
const showNew = ref(false)
const showConfirm = ref(false)

const submitting = ref(false)
const errorMessage = ref<string | null>(null)
const successMessage = ref<string | null>(null)

const policyChecks = computed(() => {
  const pwd = newPassword.value
  return [
    {
      key: 'length',
      label: 'Minimal 10 karakter',
      passed: pwd.length >= 10,
    },
    {
      key: 'upper',
      label: 'Minimal 1 huruf besar (A–Z)',
      passed: /[A-Z]/.test(pwd),
    },
    {
      key: 'lower',
      label: 'Minimal 1 huruf kecil (a–z)',
      passed: /[a-z]/.test(pwd),
    },
    {
      key: 'digit',
      label: 'Minimal 1 angka (0–9)',
      passed: /[0-9]/.test(pwd),
    },
  ]
})

const policyValid = computed(() => policyChecks.value.every((item) => item.passed))
const confirmMatches = computed(
  () => confirmPassword.value.length > 0 && newPassword.value === confirmPassword.value,
)
const differsFromCurrent = computed(
  () =>
    currentPassword.value.length === 0 ||
    newPassword.value.length === 0 ||
    currentPassword.value !== newPassword.value,
)

const canSubmit = computed(
  () =>
    !submitting.value &&
    currentPassword.value.length > 0 &&
    policyValid.value &&
    confirmMatches.value &&
    differsFromCurrent.value,
)

function resetForm(): void {
  currentPassword.value = ''
  newPassword.value = ''
  confirmPassword.value = ''
  showCurrent.value = false
  showNew.value = false
  showConfirm.value = false
  errorMessage.value = null
  successMessage.value = null
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      resetForm()
    }
  },
)

function handleClose(): void {
  if (submitting.value) return
  emit('close')
}

function handleKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape' && props.open) {
    handleClose()
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
})

async function handleSubmit(): Promise<void> {
  errorMessage.value = null
  successMessage.value = null

  if (!currentPassword.value) {
    errorMessage.value = 'Masukkan sandi saat ini terlebih dahulu.'
    return
  }
  if (!policyValid.value) {
    errorMessage.value = 'Sandi baru belum memenuhi seluruh kebijakan keamanan.'
    return
  }
  if (!differsFromCurrent.value) {
    errorMessage.value = 'Sandi baru harus berbeda dari sandi saat ini.'
    return
  }
  if (!confirmMatches.value) {
    errorMessage.value = 'Konfirmasi sandi baru tidak cocok.'
    return
  }

  submitting.value = true
  try {
    await changeOwnPassword({
      current_password: currentPassword.value,
      new_password: newPassword.value,
    })
    currentPassword.value = ''
    newPassword.value = ''
    confirmPassword.value = ''
    successMessage.value =
      'Sandi berhasil diperbarui. Seluruh sesi aktif di perangkat lain telah dicabut secara otomatis.'
  } catch (err) {
    if (err instanceof ApiError) {
      if (err.code === 'INVALID_CURRENT_PASSWORD') {
        errorMessage.value = 'Sandi saat ini tidak sesuai. Periksa kembali dan coba lagi.'
      } else if (err.code === 'SAME_PASSWORD') {
        errorMessage.value = 'Sandi baru tidak boleh sama dengan sandi saat ini.'
      } else {
        errorMessage.value = err.message || 'Gagal memperbarui sandi.'
      }
    } else {
      errorMessage.value = 'Terjadi gangguan koneksi saat menyimpan sandi baru.'
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="props.open"
      class="no-print fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-labelledby="change-password-title"
      @click.self="handleClose()"
    >
      <div class="w-full max-w-md overflow-hidden rounded-2xl border border-slate-200/80 bg-white shadow-xl">
        <!-- Modal Header -->
        <div class="flex items-start justify-between gap-3 border-b border-slate-200 bg-slate-50/70 px-5 py-4">
          <div class="flex items-center gap-3">
            <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-clinical-100 text-clinical-700">
              <KeyRound class="h-4.5 w-4.5" />
            </div>
            <div>
              <h2 id="change-password-title" class="text-sm font-bold text-slate-900">
                Ganti Sandi Akun
              </h2>
              <p class="text-xs text-slate-500">
                Perbarui sandi masuk Anda sesuai kebijakan keamanan RSAS
              </p>
            </div>
          </div>
          <button
            type="button"
            class="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-200/70 hover:text-slate-600 disabled:opacity-50"
            aria-label="Tutup modal ganti sandi"
            :disabled="submitting"
            @click="handleClose()"
          >
            <X class="h-4 w-4" />
          </button>
        </div>

        <!-- Modal Body -->
        <form class="space-y-4 px-5 py-5" @submit.prevent="handleSubmit()">
          <!-- Success Alert -->
          <div
            v-if="successMessage"
            class="flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50 p-3.5 text-xs text-emerald-800"
            role="status"
          >
            <ShieldCheck class="mt-0.5 h-4 w-4 shrink-0 text-emerald-600" />
            <div>
              <p class="font-semibold">Perubahan Disimpan</p>
              <p class="mt-0.5 leading-relaxed">{{ successMessage }}</p>
            </div>
          </div>

          <!-- Error Alert -->
          <div
            v-if="errorMessage"
            class="flex items-start gap-2.5 rounded-xl border border-rose-200 bg-rose-50 p-3.5 text-xs text-rose-800"
            role="alert"
          >
            <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
            <p class="leading-relaxed">{{ errorMessage }}</p>
          </div>

          <!-- Current Password -->
          <div>
            <label for="cp-current-password" class="block text-xs font-semibold text-slate-700">
              Sandi Saat Ini <span class="text-rose-600">*</span>
            </label>
            <div class="relative mt-1.5">
              <input
                id="cp-current-password"
                v-model="currentPassword"
                :type="showCurrent ? 'text' : 'password'"
                autocomplete="current-password"
                required
                :disabled="submitting"
                placeholder="Masukkan sandi saat ini"
                class="w-full rounded-lg border border-slate-300 bg-white py-2 pl-3 pr-10 text-sm text-slate-900 placeholder:text-slate-400 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20 disabled:bg-slate-50"
              />
              <button
                type="button"
                class="absolute inset-y-0 right-0 flex items-center px-3 text-slate-400 hover:text-slate-600"
                :aria-label="showCurrent ? 'Sembunyikan sandi saat ini' : 'Tampilkan sandi saat ini'"
                @click="showCurrent = !showCurrent"
              >
                <EyeOff v-if="showCurrent" class="h-4 w-4" />
                <Eye v-else class="h-4 w-4" />
              </button>
            </div>
          </div>

          <!-- New Password -->
          <div>
            <label for="cp-new-password" class="block text-xs font-semibold text-slate-700">
              Sandi Baru <span class="text-rose-600">*</span>
            </label>
            <div class="relative mt-1.5">
              <input
                id="cp-new-password"
                v-model="newPassword"
                :type="showNew ? 'text' : 'password'"
                autocomplete="new-password"
                required
                :disabled="submitting"
                placeholder="Minimal 10 karakter (huruf besar, kecil & angka)"
                class="w-full rounded-lg border border-slate-300 bg-white py-2 pl-3 pr-10 text-sm text-slate-900 placeholder:text-slate-400 focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20 disabled:bg-slate-50"
              />
              <button
                type="button"
                class="absolute inset-y-0 right-0 flex items-center px-3 text-slate-400 hover:text-slate-600"
                :aria-label="showNew ? 'Sembunyikan sandi baru' : 'Tampilkan sandi baru'"
                @click="showNew = !showNew"
              >
                <EyeOff v-if="showNew" class="h-4 w-4" />
                <Eye v-else class="h-4 w-4" />
              </button>
            </div>

            <!-- Live Password Policy Checklist -->
            <div class="mt-2.5 rounded-lg border border-slate-200 bg-slate-50/80 p-3">
              <p class="text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                Kebijakan Sandi
              </p>
              <ul class="mt-1.5 grid grid-cols-1 gap-1 sm:grid-cols-2">
                <li
                  v-for="rule in policyChecks"
                  :key="rule.key"
                  class="flex items-center gap-1.5 text-xs transition-colors"
                  :class="rule.passed ? 'font-medium text-emerald-700' : 'text-slate-500'"
                >
                  <CheckCircle2 v-if="rule.passed" class="h-3.5 w-3.5 shrink-0 text-emerald-600" />
                  <Circle v-else class="h-3.5 w-3.5 shrink-0 text-slate-300" />
                  <span>{{ rule.label }}</span>
                </li>
              </ul>
              <p
                v-if="currentPassword && newPassword && !differsFromCurrent"
                class="mt-2 text-[11px] font-medium text-rose-600"
              >
                Sandi baru harus berbeda dari sandi saat ini.
              </p>
            </div>
          </div>

          <!-- Confirm New Password -->
          <div>
            <label for="cp-confirm-password" class="block text-xs font-semibold text-slate-700">
              Konfirmasi Sandi Baru <span class="text-rose-600">*</span>
            </label>
            <div class="relative mt-1.5">
              <input
                id="cp-confirm-password"
                v-model="confirmPassword"
                :type="showConfirm ? 'text' : 'password'"
                autocomplete="new-password"
                required
                :disabled="submitting"
                placeholder="Ulangi sandi baru"
                class="w-full rounded-lg border bg-white py-2 pl-3 pr-10 text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none focus:ring-2 disabled:bg-slate-50"
                :class="
                  confirmPassword && !confirmMatches
                    ? 'border-rose-300 focus:border-rose-500 focus:ring-rose-500/20'
                    : 'border-slate-300 focus:border-clinical-500 focus:ring-clinical-500/20'
                "
              />
              <button
                type="button"
                class="absolute inset-y-0 right-0 flex items-center px-3 text-slate-400 hover:text-slate-600"
                :aria-label="showConfirm ? 'Sembunyikan konfirmasi sandi' : 'Tampilkan konfirmasi sandi'"
                @click="showConfirm = !showConfirm"
              >
                <EyeOff v-if="showConfirm" class="h-4 w-4" />
                <Eye v-else class="h-4 w-4" />
              </button>
            </div>
            <p
              v-if="confirmPassword && !confirmMatches"
              class="mt-1 text-xs font-medium text-rose-600"
            >
              Konfirmasi sandi baru belum cocok.
            </p>
          </div>

          <!-- Actions -->
          <div class="flex items-center justify-end gap-2.5 border-t border-slate-200 pt-4">
            <button
              type="button"
              class="rounded-lg border border-slate-200 bg-white px-4 py-2 text-xs font-semibold text-slate-700 transition-colors hover:bg-slate-50 disabled:opacity-50"
              :disabled="submitting"
              @click="handleClose()"
            >
              {{ successMessage ? 'Tutup' : 'Batal' }}
            </button>
            <button
              type="submit"
              class="inline-flex items-center gap-1.5 rounded-lg bg-clinical-600 px-4 py-2 text-xs font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700 disabled:cursor-not-allowed disabled:opacity-50"
              :disabled="!canSubmit"
            >
              <Loader2 v-if="submitting" class="h-3.5 w-3.5 animate-spin" />
              <span>{{ submitting ? 'Menyimpan...' : 'Simpan Sandi Baru' }}</span>
            </button>
          </div>
        </form>
      </div>
    </div>
  </Teleport>
</template>
