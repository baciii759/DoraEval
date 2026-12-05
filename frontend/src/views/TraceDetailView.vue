<script setup lang="ts">
import ScoreBadge from '../components/ScoreBadge.vue'
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import type { Dataset, Evaluator, JudgeSettings, Observation, Trace, TraceGraph } from '../api/types'
import TraceWaterfall from '../components/TraceWaterfall.vue'
import TraceDagGraph from '../components/TraceDagGraph.vue'
import TraceCallLogs from '../components/TraceCallLogs.vue'
import TraceDiagnosisPanel from '../components/TraceDiagnosisPanel.vue'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const route = useRoute()
const router = useRouter()
const mascot = useMascotStore()

const trace = ref<Trace | null>(null)
const graph = ref<TraceGraph | null>(null)
const datasets = ref<Dataset[]>([])
const evaluators = ref<Evaluator[]>([])
const judgeSettings = ref<JudgeSettings | null>(null)
const selectedObs = ref<Observation | null>(null)
const viewMode = ref<'waterfall' | 'dag' | 'split'>('split')
const showPromoteModal = ref(false)
const promoteDatasetId = ref('')
const promoteExpected = ref('')
const toastMsg = ref('')

// On-demand Auto Evaluation
const showEvalPanel = ref(false)
const selectedEvalIds = ref<string[]>([])
const evalRunning = ref(false)

// Quick human score form
const humanMetricKey = ref('task_completion')
const humanScoreVal = ref(0.9)
const humanScoreNote = ref('')

const selectedHumanEval = computed(() =>
  evaluators.value.find((e) => e.metric_key === humanMetricKey.value) || null,
)

const diagnosisPanelRef = ref<InstanceType<typeof TraceDiagnosisPanel> | null>(null)
const errorSpanCount = computed(() => (trace.value?.observations || []).filter((o) => o.status === 'ERROR').length)

function triggerErrorDiagnosis() {
  diagnosisPanelRef.value?.openPanel()
  document.getElementById('trace-diagnosis-panel')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  void diagnosisPanelRef.value?.runDiagnosis('auto')
}

function metricLabel(key: string) {
  const found = evaluators.value.find((e) => e.metric_key === key)
  return found ? found.name : key
}

async function loadData() {
  const id = route.params.id as string
  const [tr, gr, dss, evs, jst] = await Promise.all([
    api.getTrace(id),
    api.getTraceGraph(id),
    api.listDatasets(),
    api.listEvaluators(),
    api.getJudgeSettings(),
  ])
  trace.value = tr
  graph.value = gr
  datasets.value = dss
  evaluators.value = evs
  judgeSettings.value = jst
  if (!selectedEvalIds.value.length) {
    selectedEvalIds.value = evs.filter((e) => e.enabled).map((e) => e.id)
  }
  if (dss.length) promoteDatasetId.value = dss[0].id
  promoteExpected.value = ''
  if (tr.observations?.length) {
    selectedObs.value = tr.observations[0]
  }
  if (tr.has_loop) {
    mascot.setState('ALERT', `放大镜锁定死循环！${gr.loop_detail || '检测到重复工具调用'}，建议沉淀为回归样本！`)
  } else {
    const shortVer = tr.agent_version && tr.agent_version.length > 20 ? tr.agent_version.slice(0, 18) + '…' : tr.agent_version
    mascot.setState('INSPECTING', `正在深度剖析 ${shortVer}，共 ${tr.span_count} 个 Span！`)
  }
}

async function runAutoEvalNow() {
  if (!trace.value || !selectedEvalIds.value.length) return
  evalRunning.value = true
  mascot.setState('JUDGING', `正在对当前 Trace 运行 ${selectedEvalIds.value.length} 个自动评测器...`)
  try {
    const res = await api.evaluateTrace(trace.value.id, { evaluator_ids: selectedEvalIds.value })
    showEvalPanel.value = false
    await loadData()
    const unconf = res.scores.some((s) => s.value_string === 'UNCONFIGURED')
    if (unconf) {
      toastMsg.value = `已完成 ${res.evaluated_count} 项评测（LLM_JUDGE 类需前往「Targets & LLM」配置 API Key 才会输出大模型评分）。`
      mascot.setState('ALERT', '确定性评测已完成！LLM 裁判需先在「Targets & LLM」配置 API Key。', 4500)
    } else {
      toastMsg.value = `已完成 ${res.evaluated_count} 项自动评测！可前往「测评器中心 → 人机校准」对比 Kappa。`
      mascot.setState('SUCCESS', `自动裁判打分完成（共 ${res.evaluated_count} 项）！`, 4000)
    }
    setTimeout(() => (toastMsg.value = ''), 5000)
  } finally {
    evalRunning.value = false
  }
}

onMounted(loadData)

function onSelectNode(nodeId: string) {
  const found = trace.value?.observations?.find((o) => o.id === nodeId)
  if (found) {
    selectedObs.value = found
    mascot.playClick()
  }
}

async function promoteToDataset() {
  if (!trace.value) return
  await api.promoteTrace(trace.value.id, {
    target: 'dataset',
    dataset_id: promoteDatasetId.value,
    expected_output: promoteExpected.value,
  })
  showPromoteModal.value = false
  toastMsg.value = '已保存到数据集，可在样本编辑中复核金标。'
  mascot.setState('SUCCESS', '任意门传送成功！该 Trace 与工具轨迹已存入测评集！', 3500)
  setTimeout(() => (toastMsg.value = ''), 3500)
}

async function sendToAnnotationQueue() {
  if (!trace.value) return
  await api.promoteTrace(trace.value.id, { target: 'annotation_queue' })
  toastMsg.value = '已推送至人工标注复核队列！'
  mascot.setState('JUDGING', '已将此 Trace 送入人工标注台等待专家审核！', 3000)
  setTimeout(() => (toastMsg.value = ''), 3500)
}

async function submitQuickHumanScore() {
  if (!trace.value) return
  const threshold = selectedHumanEval.value?.pass_threshold ?? 0.7
  await api.createScore({
    trace_id: trace.value.id,
    name: humanMetricKey.value,
    evaluator_id: selectedHumanEval.value?.id,
    value_numeric: humanScoreVal.value,
    passed: humanScoreVal.value >= threshold,
    reasoning: humanScoreNote.value || '人工快评打分',
    source: 'HUMAN',
    author: 'engineer',
  })
  humanScoreNote.value = ''
  await loadData()
  mascot.setState('SUCCESS', '人工评分已写入！已自动同步参与 Judge 校准统计！', 3000)
}
</script>

<template>
  <div v-if="trace" class="space-y-4">
    <!-- Top Banner -->
    <div class="pixel-card p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-3 min-w-0">
        <button @click="router.push('/traces')" class="pixel-btn text-xs py-1 px-2.5">← 返回</button>
        <div class="min-w-0">
          <div class="flex items-center gap-2 flex-wrap">
            <h1 class="font-pixel text-sm text-doraInk truncate">{{ trace.name }}</h1>
            <span
              class="pixel-badge"
              :class="trace.status === 'OK' ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
            >
              {{ trace.status }}
            </span>
            <span v-if="trace.has_loop" class="pixel-badge bg-doraRed text-white animate-pixel-shake">
              ⚠ LOOP ALERT
            </span>
            <button
              v-if="trace.session_id"
              @click="router.push(`/sessions/${encodeURIComponent(trace.session_id)}`)"
              class="pixel-badge bg-[#EAF6FF] text-doraBlue hover:bg-doraBlue hover:text-white transition cursor-pointer"
              :title="`查看 Session ${trace.session_id} 的全部多轮对话聚合分析`"
            >
              💬 所属 Session: {{ trace.session_id.slice(0, 12) }}{{ trace.session_id.length > 12 ? '…' : '' }} →
            </button>
          </div>
          <div class="text-xs font-mono text-doraMuted mt-0.5">
            ID: {{ trace.id }} · Agent: {{ trace.agent_version }} · Latency: {{ trace.total_latency_ms }}ms · Tokens:
            {{ trace.total_tokens }} · Cost: ${{ trace.total_cost_usd.toFixed(4) }}
          </div>
        </div>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <button
          v-if="trace.status === 'ERROR' || errorSpanCount > 0 || trace.has_loop"
          @click="triggerErrorDiagnosis"
          class="pixel-btn pixel-btn-red text-xs"
        >
          🩺 异常诊断分析
        </button>
        <button @click="showPromoteModal = true" class="pixel-btn pixel-btn-pink text-xs">
          <PixelGadgetIcon name="door" :size="15" />
          任意门: 沉淀至测评集
        </button>
        <button @click="sendToAnnotationQueue" class="pixel-btn pixel-btn-gold text-xs">
          <PixelGadgetIcon name="tag" :size="15" />
          推送至标注队列
        </button>
      </div>
    </div>

    <div v-if="toastMsg" class="pixel-card-sm p-3 bg-[#DCFCE7] text-doraGreen font-bold text-xs">
      ✓ {{ toastMsg }}
    </div>

    <TraceCallLogs :trace-id="trace.id" :selected-id="selectedObs?.id" @select="onSelectNode" />

    <TraceDiagnosisPanel
      ref="diagnosisPanelRef"
      :trace-id="trace.id"
      :trace-status="trace.status"
      :error-span-count="errorSpanCount"
      :has-loop="trace.has_loop"
      @select="onSelectNode"
    />

    <!-- View Mode Toggle -->
    <div class="flex items-center gap-2">
      <button
        @click="viewMode = 'split'"
        class="pixel-btn text-xs"
        :class="viewMode === 'split' ? 'pixel-btn-blue' : ''"
      >
        ⚡ 瀑布流 + DAG 双视图
      </button>
      <button
        @click="viewMode = 'waterfall'"
        class="pixel-btn text-xs"
        :class="viewMode === 'waterfall' ? 'pixel-btn-blue' : ''"
      >
        ▋ 仅瀑布流 Waterfall
      </button>
      <button
        @click="viewMode = 'dag'"
        class="pixel-btn text-xs"
        :class="viewMode === 'dag' ? 'pixel-btn-blue' : ''"
      >
        🕸 仅 DAG 执行拓扑
      </button>
    </div>

    <!-- Main Debugger Workspace -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
      <!-- Left: Waterfall & DAG -->
      <div class="lg:col-span-7 space-y-4">
        <div v-if="viewMode === 'waterfall' || viewMode === 'split'" class="pixel-card p-4">
          <TraceWaterfall
            :observations="trace.observations || []"
            :selected-id="selectedObs?.id"
            @select="(o) => { selectedObs = o; mascot.playClick() }"
          />
        </div>

        <div v-if="viewMode === 'dag' || viewMode === 'split'" class="pixel-card p-4">
          <div class="flex items-center justify-between mb-2">
            <span class="font-pixel text-xs text-doraInk">AGENT EXECUTION DAG · 交互式执行拓扑图</span>
            <span class="text-[11px] text-doraMuted">支持拖拽缩放 · 点击节点联动右侧详情</span>
          </div>
          <TraceDagGraph :graph="graph" :selected-id="selectedObs?.id" @select-node="onSelectNode" />
        </div>
      </div>

      <!-- Right: Span Inspector & Scores -->
      <div class="lg:col-span-5 space-y-4">
        <!-- Selected Span Details -->
        <div class="pixel-card p-4" v-if="selectedObs">
          <div class="flex items-center justify-between border-b-2 border-doraInk/20 pb-2 mb-3">
            <div>
              <span class="pixel-badge bg-doraBlue text-white mr-2">{{ selectedObs.type }}</span>
              <span class="font-pixel text-xs text-doraInk">{{ selectedObs.name }}</span>
            </div>
            <span class="font-mono text-xs font-bold">{{ selectedObs.latency_ms }}ms</span>
          </div>

          <div class="space-y-3 text-xs">
            <div v-if="selectedObs.status === 'ERROR'" class="p-2 bg-[#FEE2E2] border-2 border-doraRed rounded text-doraRed font-bold">
              ERROR: {{ selectedObs.status_message || 'Span 执行异常' }}
            </div>

            <div>
              <div class="font-pixel text-[10px] text-doraMuted mb-1">INPUT PAYLOAD</div>
              <pre class="p-2.5 bg-[#F8FAFC] border-2 border-doraInk/30 rounded font-mono text-[11px] whitespace-pre-wrap break-all max-h-40 overflow-auto">{{ selectedObs.input || '(empty)' }}</pre>
            </div>

            <div>
              <div class="font-pixel text-[10px] text-doraMuted mb-1">OUTPUT PAYLOAD</div>
              <pre class="p-2.5 bg-[#FFFBEB] border-2 border-doraInk/30 rounded font-mono text-[11px] whitespace-pre-wrap break-all max-h-44 overflow-auto">{{ selectedObs.output || '(empty)' }}</pre>
            </div>

            <div v-if="selectedObs.model || selectedObs.input_tokens > 0" class="grid grid-cols-3 gap-2">
              <div class="p-2 bg-[#EAF6FF] border-2 border-doraInk/30 rounded text-center">
                <div class="text-[10px] text-doraMuted">MODEL</div>
                <div class="font-bold truncate">{{ selectedObs.model || '-' }}</div>
              </div>
              <div class="p-2 bg-[#EAF6FF] border-2 border-doraInk/30 rounded text-center">
                <div class="text-[10px] text-doraMuted">TOKENS (IN/OUT)</div>
                <div class="font-bold">{{ selectedObs.input_tokens }} / {{ selectedObs.output_tokens }}</div>
              </div>
              <div class="p-2 bg-[#FFEDD5] border-2 border-doraInk/30 rounded text-center">
                <div class="text-[10px] text-doraMuted">COST</div>
                <div class="font-bold">${{ selectedObs.cost_usd.toFixed(5) }}</div>
              </div>
            </div>

            <div v-if="selectedObs.attributes && Object.keys(selectedObs.attributes).length">
              <div class="font-pixel text-[10px] text-doraMuted mb-1">OTEL / OPENINFERENCE ATTRIBUTES</div>
              <div class="bg-[#F8FAFC] border-2 border-doraInk/20 rounded p-2 space-y-1 max-h-36 overflow-auto font-mono text-[11px]">
                <div v-for="(val, key) in selectedObs.attributes" :key="key" class="flex justify-between gap-2">
                  <span class="text-doraBlue font-semibold">{{ key }}</span>
                  <span class="text-doraInk truncate">{{ val }}</span>
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- Attached Scores & Judge CoT Reasoning -->
        <div class="pixel-card p-4">
          <div class="flex items-center justify-between gap-2 mb-3">
            <h3 class="font-pixel text-xs text-doraInk flex items-center gap-1.5">
              <PixelGadgetIcon name="star" :size="16" />
              评测得分与裁判 CoT 依据 ({{ trace.scores?.length || 0 }})
            </h3>
            <button @click="showEvalPanel = !showEvalPanel" class="pixel-btn pixel-btn-blue text-xs py-1 px-2.5">
              ⚡ 立即运行自动评测
            </button>
          </div>

          <!-- Inline On-Demand Auto Evaluator Runner -->
          <div v-if="showEvalPanel" class="mb-3 p-3 bg-[#EAF6FF] border-2 border-doraInk rounded space-y-2.5">
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-xs text-doraInk">选择要对本条 Trace 运行的自动评测器：</span>
              <button
                v-if="judgeSettings && !judgeSettings.has_api_key"
                @click="router.push('/targets')"
                class="text-xs font-bold text-doraRed underline"
              >
                未配置 Judge Key → 去配置
              </button>
            </div>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-1.5 max-h-40 overflow-auto p-2 bg-white border border-doraInk/25 rounded">
              <label v-for="ev in evaluators" :key="ev.id" class="flex items-center gap-1.5 text-xs cursor-pointer">
                <input type="checkbox" :value="ev.id" v-model="selectedEvalIds" class="accent-[#009EE3]" />
                <span class="truncate">{{ ev.name }}</span>
                <span class="pixel-badge bg-[#F1F5F9] text-[10px]">{{ ev.type }}</span>
              </label>
            </div>
            <div class="flex justify-end gap-2">
              <button @click="showEvalPanel = false" class="pixel-btn text-xs py-1">取消</button>
              <button @click="runAutoEvalNow" :disabled="evalRunning || !selectedEvalIds.length" class="pixel-btn pixel-btn-gold text-xs py-1">
                {{ evalRunning ? '裁判打分中...' : `开始评测 (${selectedEvalIds.length} 项)` }}
              </button>
            </div>
          </div>

          <div class="space-y-2.5 max-h-[460px] overflow-auto pr-1">
            <div
              v-for="sc in trace.scores || []"
              :key="sc.id"
              class="p-3 rounded border-2 border-doraInk/30 bg-white"
            >
              <div class="flex items-center justify-between gap-2">
                <div class="flex items-center gap-1.5 flex-wrap">
                  <span class="font-pixel text-xs text-doraInk">{{ metricLabel(sc.name) }}</span>
                  <span class="font-mono text-[10px] text-doraMuted">{{ sc.name }}</span>
                  <span class="pixel-badge bg-[#EAF6FF] text-doraBlue">{{ sc.source }}</span>
                </div>
                <ScoreBadge :score="sc"/>
              </div>
              <p v-if="sc.reasoning" class="text-xs text-doraMuted mt-1.5 leading-relaxed whitespace-pre-wrap">
                {{ sc.reasoning }}
              </p>
            </div>
          </div>

          <!-- Quick Human Feedback -->
          <div class="mt-4 pt-3 border-t-2 border-doraInk/15 space-y-2">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="font-pixel text-xs text-doraInk">快捷人工复核打分 (参与 Judge 校准)</div>
              <select v-model="humanMetricKey" class="pixel-select text-xs py-1 px-2 max-w-[260px]">
                <option v-for="ev in evaluators" :key="ev.id" :value="ev.metric_key">
                  {{ ev.name }} ({{ ev.metric_key }})
                </option>
              </select>
            </div>
            <div
              v-if="selectedHumanEval"
              class="p-2 bg-[#F8FAFC] border border-doraInk/20 rounded text-xs text-doraMuted leading-relaxed"
            >
              <span class="font-bold text-doraInk">{{ selectedHumanEval.name }}：</span>
              {{ selectedHumanEval.description }}
              <span class="font-mono text-doraBlue ml-1">
                (≥ {{ (selectedHumanEval.pass_threshold * 100).toFixed(0) }}% 判为 PASS)
              </span>
            </div>
            <div class="flex items-center gap-2">
              <input v-model.number="humanScoreVal" type="range" min="0" max="1" step="0.1" class="flex-1" />
              <span class="font-pixel text-xs w-12 text-right">{{ (humanScoreVal * 100).toFixed(0) }}%</span>
            </div>
            <div class="flex gap-2">
              <input v-model="humanScoreNote" placeholder="输入人工复核批注..." class="pixel-input flex-1 text-xs" />
              <button @click="submitQuickHumanScore" class="pixel-btn pixel-btn-green text-xs">提交打分</button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Promote to Dataset Modal -->
    <div
      v-if="showPromoteModal"
      class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4"
      @click.self="showPromoteModal = false"
    >
      <div class="pixel-card max-w-lg w-full p-5 space-y-3">
        <div class="font-pixel text-sm flex items-center gap-2">
          <PixelGadgetIcon name="door" :size="20" />
          任意门：将当前 Trace 沉淀至测评集
        </div>
        <div>
          <label class="block text-xs font-bold mb-1">目标 Golden Dataset</label>
          <select v-model="promoteDatasetId" class="pixel-select w-full">
            <option v-for="ds in datasets" :key="ds.id" :value="ds.id">{{ ds.name }} ({{ ds.item_count }} 条)</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-bold mb-1">预期输出（可修正 Bad Case 答案作为金标）</label>
          <textarea v-model="promoteExpected" placeholder="填写独立核验的参考答案，未确认可留空" rows="3" class="pixel-textarea w-full"></textarea>
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showPromoteModal = false" class="pixel-btn text-xs">取消</button>
          <button @click="promoteToDataset" class="pixel-btn pixel-btn-pink text-xs">确认传送沉淀</button>
        </div>
      </div>
    </div>
  </div>
</template>
