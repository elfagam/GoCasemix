import { defineStore } from 'pinia'
import { ref } from 'vue'
import { fetchHealth } from '@/lib/api'
import type { DashboardFilter, HealthResponse } from '@/types/casemix'

export type ApiConnectionState = 'checking' | 'online' | 'offline'

export const useAppStore = defineStore('app', () => {
  const apiState = ref<ApiConnectionState>('checking')
  const health = ref<HealthResponse | null>(null)
  const enableIdrg = ref<boolean>(false)
  const lastHealthCheckAt = ref<string | null>(null)
  const sidebarOpen = ref<boolean>(false)

  const filters = ref<DashboardFilter>({
    tahun: new Date().getFullYear(),
    bulan: null,
    jenis_rawat: '',
    smf_code: '',
  })

  async function checkApiHealth(): Promise<void> {
    apiState.value = 'checking'
    try {
      const data = await fetchHealth()
      health.value = data
      enableIdrg.value = Boolean(data.enable_idrg)
      apiState.value = data.status === 'error' ? 'offline' : 'online'
    } catch {
      health.value = null
      apiState.value = 'offline'
    } finally {
      lastHealthCheckAt.value = new Date().toISOString()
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
    filters,
    checkApiHealth,
    toggleSidebar,
    closeSidebar,
  }
})
