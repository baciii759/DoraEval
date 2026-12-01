<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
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

const page = ref(1)
const pageSize = ref(20)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const tableViewport = ref<HTMLElement | null>(null)
const loadError = ref('')

const search = ref('')
const statusFilter = ref('')
const loopFilter = ref('')
const toolFilter = ref('')

function readFilters() {
  return {
    search: search.value.trim() || undefined,
    status: statusFilter.value || undefined,
    has_loop: loopFilter.value || undefined,
    tool: toolFilter.value.trim() || undefined,
  }
}

let appliedFilters = readFilters()
let latestRequest = 0

function fetchTraces(manual = false) {
  const filters = readFilters()
  const filtersChanged = JSON.stringify(filters) !== JSON.stringify(appliedFilters)
  return loadPage(filtersChanged ? 1 : page.value, pageSize.value, filters, manual, filtersChanged)
}

function changePage(target: number) {
  const nextPage = Math.max(1, Math.min(target, totalPages.value))
  if (nextPage !== page.value) return loadPage(nextPage, pageSize.value, appliedFilters)
}

function changePageSize(size: number) {
  if (Number.isInteger(size) && size > 0 && size !== pageSize.value) {
    return loadPage(1, size, appliedFilters)
  }
}

async function loadPage(
  target: number,
  size: number,
  filters: ReturnType<typeof readFilters>,
  manual = false,
  filtersChanged = false,
) {
  const request = ++latestRequest
  loading.value = true
  loadError.value = ''
  const startedAt = Date.now()
  if (manual) {
    mascot.playClick()
    mascot.setState('FLYING', '竹蜻蜓加速刷新 Trace 链路列表中...')
  }
  try {
    // The last page may disappear between a refresh and its response.
    while (true) {
      const res = await api.listTraces({ ...filters, limit: size, offset: (target - 1) * size })
      if (request !== latestRequest) return
      const lastPage = Math.max(1, Math.ceil(res.total / size))
      if (target > lastPage && res.total > 0) {
        target = lastPage
        continue
      }
      if (res.total === 0) target = 1
      const remaining = 280 - (Date.now() - startedAt)
      if (manual && remaining > 0) await new Promise((resolve) => setTimeout(resolve, remaining))
      if (request !== latestRequest) return
      const resetScroll = filtersChanged || page.value !== target || pageSize.value !== size
      appliedFilters = filters
      page.value = target
      pageSize.value = size
      total.value = res.total
      traces.value = res.items
      if (resetScroll && tableViewport.value) tableViewport.value.scrollTop = 0
      lastRefreshed.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
      if (filters.has_loop === 'true') {
        mascot.setState('ALERT', `已筛选出 ${res.total} 条死循环异常 Trace，点击任意行进入 DAG 排查！`)
      } else {
        mascot.setState('INSPECTING', `共 ${res.total} 条 Trace 记录，点击查看瀑布流与 DAG 拓扑图！`, 3000)
      }
      break
    }
  } catch {
    if (request === latestRequest) {
      loadError.value = 'Trace 列表加载失败，请重试。'
      mascot.setState('ALERT', loadError.value, 3000)
    }
  } finally {
    if (request === latestRequest) loading.value = false
  }
}

watch(
  () => [route.query.search, route.query.has_loop] as const,
  ([querySearch, queryLoop]) => {
    if (route.name !== 'traces') return
    search.value = typeof querySearch === 'string' ? querySearch : ''
    loopFilter.value = typeof queryLoop === 'string' ? queryLoop : ''
    fetchTraces()
  },
  { immediate: true },
)

onBeforeUnmount(() => { latestRequest++ })

function taskScore(tr: Trace) {
  const sc = tr.scores?.find((s) => s.name === 'task_completion' && s.source !== 'HUMAN')
  return sc ? sc.value_numeric : null
}
</script>

<template>
  <div class="flex min-h-0 min-w-0 flex-1 flex-col gap-2 sm:gap-4">
    <!-- Header & Multi-dim Filters -->
    <div class="pixel-card shrink-0 p-2 sm:p-4">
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

      <div class="grid grid-cols-2 md:grid-cols-4 gap-2 md:gap-3">
        <input
          v-model="search"
          @keyup.enter="fetchTraces(true)"
          placeholder="搜索 Trace ID / 输入 / 输出..."
          class="pixel-input min-w-0"
        />
        <select v-model="statusFilter" @change="fetchTraces(true)" class="pixel-select min-w-0">
          <option value="">全部状态 (OK & ERROR)</option>
          <option value="OK">OK (正常)</option>
          <option value="ERROR">ERROR (异常)</option>
        </select>
        <input
          v-model="toolFilter"
          @keyup.enter="fetchTraces(true)"
          placeholder="按工具名过滤 (如 query_order)"
          class="pixel-input min-w-0"
        />
        <select v-model="loopFilter" @change="fetchTraces(true)" class="pixel-select min-w-0">
          <option value="">死循环筛选: 全部</option>
          <option value="true">仅含死循环 (Loop Alert)</option>
          <option value="false">无死循环</option>
        </select>
      </div>
    </div>

    <!-- Traces Table -->
    <div class="pixel-card relative flex min-h-0 flex-1 flex-col overflow-hidden">
      <div v-if="loading" class="pixel-loading-bar"></div>
      <div ref="tableViewport" role="region" aria-label="Trace 列表" tabindex="0" class="min-h-0 flex-1 overflow-auto overscroll-contain transition-opacity duration-150" :class="loading ? 'opacity-55 pointer-events-none' : ''">
        <table class="pixel-table">
          <thead class="sticky top-0 z-10">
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
                <div class="font-mono text-[11px] text-doraMuted">{{ tr.id }}</div>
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
            <tr v-if="!loading && !loadError && traces.length === 0">
              <td colspan="8" class="text-center py-8 text-doraMuted">没有找到匹配的 Trace 记录</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="loadError" role="alert" class="shrink-0 px-3 py-1 text-sm text-doraRed">{{ loadError }}</p>
      <nav aria-label="Trace 列表分页" class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t-2 border-doraInk/20 px-2 py-2 sm:px-4">
        <label class="flex items-center gap-2 text-xs text-doraInk">
          每页
          <select :value="pageSize" aria-label="每页条数" class="pixel-select w-auto" :disabled="loading"
            @change="changePageSize(Number(($event.target as HTMLSelectElement).value))">
            <option v-for="size in [10, 20, 50]" :key="size" :value="size">{{ size }} 条</option>
          </select>
        </label>
        <div class="flex items-center gap-2 text-xs sm:gap-3">
          <button type="button" class="pixel-btn" :disabled="loading || page <= 1" @click="changePage(page - 1)">上一页</button>
          <span class="whitespace-nowrap tabular-nums" aria-live="polite">第 {{ page }} / {{ totalPages }} 页</span>
          <button type="button" class="pixel-btn" :disabled="loading || page >= totalPages" @click="changePage(page + 1)">下一页</button>
        </div>
      </nav>
    </div>
  </div>
</template>
