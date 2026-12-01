<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { useMessage } from '../stores/message'
import type { AgentRuntimeBundle, MCPServer, PromptAsset, SkillAsset } from '../api/types'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'
import { useMascotStore } from '../stores/mascot'

const mascot = useMascotStore()
const activeTab = ref<'prompts' | 'skills' | 'mcps' | 'bundle'>('prompts')
const message = useMessage()
const showToast = message.show

async function copyText(txt: string, label: string) {
  try {
    await navigator.clipboard.writeText(txt)
    showToast(`已复制${label}`)
    mascot.playClick()
  } catch {
    showToast('复制失败，请检查浏览器的剪贴板权限。', 'error')
  }
}

// ==================== 1. System Prompts ====================
const prompts = ref<PromptAsset[]>([])
const activePrompt = ref<PromptAsset | null>(null)
const promptUrl = computed(() => `${api.apiBaseUrl()}/prompts/by-slug/${activePrompt.value?.slug ?? ''}`)
const variableCurlExample = computed(() => `curl -fsS --get '${promptUrl.value}' --data-urlencode 'var_language=英文'`)
const showNewPrompt = ref(false)
const newPromptForm = ref({
  name: '',
  slug: '',
  description: '',
  model_hint: '',
  content: '',
  commit_message: 'initial version',
})

const newVerContent = ref('')
const newVerMsg = ref('')
const newVerModelHint = ref('')
const renderVars = ref<Record<string, string>>({})
const renderedPreview = ref('')

async function loadPrompts(selectId?: string) {
  prompts.value = await api.listPrompts()
  const target = selectId ? prompts.value.find((p) => p.id === selectId) : prompts.value[0]
  if (target) selectPrompt(target)
  else activePrompt.value = null
}

function selectPrompt(p: PromptAsset) {
  activePrompt.value = p
  newVerContent.value = p.active_content || ''
  newVerMsg.value = ''
  newVerModelHint.value = p.versions?.[0]?.model_hint || ''
  renderedPreview.value = ''
  const vars: Record<string, string> = {}
  for (const v of p.variables || []) vars[v] = ''
  renderVars.value = vars
}

async function createPrompt() {
  if (!newPromptForm.value.name.trim() || !newPromptForm.value.content.trim()) return
  const created = await api.createPrompt(newPromptForm.value)
  showNewPrompt.value = false
  newPromptForm.value = { name: '', slug: '', description: '', model_hint: '', content: '', commit_message: 'initial version' }
  await loadPrompts(created.id)
  mascot.setState('SUCCESS', `System Prompt「${created.name}」已托管至四次元口袋！`, 3000)
}

async function publishNewVersion() {
  if (!activePrompt.value || !newVerContent.value.trim()) return
  const updated = await api.createPromptVersion(activePrompt.value.id, {
    content: newVerContent.value,
    model_hint: newVerModelHint.value,
    commit_message: newVerMsg.value || 'update prompt',
    activate: true,
  })
  await loadPrompts(updated.id)
  mascot.setState('SUCCESS', `已发布并激活 v${updated.active_version}！`, 3000)
}

async function activateVersion(version: number) {
  if (!activePrompt.value) return
  const updated = await api.activatePromptVersion(activePrompt.value.id, version)
  await loadPrompts(updated.id)
  showToast(`已切换线上生效版本为 v${version}`)
}

async function previewRender() {
  if (!activePrompt.value) return
  const res = await api.renderPrompt(activePrompt.value.id, renderVars.value)
  renderedPreview.value = res.rendered
}

async function removePrompt(id: string) {
  await api.deletePrompt(id)
  await loadPrompts()
}

// ==================== 2. Skills (SKILL.md) ====================
const skills = ref<SkillAsset[]>([])
const activeSkill = ref<SkillAsset | null>(null)
const showSkillModal = ref(false)
const editingSkillId = ref('')
const skillForm = ref({
  name: '',
  slug: '',
  version: '1.0.0',
  category: 'workflow',
  description: '',
  requiredToolsStr: '',
  skill_md: '',
  resourcePath: '',
  resourceContent: '',
})

async function loadSkills(selectId?: string) {
  skills.value = await api.listSkills()
  const target = selectId ? skills.value.find((s) => s.id === selectId) : skills.value[0]
  activeSkill.value = target || null
}

function openSkillCreate() {
  editingSkillId.value = ''
  skillForm.value = {
    name: '',
    slug: '',
    version: '1.0.0',
    category: 'workflow',
    description: '',
    requiredToolsStr: '',
    skill_md: '',
    resourcePath: '',
    resourceContent: '',
  }
  showSkillModal.value = true
}

function openSkillEdit(sk: SkillAsset) {
  editingSkillId.value = sk.id
  const firstResKey = Object.keys(sk.resources || {})[0] || ''
  skillForm.value = {
    name: sk.name,
    slug: sk.slug,
    version: sk.version,
    category: sk.category,
    description: sk.description,
    requiredToolsStr: (sk.required_tools || []).join(', '),
    skill_md: sk.skill_md,
    resourcePath: firstResKey,
    resourceContent: firstResKey ? sk.resources[firstResKey] : '',
  }
  showSkillModal.value = true
}

async function saveSkill() {
  if (!skillForm.value.name.trim() || !skillForm.value.skill_md.trim()) return
  const resources: Record<string, string> = {}
  if (skillForm.value.resourcePath.trim() && skillForm.value.resourceContent.trim()) {
    resources[skillForm.value.resourcePath.trim()] = skillForm.value.resourceContent
  }
  const payload: Partial<SkillAsset> = {
    name: skillForm.value.name,
    slug: skillForm.value.slug,
    version: skillForm.value.version,
    category: skillForm.value.category,
    description: skillForm.value.description,
    skill_md: skillForm.value.skill_md,
    required_tools: skillForm.value.requiredToolsStr.split(',').map((s) => s.trim()).filter(Boolean),
    resources,
    enabled: true,
  }
  const saved = editingSkillId.value
    ? await api.updateSkill(editingSkillId.value, payload)
    : await api.createSkill(payload)
  showSkillModal.value = false
  await loadSkills(saved.id)
  mascot.setState('SUCCESS', `Skill「${saved.name}」已托管保存！`, 3000)
}

async function toggleSkillEnabled(sk: SkillAsset) {
  await api.updateSkill(sk.id, { ...sk, enabled: !sk.enabled })
  await loadSkills(sk.id)
}

async function removeSkill(id: string) {
  await api.deleteSkill(id)
  await loadSkills()
}

// ==================== 3. MCP Servers ====================
const mcps = ref<MCPServer[]>([])
const showMCPModal = ref(false)
const editingMCPId = ref('')
const probing = ref(new Set<string>())
const exportedMCPJson = ref('')
const showExportModal = ref(false)

const mcpForm = ref({
  name: '',
  slug: '',
  version: '1.0.0',
  description: '',
  transport: 'streamable_http',
  endpoint_url: '',
  command: '',
  argsStr: '',
  headersJson: '{}',
  envJson: '{}',
})

async function loadMCPs() {
  mcps.value = await api.listMCPServers()
}

function openMCPCreate() {
  editingMCPId.value = ''
  mcpForm.value = {
    name: '',
    slug: '',
    version: '1.0.0',
    description: '',
    transport: 'streamable_http',
    endpoint_url: '',
    command: '',
    argsStr: '',
    headersJson: '{}',
    envJson: '{}',
  }
  showMCPModal.value = true
}

function openMCPEdit(m: MCPServer) {
  editingMCPId.value = m.id
  mcpForm.value = {
    name: m.name,
    slug: m.slug,
    version: m.version,
    description: m.description,
    transport: m.transport,
    endpoint_url: m.endpoint_url,
    command: m.command,
    argsStr: (m.args || []).join(' '),
    headersJson: JSON.stringify(m.headers || {}, null, 2),
    envJson: JSON.stringify(m.env || {}, null, 2),
  }
  showMCPModal.value = true
}

async function saveMCP() {
  if (!mcpForm.value.name.trim()) return
  let headers: Record<string, string> = {}
  let env: Record<string, string> = {}
  try {
    headers = JSON.parse(mcpForm.value.headersJson || '{}')
    env = JSON.parse(mcpForm.value.envJson || '{}')
  } catch {
    showToast('Headers 或 Env 必须是合法 JSON 对象', 'error')
    return
  }
  const payload: Partial<MCPServer> = {
    name: mcpForm.value.name,
    slug: mcpForm.value.slug,
    version: mcpForm.value.version,
    description: mcpForm.value.description,
    transport: mcpForm.value.transport,
    endpoint_url: mcpForm.value.endpoint_url,
    command: mcpForm.value.command,
    args: mcpForm.value.argsStr.split(/\s+/).filter(Boolean),
    headers,
    env,
    enabled: true,
  }
  if (editingMCPId.value) {
    await api.updateMCPServer(editingMCPId.value, payload)
  } else {
    await api.createMCPServer(payload)
  }
  showMCPModal.value = false
  await loadMCPs()
  mascot.setState('SUCCESS', `MCP Server「${payload.name}」已托管入库！`, 3000)
}

async function pingMCP(m: MCPServer) {
  if (probing.value.has(m.id)) return
  probing.value.add(m.id)
  try {
    const res = await api.pingMCPServer(m.id)
    mcps.value = mcps.value.map(item => item.id === m.id ? res : item)
    if (res.health_status === 'HEALTHY') {
      showToast(res.transport === 'stdio' ? `${m.name} 命令配置完整` : `${m.name} 探活成功，发现 ${res.tools?.length || 0} 个工具`)
    } else {
      showToast(`${m.name} 探活失败：${res.last_error || '服务不可达'}`, 'error')
    }
  } catch {
    showToast(`${m.name} 探活请求未完成，请刷新后重试。`, 'error')
  } finally {
    probing.value.delete(m.id)
  }
}

async function exportAllMCPConfig() {
  const cfg = await api.exportMCPConfig()
  exportedMCPJson.value = JSON.stringify(cfg, null, 2)
  showExportModal.value = true
}

async function removeMCP(id: string) {
  await api.deleteMCPServer(id)
  await loadMCPs()
}

// ==================== 4. Runtime Bundle Generator ====================
const bundlePromptSlug = ref('')
const bundleSkillSlugs = ref<string[]>([])
const bundleMCPSlugs = ref<string[]>([])
const bundlePreview = ref<AgentRuntimeBundle | null>(null)

const bundleUrl = computed(() => {
  const params = new URLSearchParams()
  if (bundlePromptSlug.value) params.set('prompt_slug', bundlePromptSlug.value)
  if (bundleSkillSlugs.value.length) params.set('skill_slugs', bundleSkillSlugs.value.join(','))
  if (bundleMCPSlugs.value.length) params.set('mcp_slugs', bundleMCPSlugs.value.join(','))
  const qs = params.toString()
  return `${api.apiBaseUrl()}/registry/bundle${qs ? '?' + qs : ''}`
})

async function generateBundle() {
  bundlePreview.value = await api.getRegistryBundle({
    prompt_slug: bundlePromptSlug.value || undefined,
    skill_slugs: bundleSkillSlugs.value.length ? bundleSkillSlugs.value.join(',') : undefined,
    mcp_slugs: bundleMCPSlugs.value.length ? bundleMCPSlugs.value.join(',') : undefined,
  })
  mascot.setState('SUCCESS', 'Runtime Bundle 清单已生成，可直接供 Agent 启动热加载！', 3000)
}

onMounted(async () => {
  await Promise.all([loadPrompts(), loadSkills(), loadMCPs()])
})
</script>

<template>
  <div class="space-y-5">
    <!-- Header & Tabs -->
    <div class="pixel-card p-5 flex flex-wrap items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <PixelGadgetIcon name="star" :size="26" />
        <div>
          <h1 class="font-pixel text-lg text-doraInk">4D Pocket · Agent 资产托管中心</h1>
          <p class="text-sm text-doraMuted">
            统一托管版本化 System Prompt、标准 Skill (`SKILL.md`) 与 MCP Server，支持 Runtime 一键组合下发
          </p>
        </div>
      </div>

      <div class="flex flex-wrap gap-2">
        <button @click="activeTab = 'prompts'" class="pixel-btn" :class="activeTab === 'prompts' ? 'pixel-btn-blue' : ''">
          📜 System Prompts ({{ prompts.length }})
        </button>
        <button @click="activeTab = 'skills'" class="pixel-btn" :class="activeTab === 'skills' ? 'pixel-btn-blue' : ''">
          🧩 Skills ({{ skills.length }})
        </button>
        <button @click="activeTab = 'mcps'" class="pixel-btn" :class="activeTab === 'mcps' ? 'pixel-btn-blue' : ''">
          🔌 MCP Servers ({{ mcps.length }})
        </button>
        <button @click="activeTab = 'bundle'" class="pixel-btn" :class="activeTab === 'bundle' ? 'pixel-btn-pink' : ''">
          📦 Runtime Bundle
        </button>
      </div>
    </div>



    <!-- ==================== TAB 1: SYSTEM PROMPTS ==================== -->
    <div v-if="activeTab === 'prompts'" class="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      <div class="lg:col-span-4 pixel-card p-4 space-y-3">
        <div class="flex items-center justify-between">
          <span class="font-pixel text-sm">已托管 System Prompts</span>
          <button @click="showNewPrompt = true" class="pixel-btn pixel-btn-blue text-xs py-1 px-2.5">+ 新建 Prompt</button>
        </div>

        <div v-if="prompts.length === 0" class="p-6 text-center text-sm text-doraMuted border-2 border-dashed border-doraInk/25 rounded">
          尚未托管任何 System Prompt，点击右上角「+ 新建 Prompt」创建。
        </div>

        <div class="space-y-2">
          <div
            v-for="p in prompts"
            :key="p.id"
            @click="selectPrompt(p)"
            class="p-3 rounded border-2 cursor-pointer transition"
            :class="
              activePrompt?.id === p.id
                ? 'bg-[#E0F4FF] border-doraInk shadow-[3px_3px_0_#162447]'
                : 'bg-white border-doraInk/25 hover:border-doraInk'
            "
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-sm text-doraInk">{{ p.name }}</span>
              <span class="pixel-badge bg-[#DCFCE7] text-doraGreen">v{{ p.active_version }} Active</span>
            </div>
            <div class="font-mono text-xs text-doraBlue mt-0.5">slug: {{ p.slug }}</div>
            <p v-if="p.description" class="text-xs text-doraMuted mt-1 line-clamp-2">{{ p.description }}</p>
          </div>
        </div>
      </div>

      <div class="lg:col-span-8 space-y-4" v-if="activePrompt">
        <div class="pixel-card p-5 space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-3 border-b-2 border-doraInk/15 pb-3">
            <div>
              <h2 class="font-pixel text-base text-doraInk">{{ activePrompt.name }}</h2>
              <div class="text-xs font-mono text-doraMuted mt-0.5">
                Runtime 拉取: {{ promptUrl }}
              </div>
            </div>
            <div class="flex gap-2">
              <button
                @click="copyText(`curl -s '${promptUrl}'`, 'Runtime 拉取命令')"
                class="pixel-btn pixel-btn-gold text-xs"
              >
                复制 curl 拉取
              </button>
              <button @click="removePrompt(activePrompt.id)" class="pixel-btn pixel-btn-red text-xs">删除</button>
            </div>
          </div>

          <!-- New Version Editor -->
          <div class="space-y-2.5">
            <div class="flex items-center justify-between">
              <label class="font-bold text-sm text-doraInk">
                System Prompt 内容（支持 <code class="px-1 bg-[#E0F4FF] rounded">&#123;&#123;variable&#125;&#125;</code> 模板变量）
              </label>
              <span class="text-xs text-doraMuted">当前发布 v{{ activePrompt.active_version }} / 最新 v{{ activePrompt.latest_version }}</span>
            </div>
            <details class="rounded border border-doraInk/20 bg-[#F8FAFC] px-3 py-2 text-sm">
              <summary class="cursor-pointer font-bold text-doraInk">模板变量用法与 curl 示例</summary>
              <div class="mt-3 space-y-2 leading-relaxed">
                <p>在正文中写入占位符，例如「请用 <code v-pre>{{language}}</code> 总结这篇文档。」</p>
                <p>发布含该变量的版本后，拉取时用 <code>var_</code> 加上变量名传值。比如 <code>var_language=英文</code> 会把 <code v-pre>{{language}}</code> 替换为「英文」。</p>
                <pre class="whitespace-pre-wrap break-all rounded border border-doraInk/15 bg-white p-2 text-xs"><code>{{ variableCurlExample }}</code></pre>
                <button type="button" class="pixel-btn text-xs py-1" @click="copyText(variableCurlExample, '带变量的 curl 示例')">复制带变量的 curl 示例</button>
                <p>返回 JSON 的 <code>content</code> 字段即为渲染结果，本例为「请用英文总结这篇文档。」未传值的占位符会保留原文。</p>
              </div>
            </details>
            <textarea v-model="newVerContent" rows="8" class="pixel-textarea w-full font-mono text-sm"></textarea>
            <div class="grid grid-cols-1 md:grid-cols-3 gap-2.5">
              <input v-model="newVerMsg" placeholder="变更说明 (Commit Message)" class="pixel-input md:col-span-2" />
              <input v-model="newVerModelHint" placeholder="建议模型 (如 gpt-4o)" class="pixel-input font-mono" />
            </div>
            <button @click="publishNewVersion" class="pixel-btn pixel-btn-blue">
              发布新版本 (v{{ activePrompt.latest_version + 1 }}) 并设为线上生效
            </button>
          </div>

          <!-- Variable Render Sandbox -->
          <div v-if="(activePrompt.variables || []).length" class="p-4 bg-[#F8FAFC] border-2 border-doraInk/25 rounded space-y-2.5">
            <div class="font-bold text-sm text-doraInk">模板变量实时渲染测试</div>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <div v-for="v in activePrompt.variables" :key="v">
                <label class="block text-xs font-mono font-bold text-doraBlue mb-1">{{ v }}</label>
                <input v-model="renderVars[v]" :placeholder="`输入 ${v} 的值`" class="pixel-input w-full" />
              </div>
            </div>
            <button @click="previewRender" class="pixel-btn pixel-btn-gold text-xs">渲染预览</button>
            <pre v-if="renderedPreview" class="p-3 bg-white border-2 border-doraInk/30 rounded text-xs whitespace-pre-wrap">{{ renderedPreview }}</pre>
          </div>

          <!-- Version History -->
          <div class="space-y-2">
            <div class="font-bold text-sm text-doraInk">不可变版本历史（支持一键回滚）</div>
            <div
              v-for="ver in activePrompt.versions || []"
              :key="ver.id"
              class="p-3 bg-white border-2 border-doraInk/25 rounded flex flex-wrap items-center justify-between gap-2"
            >
              <div>
                <div class="flex items-center gap-2">
                  <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">v{{ ver.version }}</span>
                  <span v-if="ver.version === activePrompt.active_version" class="pixel-badge bg-[#DCFCE7] text-doraGreen">
                    当前线上生效
                  </span>
                  <span class="font-semibold text-sm">{{ ver.commit_message || '无变更说明' }}</span>
                </div>
                <div class="text-xs font-mono text-doraMuted mt-1">
                  模型提示: {{ ver.model_hint || '-' }} · 变量: {{ ver.variables?.join(', ') || '无' }}
                </div>
              </div>
              <div class="flex gap-2">
                <button @click="newVerContent = ver.content" class="pixel-btn text-xs py-1">载入编辑区</button>
                <button
                  v-if="ver.version !== activePrompt.active_version"
                  @click="activateVersion(ver.version)"
                  class="pixel-btn pixel-btn-green text-xs py-1"
                >
                  切换为生效版本
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 2: SKILLS (SKILL.md) ==================== -->
    <div v-else-if="activeTab === 'skills'" class="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      <div class="lg:col-span-4 pixel-card p-4 space-y-3">
        <div class="flex items-center justify-between">
          <span class="font-pixel text-sm">已托管 Skills (`SKILL.md`)</span>
          <button @click="openSkillCreate" class="pixel-btn pixel-btn-blue text-xs py-1 px-2.5">+ 新建 Skill</button>
        </div>

        <div v-if="skills.length === 0" class="p-6 text-center text-sm text-doraMuted border-2 border-dashed border-doraInk/25 rounded">
          尚未托管任何 Skill，点击「+ 新建 Skill」托管标准 `SKILL.md` 技能包。
        </div>

        <div class="space-y-2">
          <div
            v-for="sk in skills"
            :key="sk.id"
            @click="activeSkill = sk"
            class="p-3 rounded border-2 cursor-pointer transition"
            :class="
              activeSkill?.id === sk.id
                ? 'bg-[#E0F4FF] border-doraInk shadow-[3px_3px_0_#162447]'
                : 'bg-white border-doraInk/25 hover:border-doraInk'
            "
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-sm text-doraInk">{{ sk.name }}</span>
              <span class="pixel-badge" :class="sk.enabled ? 'bg-[#DCFCE7] text-doraGreen' : 'bg-gray-200 text-doraMuted'">
                {{ sk.enabled ? 'ENABLED' : 'DISABLED' }}
              </span>
            </div>
            <div class="font-mono text-xs text-doraBlue mt-0.5">{{ sk.slug }} · v{{ sk.version }}</div>
            <p class="text-xs text-doraMuted mt-1 line-clamp-2">{{ sk.description }}</p>
          </div>
        </div>
      </div>

      <div class="lg:col-span-8 pixel-card p-5 space-y-4" v-if="activeSkill">
        <div class="flex flex-wrap items-center justify-between gap-3 border-b-2 border-doraInk/15 pb-3">
          <div>
            <div class="flex items-center gap-2">
              <h2 class="font-pixel text-base text-doraInk">{{ activeSkill.name }}</h2>
              <span class="pixel-badge bg-[#FEF3C7] text-[#B45309]">{{ activeSkill.category }}</span>
              <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">v{{ activeSkill.version }}</span>
            </div>
            <div class="text-xs font-mono text-doraMuted mt-1">
              Raw SKILL.md 托管地址: {{ api.apiBaseUrl() }}/skills/by-slug/{{ activeSkill.slug }}/raw
            </div>
          </div>
          <div class="flex flex-wrap gap-2">
            <button
              @click="copyText(`${api.apiBaseUrl()}/skills/by-slug/${activeSkill.slug}/raw`, 'SKILL.md Raw URL')"
              class="pixel-btn pixel-btn-gold text-xs"
            >
              复制 Raw URL
            </button>
            <button @click="toggleSkillEnabled(activeSkill)" class="pixel-btn text-xs">
              {{ activeSkill.enabled ? '停用' : '启用' }}
            </button>
            <button @click="openSkillEdit(activeSkill)" class="pixel-btn pixel-btn-blue text-xs">编辑</button>
            <button @click="removeSkill(activeSkill.id)" class="pixel-btn pixel-btn-red text-xs">删除</button>
          </div>
        </div>

        <p class="text-sm text-doraInk">{{ activeSkill.description }}</p>

        <div v-if="activeSkill.required_tools?.length" class="flex items-center gap-2 flex-wrap">
          <span class="text-xs font-bold text-doraMuted">依赖工具 / MCP:</span>
          <span v-for="t in activeSkill.required_tools" :key="t" class="pixel-badge bg-[#EDE9FE] text-doraPurple">{{ t }}</span>
        </div>

        <div>
          <div class="text-xs font-bold text-doraMuted mb-1.5">SKILL.md 指令正文</div>
          <pre class="p-4 bg-[#F8FAFC] border-2 border-doraInk/30 rounded text-xs whitespace-pre-wrap max-h-96 overflow-auto">{{ activeSkill.skill_md }}</pre>
        </div>

        <div v-if="Object.keys(activeSkill.resources || {}).length" class="space-y-2">
          <div class="text-xs font-bold text-doraMuted">附属脚本与参考文件 (Resources)</div>
          <div v-for="(content, filename) in activeSkill.resources" :key="filename" class="border-2 border-doraInk/25 rounded overflow-hidden">
            <div class="px-3 py-1.5 bg-[#162447] text-white font-mono text-xs">{{ filename }}</div>
            <pre class="p-3 bg-white text-xs overflow-auto max-h-48">{{ content }}</pre>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 3: MCP SERVERS ==================== -->
    <div v-else-if="activeTab === 'mcps'" class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="text-sm text-doraMuted">
          支持 <b>streamable_http</b>、<b>sse</b> 与 <b>stdio</b> 协议托管，内置真实 JSON-RPC `tools/list` 探活与标准客户端配置导出
        </div>
        <div class="flex gap-2">
          <button @click="exportAllMCPConfig" class="pixel-btn pixel-btn-gold">
            导出标准 mcp.json
          </button>
          <button @click="openMCPCreate" class="pixel-btn pixel-btn-blue">+ 托管 MCP Server</button>
        </div>
      </div>

      <div v-if="mcps.length === 0" class="pixel-card p-10 text-center text-sm text-doraMuted">
        尚未托管任何 MCP Server，点击右上角「+ 托管 MCP Server」注册你的工具服务。
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div v-for="m in mcps" :key="m.id" class="pixel-card p-4 space-y-3">
          <div class="flex items-start justify-between gap-2">
            <div>
              <div class="flex items-center gap-2 flex-wrap">
                <h3 class="font-pixel text-base text-doraInk">{{ m.name }}</h3>
                <span class="pixel-badge bg-[#E0F4FF] text-doraBlue">{{ m.transport }}</span>
                <span
                  class="pixel-badge"
                  :class="
                    m.health_status === 'HEALTHY'
                      ? 'bg-[#DCFCE7] text-doraGreen'
                      : m.health_status === 'UNREACHABLE'
                        ? 'bg-[#FEE2E2] text-doraRed'
                        : 'bg-gray-100 text-doraMuted'
                  "
                >
                  {{ m.health_status }}
                </span>
              </div>
              <div class="font-mono text-xs text-doraMuted mt-1">slug: {{ m.slug }} · v{{ m.version }}</div>
            </div>
            <div class="flex gap-1.5">
              <button @click="pingMCP(m)" :disabled="probing.has(m.id)" class="pixel-btn pixel-btn-gold text-xs py-1 px-2">
                {{ probing.has(m.id) ? '探活中...' : 'Ping 探活' }}
              </button>
              <button @click="openMCPEdit(m)" class="pixel-btn text-xs py-1 px-2">编辑</button>
              <button @click="removeMCP(m.id)" class="pixel-btn pixel-btn-red text-xs py-1 px-2">删除</button>
            </div>
          </div>

          <p v-if="m.description" class="text-sm text-doraMuted">{{ m.description }}</p>

          <div class="p-2.5 bg-[#F8FAFC] border-2 border-doraInk/20 rounded font-mono text-xs break-all">
            <template v-if="m.transport === 'stdio'">
              $ {{ m.command }} {{ (m.args || []).join(' ') }}
            </template>
            <template v-else>
              URL: {{ m.endpoint_url || '(未配置)' }}
            </template>
          </div>

          <div v-if="m.tools?.length" class="space-y-1">
            <div class="text-xs font-bold text-doraMuted">已发现 Tools ({{ m.tools.length }})</div>
            <div class="flex flex-wrap gap-1.5">
              <span v-for="t in m.tools" :key="t.name" class="pixel-badge bg-[#DCFCE7] text-doraGreen" :title="t.description">
                {{ t.name }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- ==================== TAB 4: RUNTIME BUNDLE ==================== -->
    <div v-else class="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      <div class="lg:col-span-5 pixel-card p-5 space-y-4">
        <h2 class="font-pixel text-base text-doraInk">组合 Agent Runtime Bundle</h2>
        <p class="text-sm text-doraMuted">
          选择要下发给 Agent 的 1 个 System Prompt、任意多个 Skills 与 MCP Servers，生成统一热加载 URL。
        </p>

        <div>
          <label class="block text-sm font-bold mb-1">System Prompt</label>
          <select v-model="bundlePromptSlug" class="pixel-select w-full">
            <option value="">不挂载 System Prompt</option>
            <option v-for="p in prompts" :key="p.id" :value="p.slug">{{ p.name }} ({{ p.slug }} · v{{ p.active_version }})</option>
          </select>
        </div>

        <div>
          <label class="block text-sm font-bold mb-1">挂载 Skills ({{ bundleSkillSlugs.length }})</label>
          <div class="space-y-1.5 p-2.5 bg-[#F8FAFC] border-2 border-doraInk/20 rounded max-h-36 overflow-auto">
            <label v-for="sk in skills" :key="sk.id" class="flex items-center gap-2 text-sm cursor-pointer">
              <input type="checkbox" :value="sk.slug" v-model="bundleSkillSlugs" class="accent-[#009EE3]" />
              <span>{{ sk.name }} <span class="font-mono text-xs text-doraMuted">({{ sk.slug }})</span></span>
            </label>
            <div v-if="skills.length === 0" class="text-xs text-doraMuted">暂无已托管 Skill</div>
          </div>
        </div>

        <div>
          <label class="block text-sm font-bold mb-1">挂载 MCP Servers ({{ bundleMCPSlugs.length }})</label>
          <div class="space-y-1.5 p-2.5 bg-[#F8FAFC] border-2 border-doraInk/20 rounded max-h-36 overflow-auto">
            <label v-for="m in mcps" :key="m.id" class="flex items-center gap-2 text-sm cursor-pointer">
              <input type="checkbox" :value="m.slug" v-model="bundleMCPSlugs" class="accent-[#009EE3]" />
              <span>{{ m.name }} <span class="font-mono text-xs text-doraMuted">({{ m.slug }})</span></span>
            </label>
            <div v-if="mcps.length === 0" class="text-xs text-doraMuted">暂无已托管 MCP Server</div>
          </div>
        </div>

        <button @click="generateBundle" class="pixel-btn pixel-btn-pink w-full">生成并预览 Runtime Bundle</button>
      </div>

      <div class="lg:col-span-7 pixel-card p-5 space-y-3">
        <div class="flex items-center justify-between gap-2">
          <span class="font-pixel text-sm">Bundle 动态拉取地址</span>
          <button @click="copyText(bundleUrl, 'Bundle URL')" class="pixel-btn pixel-btn-gold text-xs py-1">复制 URL</button>
        </div>
        <div class="p-3 bg-[#E0F4FF] border-2 border-doraInk rounded font-mono text-xs break-all">
          GET {{ bundleUrl }}
        </div>
        <div v-if="bundlePreview">
          <div class="flex items-center justify-between mb-1.5">
            <span class="text-xs font-bold text-doraMuted">实时返回的 Agent Runtime Manifest JSON</span>
            <button @click="copyText(JSON.stringify(bundlePreview, null, 2), 'Manifest JSON')" class="pixel-btn text-xs py-1">
              复制 JSON
            </button>
          </div>
          <pre class="p-4 bg-[#162447] text-[#E0F4FF] rounded text-xs overflow-auto max-h-[440px]">{{ JSON.stringify(bundlePreview, null, 2) }}</pre>
        </div>
      </div>
    </div>

    <!-- ==================== MODALS ==================== -->
    <!-- New Prompt Modal -->
    <div v-if="showNewPrompt" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showNewPrompt = false">
      <div class="pixel-card max-w-2xl w-full p-5 space-y-3">
        <h3 class="font-pixel text-base">新建托管 System Prompt</h3>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <input v-model="newPromptForm.name" placeholder="Prompt 名称（如 客服 Agent 主提示词）" class="pixel-input" />
          <input v-model="newPromptForm.slug" placeholder="唯一 Slug（如 support-agent-system）" class="pixel-input font-mono" />
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <input v-model="newPromptForm.description" placeholder="用途说明" class="pixel-input" />
          <input v-model="newPromptForm.model_hint" placeholder="推荐模型（如 gpt-4o / deepseek-chat）" class="pixel-input font-mono" />
        </div>
        <textarea
          v-model="newPromptForm.content"
          rows="8"
          placeholder="输入 System Prompt 正文，支持 {{company_name}} 等变量占位符..."
          class="pixel-textarea w-full font-mono text-sm"
        ></textarea>
        <div class="flex justify-end gap-2">
          <button @click="showNewPrompt = false" class="pixel-btn">取消</button>
          <button @click="createPrompt" class="pixel-btn pixel-btn-blue">创建并发布 v1</button>
        </div>
      </div>
    </div>

    <!-- Skill Modal -->
    <div v-if="showSkillModal" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showSkillModal = false">
      <div class="pixel-card max-w-2xl w-full p-5 space-y-3 max-h-[90vh] overflow-auto">
        <h3 class="font-pixel text-base">{{ editingSkillId ? '编辑 Skill' : '新建托管 Skill (SKILL.md)' }}</h3>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <input v-model="skillForm.name" placeholder="Skill 名称" class="pixel-input" />
          <input v-model="skillForm.slug" placeholder="唯一 Slug（如 code-review-checklist）" class="pixel-input font-mono" />
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <input v-model="skillForm.version" placeholder="版本 (1.0.0)" class="pixel-input font-mono" />
          <input v-model="skillForm.category" placeholder="分类 (workflow / rag / ops)" class="pixel-input" />
          <input v-model="skillForm.requiredToolsStr" placeholder="依赖工具 (逗号分隔)" class="pixel-input font-mono" />
        </div>
        <input v-model="skillForm.description" placeholder="触发场景与能力简介（写入 YAML frontmatter description）" class="pixel-input w-full" />
        <textarea
          v-model="skillForm.skill_md"
          rows="8"
          placeholder="输入 SKILL.md 详细指令内容（Markdown 格式）..."
          class="pixel-textarea w-full font-mono text-sm"
        ></textarea>
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
          <input v-model="skillForm.resourcePath" placeholder="附属文件路径 (如 scripts/check.py)" class="pixel-input font-mono text-xs" />
          <input v-model="skillForm.resourceContent" placeholder="附属脚本/参考内容（可选）" class="pixel-input sm:col-span-2 font-mono text-xs" />
        </div>
        <div class="flex justify-end gap-2">
          <button @click="showSkillModal = false" class="pixel-btn">取消</button>
          <button @click="saveSkill" class="pixel-btn pixel-btn-blue">保存 Skill</button>
        </div>
      </div>
    </div>

    <!-- MCP Modal -->
    <div v-if="showMCPModal" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showMCPModal = false">
      <div class="pixel-card max-w-2xl w-full p-5 space-y-3 max-h-[90vh] overflow-auto">
        <h3 class="font-pixel text-base">{{ editingMCPId ? '编辑 MCP Server' : '托管新的 MCP Server' }}</h3>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <input v-model="mcpForm.name" placeholder="MCP 名称（如 GitHub MCP）" class="pixel-input" />
          <input v-model="mcpForm.slug" placeholder="唯一 Slug（如 github）" class="pixel-input font-mono" />
        </div>
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <select v-model="mcpForm.transport" class="pixel-select">
            <option value="streamable_http">streamable_http (远程 HTTP MCP)</option>
            <option value="sse">sse (远程 SSE MCP)</option>
            <option value="stdio">stdio (本地命令行 MCP)</option>
          </select>
          <input v-model="mcpForm.version" placeholder="版本 (1.0.0)" class="pixel-input font-mono" />
        </div>
        <input v-model="mcpForm.description" placeholder="MCP 功能描述" class="pixel-input w-full" />

        <template v-if="mcpForm.transport === 'stdio'">
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <input v-model="mcpForm.command" placeholder="Command (如 npx / uvx)" class="pixel-input font-mono" />
            <input v-model="mcpForm.argsStr" placeholder="Args 空格分隔 (如 -y @modelcontextprotocol/server-github)" class="pixel-input sm:col-span-2 font-mono" />
          </div>
          <div>
            <label class="block text-xs font-bold mb-1">环境变量 Env (JSON)</label>
            <textarea v-model="mcpForm.envJson" rows="3" class="pixel-textarea w-full font-mono text-xs"></textarea>
          </div>
        </template>
        <template v-else>
          <input v-model="mcpForm.endpoint_url" placeholder="MCP Endpoint URL (如 https://mcp.example.com/mcp)" class="pixel-input w-full font-mono" />
          <div>
            <label class="block text-xs font-bold mb-1">请求头 Headers (JSON，如 Authorization)</label>
            <textarea v-model="mcpForm.headersJson" rows="3" class="pixel-textarea w-full font-mono text-xs"></textarea>
          </div>
        </template>

        <div class="flex justify-end gap-2">
          <button @click="showMCPModal = false" class="pixel-btn">取消</button>
          <button @click="saveMCP" class="pixel-btn pixel-btn-blue">保存 MCP 配置</button>
        </div>
      </div>
    </div>

    <!-- Export MCP JSON Modal -->
    <div v-if="showExportModal" class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4" @click.self="showExportModal = false">
      <div class="pixel-card max-w-xl w-full p-5 space-y-3">
        <div class="flex items-center justify-between">
          <h3 class="font-pixel text-base">标准 MCP 客户端配置 (`mcpServers`)</h3>
          <button @click="copyText(exportedMCPJson, 'mcpServers JSON')" class="pixel-btn pixel-btn-gold text-xs">一键复制</button>
        </div>
        <pre class="p-4 bg-[#162447] text-[#E0F4FF] rounded text-xs overflow-auto max-h-96">{{ exportedMCPJson }}</pre>
        <div class="flex justify-end">
          <button @click="showExportModal = false" class="pixel-btn">关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>
