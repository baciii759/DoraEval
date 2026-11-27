<script setup lang="ts">
import { computed } from 'vue'
import { VueFlow, MarkerType } from '@vue-flow/core'
import { Background } from '@vue-flow/background'
import { Controls } from '@vue-flow/controls'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import type { TraceGraph } from '../api/types'

const props = defineProps<{
  graph: TraceGraph | null
  selectedId?: string
}>()

const emit = defineEmits<{
  (e: 'selectNode', nodeId: string): void
}>()

const typeColors: Record<string, string> = {
  AGENT: '#009EE3',
  PLAN: '#F59E0B',
  LLM: '#7C3AED',
  TOOL: '#10B981',
  RETRIEVER: '#0EA5E9',
  GUARDRAIL: '#E63946',
}

const nodes = computed(() => {
  if (!props.graph) return []
  return props.graph.nodes.map((n) => ({
    id: n.id,
    type: 'default',
    position: { x: n.x, y: n.y },
    data: {
      label: `[${n.type}] ${n.label}\n${n.latency_ms}ms${n.tokens ? ` · ${n.tokens} tok` : ''}`,
    },
    style: {
      background: n.is_loop || n.status === 'ERROR' ? '#FEE2E2' : '#FFFDF7',
      border: `3px solid ${n.is_loop || n.status === 'ERROR' ? '#E63946' : props.selectedId === n.id ? '#009EE3' : '#1D2B53'}`,
      boxShadow: `4px 4px 0px ${n.is_loop || n.status === 'ERROR' ? '#E63946' : '#1D2B53'}`,
      borderRadius: '4px',
      padding: '8px 12px',
      fontSize: '11px',
      fontFamily: '"JetBrains Mono", monospace',
      fontWeight: '700',
      color: '#1D2B53',
      borderTop: `6px solid ${typeColors[n.type] || '#1D2B53'}`,
      width: '215px',
      whiteSpace: 'pre-line',
    },
  }))
})

const edges = computed(() => {
  if (!props.graph) return []
  return props.graph.edges.map((e) => ({
    id: e.id,
    source: e.source,
    target: e.target,
    label: e.label,
    animated: e.animated || e.is_loop,
    markerEnd: MarkerType.ArrowClosed,
    style: {
      stroke: e.is_loop ? '#E63946' : '#1D2B53',
      strokeWidth: e.is_loop ? 3 : 2,
      strokeDasharray: e.is_loop ? '6 4' : undefined,
    },
    labelStyle: {
      fill: e.is_loop ? '#E63946' : '#1D2B53',
      fontWeight: 700,
      fontSize: 10,
      fontFamily: '"Silkscreen", monospace',
    },
    labelBgStyle: {
      fill: e.is_loop ? '#FEE2E2' : '#FFFDF7',
      stroke: '#1D2B53',
    },
  }))
})

function onNodeClick(evt: any) {
  if (evt?.node?.id) {
    emit('selectNode', evt.node.id)
  }
}
</script>

<template>
  <div class="relative w-full h-[460px] border-3 border-doraInk rounded bg-[#F0F9FF] overflow-hidden">
    <div
      v-if="graph?.has_loop"
      class="absolute top-3 left-3 z-10 pixel-badge bg-doraRed text-white shadow-[2px_2px_0_#1D2B53] animate-pixel-shake"
    >
      ⚠ LOOP DETECTED: {{ graph.loop_detail }}
    </div>
    <VueFlow
      :nodes="nodes"
      :edges="edges"
      fit-view-on-init
      @node-click="onNodeClick"
    >
      <Background pattern-color="#93C5FD" :gap="20" />
      <Controls />
    </VueFlow>
  </div>
</template>
