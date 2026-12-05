<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import type { SessionDetail, Trace } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const route = useRoute()
const router = useRouter()
const mascot = useMascotStore()

const detail = ref<SessionDetail | null>(null)
const loading = ref(false)
const evalRunning = ref(false)
const toastMsg = ref('')
const errorMsg = ref('')
const copiedKey = ref('')
const expandedSpans = ref<Record<string, boolean>>({})
let copyTimer: number | undefined

const maxTurnTokens = computed(() => {
  const turns = detail.value?.turns || []
  return Math.max(1, ...turns.map((t) => t.total_tokens || 0))
})

const maxTurnLatency = computed(() => {
  const turns = detail.value?.turns || []
  return Math.max(1, ...turns.map((t) => t.total_latency_ms || 0))
})

const sortedToolUsage = computed(() => {
  const entries = Object.entries(detail.value?.tool_usage || {})
  return entries.sort((a, b) => b[1] - a[1])
})

async function copyText(key: string, value: string, label: string) {
  let ok = false
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(value)
      ok = true
    }
  } catch {
    ok = false
  }
  if (!ok) {
    const el = document.createElement('textarea')
    el.value = value
    el.setAttribute('readonly', '')
    el.style.position = 'fixed'
    el.style.opacity = '0'
    document.body.appendChild(el)
    el.select()
    try {
      ok = document.execCommand('copy')
    } finally {
      document.body.removeChild(el)
    }
  }
  if (ok) {
    copiedKey.value = key
    mascot.playClick()
    mascot.setState('SUCCESS', `已复制 ${label}：${value}`, 2200)
    if (copyTimer) window.clearTimeout(copyTimer)
    copyTimer = window.setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = ''
    }, 1800)
  }
}

async function loadSession(manual = false) {
  const sid = route.params.sessionId as string
  if (!sid) return
  loading.value = true
  errorMsg.value = ''
  try {
    const res = await api.getSession(sid)
    detail.value = res
    if (manual) {
      mascot.playClick()
    }
    if (res.summary.error_count > 0) {
      mascot.setState(
        'ALERT',
        `会话共 ${res.summary.turn_count} 轮，其中 ${res.summary.error_count} 轮异常，可直接定位单轮剖析！`,
        3800,
      )
    } else {
      mascot.setState('INSPECTING', `正在分析多轮会话（共 ${res.summary.turn_count} 轮，累计 ${res.summary.total_tokens} tok）！`, 3200)
    }
  } catch (err: any) {
    errorMsg.value = err?.response?.data?.error || '无法加载该 Session 会话详情'
  } finally {
    loading.value = false
  }
}

async function evaluateWholeSession() {
  if (!detail.value || evalRunning.value) return
  evalRunning.value = true
  toastMsg.value = ''
  mascot.playClick()
  mascot.setState('JUDGING', `正在对会话全部 ${detail.value.summary.turn_count} 轮运行自动评测...`)
  try {
    const res = await api.evaluateSession(detail.value.summary.session_id)
    await loadSession(false)
    toastMsg.value = `已完成全会话 ${res.turn_count} 轮自动评测，共写入 ${res.evaluated_scores} 条得分（通过 ${res.passed_scores} 项）。`
    mascot.setState('SUCCESS', `全会话评测完成！${res.passed_scores}/${res.evaluated_scores} 项通过！`, 4000)
    setTimeout(() => (toastMsg.value = ''), 5500)
  } finally {
    evalRunning.value = false
  }
}

function turnTools(tr: Trace): string[] {
  return (tr.observations || []).filter((o) => o.type === 'TOOL').map((o) => o.name)
}

function turnErrorMsg(tr: Trace): string {
  const errObs = (tr.observations || []).find((o) => o.status === 'ERROR' && o.status_message)
  return errObs?.status_message || ''
}

function tokenDelta(idx: number): number | null {
  const turns = detail.value?.turns || []
  if (idx === 0 || !turns[idx] || !turns[idx - 1]) return null
  return (turns[idx].total_tokens || 0) - (turns[idx - 1].total_tokens || 0)
}

function fmtTime(iso: string) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

function fmtDuration(ms: number) {
  if (ms < 1000) return `${ms}ms`
  if (ms < 60000) return `${(ms / 1000).toFixed(1)}s`
  const mins = Math.floor(ms / 60000)
  const secs = Math.round((ms % 60000) / 1000)
  return `${mins}m ${secs}s`
}

function toggleSpans(traceId: string) {
  expandedSpans.value[traceId] = !expandedSpans.value[traceId]
}

watch(() => route.params.sessionId, () => void loadSession(false))
onMounted(() => void loadSession(false))
</script>

<template>
  <div class="space-y-4">
    <div v-if="errorMsg" class="pixel-card p-6 text-center space-y-3">
      <div class="text-sm font-bold text-doraRed">⚠ {{ errorMsg }}</div>
      <button @click="router.push('/traces?view=sessions')" class="pixel-btn pixel-btn-blue text-xs">← 返回会话列表</button>
    </div>

    <div v-else-if="loading && !detail" class="pixel-card p-10 text-center text-doraBlue font-bold text-sm">
      <span class="pixel-spinner mr-2 align-middle"></span>
      正在聚合多轮会话上下文与 Trace 数据...
    </div>

    <template v-else-if="detail">
      <!-- Top Session Banner -->
      <div class="pixel-card p-4 space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex items-center gap-3 min-w-0">
            <button @click="router.push('/traces?view=sessions')" class="pixel-btn text-xs py-1 px-2.5 shrink-0">← 会话列表</button>
            <div class="min-w-0">
              <div class="flex items-center gap-2 flex-wrap">
                <PixelGadgetIcon name="trace" :size="18" />
                <h1 class="font-pixel text-sm text-doraInk">多轮会话聚合分析</h1>
                <span
                  class="pixel-badge"
                  :class="detail.summary.status === 'OK' ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                >
                  {{ detail.summary.status === 'OK' ? '全轮正常' : `${detail.summary.error_count} 轮异常` }}
                </span>
                <span class="pixel-badge bg-[#EAF6FF] text-doraBlue">共 {{ detail.summary.turn_count }} 轮对话</span>
                <span v-if="detail.summary.loop_count > 0" class="pixel-badge bg-doraRed text-white">
                  ⚠ {{ detail.summary.loop_count }} 轮死循环
                </span>
              </div>
              <div class="flex items-center gap-2 flex-wrap mt-1 text-xs font-mono text-doraMuted">
                <span>Session: <b class="text-doraInk">{{ detail.summary.session_id }}</b></span>
                <button
                  type="button"
                  @click="copyText('session', detail.summary.session_id, 'Session ID')"
                  class="px-1.5 py-0.5 text-[10px] font-bold rounded border transition cursor-pointer"
                  :class="
                    copiedKey === 'session'
                      ? 'bg-[#DCFCE7] border-doraGreen text-doraGreen'
                      : 'bg-[#F8FAFC] border-doraInk/25 text-doraInk hover:bg-[#EAF6FF] hover:border-doraBlue'
                  "
                >
                  {{ copiedKey === 'session' ? '✓ 已复制' : '复制 Session ID' }}
                </button>
                <span v-if="detail.summary.agent_version">· Agent: {{ detail.summary.agent_version }}</span>
                <span>· 跨度: {{ fmtDuration(detail.summary.duration_ms) }}</span>
              </div>
            </div>
          </div>

          <div class="flex items-center gap-2 flex-wrap">
            <button
              @click="router.push({ path: '/traces', query: { session_id: detail.summary.session_id } })"
              class="pixel-btn text-xs"
            >
              在 Trace 列表查看
            </button>
            <button @click="loadSession(true)" :disabled="loading" class="pixel-btn text-xs">
              <span v-if="loading" class="pixel-spinner"></span>
              <span>刷新</span>
            </button>
            <button @click="evaluateWholeSession" :disabled="evalRunning" class="pixel-btn pixel-btn-blue text-xs">
              <span v-if="evalRunning" class="pixel-spinner"></span>
              <span>{{ evalRunning ? '全会话评测中...' : `⚡ 批量评测全会话 (${detail.summary.turn_count} 轮)` }}</span>
            </button>
          </div>
        </div>

        <div v-if="loading || evalRunning" class="pixel-loading-bar"></div>
        <div v-if="toastMsg" class="p-2.5 bg-[#DCFCE7] border-2 border-doraGreen rounded text-xs font-bold text-doraGreen">
          ✓ {{ toastMsg }}
        </div>

        <!-- KPI Rollup Strip -->
        <div class="grid grid-cols-2 md:grid-cols-5 gap-2.5 pt-1">
          <div class="p-2.5 rounded border-2 border-doraInk/20 bg-[#F8FAFC]">
            <div class="text-[11px] text-doraMuted font-bold">对话轮次 / 异常</div>
            <div class="font-pixel text-base text-doraInk mt-0.5">
              {{ detail.summary.turn_count }} 轮
              <span v-if="detail.summary.error_count" class="text-xs text-doraRed">({{ detail.summary.error_count }} ERR)</span>
            </div>
          </div>
          <div class="p-2.5 rounded border-2 border-doraInk/20 bg-[#F8FAFC]">
            <div class="text-[11px] text-doraMuted font-bold">累计耗时 / 均轮</div>
            <div class="font-mono text-sm font-bold text-doraInk mt-0.5">
              {{ fmtDuration(detail.summary.total_latency_ms) }}
              <span class="text-[11px] text-doraMuted font-normal">/ {{ fmtDuration(detail.summary.avg_latency_ms) }}</span>
            </div>
          </div>
          <div class="p-2.5 rounded border-2 border-doraInk/20 bg-[#F8FAFC]">
            <div class="text-[11px] text-doraMuted font-bold">累计 Tokens / 成本</div>
            <div class="font-mono text-sm font-bold text-doraInk mt-0.5">
              {{ detail.summary.total_tokens.toLocaleString() }}
              <span class="text-[11px] text-[#C2410C] font-normal">(${{ detail.summary.total_cost_usd.toFixed(4) }})</span>
            </div>
          </div>
          <div class="p-2.5 rounded border-2 border-doraInk/20 bg-[#F8FAFC]">
            <div class="text-[11px] text-doraMuted font-bold">累计 Spans / 工具调用</div>
            <div class="font-mono text-sm font-bold text-doraInk mt-0.5">
              {{ detail.summary.span_count }} <span class="text-xs text-doraMuted font-normal">/ {{ detail.summary.tool_call_count }} tools</span>
            </div>
          </div>
          <div class="p-2.5 rounded border-2 border-doraInk/20 bg-[#F8FAFC]">
            <div class="text-[11px] text-doraMuted font-bold">均轮任务分 / 诊断记录</div>
            <div class="font-mono text-sm font-bold mt-0.5">
              <span v-if="detail.summary.avg_task_score != null" class="text-doraGreen">
                {{ (detail.summary.avg_task_score * 100).toFixed(0) }}%
              </span>
              <span v-else class="text-doraMuted">--</span>
              <span class="text-[11px] text-doraBlue font-normal ml-1.5">· {{ detail.diagnosis_count }} 条诊断</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Multi-turn Growth & Tool Usage Analysis -->
      <div class="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <div class="lg:col-span-7 pixel-card p-4 space-y-2.5">
          <div class="flex items-center justify-between">
            <span class="font-pixel text-xs text-doraInk">📈 逐轮 Token 上下文增长 & 耗时对比</span>
            <span class="text-[11px] text-doraMuted">快速识别上下文膨胀或单轮超时拐点</span>
          </div>
          <div class="space-y-2">
            <div v-for="(tr, idx) in detail.turns" :key="tr.id" class="grid grid-cols-12 items-center gap-2 text-xs">
              <div class="col-span-2 font-mono font-bold flex items-center gap-1">
                <span>Turn {{ idx + 1 }}</span>
                <span v-if="tr.status === 'ERROR'" class="text-doraRed">●</span>
              </div>
              <div class="col-span-5">
                <div class="h-4 bg-[#EAF6FF] border border-doraInk/25 rounded overflow-hidden relative">
                  <div
                    class="h-full transition-all"
                    :class="tr.status === 'ERROR' ? 'bg-doraRed/80' : 'bg-doraBlue'"
                    :style="{ width: `${Math.max(4, Math.round(((tr.total_tokens || 0) / maxTurnTokens) * 100))}%` }"
                  ></div>
                  <span class="absolute inset-0 px-1.5 flex items-center justify-between text-[10px] font-mono text-doraInk font-bold">
                    <span>{{ (tr.total_tokens || 0).toLocaleString() }} tok</span>
                  </span>
                </div>
              </div>
              <div class="col-span-5">
                <div class="h-4 bg-[#FFFBEB] border border-doraInk/25 rounded overflow-hidden relative">
                  <div
                    class="h-full bg-[#F59E0B]/70 transition-all"
                    :style="{ width: `${Math.max(4, Math.round(((tr.total_latency_ms || 0) / maxTurnLatency) * 100))}%` }"
                  ></div>
                  <span class="absolute inset-0 px-1.5 flex items-center justify-between text-[10px] font-mono text-doraInk font-bold">
                    <span>{{ tr.total_latency_ms }} ms</span>
                  </span>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="lg:col-span-5 pixel-card p-4 space-y-2.5">
          <div class="flex items-center justify-between">
            <span class="font-pixel text-xs text-doraInk">🧰 全会话工具调用频次分布</span>
            <span class="text-[11px] text-doraMuted">跨轮次聚合统计</span>
          </div>
          <div v-if="sortedToolUsage.length" class="flex flex-wrap gap-2">
            <span
              v-for="[toolName, cnt] in sortedToolUsage"
              :key="toolName"
              class="px-2.5 py-1 rounded border-2 border-doraInk/25 bg-[#F8FAFC] text-xs font-mono flex items-center gap-1.5"
            >
              <span class="font-bold text-doraInk">{{ toolName }}</span>
              <span class="pixel-badge bg-doraBlue text-white">×{{ cnt }}</span>
            </span>
          </div>
          <p v-else class="text-xs text-doraMuted py-3">该会话所有轮次均未调用外部 TOOL。</p>
          <div class="text-[11px] text-doraMuted pt-2 border-t border-doraInk/15 font-mono">
            开始时间：{{ fmtTime(detail.summary.started_at) }} · 结束时间：{{ fmtTime(detail.summary.ended_at) }}
          </div>
        </div>
      </div>

      <!-- Chronological Multi-Turn Conversation Timeline -->
      <div class="space-y-3">
        <div class="flex items-center justify-between">
          <h2 class="font-pixel text-sm text-doraInk">💬 多轮对话时间轴（按时间正序 Turn 1 → Turn {{ detail.turns.length }}）</h2>
          <span class="text-xs text-doraMuted">点击任意轮次「剖析 Trace」查看完整 Waterfall / DAG / 调用日志与异常诊断</span>
        </div>

        <div
          v-for="(tr, idx) in detail.turns"
          :key="tr.id"
          class="pixel-card p-4 space-y-3"
          :class="tr.status === 'ERROR' ? 'border-doraRed bg-[#FFFDFB]' : ''"
        >
          <!-- Turn Header -->
          <div class="flex flex-wrap items-center justify-between gap-2 border-b-2 border-doraInk/15 pb-2.5">
            <div class="flex items-center gap-2 flex-wrap">
              <span class="pixel-badge bg-doraInk text-white">Turn #{{ idx + 1 }}</span>
              <span
                class="pixel-badge"
                :class="tr.status === 'OK' ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
              >
                {{ tr.status }}
              </span>
              <span v-if="tr.has_loop" class="pixel-badge bg-doraRed text-white">LOOP!</span>
              <span class="font-mono text-xs text-doraInk font-bold">{{ tr.id }}</span>
              <button
                type="button"
                @click="copyText(tr.id, tr.id, 'Trace ID')"
                class="px-1.5 py-0.5 text-[10px] font-bold rounded border transition cursor-pointer"
                :class="
                  copiedKey === tr.id
                    ? 'bg-[#DCFCE7] border-doraGreen text-doraGreen'
                    : 'bg-[#F8FAFC] border-doraInk/25 text-doraInk hover:bg-[#EAF6FF] hover:border-doraBlue'
                "
              >
                {{ copiedKey === tr.id ? '✓ 已复制' : '复制 ID' }}
              </button>
              <span class="text-[11px] font-mono text-doraMuted">{{ fmtTime(tr.started_at) }}</span>
              <span v-if="tr.metadata?.['folio.turn_id']" class="text-[10px] font-mono text-doraMuted">
                turn_id: {{ tr.metadata['folio.turn_id'] }}
              </span>
            </div>

            <div class="flex items-center gap-2 flex-wrap text-xs font-mono">
              <span>{{ tr.total_latency_ms }}ms</span>
              <span>· {{ tr.total_tokens.toLocaleString() }} tok</span>
              <span
                v-if="tokenDelta(idx) !== null"
                class="text-[11px] font-bold"
                :class="(tokenDelta(idx) || 0) > 0 ? 'text-[#C2410C]' : 'text-doraGreen'"
                title="较上一轮 Token 变化量"
              >
                ({{ (tokenDelta(idx) || 0) >= 0 ? '+' : '' }}{{ tokenDelta(idx) }})
              </span>
              <span class="text-[#C2410C]">· ${{ tr.total_cost_usd.toFixed(4) }}</span>
              <button
                @click="router.push(`/traces/${tr.id}`)"
                class="pixel-btn text-xs py-1 px-2.5 ml-1"
                :class="tr.status === 'ERROR' ? 'pixel-btn-red' : 'pixel-btn-blue'"
              >
                {{ tr.status === 'ERROR' ? '🩺 剖析 / 诊断 →' : '🔍 剖析本轮 Trace →' }}
              </button>
            </div>
          </div>

          <!-- User & Agent Dialogue Bubbles -->
          <div class="grid grid-cols-1 lg:grid-cols-2 gap-3">
            <div class="p-3 rounded border-2 border-doraBlue/35 bg-[#F0F9FF] space-y-1">
              <div class="text-[11px] font-bold text-doraBlue">👤 用户输入 (Input)</div>
              <div class="text-xs text-doraInk whitespace-pre-wrap break-words max-h-52 overflow-auto leading-relaxed">
                {{ tr.input || '(empty)' }}
              </div>
            </div>

            <div
              class="p-3 rounded border-2 space-y-1"
              :class="tr.status === 'ERROR' ? 'border-doraRed/50 bg-[#FEF2F2]' : 'border-doraInk/20 bg-[#FFFDF7]'"
            >
              <div class="text-[11px] font-bold" :class="tr.status === 'ERROR' ? 'text-doraRed' : 'text-doraInk'">
                🤖 Agent 回复 (Output)
              </div>
              <div v-if="tr.status === 'ERROR' && turnErrorMsg(tr)" class="text-xs font-bold text-doraRed mb-1">
                ⚠ {{ turnErrorMsg(tr) }}
              </div>
              <div class="text-xs text-doraInk whitespace-pre-wrap break-words max-h-52 overflow-auto leading-relaxed">
                {{ tr.output || '(empty)' }}
              </div>
            </div>
          </div>

          <!-- Tools, Scores & Collapsible Spans Footer -->
          <div class="flex flex-wrap items-center justify-between gap-2 pt-1 text-xs">
            <div class="flex items-center gap-1.5 flex-wrap">
              <span class="text-[11px] font-bold text-doraMuted">工具轨迹:</span>
              <span
                v-for="(tn, tidx) in turnTools(tr)"
                :key="tidx"
                class="px-2 py-0.5 rounded bg-[#EAF6FF] border border-doraInk/25 font-mono text-[11px]"
              >
                {{ tidx + 1 }}. {{ tn }}
              </span>
              <span v-if="!turnTools(tr).length" class="text-[11px] text-doraMuted">无工具调用</span>

              <template v-if="tr.scores?.length">
                <span class="text-doraMuted mx-1">|</span>
                <span
                  v-for="sc in tr.scores.slice(0, 4)"
                  :key="sc.id"
                  class="pixel-badge"
                  :class="sc.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                  :title="sc.reasoning"
                >
                  {{ sc.name }}: {{ (sc.value_numeric * 100).toFixed(0) }}%
                </span>
              </template>
            </div>

            <button
              v-if="tr.observations?.length"
              @click="toggleSpans(tr.id)"
              class="text-xs font-bold text-doraBlue hover:underline"
            >
              {{ expandedSpans[tr.id] ? '收起步骤明细 ▴' : `展开 ${tr.observations.length} 个步骤明细 ▾` }}
            </button>
          </div>

          <!-- Collapsible Compact Span List -->
          <div v-if="expandedSpans[tr.id] && tr.observations?.length" class="p-2.5 rounded bg-[#F8FAFC] border border-doraInk/20 space-y-1">
            <div
              v-for="(obs, oidx) in tr.observations"
              :key="obs.id"
              class="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono px-2 py-1 rounded bg-white border"
              :class="obs.status === 'ERROR' ? 'border-doraRed/60 bg-[#FEF2F2]' : 'border-doraInk/15'"
            >
              <div class="flex items-center gap-1.5 min-w-0">
                <span class="text-doraMuted">{{ oidx + 1 }}.</span>
                <span class="pixel-badge bg-[#EAF6FF] text-doraBlue">{{ obs.type }}</span>
                <span class="font-bold text-doraInk truncate">{{ obs.name }}</span>
                <span v-if="obs.status === 'ERROR'" class="text-doraRed font-bold">ERR</span>
                <span v-if="obs.status_message" class="text-doraRed truncate max-w-[300px]">— {{ obs.status_message }}</span>
              </div>
              <div class="text-doraMuted shrink-0">
                {{ obs.latency_ms }}ms
                <span v-if="obs.input_tokens || obs.output_tokens"> · {{ obs.input_tokens }}/{{ obs.output_tokens }} tok</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
