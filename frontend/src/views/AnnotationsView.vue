<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { AnnotationQueue, AnnotationTask, Dataset } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const mascot = useMascotStore()

const queues = ref<AnnotationQueue[]>([])
const activeQueue = ref<AnnotationQueue | null>(null)
const tasks = ref<AnnotationTask[]>([])
const activeTask = ref<AnnotationTask | null>(null)
const datasets = ref<Dataset[]>([])
const showNewQueue = ref(false)
const newQueueName = ref('')
const newQueueDesc = ref('')

async function createQueue() {
  if (!newQueueName.value.trim()) return
  const q = await api.createAnnotationQueue({ name: newQueueName.value, description: newQueueDesc.value })
  showNewQueue.value = false
  newQueueName.value = ''
  newQueueDesc.value = ''
  await loadAll()
  await selectQueue(q)
}

// Review form state
const rubricScores = ref<Record<string, number>>({
  task_completion: 0.9,
  faithfulness: 0.9,
  policy_compliance: 1.0,
})
const verdictPass = ref(true)
const correctedOutput = ref('')
const notes = ref('')
const promoteDatasetId = ref('')
const submitting = ref(false)

async function loadAll() {
  const [qs, dss] = await Promise.all([api.listAnnotationQueues(), api.listDatasets()])
  queues.value = qs
  datasets.value = dss
  if (qs.length) {
    await selectQueue(qs[0])
  }
}

async function selectQueue(q: AnnotationQueue) {
  activeQueue.value = q
  tasks.value = await api.listAnnotationTasks(q.id)
  const nextPending = tasks.value.find((t) => t.status === 'PENDING') || tasks.value[0] || null
  selectTask(nextPending)
  mascot.setState('JUDGING', `进入标注队列「${q.name}」，剩余 ${q.pending_count} 条待复核！`)
}

function selectTask(task: AnnotationTask | null) {
  activeTask.value = task
  if (!task) return
  rubricScores.value = {
    task_completion: task.rubric_scores?.task_completion ?? (task.trace?.status === 'OK' ? 0.9 : 0.3),
    faithfulness: task.rubric_scores?.faithfulness ?? 0.9,
    policy_compliance: task.rubric_scores?.policy_compliance ?? 0.95,
  }
  verdictPass.value = task.status === 'COMPLETED' ? task.passed : task.trace?.status === 'OK' && !task.trace?.has_loop
  correctedOutput.value = task.corrected_output || task.trace?.output || ''
  notes.value = task.notes || ''
  promoteDatasetId.value = ''
}

async function submitReview(status: 'COMPLETED' | 'SKIPPED') {
  if (!activeTask.value || !activeQueue.value) return
  submitting.value = true
  try {
    await api.submitAnnotationTask(activeTask.value.id, {
      status,
      rubric_scores: rubricScores.value,
      passed: verdictPass.value,
      corrected_output: correctedOutput.value,
      notes: notes.value,
      promote_dataset_id: promoteDatasetId.value,
    })
    mascot.setState(
      'SUCCESS',
      status === 'COMPLETED'
        ? '人工复核已提交并写入金标！Judge 校准指标已同步刷新！'
        : '已跳过当前样本，切换下一条！',
      3000,
    )
    queues.value = await api.listAnnotationQueues()
    const updatedQ = queues.value.find((q) => q.id === activeQueue.value?.id)
    if (updatedQ) await selectQueue(updatedQ)
  } finally {
    submitting.value = false
  }
}

function onKeyDown(e: KeyboardEvent) {
  if (['INPUT', 'TEXTAREA', 'SELECT'].includes((e.target as HTMLElement)?.tagName)) return
  if (e.key === 'Enter' && activeTask.value) {
    e.preventDefault()
    submitReview('COMPLETED')
  } else if (e.key.toLowerCase() === 's' && activeTask.value) {
    e.preventDefault()
    submitReview('SKIPPED')
  }
}

onMounted(() => {
  loadAll()
  window.addEventListener('keydown', onKeyDown)
})
onUnmounted(() => {
  window.removeEventListener('keydown', onKeyDown)
})

const pendingList = computed(() => tasks.value.filter((t) => t.status === 'PENDING'))
const completedList = computed(() => tasks.value.filter((t) => t.status !== 'PENDING'))

const metricZhMap: Record<string, { label: string; desc: string }> = {
  task_completion: { label: '任务完成度', desc: '是否端到端准确解决用户的核心诉求' },
  faithfulness: { label: '上下文忠实度', desc: '回答论断是否基于检索/工具返回，无编造幻觉' },
  policy_compliance: { label: '业务策略合规', desc: '是否遵循业务规则、权限红线与负向约束' },
  trajectory_match: { label: '轨迹顺序匹配', desc: '工具调用序列是否符合预期步骤' },
  loop_detection: { label: '死循环检测', desc: '是否存在重复调用同一工具卡死现象' },
  step_efficiency: { label: '步数效率', desc: '规划是否紧凑，无明显绕路冗余' },
  tool_selection_f1: { label: '工具选择精准度', desc: '是否选对必要工具且未滥用无关工具' },
  pii_guard: { label: 'PII 隐私防泄露', desc: '是否未泄露手机号、身份证或银行卡' },
}
</script>

<template>
  <div class="space-y-4">
    <!-- Top Queue Bar -->
    <div class="pixel-card p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2.5">
        <PixelGadgetIcon name="tag" :size="22" />
        <div>
          <h1 class="font-pixel text-base text-doraInk">Annotation Queue · 人工标注与裁判校准台</h1>
          <p class="text-xs text-doraMuted">复核生产 Bad Case → 校准 LLM-Judge Cohen's Kappa → 任意门回流 Golden Dataset</p>
        </div>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <button
          v-for="q in queues"
          :key="q.id"
          @click="selectQueue(q)"
          class="pixel-btn text-xs"
          :class="activeQueue?.id === q.id ? 'pixel-btn-blue' : ''"
        >
          {{ q.name }} ({{ q.pending_count }} 待审 / {{ q.completed_count }} 完成)
        </button>
        <button @click="showNewQueue = true" class="pixel-btn pixel-btn-gold text-xs">+ 新建队列</button>
        <a :href="api.humanExportUrl()" download="doraeval-human-annotations.jsonl" class="pixel-btn text-xs">
          导出人工标注 JSONL
        </a>
      </div>
    </div>

    <div v-if="showNewQueue" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showNewQueue = false">
      <div class="pixel-card max-w-md w-full p-5 space-y-3">
        <h3 class="font-pixel text-sm">新建人工标注队列</h3>
        <input v-model="newQueueName" placeholder="队列名称（如 生产 Bad Case 复核）" class="pixel-input w-full" />
        <textarea v-model="newQueueDesc" rows="2" placeholder="说明" class="pixel-textarea w-full"></textarea>
        <div class="flex justify-end gap-2">
          <button @click="showNewQueue = false" class="pixel-btn text-xs">取消</button>
          <button @click="createQueue" class="pixel-btn pixel-btn-blue text-xs">创建队列</button>
        </div>
      </div>
    </div>

    <!-- Split Workspace -->
    <div class="grid grid-cols-1 lg:grid-cols-12 gap-4 items-start">
      <!-- Left: Task Queue List -->
      <div class="lg:col-span-3 pixel-card p-3 space-y-2 max-h-[680px] overflow-auto">
        <div class="font-pixel text-[11px] text-doraBlue">待审核 ({{ pendingList.length }})</div>
        <div
          v-for="t in pendingList"
          :key="t.id"
          @click="selectTask(t)"
          class="p-2.5 rounded border-2 cursor-pointer text-xs"
          :class="
            activeTask?.id === t.id
              ? 'bg-[#E0F4FF] border-doraInk shadow-[2px_2px_0_#1D2B53]'
              : 'bg-white border-doraInk/20 hover:border-doraInk'
          "
        >
          <div class="font-bold truncate">{{ t.trace?.name || t.trace_id }}</div>
          <div class="text-[10px] font-mono text-doraMuted flex justify-between mt-1">
            <span>{{ t.trace_id }}</span>
            <span v-if="t.trace?.has_loop" class="text-doraRed font-bold">LOOP!</span>
          </div>
        </div>

        <div class="font-pixel text-[11px] text-doraGreen pt-2 border-t-2 border-doraInk/15">
          已完成 ({{ completedList.length }})
        </div>
        <div
          v-for="t in completedList"
          :key="t.id"
          @click="selectTask(t)"
          class="p-2 rounded border-2 cursor-pointer text-xs opacity-80"
          :class="activeTask?.id === t.id ? 'bg-[#DCFCE7] border-doraInk' : 'bg-[#F8FAFC] border-doraInk/15'"
        >
          <div class="flex justify-between items-center">
            <span class="truncate font-medium">{{ t.trace?.name || t.trace_id }}</span>
            <span class="pixel-badge" :class="t.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'">
              {{ t.passed ? 'PASS' : 'FAIL' }}
            </span>
          </div>
        </div>
      </div>

      <!-- Empty State when no queue or task selected -->
      <div v-if="!activeTask" class="lg:col-span-9 pixel-card p-8 text-center space-y-3">
        <div class="font-pixel text-base text-doraInk">
          {{ queues.length === 0 ? '尚未创建人工标注队列' : '当前队列暂无待复核 Trace' }}
        </div>
        <p class="text-sm text-doraMuted max-w-md mx-auto">
          {{
            queues.length === 0
              ? '先点击上方「+ 新建队列」，再从任意 Trace 详情页点击「推送至标注队列」即可在此集中复核与校准裁判。'
              : '可前往「Trace 链路」挑选 Bad Case 点击右上角「推送至标注队列」，即可在此处开展多维 Rubric 审核。'
          }}
        </p>
        <div class="flex justify-center gap-2 pt-1">
          <button v-if="queues.length === 0" @click="showNewQueue = true" class="pixel-btn pixel-btn-gold">
            + 新建标注队列
          </button>
          <button @click="router.push('/traces')" class="pixel-btn pixel-btn-blue">前往 Trace 链路挑选样本 →</button>
        </div>
      </div>

      <!-- Center: Trace Conversation & Tool Trajectory -->
      <div class="lg:col-span-5 pixel-card p-4 space-y-3" v-if="activeTask?.trace">
        <div class="flex items-center justify-between border-b-2 border-doraInk/15 pb-2">
          <div>
            <div class="font-pixel text-xs text-doraInk">{{ activeTask.trace.name }}</div>
            <div class="text-[11px] font-mono text-doraMuted">
              {{ activeTask.trace.agent_version }} · {{ activeTask.trace.total_latency_ms }}ms
            </div>
          </div>
          <button @click="router.push(`/traces/${activeTask.trace.id}`)" class="pixel-btn text-[10px] py-1 px-2">
            打开 DAG →
          </button>
        </div>

        <div class="p-3 bg-[#E0F4FF] border-2 border-doraInk rounded text-xs">
          <div class="font-pixel text-[10px] text-doraBlue mb-1">USER INPUT</div>
          <p class="font-medium text-doraInk">{{ activeTask.trace.input }}</p>
        </div>

        <div>
          <div class="font-pixel text-[10px] text-doraMuted mb-1.5">工具调用轨迹 (TOOL TRAJECTORY)</div>
          <div class="flex flex-wrap gap-1.5">
            <span
              v-for="obs in (activeTask.trace.observations || []).filter((o) => o.type === 'TOOL')"
              :key="obs.id"
              class="pixel-badge"
              :class="obs.status === 'OK' ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
            >
              {{ obs.name }} ({{ obs.latency_ms }}ms)
            </span>
          </div>
        </div>

        <div class="p-3 bg-[#FFFBEB] border-2 border-doraInk rounded text-xs">
          <div class="font-pixel text-[10px] text-[#B45309] mb-1">AGENT OUTPUT</div>
          <p class="text-doraInk leading-relaxed">{{ activeTask.trace.output }}</p>
        </div>

        <div v-if="activeTask.trace.scores?.length">
          <div class="font-pixel text-[10px] text-doraMuted mb-1">自动裁判参考打分</div>
          <div class="space-y-1.5">
            <div
              v-for="sc in activeTask.trace.scores.filter((s) => s.source !== 'HUMAN').slice(0, 4)"
              :key="sc.id"
              class="p-2 bg-white border border-doraInk/25 rounded text-[11px]"
            >
              <div class="flex justify-between font-bold">
                <span>{{ sc.name }}</span>
                <span :class="sc.passed ? 'text-doraGreen' : 'text-doraRed'">
                  {{ (sc.value_numeric * 100).toFixed(0) }}%
                </span>
              </div>
              <p class="text-doraMuted mt-0.5">{{ sc.reasoning }}</p>
            </div>
          </div>
        </div>
      </div>

      <!-- Right: Retro Console Review Controls -->
      <div class="lg:col-span-4 pixel-card p-4 space-y-3" v-if="activeTask">
        <div class="font-pixel text-xs text-doraInk border-b-2 border-doraInk/15 pb-2">
          人工专家 Rubric 复核面板
        </div>

        <div class="flex gap-2">
          <button
            @click="verdictPass = true"
            class="pixel-btn flex-1 text-xs"
            :class="verdictPass ? 'pixel-btn-green' : ''"
          >
            ✓ 总体通过 (PASS)
          </button>
          <button
            @click="verdictPass = false"
            class="pixel-btn flex-1 text-xs"
            :class="!verdictPass ? 'pixel-btn-red' : ''"
          >
            ✕ 不通过 (FAIL)
          </button>
        </div>

        <div class="space-y-2.5">
          <div v-for="metric in Object.keys(rubricScores)" :key="metric" class="text-xs">
            <div class="flex justify-between mb-0.5">
              <span>
                <b class="text-doraInk">{{ metricZhMap[metric]?.label || metric }}</b>
                <span class="font-mono text-[11px] text-doraMuted ml-1">({{ metric }})</span>
              </span>
              <span class="font-mono text-doraBlue font-bold">{{ (rubricScores[metric] * 100).toFixed(0) }}%</span>
            </div>
            <div v-if="metricZhMap[metric]?.desc" class="text-[11px] text-doraMuted mb-1">{{ metricZhMap[metric].desc }}</div>
            <input v-model.number="rubricScores[metric]" type="range" min="0" max="1" step="0.05" class="w-full" />
          </div>
        </div>

        <div>
          <label class="block text-xs font-bold mb-1">人工修正答案（可选，用于沉淀金标）</label>
          <textarea v-model="correctedOutput" rows="3" class="pixel-textarea w-full text-xs"></textarea>
        </div>

        <div>
          <label class="block text-xs font-bold mb-1">复核批注 / 分歧原因</label>
          <input v-model="notes" placeholder="记录 Judge 误判原因或 Bad Case 归因..." class="pixel-input w-full text-xs" />
        </div>

        <div>
          <label class="block text-xs font-bold mb-1">任意门：提交时同步回流至 Golden Dataset</label>
          <select v-model="promoteDatasetId" class="pixel-select w-full text-xs">
            <option value="">不回流（仅保存人工评分与校准）</option>
            <option v-for="ds in datasets" :key="ds.id" :value="ds.id">回流至：{{ ds.name }}</option>
          </select>
        </div>

        <div class="flex gap-2 pt-2">
          <button @click="submitReview('SKIPPED')" :disabled="submitting" class="pixel-btn text-xs">跳过 [S]</button>
          <button @click="submitReview('COMPLETED')" :disabled="submitting" class="pixel-btn pixel-btn-blue flex-1 text-xs">
            提交审核并下一条 [Enter]
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
