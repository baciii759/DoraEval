<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { FailureModeStat, OverviewMetrics, ParetoPoint, TrendPoint } from '../api/types'
import EChartsBox from '../components/EChartsBox.vue'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const mascot = useMascotStore()

const overview = ref<OverviewMetrics | null>(null)
const trends = ref<TrendPoint[]>([])
const pareto = ref<ParetoPoint[]>([])
const failureModes = ref<FailureModeStat[]>([])
const loading = ref(false)
const lastRefreshed = ref('')

async function loadAll(manual = false) {
  if (loading.value) return
  loading.value = true
  const t0 = Date.now()
  if (manual) {
    mascot.playClick()
    mascot.setState('FLYING', '竹蜻蜓起飞，正在刷新总览看板指标...')
  }
  try {
    const [ov, tr, pa, fm] = await Promise.all([
      api.getOverview(),
      api.getTrends(),
      api.getPareto(),
      api.getFailureModes(),
    ])
    const elapsed = Date.now() - t0
    if (manual && elapsed < 280) {
      await new Promise((r) => setTimeout(r, 280 - elapsed))
    }
    overview.value = ov
    trends.value = Array.isArray(tr) ? tr : []
    pareto.value = Array.isArray(pa) ? pa : []
    failureModes.value = Array.isArray(fm?.items) ? fm.items : []
    lastRefreshed.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
    if (ov.total_traces === 0) {
      mascot.setState('IDLE', '暂无上报数据，请通过 OTLP / Batch API 上报或注册真实 Agent 发起实验！')
    } else if (ov.loop_traces > 0) {
      mascot.setState('IDLE', `共监控 ${ov.total_traces} 条 Trace，发现 ${ov.loop_traces} 条死循环待排查！`)
    } else {
      mascot.setState('SUCCESS', '所有 Agent 指标表现优异，系统稳定运行中！', 3000)
    }
  } finally {
    loading.value = false
  }
}

onMounted(() => loadAll(false))

const trendOption = computed(() => {
  const labels = trends.value.map((t) => t.label)
  return {
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#FFFDF7',
      borderColor: '#1D2B53',
      borderWidth: 3,
      textStyle: { color: '#1D2B53', fontFamily: 'JetBrains Mono', fontSize: 12 },
      extraCssText: 'box-shadow: 4px 4px 0 #1D2B53; border-radius: 2px;',
    },
    legend: {
      top: 0,
      right: 6,
      textStyle: { color: '#162447', fontFamily: 'Inter, PingFang SC, sans-serif', fontWeight: 'bold', fontSize: 12 },
      icon: 'rect',
    },
    grid: { left: 42, right: 46, top: 38, bottom: 28 },
    xAxis: {
      type: 'category',
      data: labels,
      axisLine: { lineStyle: { color: '#1D2B53', width: 2 } },
      axisLabel: { color: '#162447', fontFamily: 'JetBrains Mono, monospace', fontWeight: 'bold', fontSize: 11 },
    },
    yAxis: [
      {
        type: 'value',
        name: 'Quality %',
        min: 0,
        max: 100,
        axisLine: { show: true, lineStyle: { color: '#1D2B53', width: 2 } },
        splitLine: { lineStyle: { type: 'dashed', color: '#CBE5F6' } },
        axisLabel: { color: '#1D2B53', fontFamily: 'JetBrains Mono' },
      },
      {
        type: 'value',
        name: 'Latency (s)',
        axisLine: { show: true, lineStyle: { color: '#1D2B53', width: 2 } },
        splitLine: { show: false },
        axisLabel: { color: '#5B6E96', fontFamily: 'JetBrains Mono' },
      },
    ],
    series: [
      {
        name: 'Quality',
        type: 'bar',
        barWidth: 26,
        data: trends.value.map((t) => +(t.avg_quality * 100).toFixed(1)),
        itemStyle: { color: '#009EE3', borderColor: '#1D2B53', borderWidth: 2 },
      },
      {
        name: 'Latency(s)',
        type: 'line',
        yAxisIndex: 1,
        step: 'middle',
        symbol: 'rect',
        symbolSize: 8,
        data: trends.value.map((t) => +(t.avg_latency_ms / 1000).toFixed(2)),
        lineStyle: { color: '#FFD400', width: 3 },
        itemStyle: { color: '#FFD400', borderColor: '#1D2B53', borderWidth: 2 },
      },
      {
        name: 'Cost(¢)',
        type: 'line',
        step: 'middle',
        symbol: 'rect',
        symbolSize: 8,
        data: trends.value.map((t) => +(t.total_cost_usd * 1000).toFixed(1)),
        lineStyle: { color: '#E63946', width: 3 },
        itemStyle: { color: '#E63946', borderColor: '#1D2B53', borderWidth: 2 },
      },
    ],
  }
})

const radarOption = computed(() => {
  const rm = overview.value?.radar_metrics || {}
  const vals = [
    +(100 * (rm.task_completion || 0)).toFixed(1),
    +(100 * (rm.trajectory_match || 0)).toFixed(1),
    +(100 * (rm.tool_selection_f1 || 0)).toFixed(1),
    +(100 * (rm.faithfulness || 0)).toFixed(1),
    +(100 * (rm.policy_compliance || 0)).toFixed(1),
    +(100 * (rm.step_efficiency || 0)).toFixed(1),
  ]
  return {
    tooltip: {
      backgroundColor: '#FFFDF7',
      borderColor: '#1D2B53',
      borderWidth: 2,
      textStyle: { color: '#1D2B53', fontFamily: 'JetBrains Mono', fontSize: 12 },
    },
    radar: {
      radius: '64%',
      indicator: [
        { name: 'Task Comp', max: 100 },
        { name: 'Trajectory', max: 100 },
        { name: 'Tool F1', max: 100 },
        { name: 'Faithful', max: 100 },
        { name: 'Policy', max: 100 },
        { name: 'Efficiency', max: 100 },
      ],
      axisName: { color: '#162447', fontFamily: 'Inter, PingFang SC, sans-serif', fontWeight: 'bold', fontSize: 11 },
      splitLine: { lineStyle: { color: '#94A3B8', type: 'dashed' } },
      axisLine: { lineStyle: { color: '#94A3B8' } },
      splitArea: { areaStyle: { color: ['#FFFFFF', '#EAF6FF'] } },
    },
    series: [
      {
        type: 'radar',
        data: [
          {
            value: vals,
            name: 'Current Platform Avg',
            areaStyle: { color: 'rgba(0, 158, 227, 0.35)' },
            lineStyle: { color: '#009EE3', width: 3 },
            itemStyle: { color: '#FFD400', borderColor: '#1D2B53', borderWidth: 2 },
            symbol: 'rect',
            symbolSize: 7,
          },
          {
            value: [85, 85, 85, 85, 90, 80],
            name: 'Production Gate',
            areaStyle: { color: 'rgba(255, 212, 0, 0.16)' },
            lineStyle: { color: '#FFD400', width: 2, type: 'dashed' },
            symbol: 'none',
          },
        ],
      },
    ],
  }
})

const paretoOption = computed(() => ({
  tooltip: {
    trigger: 'item',
    backgroundColor: '#FFFDF7',
    borderColor: '#1D2B53',
    borderWidth: 3,
    textStyle: { color: '#1D2B53', fontFamily: 'JetBrains Mono', fontSize: 12 },
    formatter: (p: any) => {
      const d = p.data
      return `<b>${d.name}</b><br/>Quality: ${(d.quality * 100).toFixed(1)}%<br/>pass^k: ${(d.powerK * 100).toFixed(1)}%<br/>CPST: $${d.cost.toFixed(4)}<br/>Latency: ${Math.round(d.lat)}ms`
    },
  },
  grid: { left: 54, right: 24, top: 24, bottom: 38 },
  xAxis: {
    type: 'value',
    name: 'CPST ($)',
    nameLocation: 'middle',
    nameGap: 24,
    axisLine: { lineStyle: { color: '#1D2B53', width: 2 } },
    splitLine: { lineStyle: { type: 'dashed', color: '#CBE5F6' } },
  },
  yAxis: {
    type: 'value',
    name: 'Quality %',
    min: 40,
    max: 100,
    axisLine: { lineStyle: { color: '#1D2B53', width: 2 } },
    splitLine: { lineStyle: { type: 'dashed', color: '#CBE5F6' } },
  },
  series: [
    {
      type: 'scatter',
      symbol: 'rect',
      symbolSize: 18,
      data: pareto.value.map((pt, idx) => ({
        value: [pt.avg_cost_usd, +(pt.quality_score * 100).toFixed(1)],
        name: pt.name,
        quality: pt.quality_score,
        cost: pt.avg_cost_usd,
        lat: pt.avg_latency_ms,
        powerK: pt.pass_power_k,
        itemStyle: {
          color: ['#009EE3', '#22C55E', '#FFD400', '#FF6B9D'][idx % 4],
          borderColor: '#1D2B53',
          borderWidth: 2.5,
        },
      })),
    },
  ],
}))

const failureOption = computed(() => ({
  tooltip: {
    trigger: 'axis',
    backgroundColor: '#FFFDF7',
    borderColor: '#1D2B53',
    borderWidth: 2,
  },
  grid: { left: 150, right: 26, top: 12, bottom: 24 },
  xAxis: {
    type: 'value',
    axisLine: { lineStyle: { color: '#1D2B53', width: 2 } },
    splitLine: { lineStyle: { type: 'dashed', color: '#CBE5F6' } },
  },
  yAxis: {
    type: 'category',
    data: failureModes.value.map((f) => f.label),
    axisLine: { lineStyle: { color: '#1D2B53', width: 2 } },
    axisLabel: { color: '#1D2B53', fontSize: 11, fontWeight: 600 },
  },
  series: [
    {
      type: 'bar',
      barWidth: 16,
      data: failureModes.value.map((f, i) => ({
        value: f.count,
        itemStyle: {
          color: ['#E63946', '#F59E0B', '#7C3AED', '#FF6B9D', '#009EE3'][i % 5],
          borderColor: '#1D2B53',
          borderWidth: 2,
        },
      })),
    },
  ],
}))
</script>

<template>
  <div class="space-y-5">
    <!-- Top 4 Chunky Pixel KPI Cards -->
    <div class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
      <div class="pixel-card p-4 cursor-pointer hover:-translate-y-0.5 transition" @click="router.push('/traces')">
        <div class="flex items-center justify-between text-xs font-pixel text-doraMuted mb-2">
          <span>TOTAL TRACES</span>
          <PixelGadgetIcon name="trace" :size="20" />
        </div>
        <div class="flex items-baseline justify-between">
          <span class="font-pixel text-3xl text-doraInk">{{ overview?.total_traces ?? '--' }}</span>
          <span class="pixel-badge bg-[#DCFCE7] text-doraGreen">
            P95 {{ Math.round(overview?.p95_latency_ms || 0) }}ms
          </span>
        </div>
        <div class="mt-2 text-[11px] text-doraMuted flex justify-between">
          <span>死循环告警: <b class="text-doraRed">{{ overview?.loop_traces ?? 0 }}</b></span>
          <span>错误数: <b class="text-doraRed">{{ overview?.error_traces ?? 0 }}</b></span>
        </div>
      </div>

      <div class="pixel-card p-4">
        <div class="flex items-center justify-between text-xs font-pixel text-doraMuted mb-2">
          <span>TASK COMPLETION</span>
          <PixelGadgetIcon name="star" :size="22" />
        </div>
        <div class="flex items-baseline justify-between">
          <span class="font-pixel text-3xl text-doraInk">
            {{ overview ? (overview.avg_task_completion * 100).toFixed(1) + '%' : '--' }}
          </span>
          <span class="pixel-badge bg-[#FEF3C7] text-[#B45309]">L1 OUTCOME</span>
        </div>
        <div class="mt-2 text-[11px] text-doraMuted">基于 LLM-as-a-Judge + 轨迹综合评估</div>
      </div>

      <div class="pixel-card p-4 cursor-pointer hover:-translate-y-0.5 transition" @click="router.push('/experiments')">
        <div class="flex items-center justify-between text-xs font-pixel text-doraMuted mb-2">
          <span>PASS^K STABILITY</span>
          <PixelGadgetIcon name="shield" :size="22" />
        </div>
        <div class="flex items-baseline justify-between">
          <span class="font-pixel text-3xl text-doraBlue">
            {{ overview ? (overview.latest_pass_power_k * 100).toFixed(1) + '%' : '--' }}
          </span>
          <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">连续一致率</span>
        </div>
        <div class="mt-2 text-[11px] text-doraMuted">生产无人值守 Agent 稳定性核心门槛</div>
      </div>

      <div class="pixel-card p-4">
        <div class="flex items-center justify-between text-xs font-pixel text-doraMuted mb-2">
          <span>CPST COST</span>
          <PixelGadgetIcon name="dorayaki" :size="24" />
        </div>
        <div class="flex items-baseline justify-between">
          <span class="font-pixel text-3xl text-doraInk">
            ${{ overview ? overview.cpst_usd.toFixed(4) : '0.0000' }}
          </span>
          <span class="pixel-badge bg-[#FFEDD5] text-[#C2410C]">铜锣烧能耗</span>
        </div>
        <div class="mt-2 text-[11px] text-doraMuted flex justify-between">
          <span>单次成功任务成本</span>
          <span>Tokens: {{ (overview?.total_tokens || 0).toLocaleString() }}</span>
        </div>
      </div>
    </div>

      <!-- Quick Start Banner when DB is empty -->
      <div v-if="!loading && overview && overview.total_traces === 0" class="pixel-card p-5 bg-[#FFFDF7]">
        <div class="flex flex-wrap items-center justify-between gap-2 mb-3">
          <div>
            <h2 class="font-pixel text-base text-doraInk">🚀 欢迎使用 DoraEval！当前为纯净零数据状态，3 步快速开始</h2>
            <p class="text-sm text-doraMuted mt-0.5">上报真实 Trace 或发起首场测评实验后，下方 KPI、趋势图、帕累托前沿与排行榜将自动点亮</p>
          </div>
          <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">ZERO-MOCK CLEAN MODE</span>
        </div>
        <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
          <button @click="router.push('/registry')" class="pixel-card-sm p-3.5 text-left hover:bg-[#E0F4FF] transition cursor-pointer">
            <div class="font-bold text-sm text-doraBlue mb-1">① 托管 Prompt / Skill / MCP</div>
            <p class="text-xs text-doraMuted">前往「4D Pocket」统一托管版本化 System Prompt、SKILL.md 与 MCP Server。</p>
          </button>
          <button @click="router.push('/targets')" class="pixel-card-sm p-3.5 text-left hover:bg-[#FEF3C7] transition cursor-pointer">
            <div class="font-bold text-sm text-doraInk mb-1">② 注册真实 Agent 与裁判模型</div>
            <p class="text-xs text-doraMuted">配置 OpenAI Compatible / HTTP Webhook 被测目标与 LLM-as-a-Judge API Key。</p>
          </button>
          <button @click="router.push('/datasets')" class="pixel-card-sm p-3.5 text-left hover:bg-[#DCFCE7] transition cursor-pointer">
            <div class="font-bold text-sm text-doraGreen mb-1">③ 创建测评集或接入 OTLP 上报</div>
            <p class="text-xs text-doraMuted">导入 Golden Dataset 发起多 Trial 实验，或直接向 POST /v1/traces 上报生产 Trace。</p>
          </button>
        </div>
      </div>

    <!-- Middle Row: Quality vs Cost Trend + Capability Radar & Leaderboard -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
      <div class="lg:col-span-7 pixel-card overflow-hidden">
        <div v-if="loading" class="pixel-loading-bar"></div>
        <div class="p-4">
          <div class="flex items-center justify-between mb-3 gap-2">
            <div>
              <h2 class="font-pixel text-sm text-doraInk">Quality vs Cost & Latency Trend</h2>
              <p class="text-xs text-doraMuted">质量分柱状图叠加像素阶梯延迟/成本曲线</p>
            </div>
            <div class="flex items-center gap-2">
              <span v-if="lastRefreshed" class="text-xs font-mono text-doraMuted">更新于 {{ lastRefreshed }}</span>
              <button @click="loadAll(true)" :disabled="loading" class="pixel-btn text-xs py-1 px-2.5 min-w-[90px]">
                <span v-if="loading" class="pixel-spinner"></span>
                <span>{{ loading ? '刷新中...' : '刷新数据' }}</span>
              </button>
            </div>
          </div>
          <div class="transition-opacity duration-150" :class="loading ? 'opacity-55' : ''">
            <EChartsBox :option="trendOption" height="310px" />
          </div>
        </div>
      </div>

      <div class="lg:col-span-5 space-y-5">
        <div class="pixel-card p-4">
          <h2 class="font-pixel text-sm text-doraInk mb-1">6-Layer Capability Radar</h2>
          <p class="text-xs text-doraMuted mb-2">当前 Agent 平均能力 vs 生产发布门禁基线</p>
          <EChartsBox :option="radarOption" height="230px" />
        </div>
      </div>
    </div>

    <!-- Model Leaderboard + Pareto & Failure Modes -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
      <div class="lg:col-span-6 pixel-card overflow-hidden">
        <div class="px-4 py-3 bg-[#1D2B53] text-white flex items-center justify-between">
          <span class="font-pixel text-xs flex items-center gap-2">
            <PixelGadgetIcon name="bot" :size="16" />
            Model & Agent Leaderboard
          </span>
          <button
            @click="router.push('/experiments/compare')"
            class="pixel-badge bg-doraPink text-doraInk cursor-pointer hover:brightness-105"
          >
            对比 Diff →
          </button>
        </div>
        <div class="overflow-x-auto">
          <table class="pixel-table">
            <thead>
              <tr>
                <th>Agent 版本</th>
                <th>Completion</th>
                <th>pass^3</th>
                <th>Latency</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in overview?.model_leaderboard || []" :key="row.agent_version">
                <td class="font-bold text-doraInk">{{ row.agent_version }}</td>
                <td class="font-mono font-bold">{{ (row.completion_rate * 100).toFixed(1) }}%</td>
                <td class="font-mono text-doraBlue font-bold">{{ (row.pass_power_3 * 100).toFixed(1) }}%</td>
                <td class="font-mono">{{ (row.avg_latency_ms / 1000).toFixed(2) }}s</td>
                <td>
                  <span
                    class="pixel-badge"
                    :class="row.status === 'HEALTHY' ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                  >
                    {{ row.status }}
                  </span>
                </td>
              </tr>
              <tr v-if="!loading && !(overview?.model_leaderboard?.length)">
                <td colspan="5" class="text-center text-doraMuted py-6">暂无 Agent 排行数据</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>

      <div class="lg:col-span-6 grid grid-cols-1 gap-5">
        <div class="pixel-card p-4">
          <h2 class="font-pixel text-sm text-doraInk mb-1">Cost-Quality Pareto Frontier</h2>
          <p class="text-xs text-doraMuted mb-1">越靠近左上角（低成本 × 高质量）性价比越高</p>
          <EChartsBox :option="paretoOption" height="190px" />
        </div>

        <div class="pixel-card p-4">
          <h2 class="font-pixel text-sm text-doraInk mb-1">Agent Failure Mode Root-Cause</h2>
          <p class="text-xs text-doraMuted mb-1">自动化链路归因：死循环 / 幻觉 / 工具报错 / 策略违规</p>
          <EChartsBox :option="failureOption" height="190px" />
        </div>
      </div>
    </div>
  </div>
</template>
