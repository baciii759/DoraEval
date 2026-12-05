<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import type { SessionSummary, Trace } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const route = useRoute()
const router = useRouter()
const mascot = useMascotStore()

const viewMode = ref<'traces' | 'sessions'>(route.query.view === 'sessions' ? 'sessions' : 'traces')
const traces = ref<Trace[]>([])
const sessions = ref<SessionSummary[]>([])
const total = ref(0)
const sessionTotal = ref(0)
const loading = ref(false)
const lastRefreshed = ref('')

const search = ref((route.query.search as string) || '')
const statusFilter = ref((route.query.status as string) || '')
const loopFilter = ref((route.query.has_loop as string) || '')
const sessionFilter = ref((route.query.session_id as string) || '')
const toolFilter = ref('')
const multiTurnOnly = ref(false)
const copiedKey = ref('')
let copyTimer: number | undefined

async function copyId(key: string, value: string, label: string) {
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

async function fetchTraces(manual = false) {
  if (loading.value) return
  loading.value = true
  const t0 = Date.now()
  if (manual) {
    mascot.playClick()
    mascot.setState('FLYING', '竹蜻蜓加速刷新 Trace 链路列表中...')
  }
  try {
    const params: Record<string, any> = { limit: 60 }
    if (search.value.trim()) params.search = search.value.trim()
    if (statusFilter.value) params.status = statusFilter.value
    if (loopFilter.value) params.has_loop = loopFilter.value
    if (sessionFilter.value.trim()) params.session_id = sessionFilter.value.trim()
    if (toolFilter.value.trim()) params.tool = toolFilter.value.trim()
    const res = await api.listTraces(params)
    const elapsed = Date.now() - t0
    if (manual && elapsed < 260) {
      await new Promise((r) => setTimeout(r, 260 - elapsed))
    }
    traces.value = res.items
    total.value = res.total
    lastRefreshed.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
    if (loopFilter.value === 'true') {
      mascot.setState('ALERT', `已筛选出 ${res.total} 条死循环异常 Trace，点击任意行进入 DAG 排查！`)
    } else {
      mascot.setState('INSPECTING', `共加载 ${res.total} 条 Trace 记录，点击查看瀑布流与 DAG 拓扑图！`, 3000)
    }
  } finally {
    loading.value = false
  }
}

async function fetchSessions(manual = false) {
  if (loading.value) return
  loading.value = true
  const t0 = Date.now()
  if (manual) {
    mascot.playClick()
    mascot.setState('FLYING', '正在按 Session 聚合多轮对话会话...')
  }
  try {
    const params: Record<string, any> = { limit: 60 }
    if (search.value.trim()) params.search = search.value.trim()
    if (statusFilter.value) params.status = statusFilter.value
    if (loopFilter.value) params.has_loop = loopFilter.value
    if (multiTurnOnly.value) params.min_turns = 2
    const res = await api.listSessions(params)
    const elapsed = Date.now() - t0
    if (manual && elapsed < 260) {
      await new Promise((r) => setTimeout(r, 260 - elapsed))
    }
    sessions.value = res.items || []
    sessionTotal.value = res.total
    lastRefreshed.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
    mascot.setState('INSPECTING', `已聚合 ${res.total} 个多轮会话 Session，点击可查看完整对话时间轴！`, 3000)
  } finally {
    loading.value = false
  }
}

function refreshCurrent(manual = false) {
  if (viewMode.value === 'sessions') {
    void fetchSessions(manual)
  } else {
    void fetchTraces(manual)
  }
}

function switchMode(mode: 'traces' | 'sessions') {
  if (viewMode.value === mode) return
  viewMode.value = mode
  mascot.playClick()
  refreshCurrent(false)
}

function clearSessionFilter() {
  sessionFilter.value = ''
  router.replace({ path: '/traces' })
  void fetchTraces(true)
}

watch(
  () => route.query,
  (q) => {
    if (q.view === 'sessions') viewMode.value = 'sessions'
    else if (q.view === 'traces') viewMode.value = 'traces'
    if (typeof q.search === 'string') search.value = q.search
    if (typeof q.status === 'string') statusFilter.value = q.status
    if (typeof q.has_loop === 'string') loopFilter.value = q.has_loop
    if (typeof q.session_id === 'string') {
      sessionFilter.value = q.session_id
      viewMode.value = 'traces'
    }
    refreshCurrent(false)
  },
)

onMounted(() => refreshCurrent(false))

function taskScore(tr: Trace) {
  const sc = tr.scores?.find((s) => s.name === 'task_completion' && s.source !== 'HUMAN')
  return sc ? sc.value_numeric : null
}

function fmtDuration(ms: number) {
  if (ms < 1000) return `${ms}ms`
  if (ms < 60000) return `${(ms / 1000).toFixed(1)}s`
  return `${Math.floor(ms / 60000)}m ${Math.round((ms % 60000) / 1000)}s`
}

function fmtTime(iso: string) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}
</script>

<template>
  <div class="space-y-4">
    <!-- Header & Multi-dim Filters -->
    <div class="pixel-card p-4">
      <div class="flex flex-wrap items-center justify-between gap-3 mb-3">
        <div class="flex items-center gap-2">
          <PixelGadgetIcon name="trace" :size="22" />
          <div>
            <h1 class="font-pixel text-base text-doraInk">Trace Explorer · 全链路可观测</h1>
            <p class="text-xs text-doraMuted">
              <template v-if="viewMode === 'sessions'">
                按 Session 聚合多轮对话链路，共 {{ sessionTotal }} 个会话
              </template>
              <template v-else>
                原生兼容 OTLP/HTTP (`gen_ai.*` / OpenInference)，共 {{ total }} 条链路
              </template>
            </p>
          </div>
        </div>
        <div class="flex items-center gap-2 flex-wrap">
          <!-- View Mode Toggle -->
          <div class="inline-flex rounded border-2 border-doraInk overflow-hidden bg-white">
            <button
              @click="switchMode('traces')"
              class="px-3 py-1.5 text-xs font-bold transition cursor-pointer"
              :class="viewMode === 'traces' ? 'bg-doraBlue text-white' : 'text-doraInk hover:bg-[#EAF6FF]'"
            >
              ▋ 按 Trace 列表
            </button>
            <button
              @click="switchMode('sessions')"
              class="px-3 py-1.5 text-xs font-bold border-l-2 border-doraInk transition cursor-pointer"
              :class="viewMode === 'sessions' ? 'bg-doraBlue text-white' : 'text-doraInk hover:bg-[#EAF6FF]'"
            >
              💬 按 Session 聚合
            </button>
          </div>

          <span v-if="lastRefreshed" class="text-xs font-mono text-doraMuted">更新于 {{ lastRefreshed }}</span>
          <button
            v-if="viewMode === 'sessions'"
            @click="multiTurnOnly = !multiTurnOnly; fetchSessions(true)"
            :disabled="loading"
            class="pixel-btn text-xs"
            :class="multiTurnOnly ? 'pixel-btn-gold' : ''"
          >
            {{ multiTurnOnly ? '✓ 仅看多轮 (≥2 轮)' : '仅看多轮 (≥2 轮)' }}
          </button>
          <button
            v-else
            @click="loopFilter = loopFilter === 'true' ? '' : 'true'; fetchTraces(true)"
            :disabled="loading"
            class="pixel-btn text-xs"
            :class="loopFilter === 'true' ? 'pixel-btn-red' : ''"
          >
            <PixelGadgetIcon name="alert" :size="14" />
            仅看死循环 Loop
          </button>
          <button @click="refreshCurrent(true)" :disabled="loading" class="pixel-btn pixel-btn-blue text-xs min-w-[96px]">
            <span v-if="loading" class="pixel-spinner"></span>
            <span>{{ loading ? '刷新中...' : '刷新查询' }}</span>
          </button>
        </div>
      </div>

      <!-- Active Session Filter Pill (when filtering trace list by session_id) -->
      <div
        v-if="viewMode === 'traces' && sessionFilter"
        class="mb-3 p-2.5 rounded bg-[#EAF6FF] border-2 border-doraBlue flex flex-wrap items-center justify-between gap-2 text-xs"
      >
        <div class="flex items-center gap-2 font-mono">
          <span class="font-bold text-doraInk">当前仅查看 Session 下的 Trace：</span>
          <span class="font-bold text-doraBlue">{{ sessionFilter }}</span>
        </div>
        <div class="flex items-center gap-2">
          <button
            @click="router.push(`/sessions/${encodeURIComponent(sessionFilter)}`)"
            class="pixel-btn pixel-btn-blue text-[11px] py-0.5 px-2"
          >
            打开多轮聚合分析 →
          </button>
          <button @click="clearSessionFilter" class="pixel-btn text-[11px] py-0.5 px-2">清除筛选</button>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
        <input
          v-model="search"
          @keyup.enter="refreshCurrent(true)"
          :placeholder="viewMode === 'sessions' ? '搜索 Session ID / 首轮话题 / 对话内容...' : '搜索 Trace ID / Session ID / 输入 / 输出...'"
          class="pixel-input"
        />
        <select v-model="statusFilter" @change="refreshCurrent(true)" class="pixel-select">
          <option value="">全部状态 (OK & ERROR)</option>
          <option value="OK">{{ viewMode === 'sessions' ? 'OK (全轮正常)' : 'OK (正常)' }}</option>
          <option value="ERROR">{{ viewMode === 'sessions' ? 'ERROR (含异常轮次)' : 'ERROR (异常)' }}</option>
        </select>
        <input
          v-if="viewMode === 'traces'"
          v-model="toolFilter"
          @keyup.enter="fetchTraces(true)"
          placeholder="按工具名过滤 (如 query_order)"
          class="pixel-input"
        />
        <select v-if="viewMode === 'sessions'" v-model="loopFilter" @change="fetchSessions(true)" class="pixel-select">
          <option value="">死循环筛选: 全部会话</option>
          <option value="true">仅含死循环会话</option>
          <option value="false">无死循环会话</option>
        </select>
        <select v-else v-model="loopFilter" @change="fetchTraces(true)" class="pixel-select">
          <option value="">死循环筛选: 全部</option>
          <option value="true">仅含死循环 (Loop Alert)</option>
          <option value="false">无死循环</option>
        </select>
        <div v-if="viewMode === 'sessions'" class="flex items-center text-xs text-doraMuted px-1">
          💡 点击任意会话行可进入多轮时间轴，查看上下文 Token 增长与全轮工具调用
        </div>
      </div>
    </div>

    <!-- Mode 1: Aggregated Sessions Table -->
    <div v-if="viewMode === 'sessions'" class="pixel-card overflow-hidden relative">
      <div v-if="loading" class="pixel-loading-bar"></div>
      <div class="overflow-x-auto transition-opacity duration-150" :class="loading ? 'opacity-55 pointer-events-none' : ''">
        <table class="pixel-table">
          <thead>
            <tr>
              <th>Session / Agent</th>
              <th>首轮话题 & 末轮预览</th>
              <th>轮次与状态</th>
              <th>累计 Spans / Tools</th>
              <th>总耗时 / 均轮</th>
              <th>总 Tokens / Cost</th>
              <th>最近活跃</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="s in sessions"
              :key="s.session_id"
              @click="router.push(`/sessions/${encodeURIComponent(s.session_id)}`)"
              class="cursor-pointer"
            >
              <td class="max-w-[240px]">
                <div class="flex items-center gap-1.5 min-w-0">
                  <span class="font-mono text-xs font-bold text-doraInk truncate" :title="s.session_id">{{ s.session_id }}</span>
                  <button
                    type="button"
                    @click.stop="copyId('sess:' + s.session_id, s.session_id, 'Session ID')"
                    class="shrink-0 px-1.5 py-0.5 text-[10px] font-bold rounded border transition cursor-pointer"
                    :class="
                      copiedKey === 'sess:' + s.session_id
                        ? 'bg-[#DCFCE7] border-doraGreen text-doraGreen'
                        : 'bg-[#F8FAFC] border-doraInk/25 text-doraInk/80 hover:bg-[#EAF6FF] hover:border-doraBlue hover:text-doraBlue'
                    "
                  >
                    {{ copiedKey === 'sess:' + s.session_id ? '✓ 已复制' : '复制' }}
                  </button>
                </div>
                <div class="text-[11px] text-doraMuted truncate mt-0.5" :title="s.agent_version">
                  {{ s.agent_version || '-' }}
                </div>
              </td>
              <td class="max-w-xs">
                <div class="truncate text-xs text-doraInk font-medium" :title="s.first_input">
                  <span class="text-doraBlue font-bold mr-1">首轮:</span>{{ s.first_input || '-' }}
                </div>
                <div class="truncate text-[11px] text-doraMuted mt-0.5" :title="s.last_output || s.last_input">
                  <span class="font-semibold mr-1">末轮:</span>{{ s.last_output || s.last_input || '(empty)' }}
                </div>
              </td>
              <td class="whitespace-nowrap">
                <div class="flex flex-wrap gap-1">
                  <span
                    class="pixel-badge"
                    :class="s.turn_count >= 2 ? 'bg-[#EAF6FF] text-doraBlue' : 'bg-[#F1F5F9] text-doraMuted'"
                  >
                    {{ s.turn_count }} 轮
                  </span>
                  <span
                    class="pixel-badge"
                    :class="s.error_count === 0 ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                  >
                    {{ s.error_count === 0 ? 'OK' : `${s.error_count} ERR` }}
                  </span>
                  <span v-if="s.loop_count > 0" class="pixel-badge bg-doraRed text-white">
                    LOOP×{{ s.loop_count }}
                  </span>
                </div>
              </td>
              <td class="font-mono text-xs whitespace-nowrap">
                <span>{{ s.span_count }} spans</span>
                <span class="text-doraMuted"> / {{ s.tool_call_count }} tools</span>
              </td>
              <td class="font-mono text-xs whitespace-nowrap">
                <div class="font-bold">{{ fmtDuration(s.total_latency_ms) }}</div>
                <div class="text-[11px] text-doraMuted">均 {{ fmtDuration(s.avg_latency_ms) }}</div>
              </td>
              <td class="font-mono text-xs whitespace-nowrap">
                <div>{{ s.total_tokens.toLocaleString() }} tok</div>
                <div class="text-[11px] text-[#C2410C]">${{ s.total_cost_usd.toFixed(4) }}</div>
              </td>
              <td class="font-mono text-[11px] text-doraMuted whitespace-nowrap">
                <div>{{ fmtTime(s.ended_at) }}</div>
                <div v-if="s.duration_ms > 0">跨度 {{ fmtDuration(s.duration_ms) }}</div>
              </td>
              <td class="whitespace-nowrap">
                <button
                  @click.stop="router.push(`/sessions/${encodeURIComponent(s.session_id)}`)"
                  class="pixel-btn pixel-btn-blue text-xs py-1 px-2.5"
                >
                  多轮分析 →
                </button>
              </td>
            </tr>
            <tr v-if="loading && sessions.length === 0">
              <td colspan="8" class="text-center py-10 text-doraBlue font-bold">
                <span class="pixel-spinner mr-2 align-middle"></span>
                正在按 Session 聚合多轮会话数据...
              </td>
            </tr>
            <tr v-if="!loading && sessions.length === 0">
              <td colspan="8" class="text-center py-8 text-doraMuted">
                没有找到带 <code class="font-mono">session_id</code> 的会话记录（上报 Trace 时附带 <code class="font-mono">session.id</code> / <code class="font-mono">session_id</code> 即可自动聚合）。
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Mode 2: Traces Table -->
    <div v-else class="pixel-card overflow-hidden relative">
      <div v-if="loading" class="pixel-loading-bar"></div>
      <div class="overflow-x-auto transition-opacity duration-150" :class="loading ? 'opacity-55 pointer-events-none' : ''">
        <table class="pixel-table">
          <thead>
            <tr>
              <th>Trace / Agent / Session</th>
              <th>用户输入预览</th>
              <th>状态与标签</th>
              <th>Spans / Tools</th>
              <th>Latency</th>
              <th>Tokens / Cost</th>
              <th>Task Score</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="tr in traces"
              :key="tr.id"
              @click="router.push(`/traces/${tr.id}`)"
              class="cursor-pointer"
            >
              <td class="max-w-[250px]">
                <div class="font-bold text-doraInk text-xs truncate" :title="tr.agent_version || tr.name">
                  {{ tr.agent_version || tr.name }}
                </div>
                <div class="flex items-center gap-1.5 mt-0.5 min-w-0">
                  <span class="font-mono text-[11px] text-doraMuted truncate" :title="tr.id">{{ tr.id }}</span>
                  <button
                    type="button"
                    @click.stop="copyId('tr:' + tr.id, tr.id, 'Trace ID')"
                    :title="`复制 Trace ID: ${tr.id}`"
                    :aria-label="`复制 Trace ID ${tr.id}`"
                    class="shrink-0 px-1.5 py-0.5 text-[10px] font-bold rounded border transition cursor-pointer"
                    :class="
                      copiedKey === 'tr:' + tr.id
                        ? 'bg-[#DCFCE7] border-doraGreen text-doraGreen'
                        : 'bg-[#F8FAFC] border-doraInk/25 text-doraInk/80 hover:bg-[#EAF6FF] hover:border-doraBlue hover:text-doraBlue'
                    "
                  >
                    {{ copiedKey === 'tr:' + tr.id ? '✓ 已复制' : '复制' }}
                  </button>
                </div>
                <div v-if="tr.session_id" class="mt-1">
                  <button
                    type="button"
                    @click.stop="router.push(`/sessions/${encodeURIComponent(tr.session_id)}`)"
                    :title="`查看 Session ${tr.session_id} 的全部多轮对话`"
                    class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-[#EAF6FF] border border-doraBlue/40 text-[10px] font-mono text-doraBlue hover:bg-doraBlue hover:text-white transition cursor-pointer"
                  >
                    💬 {{ tr.session_id.slice(0, 10) }}{{ tr.session_id.length > 10 ? '…' : '' }}
                  </button>
                </div>
              </td>
              <td class="max-w-xs">
                <div class="truncate text-xs text-doraInk font-medium" :title="tr.input">{{ tr.input || tr.name }}</div>
                <div class="truncate text-[11px] text-doraMuted" :title="tr.output">{{ tr.output }}</div>
              </td>
              <td>
                <div class="flex flex-wrap gap-1">
                  <span
                    class="pixel-badge"
                    :class="tr.status === 'OK' ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                  >
                    {{ tr.status }}
                  </span>
                  <span v-if="tr.has_loop" class="pixel-badge bg-doraRed text-white animate-pulse">
                    LOOP!
                  </span>
                </div>
              </td>
              <td class="font-mono text-xs whitespace-nowrap">
                <span>{{ tr.span_count }} spans</span>
                <span class="text-doraMuted"> / {{ tr.tool_call_count }} tools</span>
              </td>
              <td class="font-mono text-xs font-bold whitespace-nowrap">{{ tr.total_latency_ms }} ms</td>
              <td class="font-mono text-xs whitespace-nowrap">
                <div>{{ tr.total_tokens }} tok</div>
                <div class="text-[11px] text-[#C2410C]">${{ tr.total_cost_usd.toFixed(4) }}</div>
              </td>
              <td>
                <span
                  v-if="taskScore(tr) !== null"
                  class="pixel-badge"
                  :class="(taskScore(tr) || 0) >= 0.75 ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEF3C7] text-[#B45309]'"
                >
                  {{ ((taskScore(tr) || 0) * 100).toFixed(0) }}%
                </span>
                <span v-else class="text-xs text-doraMuted">--</span>
              </td>
              <td class="whitespace-nowrap">
                <button
                  @click.stop="router.push(`/traces/${tr.id}`)"
                  class="pixel-btn pixel-btn-blue text-xs py-1 px-2.5"
                >
                  剖析 →
                </button>
              </td>
            </tr>
            <tr v-if="loading && traces.length === 0">
              <td colspan="8" class="text-center py-10 text-doraBlue font-bold">
                <span class="pixel-spinner mr-2 align-middle"></span>
                正在加载 Trace 链路数据...
              </td>
            </tr>
            <tr v-if="!loading && traces.length === 0">
              <td colspan="8" class="text-center py-8 text-doraMuted">没有找到匹配的 Trace 记录</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
