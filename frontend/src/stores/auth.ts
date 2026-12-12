import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  ApiError,
  fetchMeApi,
  loginApi,
  logoutApi,
  refreshSessionApi,
  registerAuthRefreshHandler,
} from '@/lib/api'
import { useAppStore } from '@/stores/app'
import type { RoleCode, TabRouteName, UserProfile } from '@/types/casemix'

/**
 * RBAC Route Matrix — selaras dengan Master PRD Blueprint §4.3 & backend/internal/auth/rbac.go.
 * - ringkasan (D01-D02): seluruh 8 peran
 * - pending-umur (D03-D04): seluruh 8 peran
 * - koding-idrg (D05-D07): semua kecuali KEUANGAN
 * - query-dpjp (D08, D12): semua kecuali KEUANGAN
 * - biaya-rekonsiliasi (D09-D11): seluruh 8 peran (panel D10 dibatasi peran tertentu)
 * - audit-sdm (D13-D14): ADMIN_IT, DIREKSI, KEPALA_PENJAMINAN, KODER, VERIFIKATOR, SPI
 * - users (Manajemen User): eksklusif ADMIN_IT
 */
export const ALL_ROLES: RoleCode[] = [
  'ADMIN_IT',
  'DIREKSI',
  'KEPALA_PENJAMINAN',
  'KETUA_SMF',
  'KODER',
  'VERIFIKATOR',
  'KEUANGAN',
  'SPI',
]

export const ROUTE_ROLE_MATRIX: Record<TabRouteName, RoleCode[]> = {
  ringkasan: ALL_ROLES,
  'pending-umur': ALL_ROLES,
  'koding-idrg': ['ADMIN_IT', 'DIREKSI', 'KEPALA_PENJAMINAN', 'KETUA_SMF', 'KODER', 'VERIFIKATOR', 'SPI'],
  'query-dpjp': ['ADMIN_IT', 'DIREKSI', 'KEPALA_PENJAMINAN', 'KETUA_SMF', 'KODER', 'VERIFIKATOR', 'SPI'],
  'biaya-rekonsiliasi': ALL_ROLES,
  'audit-sdm': ['ADMIN_IT', 'DIREKSI', 'KEPALA_PENJAMINAN', 'KODER', 'VERIFIKATOR', 'SPI'],
  users: ['ADMIN_IT'],
}

export const D10_RECONCILIATION_ROLES: RoleCode[] = [
  'ADMIN_IT',
  'DIREKSI',
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
  'KEUANGAN',
  'SPI',
]

export const FINANCIAL_CSV_EXPORT_ROLES: RoleCode[] = [
  'DIREKSI',
  'KEPALA_PENJAMINAN',
  'KEUANGAN',
]

export const WATCHLIST_CSV_EXPORT_ROLES: RoleCode[] = [
  'DIREKSI',
  'KEPALA_PENJAMINAN',
  'VERIFIKATOR',
]

export const RECONCILIATION_DRAFT_ROLES: RoleCode[] = ['KEPALA_PENJAMINAN', 'VERIFIKATOR']

export const AUDIT_SDM_WRITE_ROLES: RoleCode[] = ['KEPALA_PENJAMINAN', 'VERIFIKATOR']

export const useAuthStore = defineStore('auth', () => {
  const user = ref<UserProfile | null>(null)
  const initialized = ref<boolean>(false)
  const loading = ref<boolean>(false)
  const errorMessage = ref<string | null>(null)
  const errorCode = ref<string | null>(null)

  const isAuthenticated = computed<boolean>(() => user.value !== null)
  const role = computed<RoleCode | null>(() => user.value?.role ?? null)

  /** KETUA_SMF wajib terkunci pada smf_code miliknya (Row-Level Enforcement §4.4). */
  const isSmfLocked = computed<boolean>(
    () => user.value?.role === 'KETUA_SMF' && Boolean(user.value?.smf_code),
  )

  const lockedSmfCode = computed<string>(() =>
    isSmfLocked.value ? (user.value?.smf_code ?? '') : '',
  )

  function syncAppContext(profile: UserProfile | null): void {
    const appStore = useAppStore()
    if (profile) {
      appStore.enableIdrg = Boolean(profile.enable_idrg)
      if (profile.role === 'KETUA_SMF' && profile.smf_code) {
        appStore.filters.smf_code = profile.smf_code
      }
    } else {
      appStore.filters.smf_code = ''
    }
  }

  function canAccessRoute(routeName: string, roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    if (!targetRole) return false
    if (!(routeName in ROUTE_ROLE_MATRIX)) return true

    const tab = routeName as TabRouteName
    if (user.value?.allowed_routes && roleOverride === undefined) {
      return user.value.allowed_routes.includes(tab)
    }
    return ROUTE_ROLE_MATRIX[tab].includes(targetRole)
  }

  function canAccessD10(roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    if (!targetRole) return false
    return D10_RECONCILIATION_ROLES.includes(targetRole)
  }

  function canManageReconciliationDraft(roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    if (!targetRole) return false
    return RECONCILIATION_DRAFT_ROLES.includes(targetRole)
  }

  function canInputKeuangan(roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    return targetRole === 'KEUANGAN'
  }

  function canApproveReconciliation(roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    return targetRole === 'KEPALA_PENJAMINAN'
  }

  function canManageAuditSdm(roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    if (!targetRole) return false
    return AUDIT_SDM_WRITE_ROLES.includes(targetRole)
  }

  function canExportFinancialCsv(roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    if (!targetRole) return false
    return FINANCIAL_CSV_EXPORT_ROLES.includes(targetRole)
  }

  function canExportWatchlistCsv(roleOverride?: RoleCode | null): boolean {
    const targetRole = roleOverride !== undefined ? roleOverride : user.value?.role ?? null
    if (!targetRole) return false
    return WATCHLIST_CSV_EXPORT_ROLES.includes(targetRole)
  }

  function clearError(): void {
    errorMessage.value = null
    errorCode.value = null
  }

  async function refreshSession(): Promise<boolean> {
    try {
      await refreshSessionApi()
      return true
    } catch {
      user.value = null
      syncAppContext(null)
      return false
    }
  }

  registerAuthRefreshHandler(refreshSession)

  async function fetchSession(force = false): Promise<UserProfile | null> {
    if (initialized.value && !force && user.value) {
      return user.value
    }
    loading.value = true
    try {
      const profile = await fetchMeApi()
      user.value = profile
      syncAppContext(profile)
      return profile
    } catch {
      user.value = null
      syncAppContext(null)
      return null
    } finally {
      initialized.value = true
      loading.value = false
    }
  }

  async function login(username: string, password: string): Promise<boolean> {
    loading.value = true
    clearError()
    try {
      const profile = await loginApi({ username: username.trim(), password })
      user.value = profile
      initialized.value = true
      syncAppContext(profile)
      return true
    } catch (err) {
      if (err instanceof ApiError) {
        errorCode.value = err.code
        errorMessage.value = err.message
      } else {
        errorCode.value = 'NETWORK_ERROR'
        errorMessage.value = 'Tidak dapat terhubung ke server autentikasi Casemix.'
      }
      return false
    } finally {
      loading.value = false
    }
  }

  async function logout(): Promise<void> {
    loading.value = true
    try {
      await logoutApi()
    } catch {
      // Tetap bersihkan state lokal meskipun sesi server sudah kedaluwarsa.
    } finally {
      user.value = null
      initialized.value = true
      clearError()
      syncAppContext(null)
      loading.value = false
    }
  }

  return {
    user,
    initialized,
    loading,
    errorMessage,
    errorCode,
    isAuthenticated,
    role,
    isSmfLocked,
    lockedSmfCode,
    canAccessRoute,
    canAccessD10,
    canManageReconciliationDraft,
    canInputKeuangan,
    canApproveReconciliation,
    canManageAuditSdm,
    canExportFinancialCsv,
    canExportWatchlistCsv,
    clearError,
    fetchSession,
    refreshSession,
    login,
    logout,
  }
})
