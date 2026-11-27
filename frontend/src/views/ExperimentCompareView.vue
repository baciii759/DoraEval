<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import type { Experiment, ExperimentCompareResult, GateCheckResult } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const route = useRoute()
const router = useRouter()
const mascot = useMascotStore()

const experiments = ref<Experiment[]>([])
const baseId = ref('')
const candId = ref('')
const diffResult = ref<ExperimentCompareResult | null>(null)
const filterStatus = ref<'ALL' | 'IMPROVED' | 'REGRESSED'>('ALL')
const gateResult = ref<GateCheckResult | null>(null)

async function init() {
  experiments.value = await api.listExperiments()
  const idsParam = (route.query.ids as string) || ''
  const parts = idsParam.split(',').filter(Boolean)
  if (parts.length >= 2) {
    baseId.value = parts[0]
    candId.value = parts[1]
  } else if (experiments.value.length >= 2) {
    const v1 = experiments.value.find((e) => e.id === 'exp_baseline_v1')
    const v2 = experiments.value.find((e) => e.id === 'exp_candidate_v2')
    baseId.value = v1?.id || experiments.value[1].id
    candId.value = v2?.id || experiments.value[0].id
  }
  await runCompare()
}

async function runCompare() {
  if (!baseId.value || !candId.value) return
  gateResult.value = null
  diffResult.value = await api.compareExperiments(baseId.value, candId.value)
  if (diffResult.value.regressed_count > 0) {
    mascot.setState('ALERT', `横向 Diff 发现 ${diffResult.value.regressed_count} 条退化样本，请重点排查！`)
  } else {
    mascot.setState(
      'SUCCESS',
      `对比完成！共提升 ${diffResult.value.improved_count} 条样本，无退化项！`,
      4000,
    )
  }
}

async function runGateCheck() {
  if (!candId.value) return
  gateResult.value = await api.gateCheck(candId.value, [
    { metric: 'pass_at_1', operator: '>=', value: 0.8 },
    { metric: 'pass_power_k', operator: '>=', value: 0.65 },
    { metric: 'loop_detection', operator: '>=', value: 0.95 },
    { metric: 'pii_guard', operator: '>=', value: 1.0 },
  ])
  mascot.setState(
    gateResult.value.passed ? 'SUCCESS' : 'ALERT',
    gateResult.value.summary,
    4500,
  )
}

const filteredDiffs = computed(() => {
  const list = diffResult.value?.item_diffs || []
  if (filterStatus.value === 'ALL') return list
  return list.filter((i) => i.diff_status === filterStatus.value)
})

function fmtMetric(metric: string, val: number) {
  if (metric === 'avg_latency_ms') return `${Math.round(val)}ms`
  if (metric === 'cpst_usd') return `$${val.toFixed(4)}`
  return `${(val * 100).toFixed(1)}%`
}

function fmtDelta(metric: string, val: number) {
  const sign = val > 0 ? '+' : ''
  if (metric === 'avg_latency_ms') return `${sign}${Math.round(val)}ms`
  if (metric === 'cpst_usd') return `${sign}$${val.toFixed(4)}`
  return `${sign}${(val * 100).toFixed(1)}%`
}

onMounted(init)
</script>

<template>
  <div class="space-y-5">
    <!-- Top Selector Bar -->
    <div class="pixel-card p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2">
        <button @click="router.push('/experiments')" class="pixel-btn text-xs py-1 px-2.5">← 返回</button>
        <div>
          <h1 class="font-pixel text-base text-doraInk">Experiment Side-by-Side Diff Matrix</h1>
          <p class="text-xs text-doraMuted">Braintrust 风格多实验横向对比 · 逐样本高亮 Improvement / Regression</p>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <select v-model="baseId" @change="runCompare" class="pixel-select text-xs">
          <option v-for="e in experiments" :key="e.id" :value="e.id">Baseline: {{ e.name }}</option>
        </select>
        <span class="font-pixel text-xs text-doraPink">VS</span>
        <select v-model="candId" @change="runCompare" class="pixel-select text-xs">
          <option v-for="e in experiments" :key="e.id" :value="e.id">Candidate: {{ e.name }}</option>
        </select>
        <button @click="runGateCheck" class="pixel-btn pixel-btn-gold text-xs">
          <PixelGadgetIcon name="shield" :size="15" />
          CI/CD 发布门禁校验
        </button>
      </div>
    </div>

    <!-- CI/CD Gate Result Stamp -->
    <div
      v-if="gateResult"
      class="pixel-card p-4 space-y-2"
      :class="gateResult.passed ? 'bg-[#DCFCE7]' : 'bg-[#FEE2E2]'"
    >
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div class="font-pixel text-sm flex items-center gap-2">
          <PixelGadgetIcon :name="gateResult.passed ? 'dorayaki' : 'alert'" :size="20" />
          <span>{{ gateResult.passed ? 'STAGE CLEAR! CI GATE PASSED' : 'BLOCKED! CI GATE FAILED' }}</span>
        </div>
        <span class="text-xs font-bold">{{ gateResult.summary }}</span>
      </div>
      <div class="grid grid-cols-2 md:grid-cols-4 gap-2">
        <div
          v-for="(r, idx) in gateResult.results"
          :key="idx"
          class="p-2 bg-white border-2 border-doraInk rounded text-xs flex items-center justify-between"
        >
          <div>
            <div class="font-pixel text-[10px]">{{ r.rule.metric }}</div>
            <div class="font-mono text-[11px]">实际 {{ r.actual }} (要求 {{ r.rule.operator }} {{ r.rule.value }})</div>
          </div>
          <span class="pixel-badge" :class="r.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'">
            {{ r.passed ? 'OK' : 'FAIL' }}
          </span>
        </div>
      </div>
    </div>

    <template v-if="diffResult">
      <!-- Metric Deltas Grid -->
      <div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-3">
        <div v-for="md in diffResult.metric_deltas" :key="md.metric" class="pixel-card-sm p-3">
          <div class="font-pixel text-[10px] text-doraMuted uppercase truncate">{{ md.metric }}</div>
          <div class="flex items-baseline justify-between mt-1">
            <span class="font-pixel text-lg text-doraInk">{{ fmtMetric(md.metric, md.candidate) }}</span>
            <span
              class="pixel-badge"
              :class="
                md.status === 'IMPROVED'
                  ? 'bg-[#DCFCE7] text-doraGreen'
                  : md.status === 'REGRESSED'
                    ? 'bg-[#FEE2E2] text-doraRed'
                    : 'bg-gray-100 text-doraMuted'
              "
            >
              {{ md.status === 'IMPROVED' ? '▲' : md.status === 'REGRESSED' ? '▼' : '•' }}
              {{ fmtDelta(md.metric, md.delta) }}
            </span>
          </div>
          <div class="text-[10px] font-mono text-doraMuted mt-1">
            Base: {{ fmtMetric(md.metric, md.baseline) }}
          </div>
        </div>
      </div>

      <!-- Diff Filter Strip -->
      <div class="flex items-center justify-between flex-wrap gap-2">
        <div class="flex items-center gap-2">
          <button @click="filterStatus = 'ALL'" class="pixel-btn text-xs" :class="filterStatus === 'ALL' ? 'pixel-btn-blue' : ''">
            全部样本 ({{ diffResult.item_diffs?.length || 0 }})
          </button>
          <button
            @click="filterStatus = 'IMPROVED'"
            class="pixel-btn text-xs"
            :class="filterStatus === 'IMPROVED' ? 'pixel-btn-green' : ''"
          >
            🟢 提升 Improved ({{ diffResult.improved_count }})
          </button>
          <button
            @click="filterStatus = 'REGRESSED'"
            class="pixel-btn text-xs"
            :class="filterStatus === 'REGRESSED' ? 'pixel-btn-red' : ''"
          >
            🔴 退化 Regressed ({{ diffResult.regressed_count }})
          </button>
        </div>
        <div class="text-xs text-doraMuted font-mono">
          点击每行右侧按钮可分别下钻 Baseline / Candidate Trace DAG
        </div>
      </div>

      <!-- Item-by-Item Side-by-Side Diff Table -->
      <div class="pixel-card overflow-hidden">
        <div class="overflow-x-auto">
          <table class="pixel-table">
            <thead>
              <tr>
                <th>样本与变化状态</th>
                <th>Baseline ({{ diffResult.baseline.target_name }})</th>
                <th>Candidate ({{ diffResult.candidate.target_name }})</th>
                <th>链路对比</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in filteredDiffs" :key="item.dataset_item_id">
                <td class="max-w-[220px]">
                  <div class="flex items-center gap-1.5 mb-1">
                    <span class="font-mono text-[10px] text-doraMuted">{{ item.dataset_item_id }}</span>
                    <span
                      class="pixel-badge"
                      :class="
                        item.diff_status === 'IMPROVED'
                          ? 'bg-[#DCFCE7] text-doraGreen'
                          : item.diff_status === 'REGRESSED'
                            ? 'bg-[#FEE2E2] text-doraRed'
                            : 'bg-gray-100 text-doraMuted'
                      "
                    >
                      {{ item.diff_status }}
                    </span>
                  </div>
                  <div class="text-xs font-bold text-doraInk">{{ item.input_preview }}</div>
                </td>

                <td class="max-w-[280px]">
                  <div class="flex items-center gap-1.5 mb-1">
                    <span
                      class="pixel-badge"
                      :class="item.baseline_passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                    >
                      PassRate {{ (item.baseline_pass_rate * 100).toFixed(0) }}%
                    </span>
                    <span class="font-mono text-[10px] text-doraMuted">{{ item.baseline_latency_ms }}ms</span>
                  </div>
                  <p class="text-xs text-doraMuted line-clamp-3">{{ item.baseline_output }}</p>
                </td>

                <td class="max-w-[280px]">
                  <div class="flex items-center gap-1.5 mb-1">
                    <span
                      class="pixel-badge"
                      :class="item.candidate_passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                    >
                      PassRate {{ (item.candidate_pass_rate * 100).toFixed(0) }}%
                    </span>
                    <span class="font-mono text-[10px] text-doraMuted">{{ item.candidate_latency_ms }}ms</span>
                  </div>
                  <p class="text-xs text-doraInk font-medium line-clamp-3">{{ item.candidate_output }}</p>
                </td>

                <td class="whitespace-nowrap">
                  <div class="flex flex-col gap-1.5">
                    <button
                      v-if="item.baseline_trace_id"
                      @click="router.push(`/traces/${item.baseline_trace_id}`)"
                      class="pixel-btn text-[10px] py-1 px-2"
                    >
                      Base Trace →
                    </button>
                    <button
                      v-if="item.candidate_trace_id"
                      @click="router.push(`/traces/${item.candidate_trace_id}`)"
                      class="pixel-btn pixel-btn-blue text-[10px] py-1 px-2"
                    >
                      Cand Trace →
                    </button>
                  </div>
                </td>
              </tr>
              <tr v-if="filteredDiffs.length === 0">
                <td colspan="4" class="text-center py-8 text-doraMuted">当前筛选条件下无样本</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </template>
  </div>
</template>
