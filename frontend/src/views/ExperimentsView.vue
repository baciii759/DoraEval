<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { AgentTarget, Dataset, Evaluator, Experiment, ExperimentRun } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const mascot = useMascotStore()

const experiments = ref<Experiment[]>([])
const datasets = ref<Dataset[]>([])
const targets = ref<AgentTarget[]>([])
const evaluators = ref<Evaluator[]>([])

const selectedForCompare = ref<string[]>(['exp_baseline_v1', 'exp_candidate_v2'])
const expandedExpId = ref('')
const expandedRuns = ref<ExperimentRun[]>([])

const showCreateModal = ref(false)
const createForm = ref({
  name: '',
  description: '',
  dataset_id: '',
  target_id: '',
  evaluator_ids: [] as string[],
  trials_per_item: 3,
})

const liveProgress = ref<Record<string, { completed: number; total: number; msg: string }>>({})
const eventSources: EventSource[] = []

async function loadAll() {
  const [exps, dss, tgts, evs] = await Promise.all([
    api.listExperiments(),
    api.listDatasets(),
    api.listTargets(),
    api.listEvaluators(),
  ])
  experiments.value = exps
  datasets.value = dss
  targets.value = tgts
  evaluators.value = evs

  if (!createForm.value.dataset_id && dss.length) createForm.value.dataset_id = dss[0].id
  if (!createForm.value.target_id && tgts.length) createForm.value.target_id = tgts[Math.min(1, tgts.length - 1)].id
  if (!createForm.value.evaluator_ids.length) {
    createForm.value.evaluator_ids = evs.filter((e) => e.enabled).map((e) => e.id)
  }
}

onMounted(loadAll)
onUnmounted(() => {
  eventSources.forEach((es) => es.close())
})

function toggleCompareSelect(id: string) {
  const idx = selectedForCompare.value.indexOf(id)
  if (idx >= 0) {
    selectedForCompare.value.splice(idx, 1)
  } else {
    if (selectedForCompare.value.length >= 2) {
      selectedForCompare.value.shift()
    }
    selectedForCompare.value.push(id)
  }
}

function goCompare() {
  if (selectedForCompare.value.length < 2) return
  router.push(`/experiments/compare?ids=${selectedForCompare.value[0]},${selectedForCompare.value[1]}`)
}

async function toggleRuns(expId: string) {
  if (expandedExpId.value === expId) {
    expandedExpId.value = ''
    return
  }
  expandedExpId.value = expId
  expandedRuns.value = await api.listExperimentRuns(expId)
}

async function launchExperiment() {
  if (!createForm.value.name.trim()) {
    createForm.value.name = `Eval Run · ${new Date().toLocaleTimeString()}`
  }
  const exp = await api.createExperiment({
    ...createForm.value,
    auto_run: true,
  })
  showCreateModal.value = false
  createForm.value.name = ''
  await loadAll()
  subscribeSSE(exp.id)
}

function subscribeSSE(expId: string) {
  mascot.setState('FLYING', '竹蜻蜓起飞！正在通过 SSE 实时追踪多 Trial 实验进度...')
  const es = api.streamExperiment(expId, async (evt) => {
    liveProgress.value[expId] = {
      completed: evt.completed_runs,
      total: evt.total_runs,
      msg: evt.message || '',
    }
    const target = experiments.value.find((e) => e.id === expId)
    if (target) {
      target.status = evt.status
      target.completed_runs = evt.completed_runs
      target.total_runs = evt.total_runs
      if (evt.summary) target.summary = evt.summary
    }
    if (evt.status === 'COMPLETED') {
      es.close()
      mascot.setState('SUCCESS', evt.message || '实验全部完成！快来横向对比 Diff 矩阵！', 4500)
      await loadAll()
    }
  })
  eventSources.push(es)
}
</script>

<template>
  <div class="space-y-4">
    <!-- Top Header -->
    <div class="pixel-card p-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2.5">
        <PixelGadgetIcon name="flask" :size="24" />
        <div>
          <h1 class="font-pixel text-base text-doraInk">Experiments · 多 Trial 并发测评实验</h1>
          <p class="text-xs text-doraMuted">原生计算 pass@1 / pass@k / pass^k 一致性稳定性与 CPST 单次成功成本</p>
        </div>
      </div>

      <div class="flex items-center gap-2 flex-wrap">
        <button
          @click="goCompare"
          :disabled="selectedForCompare.length < 2"
          class="pixel-btn pixel-btn-pink text-xs"
        >
          <PixelGadgetIcon name="door" :size="15" />
          横向对比 Diff ({{ selectedForCompare.length }}/2)
        </button>
        <button @click="showCreateModal = true" class="pixel-btn pixel-btn-blue text-xs">
          <PixelGadgetIcon name="copter" :size="15" />
          + 发起新实验
        </button>
      </div>
    </div>

    <!-- Experiment Cards -->
    <div class="space-y-3">
      <div v-for="exp in experiments" :key="exp.id" class="pixel-card p-4 space-y-3">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="flex items-start gap-3">
            <input
              type="checkbox"
              :checked="selectedForCompare.includes(exp.id)"
              @change="toggleCompareSelect(exp.id)"
              class="mt-1 w-4 h-4 accent-[#009EE3] cursor-pointer"
              title="勾选任意 2 个实验进入横向 Diff 对比"
            />
            <div>
              <div class="flex items-center gap-2 flex-wrap">
                <h2 class="font-pixel text-sm text-doraInk">{{ exp.name }}</h2>
                <span
                  class="pixel-badge"
                  :class="
                    exp.status === 'COMPLETED'
                      ? 'bg-[#DCFCE7] text-doraGreen'
                      : exp.status === 'RUNNING'
                        ? 'bg-[#FEF3C7] text-[#B45309] animate-pulse'
                        : 'bg-gray-100'
                  "
                >
                  {{ exp.status }}
                </span>
                <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">k={{ exp.trials_per_item }} Trials</span>
              </div>
              <p class="text-xs text-doraMuted mt-0.5">
                Dataset: <b>{{ exp.dataset_name }}</b> · Target: <b>{{ exp.target_name }}</b> ({{ exp.prompt_version }})
              </p>
            </div>
          </div>

          <div class="flex items-center gap-2">
            <button @click="toggleRuns(exp.id)" class="pixel-btn text-xs py-1">
              {{ expandedExpId === exp.id ? '收起明细' : `展开明细 (${exp.completed_runs})` }}
            </button>
          </div>
        </div>

        <!-- Live SSE Progress Bar -->
        <div v-if="exp.status === 'RUNNING'" class="space-y-1">
          <div class="flex justify-between text-xs font-mono">
            <span class="text-doraBlue font-bold">{{ liveProgress[exp.id]?.msg || '执行中...' }}</span>
            <span>{{ exp.completed_runs }} / {{ exp.total_runs }}</span>
          </div>
          <div class="w-full h-4 bg-[#EAF6FF] border-2 border-doraInk rounded-sm overflow-hidden">
            <div
              class="h-full bg-[#009EE3] transition-all duration-200"
              :style="{ width: `${exp.total_runs ? Math.round((exp.completed_runs / exp.total_runs) * 100) : 10}%` }"
            ></div>
          </div>
        </div>

        <!-- Summary Metrics Strip -->
        <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-6 gap-2.5 text-center">
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">PASS@1</div>
            <div class="font-pixel text-base text-doraInk">{{ (exp.summary.pass_at_1 * 100).toFixed(1) }}%</div>
          </div>
          <div class="p-2 bg-[#E0F4FF] border-2 border-doraInk/40 rounded">
            <div class="font-pixel text-[10px] text-doraBlue">PASS^{{ exp.trials_per_item }} 稳定性</div>
            <div class="font-pixel text-base text-doraBlue">{{ (exp.summary.pass_power_k * 100).toFixed(1) }}%</div>
          </div>
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">TASK COMP</div>
            <div class="font-pixel text-base text-doraGreen">
              {{ ((exp.summary.metric_averages?.task_completion || 0) * 100).toFixed(1) }}%
            </div>
          </div>
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">TOOL F1</div>
            <div class="font-pixel text-base text-doraInk">
              {{ ((exp.summary.metric_averages?.tool_selection_f1 || 0) * 100).toFixed(1) }}%
            </div>
          </div>
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">P95 LATENCY</div>
            <div class="font-pixel text-base text-doraInk">{{ Math.round(exp.summary.p95_latency_ms) }}ms</div>
          </div>
          <div class="p-2 bg-[#FFEDD5] border-2 border-doraInk/30 rounded">
            <div class="font-pixel text-[10px] text-[#C2410C]">CPST 铜锣烧</div>
            <div class="font-pixel text-base text-[#C2410C]">${{ exp.summary.cpst_usd.toFixed(4) }}</div>
          </div>
        </div>

        <!-- Expanded Trial Runs Table -->
        <div v-if="expandedExpId === exp.id" class="pt-2 border-t-2 border-doraInk/15 overflow-x-auto">
          <table class="pixel-table">
            <thead>
              <tr>
                <th>Sample / Trial</th>
                <th>输入</th>
                <th>实际输出</th>
                <th>判定</th>
                <th>耗时 / 成本</th>
                <th>Trace</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="rn in expandedRuns" :key="rn.id">
                <td class="font-mono text-xs whitespace-nowrap">
                  {{ rn.dataset_item_id }} <span class="pixel-badge bg-[#EAF6FF]">T{{ rn.trial_index }}</span>
                </td>
                <td class="max-w-[200px] truncate text-xs" :title="rn.input">{{ rn.input }}</td>
                <td class="max-w-[240px] truncate text-xs text-doraMuted" :title="rn.actual_output">{{ rn.actual_output }}</td>
                <td>
                  <span
                    class="pixel-badge"
                    :class="rn.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                  >
                    {{ rn.passed ? 'PASS' : 'FAIL' }}
                  </span>
                </td>
                <td class="font-mono text-xs">{{ rn.latency_ms }}ms / ${{ rn.cost_usd.toFixed(4) }}</td>
                <td>
                  <button @click="router.push(`/traces/${rn.trace_id}`)" class="text-xs font-bold text-doraBlue underline">
                    查看 DAG →
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Create Experiment Modal -->
    <div
      v-if="showCreateModal"
      class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4"
      @click.self="showCreateModal = false"
    >
      <div class="pixel-card max-w-xl w-full p-5 space-y-3">
        <div class="font-pixel text-sm flex items-center gap-2">
          <PixelGadgetIcon name="copter" :size="20" />
          发起新的多 Trial Agent 测评实验
        </div>

        <input v-model="createForm.name" placeholder="实验名称（如 SupportAgent v2.1 回归测试）" class="pixel-input w-full" />

        <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
          <div>
            <label class="block text-xs font-bold mb-1">测评数据集 (Golden Dataset)</label>
            <select v-model="createForm.dataset_id" class="pixel-select w-full">
              <option v-for="ds in datasets" :key="ds.id" :value="ds.id">{{ ds.name }} ({{ ds.item_count }} 条)</option>
            </select>
          </div>
          <div>
            <label class="block text-xs font-bold mb-1">被测 Agent Target</label>
            <select v-model="createForm.target_id" class="pixel-select w-full">
              <option v-for="t in targets" :key="t.id" :value="t.id">{{ t.name }} ({{ t.model }})</option>
            </select>
          </div>
        </div>

        <div>
          <label class="block text-xs font-bold mb-1">
            每样本独立重复次数 Trials (k = {{ createForm.trials_per_item }}，用于精确计算 pass@k 与 pass^k)
          </label>
          <input v-model.number="createForm.trials_per_item" type="range" min="1" max="5" step="1" class="w-full" />
        </div>

        <div>
          <label class="block text-xs font-bold mb-1">挂载测评器 ({{ createForm.evaluator_ids.length }} 个已选)</label>
          <div class="grid grid-cols-2 gap-1.5 max-h-36 overflow-auto p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <label v-for="ev in evaluators" :key="ev.id" class="flex items-center gap-1.5 text-xs cursor-pointer">
              <input type="checkbox" :value="ev.id" v-model="createForm.evaluator_ids" class="accent-[#009EE3]" />
              <span class="truncate">{{ ev.name }}</span>
            </label>
          </div>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button @click="showCreateModal = false" class="pixel-btn text-xs">取消</button>
          <button @click="launchExperiment" class="pixel-btn pixel-btn-blue text-xs">🚀 启动并发实验</button>
        </div>
      </div>
    </div>
  </div>
</template>
