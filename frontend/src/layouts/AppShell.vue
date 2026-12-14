<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import {
  Activity,
  Clock3,
  Cpu,
  FileText,
  KeyRound,
  Landmark,
  Lock,
  LogOut,
  Menu,
  Printer,
  RefreshCw,
  ShieldCheck,
  UserCircle2,
  Users,
  X,
} from 'lucide-vue-next'
import type { Component } from 'vue'
import ChangePasswordModal from '@/components/ChangePasswordModal.vue'
import { formatRoleLabel, formatSmfLabel } from '@/lib/format'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import type { TabRouteName } from '@/types/casemix'

interface NavItem {
  name: TabRouteName
  to: string
  label: string
  subtitle: string
  icon: Component
}

const navItems: NavItem[] = [
  {
    name: 'ringkasan',
    to: '/ringkasan',
    label: 'Ringkasan Eksekutif',
    subtitle: 'D01 · D02 · Watchlist',
    icon: Activity,
  },
  {
    name: 'pending-umur',
    to: '/pending-umur',
    label: 'Pending & Umur Klaim',
    subtitle: 'D03 · D04 · Dispute',
    icon: Clock3,
  },
  {
    name: 'koding-idrg',
    to: '/koding-idrg',
    label: 'Koding & iDRG',
    subtitle: 'D05 · D06 · D07',
    icon: Cpu,
  },
  {
    name: 'query-dpjp',
    to: '/query-dpjp',
    label: 'Query DPJP',
    subtitle: 'D08 · D12 Dokumentasi',
    icon: FileText,
  },
  {
    name: 'biaya-rekonsiliasi',
    to: '/biaya-rekonsiliasi',
    label: 'Biaya & Rekonsiliasi',
    subtitle: 'D09 · D10 · D11',
    icon: Landmark,
  },
  {
    name: 'audit-sdm',
    to: '/audit-sdm',
    label: 'Audit & SDM',
    subtitle: 'D13 · D14 Koder',
    icon: ShieldCheck,
  },
]

const adminNavItems: NavItem[] = [
  {
    name: 'users',
    to: '/manajemen-user',
    label: 'Manajemen User',
    subtitle: 'Akun FRM-024 · Role & Sandi',
    icon: Users,
  },
]

const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()

const changePasswordOpen = ref<boolean>(false)

const visibleNavItems = computed<NavItem[]>(() =>
  navItems.filter((item) => authStore.canAccessRoute(item.name)),
)

const visibleAdminNavItems = computed<NavItem[]>(() =>
  adminNavItems.filter((item) => authStore.canAccessRoute(item.name)),
)

const currentTitle = computed<string>(() => {
  return (route.meta.title as string | undefined) ?? 'Casemix Data Hub'
})

const currentSubtitle = computed<string>(() => {
  return (
    (route.meta.subtitle as string | undefined) ??
    'Instalasi Penjaminan & Unit Casemix RSUD Prof. dr. H. Aloei Saboe'
  )
})

const userRoleLabel = computed(() => formatRoleLabel(authStore.user?.role))
const userSmfLabel = computed(() =>
  authStore.user?.smf_code ? formatSmfLabel(authStore.user.smf_code) : null,
)

const apiStatusBadge = computed(() => {
  if (appStore.apiState === 'online') {
    return {
      label: 'API Terhubung',
      dotClass: 'bg-emerald-500',
      pillClass: 'border-emerald-200 bg-emerald-50 text-emerald-800',
    }
  }
  if (appStore.apiState === 'checking') {
    return {
      label: 'Memeriksa API...',
      dotClass: 'bg-amber-400 animate-pulse',
      pillClass: 'border-amber-200 bg-amber-50 text-amber-800',
    }
  }
  return {
    label: 'API Offline',
    dotClass: 'bg-rose-500',
    pillClass: 'border-rose-200 bg-rose-50 text-rose-800',
  }
})

const printDateFormatted = computed(() => {
  return new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'long',
    timeStyle: 'short',
  }).format(new Date())
})

function handlePrint(): void {
  window.print()
}

async function handleLogout(): Promise<void> {
  await authStore.logout()
  await router.replace({ name: 'login' })
}

onMounted(() => {
  void appStore.checkApiHealth()
  void appStore.loadReferenceData()
})
</script>

<template>
  <div class="min-h-screen bg-slate-50 text-slate-900 lg:flex">
    <!-- Mobile Sidebar Backdrop -->
    <div
      v-if="appStore.sidebarOpen"
      class="no-print fixed inset-0 z-30 bg-slate-900/40 backdrop-blur-sm lg:hidden"
      @click="appStore.closeSidebar()"
    />

    <!-- Sidebar Navigation -->
    <aside
      class="no-print fixed inset-y-0 left-0 z-40 flex w-72 flex-col border-r border-slate-200 bg-white transition-transform duration-200 lg:static lg:translate-x-0"
      :class="appStore.sidebarOpen ? 'translate-x-0' : '-translate-x-full'"
    >
      <!-- Brand Header -->
      <div class="flex h-16 items-center justify-between border-b border-slate-200 px-5">
        <div class="flex items-center gap-3">
          <div
            class="flex h-9 w-9 items-center justify-center rounded-lg bg-clinical-600 text-white shadow-sm"
          >
            <Activity class="h-5 w-5" />
          </div>
          <div class="min-w-0">
            <p class="truncate text-sm font-bold tracking-tight text-slate-900">
              Casemix Data Hub
            </p>
            <p class="truncate text-[11px] font-medium text-slate-500">
              RSUD Prof. dr. H. Aloei Saboe
            </p>
          </div>
        </div>
        <button
          type="button"
          class="rounded-md p-1.5 text-slate-500 hover:bg-slate-100 lg:hidden"
          aria-label="Tutup navigasi"
          @click="appStore.closeSidebar()"
        >
          <X class="h-5 w-5" />
        </button>
      </div>

      <!-- Navigation Links (RBAC Filtered) -->
      <nav class="flex-1 space-y-1 overflow-y-auto px-3 py-4" aria-label="Navigasi Utama Casemix">
        <p class="px-3 pb-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
          Modul Analitik (D01–D14)
        </p>
        <RouterLink
          v-for="item in visibleNavItems"
          :key="item.name"
          :to="item.to"
          class="group flex items-start gap-3 rounded-lg px-3 py-2.5 transition-colors"
          :class="
            route.name === item.name
              ? 'bg-clinical-50/90 text-clinical-800 shadow-[inset_3px_0_0_0_#0284c7] ring-1 ring-inset ring-clinical-200/80'
              : 'text-slate-600 hover:bg-slate-100/80 hover:text-slate-900'
          "
          @click="appStore.closeSidebar()"
        >
          <component
            :is="item.icon"
            class="mt-0.5 h-4 w-4 shrink-0"
            :class="
              route.name === item.name
                ? 'text-clinical-600'
                : 'text-slate-400 group-hover:text-slate-600'
            "
          />
          <div class="min-w-0">
            <p class="truncate text-sm font-semibold leading-5">{{ item.label }}</p>
            <p class="truncate text-xs text-slate-500">{{ item.subtitle }}</p>
          </div>
        </RouterLink>

        <!-- Admin-Only Section -->
        <template v-if="visibleAdminNavItems.length > 0">
          <div class="my-3 border-t border-slate-200/80" />
          <p class="px-3 pb-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
            Administrasi Sistem
          </p>
          <RouterLink
            v-for="item in visibleAdminNavItems"
            :key="item.name"
            :to="item.to"
            class="group flex items-start gap-3 rounded-lg px-3 py-2.5 transition-colors"
            :class="
              route.name === item.name
                ? 'bg-clinical-50/90 text-clinical-800 shadow-[inset_3px_0_0_0_#0284c7] ring-1 ring-inset ring-clinical-200/80'
                : 'text-slate-600 hover:bg-slate-100/80 hover:text-slate-900'
            "
            @click="appStore.closeSidebar()"
          >
            <component
              :is="item.icon"
              class="mt-0.5 h-4 w-4 shrink-0"
              :class="
                route.name === item.name
                  ? 'text-clinical-600'
                  : 'text-slate-400 group-hover:text-slate-600'
              "
            />
            <div class="min-w-0">
              <p class="truncate text-sm font-semibold leading-5">{{ item.label }}</p>
              <p class="truncate text-xs text-slate-500">{{ item.subtitle }}</p>
            </div>
          </RouterLink>
        </template>
      </nav>

      <!-- Authenticated User Profile & Logout -->
      <div v-if="authStore.user" class="border-t border-slate-200 bg-white px-4 py-3.5">
        <div class="flex items-start gap-2.5">
          <div class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-clinical-50 text-clinical-600 ring-1 ring-clinical-200/70">
            <UserCircle2 class="h-5 w-5" />
          </div>
          <div class="min-w-0 flex-1">
            <p class="truncate text-xs font-bold text-slate-900">
              {{ authStore.user.display_name || authStore.user.username }}
            </p>
            <p class="truncate font-mono text-[11px] text-slate-500">
              @{{ authStore.user.username }}
            </p>
            <div class="mt-1.5 flex flex-wrap items-center gap-1.5">
              <span
                class="badge-pill border border-clinical-200 bg-clinical-50 text-[11px] text-clinical-800"
              >
                {{ userRoleLabel }}
              </span>
              <span
                v-if="userSmfLabel"
                class="badge-pill border border-amber-200 bg-amber-50 text-[11px] text-amber-800"
                :title="authStore.isSmfLocked ? 'Akses data terkunci pada SMF ini' : 'SMF terdaftar'"
              >
                <Lock v-if="authStore.isSmfLocked" class="h-2.5 w-2.5" />
                <span>{{ userSmfLabel }}</span>
              </span>
            </div>
          </div>
        </div>

        <div class="mt-3 grid grid-cols-2 gap-2">
          <button
            type="button"
            class="flex items-center justify-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 transition-colors hover:border-clinical-200 hover:bg-clinical-50 hover:text-clinical-700"
            @click="changePasswordOpen = true"
          >
            <KeyRound class="h-3.5 w-3.5" />
            <span>Ganti Sandi</span>
          </button>
          <button
            type="button"
            class="flex items-center justify-center gap-1.5 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-semibold text-slate-700 transition-colors hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700"
            @click="handleLogout()"
          >
            <LogOut class="h-3.5 w-3.5" />
            <span>Keluar</span>
          </button>
        </div>
      </div>

      <!-- Sidebar Footer: Zero PII & Release Info -->
      <div class="border-t border-slate-200 bg-slate-50/70 px-4 py-3">
        <div class="flex items-center justify-between text-xs text-slate-600">
          <span class="font-medium">Kepatuhan Privasi</span>
          <span class="badge-pill bg-tealcare-50 text-tealcare-700 ring-1 ring-tealcare-200">
            Zero PII
          </span>
        </div>
        <p class="mt-1 text-[11px] text-slate-500">
          Target Go-Live Q1 2027 · Gelombang 1–3 Aktif
        </p>
      </div>
    </aside>

    <!-- Main Content Column -->
    <div class="flex min-w-0 flex-1 flex-col">
      <!-- Top Header -->
      <header
        class="no-print sticky top-0 z-20 flex h-16 items-center justify-between gap-4 border-b border-slate-200 bg-white/95 px-4 backdrop-blur sm:px-6"
      >
        <div class="flex min-w-0 items-center gap-3">
          <button
            type="button"
            class="rounded-md p-2 text-slate-600 hover:bg-slate-100 lg:hidden"
            aria-label="Buka navigasi"
            @click="appStore.toggleSidebar()"
          >
            <Menu class="h-5 w-5" />
          </button>
          <div class="min-w-0">
            <h1 class="truncate text-base font-bold text-slate-900 sm:text-lg">
              {{ currentTitle }}
            </h1>
            <p class="hidden truncate text-xs text-slate-500 sm:block">
              {{ currentSubtitle }}
            </p>
          </div>
        </div>

        <div class="flex shrink-0 items-center gap-2 sm:gap-2.5">
          <!-- iDRG Feature Flag Badge -->
          <span
            class="badge-pill border text-[11px] sm:text-xs"
            :class="
              appStore.enableIdrg
                ? 'border-clinical-200 bg-clinical-50 text-clinical-800'
                : 'border-slate-200 bg-slate-100 text-slate-600'
            "
            :title="
              appStore.enableIdrg
                ? 'Feature flag ENABLE_IDRG aktif'
                : 'Mode INA-CBG (ENABLE_IDRG=false, graceful fallback aktif)'
            "
          >
            <span
              class="h-1.5 w-1.5 rounded-full"
              :class="appStore.enableIdrg ? 'bg-clinical-600' : 'bg-slate-400'"
            />
            <span class="sm:hidden">{{ appStore.enableIdrg ? 'iDRG' : 'INA-CBG' }}</span>
            <span class="hidden sm:inline">{{ appStore.enableIdrg ? 'iDRG: Aktif' : 'iDRG: Fallback' }}</span>
          </span>

          <!-- API Connection Status -->
          <button
            type="button"
            class="badge-pill border transition-opacity hover:opacity-85"
            :class="apiStatusBadge.pillClass"
            title="Klik untuk memeriksa ulang koneksi API /api/v1/health"
            @click="appStore.checkApiHealth()"
          >
            <span class="h-2 w-2 rounded-full" :class="apiStatusBadge.dotClass" />
            <span class="hidden sm:inline">{{ apiStatusBadge.label }}</span>
            <RefreshCw
              class="h-3 w-3 opacity-70"
              :class="appStore.apiState === 'checking' ? 'animate-spin' : ''"
            />
          </button>

          <!-- Print PDF Button -->
          <button
            type="button"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 shadow-sm transition-colors hover:bg-slate-50"
            title="Cetak laporan A4 Landscape (PDF Direksi)"
            @click="handlePrint()"
          >
            <Printer class="h-3.5 w-3.5 text-slate-500" />
            <span class="hidden md:inline">Cetak PDF</span>
          </button>
        </div>
      </header>

      <!-- Print-Only Executive Header -->
      <div class="print-only hidden border-b border-slate-300 pb-3 mb-4">
        <div class="flex items-end justify-between">
          <div>
            <p class="text-xs font-semibold uppercase tracking-wider text-slate-500">
              RSUD Prof. dr. H. Aloei Saboe · Instalasi Penjaminan / Unit Casemix
            </p>
            <h2 class="text-lg font-bold text-slate-900">{{ currentTitle }}</h2>
          </div>
          <div class="text-right text-xs text-slate-600">
            <p>Dicetak: {{ printDateFormatted }}</p>
            <p>
              Pengguna: {{ authStore.user?.display_name ?? '—' }} ({{ userRoleLabel }}) ·
              {{ appStore.enableIdrg ? 'iDRG Aktif' : 'INA-CBG' }} · Zero PII
            </p>
          </div>
        </div>
      </div>

      <!-- Page View Container -->
      <main class="flex-1 p-4 sm:p-6">
        <div class="mx-auto max-w-7xl">
          <slot />
        </div>
      </main>
    </div>

    <!-- Self-Service Change Password Modal (All Authenticated Users) -->
    <ChangePasswordModal
      :open="changePasswordOpen"
      @close="changePasswordOpen = false"
    />
  </div>
</template>
