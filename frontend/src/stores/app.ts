import { defineStore } from 'pinia'
import { ref } from 'vue'
import { fetchHealth, fetchSettings } from '@/lib/api'
import { DEFAULT_SMF_OPTIONS, type SelectOption } from '@/lib/format'
import type {
  DashboardFilter,
  HealthResponse,
  SystemSettingsMap,
} from '@/types/casemix'

export type ApiConnectionState = 'checking' | 'online' | 'offline'

export const useAppStore = defineStore('app', () => {
  const apiState = ref<ApiConnectionState>('checking')
  const health = ref<HealthResponse | null>(null)
  const enableIdrg = ref<boolean>(false)
  const lastHealthCheckAt = ref<string | null>(null)
  const sidebarOpen = ref<boolean>(false)
  const settings = ref<SystemSettingsMap>({})
  const smfOptions = ref<SelectOption<string>[]>([...DEFAULT_SMF_OPTIONS])
  const settingsLoaded = ref<boolean>(false)

  const filters = ref<DashboardFilter>({
    tahun: new Date().getFullYear(),
    bulan: null,
    jenis_rawat: 'ALL',
    smf_code: '',
  })

  async function checkApiHealth(): Promise<void> {
    apiState.value = 'checking'
    try {
      const data = await fetchHealth()
      health.value = data
      if (data.enable_idrg !== undefined) {
        enableIdrg.value = Boolean(data.enable_idrg)
      }
      apiState.value = data.status === 'error' ? 'offline' : 'online'
    } catch {
      health.value = null
      apiState.value = 'offline'
    } finally {
      lastHealthCheckAt.value = new Date().toISOString()
    }
  }

  async function loadReferenceData(force = false): Promise<void> {
    if (settingsLoaded.value && !force) return
    try {
      const loaded = await fetchSettings()
      if (loaded) {
        settings.value = loaded
      }
    } catch {
      // Tetap gunakan default lokal jika endpoint settings belum tersedia.
    } finally {
      settingsLoaded.value = true
    }
  }

  function resetFilters(lockedSmfCode = ''): void {
    filters.value = {
      tahun: new Date().getFullYear(),
      bulan: null,
      jenis_rawat: 'ALL',
      smf_code: lockedSmfCode,
    }
  }

  function toggleSidebar(): void {
    sidebarOpen.value = !sidebarOpen.value
  }

  function closeSidebar(): void {
    sidebarOpen.value = false
  }

  return {
    apiState,
    health,
    enableIdrg,
    lastHealthCheckAt,
    sidebarOpen,
    settings,
    smfOptions,
    settingsLoaded,
    filters,
    checkApiHealth,
    loadReferenceData,
    resetFilters,
    toggleSidebar,
    closeSidebar,
  }
})
