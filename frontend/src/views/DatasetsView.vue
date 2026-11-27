<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api/client'
import type { Dataset, DatasetItem } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const router = useRouter()
const mascot = useMascotStore()

const datasets = ref<Dataset[]>([])
const activeDataset = ref<Dataset | null>(null)
const items = ref<DatasetItem[]>([])

const showNewDs = ref(false)
const newDsForm = ref({ name: '', description: '', version: 'v1.0' })

const showAddItem = ref(false)
const newItemForm = ref({ input: '', expected_output: '', trajectoryStr: '' })

const showImport = ref(false)
const jsonlText = ref(
  `{"input":"帮我查询会员到期时间并续费一年","expected_output":"已查询会员将于下月到期，已为您续费 12 个月。","expected_trajectory":["query_member","renew_membership"]}\n{"input":"查询发票状态并发送至邮箱","expected_output":"发票已开具并发送至您的默认安全邮箱。","expected_trajectory":["query_invoice","send_invoice"]}`,
)

async function loadDatasets(selectId?: string) {
  datasets.value = await api.listDatasets()
  const target = selectId ? datasets.value.find((d) => d.id === selectId) : datasets.value[0]
  if (target) {
    await selectDataset(target)
  }
}

async function selectDataset(ds: Dataset) {
  activeDataset.value = ds
  items.value = await api.listDatasetItems(ds.id)
}

async function createDataset() {
  if (!newDsForm.value.name.trim()) return
  const created = await api.createDataset(newDsForm.value)
  showNewDs.value = false
  newDsForm.value = { name: '', description: '', version: 'v1.0' }
  mascot.setState('SUCCESS', `记忆面包烘焙完成！已创建测评集「${created.name}」！`, 3000)
  await loadDatasets(created.id)
}

async function addItem() {
  if (!activeDataset.value || !newItemForm.value.input.trim()) return
  const traj = newItemForm.value.trajectoryStr
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
  await api.createDatasetItem(activeDataset.value.id, {
    input: newItemForm.value.input,
    expected_output: newItemForm.value.expected_output,
    expected_trajectory: traj,
  })
  showAddItem.value = false
  newItemForm.value = { input: '', expected_output: '', trajectoryStr: '' }
  await loadDatasets(activeDataset.value.id)
  mascot.setState('SUCCESS', '成功写入一条黄金测评样本！', 2500)
}

async function removeItem(itemId: string) {
  if (!activeDataset.value) return
  await api.deleteDatasetItem(activeDataset.value.id, itemId)
  await loadDatasets(activeDataset.value.id)
}

async function importJSONL() {
  if (!activeDataset.value) return
  const res = await api.importDatasetJSONL(activeDataset.value.id, jsonlText.value)
  showImport.value = false
  await loadDatasets(activeDataset.value.id)
  mascot.setState('SUCCESS', `批量导入成功！新增 ${res.imported_count} 条黄金样本与轨迹！`, 3500)
}

onMounted(() => loadDatasets())
</script>

<template>
  <div class="grid grid-cols-1 lg:grid-cols-12 gap-5">
    <!-- Left: Datasets List -->
    <div class="lg:col-span-4 space-y-3">
      <div class="pixel-card p-4">
        <div class="flex items-center justify-between mb-3">
          <div class="font-pixel text-sm flex items-center gap-2">
            <PixelGadgetIcon name="bread" :size="20" />
            <span>Golden Datasets · 记忆面包</span>
          </div>
          <button @click="showNewDs = true" class="pixel-btn pixel-btn-blue text-[11px] py-1 px-2">+ 新建</button>
        </div>

        <div class="space-y-2">
          <div
            v-for="ds in datasets"
            :key="ds.id"
            @click="selectDataset(ds)"
            class="p-3 rounded border-2 cursor-pointer transition"
            :class="
              activeDataset?.id === ds.id
                ? 'bg-[#E0F4FF] border-doraInk shadow-[3px_3px_0_#1D2B53]'
                : 'bg-white border-doraInk/25 hover:border-doraInk'
            "
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-xs text-doraInk">{{ ds.name }}</span>
              <span class="pixel-badge bg-[#FEF3C7] text-[#B45309]">{{ ds.version }}</span>
            </div>
            <p class="text-[11px] text-doraMuted mt-1 line-clamp-2">{{ ds.description }}</p>
            <div class="mt-2 flex items-center justify-between text-[11px] font-mono">
              <span class="text-doraBlue font-bold">{{ ds.item_count }} items</span>
              <div class="flex gap-1">
                <span v-for="t in ds.tags" :key="t" class="px-1.5 py-0.5 bg-[#EAF6FF] border border-doraInk/30 rounded text-[10px]">
                  #{{ t }}
                </span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Right: Dataset Items -->
    <div class="lg:col-span-8 space-y-4" v-if="activeDataset">
      <div class="pixel-card p-4 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="font-pixel text-base text-doraInk">{{ activeDataset.name }}</h2>
          <p class="text-xs text-doraMuted">{{ activeDataset.description }}</p>
        </div>
        <div class="flex items-center gap-2 flex-wrap">
          <button @click="showImport = true" class="pixel-btn pixel-btn-gold text-xs">JSONL 导入</button>
          <button @click="showAddItem = true" class="pixel-btn pixel-btn-blue text-xs">+ 添加样本</button>
          <button @click="router.push('/experiments')" class="pixel-btn pixel-btn-pink text-xs">
            <PixelGadgetIcon name="copter" :size="14" />
            发起实验 →
          </button>
        </div>
      </div>

      <div class="pixel-card overflow-hidden">
        <div class="overflow-x-auto">
          <table class="pixel-table">
            <thead>
              <tr>
                <th>用户输入 (Input)</th>
                <th>黄金预期输出 (Expected Output)</th>
                <th>黄金工具轨迹 (Expected Trajectory)</th>
                <th>来源</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="it in items" :key="it.id">
                <td class="max-w-[210px] text-xs font-medium text-doraInk">{{ it.input }}</td>
                <td class="max-w-[230px] text-xs text-doraMuted">{{ it.expected_output }}</td>
                <td>
                  <div class="flex flex-wrap gap-1">
                    <span
                      v-for="(tool, idx) in it.expected_trajectory"
                      :key="idx"
                      class="pixel-badge bg-[#DCFCE7] text-doraGreen"
                    >
                      {{ idx + 1 }}. {{ tool }}
                    </span>
                    <span v-if="!it.expected_trajectory?.length" class="text-xs text-doraMuted">--</span>
                  </div>
                </td>
                <td class="text-xs font-mono">
                  <button
                    v-if="it.source_trace_id"
                    @click="router.push(`/traces/${it.source_trace_id}`)"
                    class="text-doraBlue underline"
                  >
                    {{ it.source_trace_id }}
                  </button>
                  <span v-else class="text-doraMuted">manual</span>
                </td>
                <td>
                  <button @click="removeItem(it.id)" class="text-xs text-doraRed font-bold hover:underline">删除</button>
                </td>
              </tr>
              <tr v-if="items.length === 0">
                <td colspan="5" class="text-center py-8 text-doraMuted">该测评集尚无样本，可手工新增或从 Trace 任意门沉淀。</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <!-- Modals -->
    <div v-if="showNewDs" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showNewDs = false">
      <div class="pixel-card max-w-md w-full p-5 space-y-3">
        <h3 class="font-pixel text-sm">新建测评数据集</h3>
        <input v-model="newDsForm.name" placeholder="数据集名称" class="pixel-input w-full" />
        <input v-model="newDsForm.version" placeholder="版本号 (如 v1.0)" class="pixel-input w-full" />
        <textarea v-model="newDsForm.description" rows="3" placeholder="场景与考察说明" class="pixel-textarea w-full"></textarea>
        <div class="flex justify-end gap-2">
          <button @click="showNewDs = false" class="pixel-btn text-xs">取消</button>
          <button @click="createDataset" class="pixel-btn pixel-btn-blue text-xs">创建</button>
        </div>
      </div>
    </div>

    <div v-if="showAddItem" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showAddItem = false">
      <div class="pixel-card max-w-lg w-full p-5 space-y-3">
        <h3 class="font-pixel text-sm">添加黄金样本</h3>
        <textarea v-model="newItemForm.input" rows="2" placeholder="用户输入 Prompt" class="pixel-textarea w-full"></textarea>
        <textarea v-model="newItemForm.expected_output" rows="2" placeholder="预期输出" class="pixel-textarea w-full"></textarea>
        <input v-model="newItemForm.trajectoryStr" placeholder="预期工具调用序列 (逗号分隔，如 query_order, issue_refund)" class="pixel-input w-full" />
        <div class="flex justify-end gap-2">
          <button @click="showAddItem = false" class="pixel-btn text-xs">取消</button>
          <button @click="addItem" class="pixel-btn pixel-btn-blue text-xs">保存样本</button>
        </div>
      </div>
    </div>

    <div v-if="showImport" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showImport = false">
      <div class="pixel-card max-w-xl w-full p-5 space-y-3">
        <h3 class="font-pixel text-sm">JSONL 批量导入测评集</h3>
        <p class="text-xs text-doraMuted">每行一条 JSON，支持 input / expected_output / expected_trajectory 字段。</p>
        <textarea v-model="jsonlText" rows="6" class="pixel-textarea w-full font-mono text-xs"></textarea>
        <div class="flex justify-end gap-2">
          <button @click="showImport = false" class="pixel-btn text-xs">取消</button>
          <button @click="importJSONL" class="pixel-btn pixel-btn-gold text-xs">执行导入</button>
        </div>
      </div>
    </div>
  </div>
</template>
