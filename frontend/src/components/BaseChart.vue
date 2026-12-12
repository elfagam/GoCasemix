<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import type { ECharts, EChartsCoreOption } from 'echarts'

export interface BaseChartProps {
  option: EChartsCoreOption | null
  height?: string
  loading?: boolean
  emptyText?: string
  ariaLabel?: string
}

const props = withDefaults(defineProps<BaseChartProps>(), {
  height: '320px',
  loading: false,
  emptyText: 'Belum ada data grafik untuk filter yang dipilih.',
  ariaLabel: 'Visualisasi grafik analitik Casemix',
})

const emit = defineEmits<{
  (e: 'chart-click', params: unknown): void
}>()

const containerRef = ref<HTMLDivElement | null>(null)
let chartInstance: ECharts | null = null
let resizeObserver: ResizeObserver | null = null

function handleResize(): void {
  chartInstance?.resize()
}

function initChart(): void {
  if (!containerRef.value) return
  chartInstance = echarts.init(containerRef.value, undefined, { renderer: 'canvas' })
  chartInstance.on('click', (params: unknown) => {
    emit('chart-click', params)
  })

  if (props.option) {
    chartInstance.setOption(props.option, true)
  }

  if (typeof ResizeObserver !== 'undefined') {
    resizeObserver = new ResizeObserver(() => {
      chartInstance?.resize()
    })
    resizeObserver.observe(containerRef.value)
  }

  window.addEventListener('beforeprint', handleResize)
  window.addEventListener('afterprint', handleResize)
}

watch(
  () => props.option,
  (nextOption) => {
    if (!chartInstance) return
    if (nextOption) {
      chartInstance.setOption(nextOption, true)
    } else {
      chartInstance.clear()
    }
  },
  { deep: true },
)

watch(
  () => props.loading,
  (isLoading) => {
    if (!chartInstance) return
    if (isLoading) {
      chartInstance.showLoading('default', {
        text: 'Memuat data...',
        color: '#0284c7',
        textColor: '#334155',
        maskColor: 'rgba(255, 255, 255, 0.78)',
      })
    } else {
      chartInstance.hideLoading()
    }
  },
)

onMounted(() => {
  initChart()
  if (props.loading && chartInstance) {
    chartInstance.showLoading('default', {
      text: 'Memuat data...',
      color: '#0284c7',
      textColor: '#334155',
      maskColor: 'rgba(255, 255, 255, 0.78)',
    })
  }
})

onBeforeUnmount(() => {
  window.removeEventListener('beforeprint', handleResize)
  window.removeEventListener('afterprint', handleResize)
  resizeObserver?.disconnect()
  resizeObserver = null
  chartInstance?.dispose()
  chartInstance = null
})
</script>

<template>
  <div class="relative w-full" :style="{ height: props.height }">
    <div
      ref="containerRef"
      class="h-full w-full"
      role="img"
      :aria-label="props.ariaLabel"
    />
    <div
      v-if="!props.loading && !props.option"
      class="absolute inset-0 flex flex-col items-center justify-center rounded-lg border border-dashed border-slate-200 bg-slate-50/70 px-4 text-center"
    >
      <p class="text-sm font-medium text-slate-600">{{ props.emptyText }}</p>
    </div>
  </div>
</template>
