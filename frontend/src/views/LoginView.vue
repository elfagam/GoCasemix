<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Activity,
  AlertCircle,
  Eye,
  EyeOff,
  Lock,
  LogIn,
  ShieldCheck,
  User,
} from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const username = ref('')
const password = ref('')
const showPassword = ref(false)
const localValidationError = ref<string | null>(null)

const displayError = computed(() => {
  if (localValidationError.value) {
    return {
      code: 'VALIDATION_ERROR',
      message: localValidationError.value,
    }
  }
  if (authStore.errorMessage) {
    return {
      code: authStore.errorCode ?? 'AUTH_FAILED',
      message: authStore.errorMessage,
    }
  }
  return null
})

async function handleSubmit(): Promise<void> {
  localValidationError.value = null
  authStore.clearError()

  if (!username.value.trim() || !password.value) {
    localValidationError.value = 'Username dan kata sandi wajib diisi.'
    return
  }

  const ok = await authStore.login(username.value, password.value)
  if (!ok) return

  const redirectTarget =
    typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
      ? route.query.redirect
      : '/ringkasan'

  await router.replace(redirectTarget)
}

onMounted(() => {
  authStore.clearError()
})
</script>

<template>
  <div
    class="flex min-h-screen flex-col justify-center bg-gradient-to-br from-slate-50 via-clinical-50/40 to-tealcare-50/40 px-4 py-10 sm:px-6 lg:px-8"
  >
    <div class="mx-auto w-full max-w-md">
      <!-- Brand Identity Header -->
      <div class="mb-6 text-center">
        <div
          class="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-xl bg-clinical-600 text-white shadow-md shadow-clinical-600/20"
        >
          <Activity class="h-6 w-6" />
        </div>
        <h1 class="text-xl font-bold tracking-tight text-slate-900">
          Casemix Data Hub
        </h1>
        <p class="mt-1 text-xs font-medium text-slate-600">
          RSUD Prof. dr. H. Aloei Saboe · Instalasi Penjaminan &amp; Unit Casemix
        </p>
      </div>

      <!-- Login Card -->
      <div class="card-surface overflow-hidden">
        <div class="border-b border-slate-100 bg-slate-50/60 px-6 py-4">
          <h2 class="text-sm font-bold text-slate-900">Masuk ke Dashboard Analitik</h2>
          <p class="mt-0.5 text-xs text-slate-500">
            Gunakan akun internal RSAS pribadi Anda (RBAC 9 peran · sesi HttpOnly aman).
          </p>
        </div>

        <form class="space-y-4 px-6 py-6" @submit.prevent="handleSubmit">
          <!-- Structured Error Alert -->
          <div
            v-if="displayError"
            role="alert"
            class="flex items-start gap-2.5 rounded-lg border border-rose-200 bg-rose-50 p-3.5 text-xs text-rose-800"
          >
            <AlertCircle class="mt-0.5 h-4 w-4 shrink-0 text-rose-600" />
            <div class="min-w-0 flex-1">
              <p class="font-semibold text-rose-900">Autentikasi Gagal</p>
              <p class="mt-0.5 leading-relaxed">{{ displayError.message }}</p>
              <p class="mt-1 font-mono text-[11px] text-rose-600">
                Kode: {{ displayError.code }}
              </p>
            </div>
          </div>

          <!-- Username -->
          <div>
            <label for="login-username" class="block text-xs font-semibold text-slate-700">
              Username
            </label>
            <div class="relative mt-1.5">
              <User
                class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400"
              />
              <input
                id="login-username"
                v-model="username"
                type="text"
                autocomplete="username"
                placeholder="contoh: kepala.penjaminan"
                :disabled="authStore.loading"
                class="block w-full rounded-lg border border-slate-300 bg-white py-2.5 pl-9 pr-3 text-sm text-slate-900 placeholder-slate-400 shadow-sm transition-colors focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20 disabled:bg-slate-100"
              />
            </div>
          </div>

          <!-- Password -->
          <div>
            <label for="login-password" class="block text-xs font-semibold text-slate-700">
              Kata Sandi
            </label>
            <div class="relative mt-1.5">
              <Lock
                class="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400"
              />
              <input
                id="login-password"
                v-model="password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="current-password"
                placeholder="Masukkan kata sandi"
                :disabled="authStore.loading"
                class="block w-full rounded-lg border border-slate-300 bg-white py-2.5 pl-9 pr-10 text-sm text-slate-900 placeholder-slate-400 shadow-sm transition-colors focus:border-clinical-500 focus:outline-none focus:ring-2 focus:ring-clinical-500/20 disabled:bg-slate-100"
              />
              <button
                type="button"
                class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
                :aria-label="showPassword ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'"
                @click="showPassword = !showPassword"
              >
                <EyeOff v-if="showPassword" class="h-4 w-4" />
                <Eye v-else class="h-4 w-4" />
              </button>
            </div>
          </div>

          <!-- Submit -->
          <button
            type="submit"
            :disabled="authStore.loading"
            class="flex w-full items-center justify-center gap-2 rounded-lg bg-clinical-600 px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-clinical-700 focus:outline-none focus:ring-2 focus:ring-clinical-500 focus:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
          >
            <LogIn class="h-4 w-4" />
            <span>{{ authStore.loading ? 'Memverifikasi Sesi...' : 'Masuk ke Casemix Hub' }}</span>
          </button>
        </form>

        <!-- Zero PII & Security Governance Notice -->
        <div class="border-t border-slate-100 bg-tealcare-50/50 px-6 py-4">
          <div class="flex items-start gap-2.5">
            <ShieldCheck class="mt-0.5 h-4 w-4 shrink-0 text-tealcare-700" />
            <div class="text-[11px] leading-relaxed text-slate-600">
              <p class="font-semibold text-tealcare-700">
                Kepatuhan Privasi Zero PII (CKL-026) &amp; Akuntabilitas Akses
              </p>
              <p class="mt-0.5">
                Sistem ini tidak menyimpan atau menampilkan identitas pasien (Nama, NIK, No. RM, No.
                Kartu BPJS, Alamat). Setiap aktivitas dicatat dalam
                <code class="font-mono text-[10px]">audit_logs</code> permanen. Dilarang berbagi akun
                (<code class="font-mono text-[10px]">FRM-024</code>).
              </p>
            </div>
          </div>
        </div>
      </div>

      <p class="mt-5 text-center text-[11px] text-slate-500">
        Casemix Data Hub · Persiapan Transisi INA-CBG ke iDRG Q1 2027
      </p>
    </div>
  </div>
</template>
