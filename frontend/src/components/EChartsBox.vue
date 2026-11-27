<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import * as echarts from 'echarts'

const props = defineProps<{
  option: any
  height?: string
}>()

const container = ref<HTMLDivElement | null>(null)
let chart: echarts.ECharts | null = null
let ro: ResizeObserver | null = null

function renderChart() {
  if (!container.value) return
  if (!chart) {
    chart = echarts.init(container.value)
  }
  if (props.option) {
    chart.setOption(props.option, true)
  }
}

onMounted(() => {
  renderChart()
  if (container.value) {
    ro = new ResizeObserver(() => {
      chart?.resize()
    })
    ro.observe(container.value)
  }
})

watch(
  () => props.option,
  () => renderChart(),
  { deep: true },
)

onUnmounted(() => {
  ro?.disconnect()
  chart?.dispose()
  chart = null
})
</script>

<template>
  <div ref="container" class="w-full" :style="{ height: height || '260px' }"></div>
</template>
