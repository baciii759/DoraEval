<script setup lang="ts">
import { computed } from 'vue'
import type { Observation } from '../api/types'

const props = defineProps<{
  observations: Observation[]
  selectedId?: string
}>()

const emit = defineEmits<{
  (e: 'select', obs: Observation): void
}>()

const spanMeta = computed(() => {
  if (!props.observations.length) return { minMs: 0, totalMs: 1, rows: [] as Array<{ obs: Observation; depth: number; leftPct: number; widthPct: number }> }
  const sorted = [...props.observations].sort(
    (a, b) => new Date(a.start_time).getTime() - new Date(b.start_time).getTime(),
  )
  const minMs = Math.min(...sorted.map((o) => new Date(o.start_time).getTime()))
  const maxMs = Math.max(...sorted.map((o) => new Date(o.end_time).getTime()))
  const totalMs = Math.max(1, maxMs - minMs)

  const idDepth = new Map<string, number>()
  const rows = sorted.map((o) => {
    let depth = 0
    if (o.parent_observation_id && idDepth.has(o.parent_observation_id)) {
      depth = (idDepth.get(o.parent_observation_id) || 0) + 1
    } else if (o.parent_observation_id) {
      depth = 1
    }
    idDepth.set(o.id, depth)
    const s = new Date(o.start_time).getTime()
    const e = new Date(o.end_time).getTime()
    const leftPct = Math.max(0, Math.min(96, ((s - minMs) / totalMs) * 100))
    const widthPct = Math.max(4, Math.min(100 - leftPct, ((Math.max(e - s, o.latency_ms)) / totalMs) * 100))
    return { obs: o, depth, leftPct, widthPct }
  })
  return { minMs, totalMs, rows }
})

function typeColor(type: string) {
  switch (type) {
    case 'AGENT':
      return { bg: '#009EE3', text: '#FFFFFF' }
    case 'PLAN':
      return { bg: '#F59E0B', text: '#1D2B53' }
    case 'LLM':
      return { bg: '#7C3AED', text: '#FFFFFF' }
    case 'TOOL':
      return { bg: '#10B981', text: '#FFFFFF' }
    case 'RETRIEVER':
      return { bg: '#0EA5E9', text: '#FFFFFF' }
    case 'GUARDRAIL':
      return { bg: '#E63946', text: '#FFFFFF' }
    default:
      return { bg: '#64748B', text: '#FFFFFF' }
  }
}
</script>

<template>
  <div class="space-y-2">
    <div class="flex items-center justify-between text-xs font-pixel text-doraMuted pb-1 border-b-2 border-doraInk/20">
      <span>SPAN 树形链路 (点击节点查看详情)</span>
      <span>总跨度: {{ spanMeta.totalMs }} ms</span>
    </div>

    <div
      v-for="row in spanMeta.rows"
      :key="row.obs.id"
      @click="emit('select', row.obs)"
      class="group grid grid-cols-12 items-center gap-2 p-2 rounded border-2 cursor-pointer transition-all"
      :class="[
        selectedId === row.obs.id
          ? 'bg-[#E0F4FF] border-doraInk shadow-[2px_2px_0_#1D2B53]'
          : 'bg-white border-transparent hover:border-doraInk/50 hover:bg-[#F5FBFF]',
      ]"
    >
      <!-- Left: Tree Label -->
      <div class="col-span-6 flex items-center gap-1.5 min-w-0" :style="{ paddingLeft: `${row.depth * 16}px` }">
        <span v-if="row.depth > 0" class="text-doraMuted font-mono text-xs">└─</span>
        <span
          class="pixel-badge shrink-0"
          :style="{ backgroundColor: typeColor(row.obs.type).bg, color: typeColor(row.obs.type).text }"
        >
          {{ row.obs.type }}
        </span>
        <span class="font-semibold text-xs truncate text-doraInk" :title="row.obs.name">
          {{ row.obs.name }}
        </span>
        <span
          v-if="row.obs.status === 'ERROR'"
          class="pixel-badge bg-doraRed text-white shrink-0"
        >
          ERR
        </span>
      </div>

      <!-- Middle: Pixel Waterfall Bar -->
      <div class="col-span-4 relative h-6 bg-[#EAF6FF] border-2 border-doraInk/30 rounded-sm overflow-hidden">
        <div
          class="absolute top-0.5 bottom-0.5 border-2 border-doraInk"
          :style="{
            left: `${row.leftPct}%`,
            width: `${row.widthPct}%`,
            backgroundColor: row.obs.status === 'ERROR' ? '#E63946' : typeColor(row.obs.type).bg,
          }"
        ></div>
      </div>

      <!-- Right: Metrics -->
      <div class="col-span-2 text-right font-mono text-[11px] leading-tight">
        <div class="font-bold text-doraInk">{{ row.obs.latency_ms }} ms</div>
        <div v-if="row.obs.input_tokens + row.obs.output_tokens > 0" class="text-doraMuted">
          {{ row.obs.input_tokens + row.obs.output_tokens }} tok
        </div>
      </div>
    </div>
  </div>
</template>
