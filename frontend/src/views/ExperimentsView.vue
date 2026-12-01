<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import type { AgentTarget, Dataset, Evaluator, Experiment, ExperimentRun, SkillAsset } from '../api/types'
import ExperimentComposer from '../components/ExperimentComposer.vue'
import SkillEvaluationReport from '../components/SkillEvaluationReport.vue'
import { useMessage } from '../stores/message'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const route = useRoute()
const message = useMessage()
const pct = (v?: number) => v == null ? '—' : (v*100).toFixed(1)+'%'
const mascot = useMascotStore()

const experiments = ref<Experiment[]>([])
const datasets = ref<Dataset[]>([])
const targets = ref<AgentTarget[]>([])
const evaluators = ref<Evaluator[]>([])

const selectedForCompare = ref<string[]>([])
const expandedExpId = ref('')
const expandedRuns = ref<ExperimentRun[]>([])

const showCreateModal = ref(false)
const skills = ref<SkillAsset[]>([])
const initialSkill = ref('')
const snapshotId = ref('')
const snapshot = ref<Record<string, unknown> | null>(null)
async function showSnapshot(id: string) {
  snapshotId.value = id
  snapshot.value = null
  try {
    const value = await api.experimentSnapshot(id)
    if (snapshotId.value === id) snapshot.value = value
  } catch { if (snapshotId.value === id) { snapshotId.value = ''; message.show('无法读取实验快照', 'error') } }
}
const liveProgress = ref<Record<string, { completed: number; total: number; msg: string }>>({})
const eventSources: EventSource[] = []

async function loadAll() {
  const [exps, dss, tgts, evs, skillList] = await Promise.all([
    api.listExperiments(),
    api.listDatasets(),
    api.listTargets(),
    api.listEvaluators(), api.listSkills(),
  ])
  experiments.value = exps
  datasets.value = dss
  targets.value = tgts
  evaluators.value = evs

  skills.value = skillList
}
onMounted(async () => {
  await loadAll()
  if (route.query.mode === 'skill_pair' && typeof route.query.skill === 'string') {
    initialSkill.value = route.query.skill
    showCreateModal.value = true
  }
  for (const exp of experiments.value.filter(e=>e.status==='RUNNING' || e.status==='PENDING')) subscribeSSE(exp.id)
})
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
  expandedRuns.value = []
  const runs = await api.listExperimentRuns(expId)
  if (expandedExpId.value === expId) expandedRuns.value = runs
}

async function onCreated(id: string) {
  showCreateModal.value = false
  initialSkill.value = ''
  await loadAll()
  subscribeSSE(id)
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
    if (evt.status === 'COMPLETED' || evt.status === 'FAILED') {
      es.close()
      mascot.setState(evt.status === 'COMPLETED' ? 'SUCCESS' : 'ALERT', evt.message || evt.status, 3500)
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
        <button @click="initialSkill=''; showCreateModal = true" class="pixel-btn pixel-btn-blue text-xs">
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
            <button v-if="exp.snapshot_hash" @click="showSnapshot(exp.id)" class="pixel-btn text-xs py-1">实验快照</button>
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

        <p v-if="exp.snapshot_hash && exp.completed_runs" class="text-sm"><b>有效通过率 {{ exp.summary.valid_runs ? pct(exp.summary.effective_pass_rate) : '数据不足' }}</b> · 覆盖率 {{ pct(exp.summary.coverage) }} · 有效 {{ exp.summary.valid_runs }} / 证据不足 {{ exp.summary.unknown_runs }} / 评测出错 {{ exp.summary.error_runs }}</p>
        <SkillEvaluationReport v-if="exp.summary.skill_report" :report="exp.summary.skill_report"/>
        <!-- Summary Metrics Strip -->
        <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-6 gap-2.5 text-center">
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">PASS@1</div>
            <div class="font-pixel text-base text-doraInk">{{ exp.snapshot_hash && !exp.summary.valid_runs ? '—' : pct(exp.summary.pass_at_1) }}</div>
          </div>
          <div class="p-2 bg-[#E0F4FF] border-2 border-doraInk/40 rounded">
            <div class="font-pixel text-[10px] text-doraBlue">PASS^{{ exp.trials_per_item }} 稳定性</div>
            <div class="font-pixel text-base text-doraBlue">{{ exp.snapshot_hash && !exp.summary.complete_groups ? '—' : pct(exp.summary.pass_power_k) }}</div>
          </div>
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">TASK COMP</div>
            <div class="font-pixel text-base text-doraGreen">
              {{ pct(exp.summary.metric_averages?.task_completion) }}
            </div>
          </div>
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">TOOL F1</div>
            <div class="font-pixel text-base text-doraInk">
              {{ pct(exp.summary.metric_averages?.tool_selection_f1) }}
            </div>
          </div>
          <div class="p-2 bg-[#F8FAFC] border-2 border-doraInk/25 rounded">
            <div class="font-pixel text-[10px] text-doraMuted">P95 LATENCY</div>
            <div class="font-pixel text-base text-doraInk">{{ exp.snapshot_hash && !exp.summary.latency_samples ? '—' : Math.round(exp.summary.p95_latency_ms)+'ms' }}</div>
          </div>
          <div class="p-2 bg-[#FFEDD5] border-2 border-doraInk/30 rounded">
            <div class="font-pixel text-[10px] text-[#C2410C]">CPST 铜锣烧</div>
            <div class="font-pixel text-base text-[#C2410C]">{{ exp.snapshot_hash && (!exp.summary.success_count || exp.summary.cost_samples !== exp.completed_runs) ? '—' : '$'+exp.summary.cpst_usd.toFixed(4) }}</div>
          </div>
        </div>

        <!-- Expanded Trial Runs Table -->
        <div v-if="expandedExpId === exp.id" class="pt-2 border-t-2 border-doraInk/15 overflow-x-auto">
          <table class="pixel-table">
            <thead>
              <tr>
                <th>用例 / 试次 / 分组</th>
                <th>输入</th>
                <th>实际输出</th>
                <th>判定</th>
                <th>触发证据</th>
                <th>耗时 / 成本</th>
                <th>Trace</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="rn in expandedRuns" :key="rn.id">
                <td class="font-mono text-xs whitespace-nowrap">
                  {{ rn.dataset_item_id }} <span class="pixel-badge bg-[#EAF6FF]">T{{ rn.trial_index }}</span> {{ rn.arm === 'baseline' ? '基线' : rn.arm === 'candidate' ? '候选' : '' }}
                </td>
                <td class="max-w-[200px] truncate text-xs" :title="rn.input">{{ rn.input }}</td>
                <td class="max-w-[240px] truncate text-xs text-doraMuted" :title="rn.actual_output">{{ rn.actual_output }}</td>
                <td>
                  <span
                    class="pixel-badge"
                    :class="rn.passed ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-[#FEE2E2] text-doraRed'"
                  >
                    {{ rn.status === 'UNKNOWN' ? '证据不足' : rn.status === 'EVAL_ERROR' ? '评测出错' : rn.status === 'EXEC_ERROR' ? '执行异常' : rn.passed ? 'PASS' : 'FAIL' }}
                  </span>
                </td>
                <td class="text-xs">{{ rn.arm === 'candidate' ? rn.skill_evidence?.triggered == null ? '未知' : rn.skill_evidence.triggered ? '已触发' : '未触发' : '—' }}</td>
                <td class="font-mono text-xs">{{ rn.skill_evidence && !rn.skill_evidence.latency_measured ? '—' : rn.latency_ms+'ms' }} / {{ rn.skill_evidence && !rn.skill_evidence.cost_measured ? '—' : '$'+rn.cost_usd.toFixed(4) }}</td>
                <td>
                  <button v-if="rn.trace_id" @click="router.push(`/traces/${rn.trace_id}`)" class="text-xs font-bold text-doraBlue underline">
                    查看 DAG →
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <ExperimentComposer v-if="showCreateModal" :datasets="datasets" :evaluators="evaluators" :targets="targets" :skills="skills" :initial-skill="initialSkill" @created="onCreated" @close="showCreateModal=false" />
    <div v-if="snapshotId" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="snapshotId=''">
      <section role="dialog" aria-label="实验快照" class="pixel-card w-full max-w-2xl max-h-[90vh] overflow-auto p-5 space-y-3">
        <div class="flex justify-between items-center"><h3 class="font-pixel text-sm">实验快照</h3><button @click="snapshotId=''" class="pixel-btn text-xs">关闭</button></div>
        <p v-if="!snapshot" class="text-xs">读取中…</p>
        <template v-else><p class="text-sm">数据集 {{ snapshot.dataset_version }} · {{ snapshot.mode }}</p>
          <details v-for="(title,key) in {policy:'通过策略',skill:'候选 Skill',evaluators:'评分器',target:'被测目标',judge:'裁判模型',items:'用例与金标'}" :key="key" class="text-xs">
            <summary class="cursor-pointer font-bold">{{ title }}</summary><pre class="whitespace-pre-wrap break-all p-2 bg-slate-50">{{ JSON.stringify(snapshot[key], null, 2) ?? '未配置' }}</pre>
          </details>
        </template>
      </section>
    </div>
  </div>
</template>
