<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { Evaluator, ScoreLogItem } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const mascot = useMascotStore()

const items = ref<ScoreLogItem[]>([])
const evaluators = ref<Evaluator[]>([])
const stats = ref({ total: 0, pass_count: 0, fail_count: 0, human_count: 0 })
const loading = ref(false)
const lastRefreshed = ref('')

const search = ref('')
const metricFilter = ref('')
const sourceFilter = ref('')
const passedFilter = ref('')
const activeLog = ref<ScoreLogItem | null>(null)

function metricLabel(key: string) {
  const ev = evaluators.value.find((e) => e.metric_key === key)
  return ev ? ev.name : key
}

async function loadLogs(manual = false) {
  if (loading.value) return
  loading.value = true
  const t0 = Date.now()
  if (manual) {
    mascot.playClick()
    mascot.setState('FLYING', '正在刷新全平台评测记录总览...')
  }
  try {
    const params: Record<string, any> = { limit: 200 }
    if (search.value.trim()) params.search = search.value.trim()
    if (metricFilter.value) params.metric = metricFilter.value
    if (sourceFilter.value) params.source = sourceFilter.value
    if (passedFilter.value) params.passed = passedFilter.value

    const [res, evs] = await Promise.all([
      api.listScores(params),
      evaluators.value.length ? Promise.resolve(evaluators.value) : api.listEvaluators(),
    ])
    const elapsed = Date.now() - t0
    if (manual && elapsed < 260) {
      await new Promise((r) => setTimeout(r, 260 - elapsed))
    }
    evaluators.value = evs
    items.value = res.items || []
    stats.value = {
      total: res.total,
      pass_count: res.pass_count,
      fail_count: res.fail_count,
      human_count: res.human_count,
    }
    lastRefreshed.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
    if (res.fail_count > 0) {
      mascot.setState('INSPECTING', `共加载 ${res.total} 条评测记录，其中 ${res.fail_count} 条未通过，点击可展开完整 CoT！`, 3500)
    } else {
      mascot.setState('IDLE', `共加载 ${res.total} 条评测记录！`)
    }
  } finally {
    loading.value = false
  }
}

function fmtTime(iso: string) {
  if (!iso) return '-'
  return new Date(iso).toLocaleString('zh-CN', { hour12: false })
}

onMounted(() => loadLogs(false))
</script>

<template>
  <div class="space-y-4">
    <!-- Summary Strip -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
      <div class="pixel-card-sm p-3.5">
        <div class="text-xs font-bold text-doraMuted">总评测记录</div>
        <div class="font-pixel text-2xl text-doraInk mt-1">{{ stats.total }}</div>
      </div>
      <div class="pixel-card-sm p-3.5">
        <div class="text-xs font-bold text-doraMuted">通过 (PASS)</div>
        <div class="font-pixel text-2xl text-doraGreen mt-1">
          {{ stats.pass_count }}
          <span class="text-xs font-mono text-doraMuted">
            ({{ stats.total ? ((stats.pass_count / stats.total) * 100).toFixed(1) : '0.0' }}%)
          </span>
        </div>
      </div>
      <div class="pixel-card-sm p-3.5 cursor-pointer hover:bg-[#FEE2E2]/40" @click="passedFilter = passedFilter === 'false' ? '' : 'false'; loadLogs(true)">
        <div class="text-xs font-bold text-doraRed">未通过 / 告警 (FAIL)</div>
        <div class="font-pixel text-2xl text-doraRed mt-1">{{ stats.fail_count }}</div>
      </div>
      <div class="pixel-card-sm p-3.5 cursor-pointer hover:bg-[#E0F4FF]/40" @click="sourceFilter = sourceFilter === 'HUMAN' ? '' : 'HUMAN'; loadLogs(true)">
        <div class="text-xs font-bold text-doraBlue">人工标注 (HUMAN)</div>
        <div class="font-pixel text-2xl text-doraBlue mt-1">{{ stats.human_count }}</div>
      </div>
    </div>

    <!-- Filter Bar -->
    <div class="pixel-card p-4 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2.5">
          <PixelGadgetIcon name="star" :size="22" />
          <div>
            <h1 class="font-pixel text-base text-doraInk">Eval Logs · 全局评测记录总览</h1>
            <p class="text-xs text-doraMuted">集中查看所有 Trace 的自动裁判分（LLM_JUDGE / ONLINE / TRAJECTORY）与人工打分，点击任意行展开完整 CoT 依据</p>
          </div>
        </div>
        <div class="flex items-center gap-2 flex-wrap">
          <span v-if="lastRefreshed" class="text-xs font-mono text-doraMuted">更新于 {{ lastRefreshed }}</span>
          <a :href="api.humanExportUrl()" download="doraeval-human-annotations.jsonl" class="pixel-btn text-xs">
            导出人工标注 JSONL
          </a>
          <button @click="loadLogs(true)" :disabled="loading" class="pixel-btn pixel-btn-blue text-xs min-w-[96px]">
            <span v-if="loading" class="pixel-spinner"></span>
            <span>{{ loading ? '刷新中...' : '刷新记录' }}</span>
          </button>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
        <input
          v-model="search"
          @keyup.enter="loadLogs(true)"
          placeholder="搜索 Trace ID / 用户提问 / 裁判依据..."
          class="pixel-input"
        />
        <select v-model="metricFilter" @change="loadLogs(true)" class="pixel-select">
          <option value="">全部评测指标</option>
          <option v-for="ev in evaluators" :key="ev.id" :value="ev.metric_key">
            {{ ev.name }} ({{ ev.metric_key }})
          </option>
        </select>
        <select v-model="sourceFilter" @change="loadLogs(true)" class="pixel-select">
          <option value="">全部来源</option>
          <option value="LLM_JUDGE">LLM_JUDGE (大模型裁判)</option>
          <option value="ONLINE">ONLINE (线上自动规则)</option>
          <option value="TRAJECTORY">TRAJECTORY (轨迹算法)</option>
          <option value="AUTO_RULE">AUTO_RULE (确定性规则)</option>
          <option value="HUMAN">HUMAN (人工标注)</option>
        </select>
        <select v-model="passedFilter" @change="loadLogs(true)" class="pixel-select">
          <option value="">全部判定 (PASS & FAIL)</option>
          <option value="false">仅看未通过 (FAIL)</option>
          <option value="true">仅看通过 (PASS)</option>
        </select>
      </div>
    </div>

    <!-- Logs Table -->
    <div class="pixel-card overflow-hidden">
      <div v-if="loading" class="pixel-loading-bar"></div>
      <div class="overflow-x-auto transition-opacity duration-150" :class="loading ? 'opacity-55 pointer-events-none' : ''">
        <table class="pixel-table">
          <thead>
            <tr>
              <th>评测指标</th>
              <th>来源</th>
              <th>得分与判定</th>
              <th>所属 Trace / 提问预览</th>
              <th>裁判 CoT 依据 / 批注</th>
              <th>时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in items"
              :key="item.id"
              @click="activeLog = item"
              class="cursor-pointer"
            >
              <td class="whitespace-nowrap">
                <div class="font-bold text-doraInk text-xs">{{ metricLabel(item.name) }}</div>
                <div class="font-mono text-[11px] text-doraMuted">{{ item.name }}</div>
              </td>
              <td class="whitespace-nowrap">
                <span
                  class="pixel-badge"
                  :class="
                    item.source === 'HUMAN'
                      ? 'bg-[#E0F4FF] text-doraBlue'
                      : item.source === 'ONLINE'
                        ? 'bg-[#FEF3C7] text-[#B45309]'
                        : 'bg-[#EDE9FE] text-doraPurple'
                  "
                >
                  {{ item.source }}
                </span>
              </td>
              <td class="whitespace-nowrap">
                <span
                  class="pixel-badge"
                  :class="item.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                >
                  {{ (item.value_numeric * 100).toFixed(0) }}% · {{ item.passed ? 'PASS' : 'FAIL' }}
                </span>
              </td>
              <td class="max-w-[230px]">
                <div class="truncate text-xs font-medium text-doraInk" :title="item.trace_input">
                  {{ item.trace_input || item.trace_name || item.trace_id }}
                </div>
                <div class="font-mono text-[11px] text-doraMuted truncate">{{ item.trace_id }}</div>
              </td>
              <td class="max-w-md">
                <p class="text-xs text-doraMuted line-clamp-2 leading-relaxed">{{ item.reasoning || '-' }}</p>
              </td>
              <td class="font-mono text-[11px] text-doraMuted whitespace-nowrap">{{ fmtTime(item.created_at) }}</td>
              <td class="whitespace-nowrap">
                <div class="flex gap-1.5">
                  <button @click.stop="activeLog = item" class="pixel-btn text-xs py-1 px-2">详情</button>
                  <button
                    v-if="item.trace_id"
                    @click.stop="router.push(`/traces/${item.trace_id}`)"
                    class="pixel-btn pixel-btn-blue text-xs py-1 px-2"
                  >
                    Trace →
                  </button>
                </div>
              </td>
            </tr>
            <tr v-if="!loading && items.length === 0">
              <td colspan="7" class="text-center py-10 text-doraMuted">
                暂无匹配的评测记录（可在 Trace 详情页点击「⚡ 立即运行自动评测」或配置「线上评测规则」自动生成）
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <!-- Full CoT & Trace Side-by-Side Detail Modal -->
    <div
      v-if="activeLog"
      class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4"
      @click.self="activeLog = null"
    >
      <div class="pixel-card max-w-3xl w-full p-5 space-y-4 max-h-[88vh] overflow-auto">
        <div class="flex flex-wrap items-center justify-between gap-2 border-b-2 border-doraInk/15 pb-3">
          <div>
            <div class="flex items-center gap-2 flex-wrap">
              <h3 class="font-pixel text-base text-doraInk">{{ metricLabel(activeLog.name) }}</h3>
              <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">{{ activeLog.source }}</span>
              <span
                class="pixel-badge"
                :class="activeLog.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
              >
                {{ (activeLog.value_numeric * 100).toFixed(1) }}% · {{ activeLog.passed ? 'PASS' : 'FAIL' }}
              </span>
            </div>
            <div class="font-mono text-xs text-doraMuted mt-1">
              Trace: {{ activeLog.trace_id }} · Agent: {{ activeLog.agent_version || '-' }} · {{ fmtTime(activeLog.created_at) }}
            </div>
          </div>
          <div class="flex gap-2">
            <button
              v-if="activeLog.trace_id"
              @click="router.push(`/traces/${activeLog.trace_id}`); activeLog = null"
              class="pixel-btn pixel-btn-blue text-xs"
            >
              跳转 Trace 剖析 →
            </button>
            <button @click="activeLog = null" class="pixel-btn text-xs">关闭</button>
          </div>
        </div>

        <div class="space-y-3 text-sm">
          <div class="p-3.5 bg-[#FFFBEB] border-2 border-doraInk rounded">
            <div class="font-bold text-xs text-[#B45309] mb-1">裁判 CoT 依据 / 人工批注</div>
            <p class="text-sm text-doraInk whitespace-pre-wrap leading-relaxed">{{ activeLog.reasoning || '(无)' }}</p>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
            <div class="p-3 bg-[#E0F4FF]/60 border-2 border-doraInk/30 rounded">
              <div class="font-bold text-xs text-doraBlue mb-1">用户输入 (Input)</div>
              <pre class="text-xs whitespace-pre-wrap break-words max-h-56 overflow-auto">{{ activeLog.trace_input || '(无)' }}</pre>
            </div>
            <div class="p-3 bg-[#F8FAFC] border-2 border-doraInk/30 rounded">
              <div class="font-bold text-xs text-doraInk mb-1">Agent 实际输出 (Output)</div>
              <pre class="text-xs whitespace-pre-wrap break-words max-h-56 overflow-auto">{{ activeLog.trace_output || '(无)' }}</pre>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
