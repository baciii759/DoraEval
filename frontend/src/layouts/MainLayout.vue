<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useMascotStore } from '../stores/mascot'
import EvalCatMascot from '../components/EvalCatMascot.vue'
import PixelGadgetIcon from '../components/PixelGadgetIcon.vue'

const route = useRoute()
const router = useRouter()
const isTraceList = computed(() => route.name === 'traces')
const mascot = useMascotStore()

const globalSearch = ref('')
const showAnywhereDoor = ref(false)

const navItems = [
  { path: '/dashboard', label: 'Dashboard', zh: '总览看板', icon: 'home' as const },
  { path: '/traces', label: 'Traces', zh: 'Trace 链路', icon: 'trace' as const },
  { path: '/diagnoses', label: 'Diagnostics', zh: '异常诊断', icon: 'alert' as const },
  { path: '/eval-logs', label: 'Eval Logs', zh: '评测记录', icon: 'star' as const },
  { path: '/registry', label: '4D Pocket', zh: 'Prompt/Skill/MCP', icon: 'bell' as const },
  { path: '/datasets', label: 'Datasets', zh: '测评数据集', icon: 'bread' as const },
  { path: '/evaluators', label: 'Evaluators', zh: '测评器中心', icon: 'magnifier' as const },
  { path: '/experiments', label: 'Experiments', zh: '实验与对比', icon: 'flask' as const },
  { path: '/annotations', label: 'Annotations', zh: '人工标注台', icon: 'tag' as const },
  { path: '/online-evals', label: 'Online Evals', zh: '线上评测', icon: 'shield' as const },
  { path: '/targets', label: 'Targets & LLM', zh: '被测目标', icon: 'bot' as const },
]

function go(path: string) {
  mascot.playClick()
  router.push(path)
}

function handleSearch() {
  if (!globalSearch.value.trim()) return
  mascot.setState('INSPECTING', `正在通过任意门检索 "${globalSearch.value}"...`, 2500)
  router.push({ path: '/traces', query: { search: globalSearch.value.trim() } })
}
</script>

<template>
  <div class="flex pixel-grid-bg" :class="isTraceList ? 'trace-list-layout' : 'min-h-screen'">
    <!-- Left Doraemon Sky-Blue Pixel Sidebar -->
    <aside class="w-64 shrink-0 bg-[#009EE3] border-r-4 border-doraInk flex flex-col justify-between p-3.5 text-white sticky top-0 h-screen overflow-y-auto overflow-x-hidden">
      <div>
        <!-- Brand Header -->
        <div
          @click="go('/dashboard')"
          class="flex items-center gap-2.5 px-2 py-2.5 mb-3 cursor-pointer rounded border-2 border-transparent hover:border-white/40 transition"
        >
          <div class="p-1.5 bg-white border-2 border-doraInk shadow-[2px_2px_0_#1D2B53] rounded-sm">
            <PixelGadgetIcon name="bell" :size="24" />
          </div>
          <div>
            <div class="font-pixel-retro text-lg leading-tight tracking-tight text-white drop-shadow-[2px_2px_0_#162447]">
              DoraEval
            </div>
            <div class="text-[11px] font-medium text-[#E0F4FF]">22nd Century Agent Eval</div>
          </div>
        </div>

        <!-- Navigation Menu -->
        <nav class="space-y-1.5">
          <button
            v-for="item in navItems"
            :key="item.path"
            :aria-label="item.label + ' · ' + item.zh"
            :title="item.zh"
            @click="go(item.path)"
            class="w-full flex items-center justify-between px-3 py-2 rounded border-2 transition-all text-left"
            :class="
              route.path.startsWith(item.path)
                ? 'bg-[#0077B6] border-doraInk shadow-[3px_3px_0_#1D2B53] text-white'
                : 'border-transparent text-white/95 hover:bg-white/15 hover:border-white/30'
            "
          >
            <span class="flex items-center gap-2.5">
              <span class="p-1 bg-white/95 border border-doraInk rounded-sm">
                <PixelGadgetIcon :name="item.icon" :size="15" />
              </span>
              <span class="font-pixel text-xs">{{ item.label }}</span>
            </span>
            <span class="text-[10px] opacity-85 font-sans">{{ item.zh }}</span>
          </button>
        </nav>
      </div>

      <!-- Bottom-Left 4D Assistant Mascot Dock -->
      <div class="mascot-dock pixel-card p-2.5 text-doraInk mt-3 overflow-hidden">
        <div class="flex items-center justify-between border-b-2 border-doraInk/15 pb-1 mb-1.5 gap-1">
          <span class="font-pixel text-[11px] font-bold flex items-center gap-1 min-w-0 truncate">
            <span class="w-2 h-2 bg-doraGreen inline-block border border-doraInk shrink-0"></span>
            <span class="truncate">4D Assistant · 评评猫</span>
          </span>
          <button
            @click="mascot.feedDorayaki()"
            title="投喂铜锣烧"
            class="text-[10px] font-pixel px-1.5 py-0.5 bg-[#FEF3C7] border border-doraInk rounded-sm hover:bg-[#FDE68A] flex items-center gap-1 shrink-0"
          >
            <PixelGadgetIcon name="dorayaki" :size="12" />
            {{ mascot.dorayakiCount }}
          </button>
        </div>

        <div class="flex items-center gap-2 min-w-0">
          <div
            @click="mascot.feedDorayaki()"
            class="cursor-pointer shrink-0 bg-[#EAF6FF] border-2 border-doraInk rounded p-0.5 hover:scale-105 transition-transform"
            title="点击投喂铜锣烧互动！"
          >
            <EvalCatMascot :state="mascot.state" :size="68" />
          </div>
          <div class="text-[11px] leading-snug bg-[#F8FAFC] border-2 border-doraInk/30 rounded p-1.5 flex-1 min-w-0 min-h-[68px] max-h-[86px] overflow-hidden flex flex-col justify-between">
            <p class="text-doraInk font-medium break-all line-clamp-3" :title="mascot.message">{{ mascot.message }}</p>
            <span class="font-pixel text-[9px] text-doraBlue uppercase mt-1 truncate">STATE: {{ mascot.state }}</span>
          </div>
        </div>
      </div>
    </aside>

    <!-- Main Area -->
    <div class="flex-1 flex flex-col min-w-0">
      <!-- Top Bar -->
      <header class="shrink-0 sticky top-0 z-20 px-6 py-3 bg-[#EAF6FF]/95 backdrop-blur border-b-3 border-doraInk/20 flex items-center justify-between gap-4">
        <form @submit.prevent="handleSearch" class="flex-1 max-w-md flex items-center gap-2">
          <div class="relative flex-1">
            <input
              v-model="globalSearch"
              type="text"
              placeholder="Search traces, tool calls, sessions..."
              class="pixel-input w-full pl-9"
            />
            <span class="absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none">
              <PixelGadgetIcon name="magnifier" :size="16" />
            </span>
          </div>
        </form>

        <div class="flex items-center gap-3">
          <!-- 8-bit Sound Bell Toggle -->
          <button
            @click="mascot.toggleSound()"
            class="pixel-btn text-xs"
            :class="mascot.soundEnabled ? 'pixel-btn-gold' : ''"
            title="切换 8-bit 像素提示音"
          >
            <PixelGadgetIcon name="bell" :size="15" />
            <span>{{ mascot.soundEnabled ? '8-BIT ON' : 'MUTE' }}</span>
          </button>

          <!-- Pink Anywhere Door Quick Action -->
          <button @click="showAnywhereDoor = true" aria-label="Anywhere Door" class="pixel-btn pixel-btn-pink">
            <span>Anywhere Door</span>
            <PixelGadgetIcon name="door" :size="16" />
          </button>
        </div>
      </header>

      <!-- Route Content -->
      <main class="flex-1 max-w-[1440px] w-full mx-auto" :class="isTraceList ? 'flex min-h-0 flex-col p-2 sm:p-4 lg:p-6' : 'p-6'">
        <router-view />
      </main>
    </div>

    <!-- Anywhere Door Quick Teleport Modal -->
    <div
      v-if="showAnywhereDoor"
      class="fixed inset-0 z-50 bg-doraInk/50 flex items-center justify-center p-4"
      @click.self="showAnywhereDoor = false"
    >
      <div class="pixel-card max-w-lg w-full p-5 bg-[#FFFDF7]">
        <div class="flex items-center justify-between border-b-2 border-doraInk pb-3 mb-4">
          <div class="flex items-center gap-2 font-pixel text-base text-doraInk">
            <PixelGadgetIcon name="door" :size="22" />
            <span>任意门 · 快捷传送门 (Anywhere Door)</span>
          </div>
          <button @click="showAnywhereDoor = false" class="pixel-btn px-2 py-1 text-xs">✕</button>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <button
            @click="showAnywhereDoor = false; go('/targets')"
            class="pixel-card-sm p-3 text-left hover:bg-[#E0F4FF] transition cursor-pointer"
          >
            <div class="font-pixel text-xs text-doraBlue mb-1 flex items-center gap-1.5">
              <PixelGadgetIcon name="bot" :size="16" />
              注册被测 Agent 与裁判模型
            </div>
            <p class="text-xs text-doraMuted">配置 OpenAI Compatible / HTTP Webhook 目标与 LLM-as-a-Judge API Key。</p>
          </button>

          <button
            @click="showAnywhereDoor = false; go('/experiments/compare')"
            class="pixel-card-sm p-3 text-left hover:bg-[#FEF3C7] transition cursor-pointer"
          >
            <div class="font-pixel text-xs text-doraInk mb-1 flex items-center gap-1.5">
              <PixelGadgetIcon name="flask" :size="16" />
              多实验横向 Diff 矩阵
            </div>
            <p class="text-xs text-doraMuted">进入横向实验 Diff 对比矩阵，查看 pass^k 与退化样本分析。</p>
          </button>

          <button
            @click="showAnywhereDoor = false; go('/traces?has_loop=true')"
            class="pixel-card-sm p-3 text-left hover:bg-[#FEE2E2] transition cursor-pointer"
          >
            <div class="font-pixel text-xs text-doraRed mb-1 flex items-center gap-1.5">
              <PixelGadgetIcon name="alert" :size="16" />
              定位死循环告警 Trace
            </div>
            <p class="text-xs text-doraMuted">筛出所有触发工具死循环的异常 Trace，打开 DAG 拓扑图定位根因。</p>
          </button>

          <button
            @click="showAnywhereDoor = false; go('/annotations')"
            class="pixel-card-sm p-3 text-left hover:bg-[#DCFCE7] transition cursor-pointer"
          >
            <div class="font-pixel text-xs text-doraGreen mb-1 flex items-center gap-1.5">
              <PixelGadgetIcon name="tag" :size="16" />
              进入人工标注与校准台
            </div>
            <p class="text-xs text-doraMuted">使用键盘快捷键快速审核 Bad Case，提升 LLM-Judge Cohen's Kappa。</p>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.trace-list-layout {
  height: 100vh;
  height: 100dvh;
  overflow: hidden;
}

.trace-list-layout > aside {
  height: 100%;
}

@media (max-width: 767px) {
  .trace-list-layout > aside {
    width: 3.5rem;
    padding-inline: 4px;
  }

  .trace-list-layout aside nav button {
    justify-content: center;
    padding-inline: 0;
  }

  .trace-list-layout aside .font-pixel-retro,
  .trace-list-layout aside .font-pixel-retro + div,
  .trace-list-layout aside nav button > span:last-child,
  .trace-list-layout aside nav .font-pixel,
  .trace-list-layout .mascot-dock > div:last-child,
  .trace-list-layout .mascot-dock > div:first-child > span,
  .trace-list-layout header button span {
    display: none;
  }

  .trace-list-layout .mascot-dock {
    padding: 4px;
  }

  .trace-list-layout .mascot-dock > div:first-child {
    justify-content: center;
    margin: 0;
    padding: 0;
    border: 0;
  }

  .trace-list-layout header {
    padding: 8px;
    gap: 8px;
  }

  .trace-list-layout header form,
  .trace-list-layout header form > div {
    min-width: 0;
  }
}
</style>
