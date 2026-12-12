import { defineStore } from 'pinia'
import { ref } from 'vue'
import { fetchHealth, fetchMasterLists, fetchSettings } from '@/lib/api'
import { DEFAULT_SMF_OPTIONS, formatSmfLabel, type SelectOption } from '@/lib/format'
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

  let referenceLoadPromise: Promise<void> | null = null

  async function loadReferenceData(force = false): Promise<void> {
    if (settingsLoaded.value && !force) return
    if (referenceLoadPromise && !force) return referenceLoadPromise

    referenceLoadPromise = (async () => {
      try {
        const [settingsResult, smfResult] = await Promise.allSettled([
          fetchSettings(),
          fetchMasterLists('SMF'),
        ])

        if (settingsResult.status === 'fulfilled' && settingsResult.value) {
          settings.value = settingsResult.value
        }

        if (smfResult.status === 'fulfilled' && Array.isArray(smfResult.value)) {
          const mapped = smfResult.value
            .filter((item) => Boolean(item?.code) && item.is_active !== false)
            .map((item) => ({
              value: item.code,
              label: item.label || formatSmfLabel(item.code),
            }))
          if (mapped.length > 0) {
            smfOptions.value = mapped
          }
        }
      } finally {
        settingsLoaded.value = true
        referenceLoadPromise = null
      }
    })()

    return referenceLoadPromise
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
