<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { AgentTarget, Dataset, Evaluator, ExperimentMode, SkillAsset } from '../api/types'
import { api } from '../api/client'

const props = defineProps<{ datasets: Dataset[]; evaluators: Evaluator[]; targets: AgentTarget[]; skills: SkillAsset[]; initialSkill?: string }>()
const emit = defineEmits<{close: []; created: [id: string]}>()
const mode = ref<ExperimentMode>(props.initialSkill ? 'skill_pair' : 'execute')
const datasetId = ref(props.datasets[0]?.id ?? '')
const targetId = ref('')
const skillId = ref(props.initialSkill || props.skills.find(s => s.enabled)?.id || '')
const name = ref('')
const trialCount = ref(1)
const threshold = ref(0.7)
const minCoverage = ref(1)
const selected = ref(props.evaluators.filter(e => e.enabled).map(e => e.id))
const required = ref(props.evaluators.filter(e => e.enabled && e.metric_key === 'task_completion').map(e => e.metric_key))
const weights = ref<Record<string,number>>({})
const saving = ref(false)
const error = ref('')
const applicableTargets = computed(() => mode.value === 'skill_pair' ? props.targets.filter(t => t.type === 'HTTP_WEBHOOK') : props.targets)
const gradingRules = computed(() => props.evaluators.filter(ev => selected.value.includes(ev.id)))
watch(applicableTargets, targets => {
  if (!targets.some(t => t.id === targetId.value)) targetId.value = targets[0]?.id ?? ''
}, { immediate: true })
async function submit() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    const keys = gradingRules.value.map(ev => ev.metric_key)
    const exp = await api.createExperiment({
      name: name.value.trim() || ('测评 · ' + new Date().toLocaleString()),
      mode: mode.value, dataset_id: datasetId.value,
      target_id: mode.value === 'replay' ? undefined : targetId.value,
      skill_id: mode.value === 'skill_pair' ? skillId.value : undefined,
      trials_per_item: mode.value === 'replay' ? 1 : trialCount.value,
      evaluator_ids: selected.value, auto_run: true,
      policy: {
        threshold: threshold.value, min_coverage: minCoverage.value,
        required: required.value.filter(key => keys.includes(key)),
        weights: Object.fromEntries(keys.map(k => [k,weights.value[k] ?? 1])),
      },
    })
    emit('created', exp.id)
  } catch(ex: any) { error.value = ex.response?.data?.error || ex.message || '创建实验失败' }
  finally { saving.value = false }
}
</script>

<template>
  <div class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="!saving && emit('close')">
    <form role="dialog" aria-labelledby="create-exp-title" class="pixel-card w-full max-w-2xl max-h-[90vh] overflow-auto p-5 space-y-4" @submit.prevent="submit">
      <h3 id="create-exp-title" class="font-pixel text-sm">发起评测实验</h3>
      <div class="grid sm:grid-cols-2 gap-3 text-sm">
        <label>评测方式<select v-model="mode" class="pixel-select w-full mt-1"><option value="execute">运行目标 Agent</option><option value="replay">重评录制轨迹</option><option value="skill_pair">Skill 配对评测</option></select></label>
        <label>实验名称<input v-model="name" placeholder="可选" class="pixel-input w-full mt-1" /></label>
        <label>数据集<select v-model="datasetId" required class="pixel-select w-full mt-1"><option v-for="ds in datasets" :value="ds.id" :key="ds.id">{{ ds.name }} · {{ ds.version }}</option></select></label>
        <label v-if="mode !== 'replay'">被测目标<select v-model="targetId" required class="pixel-select w-full mt-1"><option v-for="target in applicableTargets" :key="target.id" :value="target.id">{{ target.name }}</option></select></label>
        <label v-if="mode === 'skill_pair'">候选 Skill<select v-model="skillId" required class="pixel-select w-full mt-1"><option v-for="skill in skills.filter(s => s.enabled)" :value="skill.id" :key="skill.id">{{ skill.name }} · {{ skill.version }}</option></select></label>
        <label v-if="mode !== 'replay'">每个样本试次<input v-model.number="trialCount" required type="number" min="1" max="5" class="pixel-input w-full mt-1" /></label>
      </div>
      <p v-if="mode==='skill_pair'" class="text-xs text-doraMuted">每个用例分别运行禁用 Skill 的基线和允许选择候选 Skill 的版本。{{ applicableTargets.length ? '两组使用独立会话，按样本与试次配对。' : '请先在 Targets & LLM 添加 HTTP Webhook 目标。' }}</p>
      <p v-if="mode==='replay'" class="text-xs text-doraMuted">选用带来源 Trace 的样本，按冻结的评分规则重评原始执行。</p>
      <fieldset class="space-y-2 text-sm">
        <legend class="font-semibold">评分规则</legend>
        <div class="grid gap-x-2 grid-cols-[minmax(0,1fr)_3rem_4rem] px-1 text-xs text-doraMuted"><span>测评器</span><span>必过</span><span>权重</span></div>
        <div v-for="ev in evaluators" :key="ev.id" class="grid items-center gap-2 grid-cols-[minmax(0,1fr)_3rem_4rem] border-t border-doraInk/15 pt-1">
          <label class="flex gap-2 items-center"><input type="checkbox" v-model="selected" :value="ev.id"/>{{ ev.name }}</label>
          <input :aria-label="ev.name + '必过'" class="justify-self-start" type="checkbox" v-model="required" :value="ev.metric_key" :disabled="!selected.includes(ev.id)" />
          <input :aria-label="ev.name + '权重'" class="pixel-input w-full text-xs" type="number" min="0.001" step="any" :value="weights[ev.metric_key] ?? 1" @input="weights[ev.metric_key]=Number(($event.target as HTMLInputElement).value)" :disabled="!selected.includes(ev.id)" />
        </div>
      </fieldset>
      <div class="grid grid-cols-2 gap-3 text-sm"><label>加权通过阈值<input v-model.number="threshold" type="number" required min="0" max="1" step="0.01" class="pixel-input w-full" /></label><label>最低有效覆盖率<input v-model.number="minCoverage" type="number" required min="0" max="1" step="0.01" class="pixel-input w-full" /></label></div>
      <p v-if="error" role="alert" class="text-doraRed text-sm">{{ error }}</p>
      <div class="flex justify-end gap-2"><button type="button" class="pixel-btn text-xs" :disabled="saving" @click="emit('close')">取消</button><button class="pixel-btn pixel-btn-blue text-xs" :disabled="saving || !datasetId || !selected.length || (mode !== 'replay' && !targetId) || (mode === 'skill_pair' && !skillId)">{{ saving ? '启动中…' : '开始实验' }}</button></div>
    </form>
  </div>
</template>
