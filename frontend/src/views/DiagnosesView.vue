<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { TraceDiagnosis } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const mascot = useMascotStore()

const items = ref<TraceDiagnosis[]>([])
const stats = ref({ total: 0, open_count: 0, resolved_count: 0, critical_count: 0, llm_count: 0 })
const loading = ref(false)
const lastRefreshed = ref('')

const search = ref('')
const statusFilter = ref('')
const categoryFilter = ref('')
const severityFilter = ref('')
const activeDiag = ref<TraceDiagnosis | null>(null)
const modalNote = ref('')
const savingModal = ref(false)

const CATEGORY_OPTIONS = [
  { value: '', label: '全部异常分类' },
  { value: 'NETWORK_GATEWAY', label: '网关 / 上游服务不可用' },
  { value: 'UPSTREAM_LLM_ERROR', label: '大模型上游调用异常' },
  { value: 'RATE_LIMIT', label: '接口限流 / 配额耗尽' },
  { value: 'TIMEOUT', label: '调用超时或请求取消' },
  { value: 'TOOL_FAILURE', label: '工具执行异常' },
  { value: 'CONTEXT_OVERFLOW', label: '上下文超限 / Token 计数异常' },
  { value: 'LOOP_STUCK', label: '工具调用死循环' },
  { value: 'AUTH_CONFIG', label: '鉴权 / 密钥或配置异常' },
  { value: 'AGENT_LOGIC', label: 'Agent 编排或逻辑异常' },
]

async function loadDiagnoses(manual = false) {
  if (loading.value) return
  loading.value = true
  const t0 = Date.now()
  if (manual) {
    mascot.playClick()
    mascot.setState('FLYING', '正在刷新全平台异常诊断记录...')
  }
  try {
    const params: Record<string, any> = { limit: 200 }
    if (search.value.trim()) params.search = search.value.trim()
    if (statusFilter.value) params.status = statusFilter.value
    if (categoryFilter.value) params.category = categoryFilter.value
    if (severityFilter.value) params.severity = severityFilter.value

    const res = await api.listDiagnoses(params)
    const elapsed = Date.now() - t0
    if (manual && elapsed < 240) {
      await new Promise((r) => setTimeout(r, 240 - elapsed))
    }
    items.value = res.items || []
    stats.value = {
      total: res.total,
      open_count: res.open_count,
      resolved_count: res.resolved_count,
      critical_count: res.critical_count,
      llm_count: res.llm_count,
    }
    lastRefreshed.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
    if (res.open_count > 0) {
      mascot.setState('INSPECTING', `共加载 ${res.total} 条诊断记录，其中 ${res.open_count} 条待处理。`, 3000)
    } else {
      mascot.setState('IDLE', `共加载 ${res.total} 条异常诊断记录！`)
    }
  } finally {
    loading.value = false
  }
}

function openDetail(d: TraceDiagnosis) {
  activeDiag.value = d
  modalNote.value = d.note || ''
}

async function saveModalUpdate(newStatus?: string) {
  if (!activeDiag.value) return
  savingModal.value = true
  try {
    const updated = await api.updateDiagnosis(activeDiag.value.id, {
      status: newStatus || activeDiag.value.status,
      note: modalNote.value,
    })
    activeDiag.value = updated
    await loadDiagnoses(false)
  } finally {
    savingModal.value = false
  }
}

async function removeDiag(id: string) {
  await api.deleteDiagnosis(id)
  if (activeDiag.value?.id === id) activeDiag.value = null
  await loadDiagnoses(false)
}

function severityClass(sev: string) {
  switch (sev) {
    case 'CRITICAL':
      return 'bg-doraRed text-white'
    case 'HIGH':
      return 'bg-[#FEE2E2] text-doraRed'
    case 'MEDIUM':
      return 'bg-[#FEF3C7] text-[#B45309]'
    default:
      return 'bg-[#EAF6FF] text-doraBlue'
  }
}

function statusClass(st: string) {
  switch (st) {
    case 'RESOLVED':
      return 'bg-[#DCFCE7] text-doraGreen'
    case 'IGNORED':
      return 'bg-gray-200 text-doraMuted'
    default:
      return 'bg-[#FEE2E2] text-doraRed'
  }
}

function statusLabel(st: string) {
  switch (st) {
    case 'RESOLVED':
      return '已解决'
    case 'IGNORED':
      return '已忽略'
    default:
      return '待处理'
  }
}

function fmtTime(iso: string) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

onMounted(() => loadDiagnoses(false))
</script>

<template>
  <div class="space-y-4">
    <!-- Summary KPI Strip -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
      <div class="pixel-card-sm p-3.5">
        <div class="text-xs font-bold text-doraMuted">总诊断记录</div>
        <div class="font-pixel text-2xl text-doraInk mt-1">{{ stats.total }}</div>
      </div>
      <div class="pixel-card-sm p-3.5">
        <div class="text-xs font-bold text-doraMuted">待处理 (OPEN)</div>
        <div class="font-pixel text-2xl text-doraRed mt-1">{{ stats.open_count }}</div>
      </div>
      <div class="pixel-card-sm p-3.5">
        <div class="text-xs font-bold text-doraMuted">已解决 (RESOLVED)</div>
        <div class="font-pixel text-2xl text-doraGreen mt-1">{{ stats.resolved_count }}</div>
      </div>
      <div class="pixel-card-sm p-3.5">
        <div class="text-xs font-bold text-doraMuted">AI 深度诊断 / CRITICAL</div>
        <div class="font-pixel text-2xl text-doraBlue mt-1">
          {{ stats.llm_count }} <span class="text-sm text-doraRed">/ {{ stats.critical_count }}</span>
        </div>
      </div>
    </div>

    <!-- Filter Toolbar -->
    <div class="pixel-card p-4 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <PixelGadgetIcon name="alert" :size="20" />
          <div>
            <h1 class="font-pixel text-base text-doraInk">Diagnostics · 异常诊断记录库</h1>
            <p class="text-xs text-doraMuted">集中归档所有 ERROR Trace 的根因分析、异常传播链、修复建议与处理状态</p>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <span v-if="lastRefreshed" class="text-[11px] font-mono text-doraMuted">更新于 {{ lastRefreshed }}</span>
          <button @click="loadDiagnoses(true)" :disabled="loading" class="pixel-btn pixel-btn-blue text-xs">
            <span v-if="loading" class="pixel-spinner" aria-hidden="true"></span>
            <span>{{ loading ? '刷新中...' : '刷新记录' }}</span>
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-4 gap-2.5">
        <input
          v-model="search"
          @keyup.enter="loadDiagnoses(true)"
          placeholder="搜索 Trace ID / 结论 / 根因 / 备注..."
          class="pixel-input text-xs"
        />
        <select v-model="statusFilter" @change="loadDiagnoses(false)" class="pixel-select text-xs">
          <option value="">全部处理状态</option>
          <option value="OPEN">待处理 (OPEN)</option>
          <option value="RESOLVED">已解决 (RESOLVED)</option>
          <option value="IGNORED">已忽略 (IGNORED)</option>
        </select>
        <select v-model="categoryFilter" @change="loadDiagnoses(false)" class="pixel-select text-xs">
          <option v-for="c in CATEGORY_OPTIONS" :key="c.value" :value="c.value">{{ c.label }}</option>
        </select>
        <select v-model="severityFilter" @change="loadDiagnoses(false)" class="pixel-select text-xs">
          <option value="">全部严重级别</option>
          <option value="CRITICAL">CRITICAL (严重)</option>
          <option value="HIGH">HIGH (高)</option>
          <option value="MEDIUM">MEDIUM (中)</option>
          <option value="LOW">LOW (低)</option>
        </select>
      </div>

      <div v-if="loading" class="pixel-loading-bar"></div>
    </div>

    <!-- Records Table -->
    <div class="pixel-card overflow-hidden">
      <div class="overflow-x-auto">
        <table class="pixel-table">
          <thead>
            <tr>
              <th>时间 / ID</th>
              <th>异常 Trace</th>
              <th>严重度 & 分类</th>
              <th>诊断结论摘要</th>
              <th>来源</th>
              <th>状态</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="d in items" :key="d.id">
              <td class="whitespace-nowrap">
                <div class="text-xs font-mono text-doraInk">{{ fmtTime(d.created_at) }}</div>
                <div class="text-[10px] font-mono text-doraMuted">{{ d.id }}</div>
              </td>
              <td class="max-w-[180px]">
                <button
                  @click="router.push(`/traces/${d.trace_id}`)"
                  class="font-bold text-xs text-doraBlue hover:underline text-left truncate block max-w-full"
                >
                  {{ d.trace_name || d.trace_id }}
                </button>
                <div class="font-mono text-[10px] text-doraMuted truncate">{{ d.trace_id }}</div>
              </td>
              <td class="whitespace-nowrap">
                <div class="flex items-center gap-1 flex-wrap">
                  <span class="pixel-badge" :class="severityClass(d.severity)">{{ d.severity }}</span>
                  <span class="pixel-badge bg-[#EAF6FF] text-doraBlue">{{ d.category_label }}</span>
                </div>
              </td>
              <td class="max-w-[320px]">
                <p class="text-xs text-doraInk line-clamp-2">{{ d.summary }}</p>
                <p v-if="d.note" class="text-[11px] text-doraGreen mt-0.5 line-clamp-1">备注: {{ d.note }}</p>
              </td>
              <td class="whitespace-nowrap">
                <span class="pixel-badge bg-[#EDE9FE] text-doraPurple">
                  {{ d.analysis_source === 'LLM_ASSISTED' ? `AI (${d.model || 'LLM'})` : '规则引擎' }}
                </span>
              </td>
              <td class="whitespace-nowrap">
                <span class="pixel-badge" :class="statusClass(d.status)">{{ statusLabel(d.status) }}</span>
              </td>
              <td class="whitespace-nowrap">
                <div class="flex items-center gap-2">
                  <button @click="openDetail(d)" class="pixel-btn pixel-btn-blue text-xs py-1 px-2">查看详情</button>
                  <button @click="router.push(`/traces/${d.trace_id}`)" class="text-xs font-bold text-doraBlue hover:underline">
                    剖析 →
                  </button>
                </div>
              </td>
            </tr>
            <tr v-if="!items.length && !loading">
              <td colspan="7" class="text-center py-10 text-xs text-doraMuted">
                暂无保存的异常诊断记录。可前往任意 <button @click="router.push('/traces?status=ERROR')" class="text-doraBlue font-bold underline">ERROR Trace 详情页</button> 点击「🩺 结合日志诊断并保存」。
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Detail Modal -->
    <div
      v-if="activeDiag"
      class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4"
      @click.self="activeDiag = null"
    >
      <div class="pixel-card max-w-3xl w-full max-h-[88vh] overflow-auto p-5 bg-[#FFFDF7] space-y-4">
        <div class="flex items-center justify-between gap-2 border-b-2 border-doraInk pb-3">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="pixel-badge" :class="severityClass(activeDiag.severity)">{{ activeDiag.severity }}</span>
            <span class="font-pixel text-sm text-doraInk">{{ activeDiag.category_label }}</span>
            <span class="pixel-badge" :class="statusClass(activeDiag.status)">{{ statusLabel(activeDiag.status) }}</span>
          </div>
          <button @click="activeDiag = null" class="pixel-btn text-xs py-1 px-2">✕</button>
        </div>

        <div class="p-3 rounded bg-[#FFFBEB] border-2 border-[#F59E0B]/60">
          <div class="text-[11px] font-bold text-[#B45309] mb-1">📌 诊断结论</div>
          <p class="text-sm font-bold text-doraInk">{{ activeDiag.summary }}</p>
        </div>

        <div v-if="activeDiag.error_chain?.length">
          <div class="text-xs font-bold text-doraInk mb-1">🔗 异常传播链路</div>
          <div class="flex items-center gap-1.5 flex-wrap">
            <template v-for="(hop, idx) in activeDiag.error_chain" :key="idx">
              <span class="px-2 py-1 rounded border border-doraRed/40 bg-[#FEF2F2] text-[11px] font-mono">{{ hop }}</span>
              <span v-if="idx < activeDiag.error_chain.length - 1" class="text-doraRed font-bold text-xs">→</span>
            </template>
          </div>
        </div>

        <div>
          <div class="text-xs font-bold text-doraInk mb-1">🔍 根因深度分析</div>
          <div class="p-3 rounded bg-white border border-doraInk/20 text-xs text-doraInk leading-relaxed whitespace-pre-wrap">
            {{ activeDiag.root_cause }}
          </div>
        </div>

        <div v-if="activeDiag.suggestions?.length">
          <div class="text-xs font-bold text-doraInk mb-1">🛠️ 建议修复措施</div>
          <div class="space-y-1.5">
            <div v-for="(sug, idx) in activeDiag.suggestions" :key="idx" class="p-2.5 rounded bg-white border border-doraInk/20 text-xs flex gap-2">
              <span class="pixel-badge shrink-0" :class="sug.priority === 'P0' ? 'bg-doraRed text-white' : 'bg-[#FEF3C7] text-[#B45309]'">
                {{ sug.priority }}
              </span>
              <span><b v-if="sug.owner" class="text-doraBlue mr-1">[{{ sug.owner }}]</b>{{ sug.action }}</span>
            </div>
          </div>
        </div>

        <div class="space-y-2 pt-2 border-t-2 border-doraInk/15">
          <label class="block text-xs font-bold text-doraInk">📝 工程师复盘备注</label>
          <textarea v-model="modalNote" rows="2" class="pixel-textarea w-full text-xs" placeholder="补充修复方案或复盘结论..."></textarea>
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex gap-2">
              <button @click="router.push(`/traces/${activeDiag.trace_id}`)" class="pixel-btn pixel-btn-blue text-xs">
                前往 Trace 详情 →
              </button>
              <button @click="removeDiag(activeDiag.id)" class="text-xs font-bold text-doraRed hover:underline">
                删除记录
              </button>
            </div>
            <div class="flex gap-2">
              <button @click="saveModalUpdate('RESOLVED')" :disabled="savingModal" class="pixel-btn pixel-btn-green text-xs">
                ✓ 标记已解决并保存
              </button>
              <button @click="saveModalUpdate()" :disabled="savingModal" class="pixel-btn pixel-btn-gold text-xs">
                仅保存备注
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
