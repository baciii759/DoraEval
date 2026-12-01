<script setup lang="ts">
import { computed } from 'vue'
import type { Score } from '../api/types'
const props = defineProps<{score: Score}>()
const outcome = computed(() => {
  if (props.score.outcome) return props.score.outcome
  if (props.score.value_string === 'UNKNOWN') return 'UNKNOWN'
  if (['UNCONFIGURED', 'ERROR'].includes(props.score.value_string || '')) return 'ERROR'
  return props.score.passed ? 'PASS' : 'FAIL'
})
</script>

<template>
  <span class="pixel-badge" :title="score.reasoning" :class="outcome === 'PASS' ? 'bg-green-50 text-green-800' : outcome === 'FAIL' ? 'bg-red-50 text-red-800' : 'bg-amber-50 text-amber-900'">
    <template v-if="outcome === 'PASS' || outcome === 'FAIL'">{{ (score.value_numeric * 100).toFixed(1) }}% · {{ outcome }}</template>
    <template v-else>{{ outcome === 'UNKNOWN' ? '证据不足' : '评测出错' }}</template>
  </span>
</template>
