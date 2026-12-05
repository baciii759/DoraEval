<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import type { Trace } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const route = useRoute()
const router = useRouter()
const mascot = useMascotStore()

const traces = ref<Trace[]>([])
const total = ref(0)
const loading = ref(false)
const lastRefreshed = ref('')

const search = ref((route.query.search as string) || '')
const statusFilter = ref((route.query.status as string) || '')
const loopFilter = ref((route.query.has_loop as string) || '')
const toolFilter = ref('')
const copiedTraceId = ref('')
let copyTimer: number | undefined

async function copyTraceId(traceId: string) {
  let ok = false
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(traceId)
      ok = true
    }
  } catch {
    ok = false
  }
  if (!ok) {
    const el = document.createElement('textarea')
    el.value = traceId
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
    copiedTraceId.value = traceId
    mascot.playClick()
    mascot.setState('SUCCESS', `已复制 Trace ID：${traceId}`, 2200)
    if (copyTimer) window.clearTimeout(copyTimer)
    copyTimer = window.setTimeout(() => {
      if (copiedTraceId.value === traceId) copiedTraceId.value = ''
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
    if (toolFilter.value.trim()) params.tool = toolFilter.value.trim()
    const res = await api.listTraces(params)
    // Ensure crisp visible loading feedback when manually refreshed
    const elapsed = Date.now() - t0
    if (manual && elapsed < 280) {
      await new Promise((r) => setTimeout(r, 280 - elapsed))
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

watch(
  () => route.query,
  (q) => {
    if (typeof q.search === 'string') search.value = q.search
    if (typeof q.status === 'string') statusFilter.value = q.status
    if (typeof q.has_loop === 'string') loopFilter.value = q.has_loop
    fetchTraces()
  },
)

onMounted(() => fetchTraces(false))

function taskScore(tr: Trace) {
  const sc = tr.scores?.find((s) => s.name === 'task_completion' && s.source !== 'HUMAN')
  return sc ? sc.value_numeric : null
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
            <p class="text-xs text-doraMuted">原生兼容 OTLP/HTTP (`gen_ai.*` / OpenInference)，共 {{ total }} 条链路</p>
          </div>
        </div>
        <div class="flex items-center gap-2 flex-wrap">
          <span v-if="lastRefreshed" class="text-xs font-mono text-doraMuted">更新于 {{ lastRefreshed }}</span>
          <button
            @click="loopFilter = loopFilter === 'true' ? '' : 'true'; fetchTraces(true)"
            :disabled="loading"
            class="pixel-btn text-xs"
            :class="loopFilter === 'true' ? 'pixel-btn-red' : ''"
          >
            <PixelGadgetIcon name="alert" :size="14" />
            仅看死循环 Loop
          </button>
          <button @click="fetchTraces(true)" :disabled="loading" class="pixel-btn pixel-btn-blue text-xs min-w-[96px]">
            <span v-if="loading" class="pixel-spinner"></span>
            <span>{{ loading ? '刷新中...' : '刷新查询' }}</span>
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
        <input
          v-model="search"
          @keyup.enter="fetchTraces(true)"
          placeholder="搜索 Trace ID / 输入 / 输出..."
          class="pixel-input"
        />
        <select v-model="statusFilter" @change="fetchTraces(true)" class="pixel-select">
          <option value="">全部状态 (OK & ERROR)</option>
          <option value="OK">OK (正常)</option>
          <option value="ERROR">ERROR (异常)</option>
        </select>
        <input
          v-model="toolFilter"
          @keyup.enter="fetchTraces(true)"
          placeholder="按工具名过滤 (如 query_order)"
          class="pixel-input"
        />
        <select v-model="loopFilter" @change="fetchTraces(true)" class="pixel-select">
          <option value="">死循环筛选: 全部</option>
          <option value="true">仅含死循环 (Loop Alert)</option>
          <option value="false">无死循环</option>
        </select>
      </div>
    </div>

    <!-- Traces Table -->
    <div class="pixel-card overflow-hidden relative">
      <div v-if="loading" class="pixel-loading-bar"></div>
      <div class="overflow-x-auto transition-opacity duration-150" :class="loading ? 'opacity-55 pointer-events-none' : ''">
        <table class="pixel-table">
          <thead>
            <tr>
              <th>Trace / Agent</th>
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
              <td class="max-w-[230px]">
                <div class="font-bold text-doraInk text-xs truncate" :title="tr.agent_version || tr.name">
                  {{ tr.agent_version || tr.name }}
                </div>
                <div class="flex items-center gap-1.5 mt-0.5 min-w-0">
                  <span class="font-mono text-[11px] text-doraMuted truncate" :title="tr.id">{{ tr.id }}</span>
                  <button
                    type="button"
                    @click.stop="copyTraceId(tr.id)"
                    :title="`复制 Trace ID: ${tr.id}`"
                    :aria-label="`复制 Trace ID ${tr.id}`"
                    class="shrink-0 px-1.5 py-0.5 text-[10px] font-bold rounded border transition cursor-pointer"
                    :class="
                      copiedTraceId === tr.id
                        ? 'bg-[#DCFCE7] border-doraGreen text-doraGreen'
                        : 'bg-[#F8FAFC] border-doraInk/25 text-doraInk/80 hover:bg-[#EAF6FF] hover:border-doraBlue hover:text-doraBlue'
                    "
                  >
                    {{ copiedTraceId === tr.id ? '✓ 已复制' : '复制' }}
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
