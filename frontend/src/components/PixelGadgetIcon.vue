<script setup lang="ts">
defineProps<{
  name:
    | 'bell'
    | 'door'
    | 'copter'
    | 'dorayaki'
    | 'magnifier'
    | 'bread'
    | 'flask'
    | 'shield'
    | 'star'
    | 'bot'
    | 'tag'
    | 'home'
    | 'alert'
    | 'trace'
  size?: number
}>()
</script>

<template>
  <svg
    :width="size || 18"
    :height="size || 18"
    viewBox="0 0 16 16"
    shape-rendering="crispEdges"
    class="inline-block shrink-0"
  >
    <!-- Golden Bell -->
    <g v-if="name === 'bell'">
      <rect x="5" y="2" width="6" height="1" fill="#1D2B53" />
      <rect x="3" y="3" width="10" height="8" fill="#1D2B53" />
      <rect x="4" y="3" width="8" height="7" fill="#FFD400" />
      <rect x="5" y="4" width="2" height="2" fill="#FFFDF7" />
      <rect x="4" y="7" width="8" height="1" fill="#D97706" />
      <rect x="7" y="8" width="2" height="2" fill="#1D2B53" />
      <rect x="5" y="11" width="6" height="2" fill="#1D2B53" />
      <rect x="6" y="11" width="4" height="1" fill="#FFD400" />
    </g>

    <!-- Anywhere Door -->
    <g v-else-if="name === 'door'">
      <rect x="3" y="1" width="10" height="14" fill="#1D2B53" />
      <rect x="4" y="2" width="8" height="12" fill="#FF6B9D" />
      <rect x="5" y="3" width="6" height="4" fill="#FFA6C9" />
      <rect x="5" y="8" width="6" height="5" fill="#F43F5E" />
      <rect x="10" y="8" width="1" height="2" fill="#FFD400" />
    </g>

    <!-- Bamboo Copter -->
    <g v-else-if="name === 'copter'">
      <rect x="1" y="3" width="14" height="3" fill="#1D2B53" />
      <rect x="2" y="4" width="12" height="1" fill="#FFD400" />
      <rect x="7" y="6" width="2" height="5" fill="#1D2B53" />
      <rect x="5" y="10" width="6" height="3" fill="#1D2B53" />
      <rect x="6" y="11" width="4" height="1" fill="#FFD400" />
    </g>

    <!-- Dorayaki -->
    <g v-else-if="name === 'dorayaki'">
      <rect x="3" y="3" width="10" height="2" fill="#1D2B53" />
      <rect x="2" y="5" width="12" height="6" fill="#1D2B53" />
      <rect x="3" y="11" width="10" height="2" fill="#1D2B53" />
      <rect x="3" y="4" width="10" height="3" fill="#D97706" />
      <rect x="4" y="4" width="6" height="1" fill="#F59E0B" />
      <rect x="3" y="7" width="10" height="2" fill="#5C2D0C" />
      <rect x="3" y="9" width="10" height="2" fill="#D97706" />
    </g>

    <!-- Magnifier -->
    <g v-else-if="name === 'magnifier'">
      <rect x="3" y="2" width="6" height="1" fill="#1D2B53" />
      <rect x="2" y="3" width="8" height="6" fill="#1D2B53" />
      <rect x="3" y="9" width="6" height="1" fill="#1D2B53" />
      <rect x="3" y="3" width="6" height="6" fill="#7DD3FC" />
      <rect x="4" y="4" width="2" height="2" fill="#FFFDF7" />
      <rect x="9" y="9" width="2" height="2" fill="#1D2B53" />
      <rect x="11" y="11" width="3" height="3" fill="#92400E" />
    </g>

    <!-- Memory Bread (Datasets) -->
    <g v-else-if="name === 'bread'">
      <rect x="2" y="2" width="12" height="12" fill="#1D2B53" />
      <rect x="3" y="3" width="10" height="10" fill="#F59E0B" />
      <rect x="4" y="4" width="8" height="8" fill="#FEF3C7" />
      <rect x="5" y="5" width="6" height="1" fill="#1D2B53" />
      <rect x="5" y="7" width="4" height="1" fill="#1D2B53" />
      <rect x="5" y="9" width="6" height="1" fill="#1D2B53" />
    </g>

    <!-- Flask (Experiments) -->
    <g v-else-if="name === 'flask'">
      <rect x="6" y="1" width="4" height="5" fill="#1D2B53" />
      <rect x="7" y="2" width="2" height="4" fill="#FFFDF7" />
      <rect x="4" y="6" width="8" height="3" fill="#1D2B53" />
      <rect x="2" y="9" width="12" height="5" fill="#1D2B53" />
      <rect x="3" y="9" width="10" height="4" fill="#38BDF8" />
      <rect x="5" y="7" width="6" height="2" fill="#E0F4FF" />
      <rect x="5" y="10" width="2" height="2" fill="#FFFDF7" />
    </g>

    <!-- Shield (Online Evals / Stability) -->
    <g v-else-if="name === 'shield'">
      <rect x="3" y="1" width="10" height="2" fill="#1D2B53" />
      <rect x="2" y="3" width="12" height="6" fill="#1D2B53" />
      <rect x="4" y="9" width="8" height="3" fill="#1D2B53" />
      <rect x="6" y="12" width="4" height="2" fill="#1D2B53" />
      <rect x="3" y="3" width="10" height="6" fill="#38BDF8" />
      <rect x="5" y="9" width="6" height="2" fill="#009EE3" />
      <rect x="5" y="4" width="2" height="4" fill="#FFFDF7" />
    </g>

    <!-- Star -->
    <g v-else-if="name === 'star'">
      <rect x="7" y="1" width="2" height="3" fill="#1D2B53" />
      <rect x="2" y="5" width="12" height="3" fill="#1D2B53" />
      <rect x="4" y="8" width="8" height="3" fill="#1D2B53" />
      <rect x="3" y="11" width="4" height="3" fill="#1D2B53" />
      <rect x="9" y="11" width="4" height="3" fill="#1D2B53" />
      <rect x="7" y="2" width="2" height="10" fill="#FFD400" />
      <rect x="3" y="6" width="10" height="2" fill="#FFD400" />
      <rect x="5" y="8" width="6" height="2" fill="#FFD400" />
      <rect x="4" y="11" width="2" height="2" fill="#FFD400" />
      <rect x="10" y="11" width="2" height="2" fill="#FFD400" />
    </g>

    <!-- Trace Tree -->
    <g v-else-if="name === 'trace'">
      <rect x="2" y="2" width="12" height="3" fill="#1D2B53" />
      <rect x="3" y="3" width="10" height="1" fill="#38BDF8" />
      <rect x="3" y="5" width="2" height="8" fill="#1D2B53" />
      <rect x="5" y="7" width="8" height="3" fill="#1D2B53" />
      <rect x="6" y="8" width="6" height="1" fill="#FFD400" />
      <rect x="5" y="11" width="9" height="3" fill="#1D2B53" />
      <rect x="6" y="12" width="7" height="1" fill="#FF6B9D" />
    </g>

    <!-- Home -->
    <g v-else-if="name === 'home'">
      <rect x="7" y="1" width="2" height="2" fill="#1D2B53" />
      <rect x="5" y="3" width="6" height="2" fill="#1D2B53" />
      <rect x="2" y="5" width="12" height="3" fill="#1D2B53" />
      <rect x="3" y="8" width="10" height="6" fill="#1D2B53" />
      <rect x="4" y="8" width="8" height="5" fill="#FFFDF7" />
      <rect x="7" y="10" width="2" height="3" fill="#E63946" />
      <rect x="4" y="5" width="8" height="2" fill="#FF6B9D" />
    </g>

    <!-- Tag / Annotation -->
    <g v-else-if="name === 'tag'">
      <rect x="2" y="3" width="12" height="10" fill="#1D2B53" />
      <rect x="3" y="4" width="10" height="8" fill="#FFFDF7" />
      <rect x="5" y="6" width="6" height="2" fill="#16A34A" />
      <rect x="5" y="9" width="4" height="1" fill="#1D2B53" />
    </g>

    <!-- Alert -->
    <g v-else-if="name === 'alert'">
      <rect x="6" y="1" width="4" height="3" fill="#1D2B53" />
      <rect x="4" y="4" width="8" height="4" fill="#1D2B53" />
      <rect x="2" y="8" width="12" height="6" fill="#1D2B53" />
      <rect x="5" y="5" width="6" height="8" fill="#E63946" />
      <rect x="3" y="9" width="10" height="4" fill="#E63946" />
      <rect x="7" y="6" width="2" height="4" fill="#FFFDF7" />
      <rect x="7" y="11" width="2" height="1" fill="#FFFDF7" />
    </g>

    <!-- Bot (Agent Targets) -->
    <g v-else>
      <rect x="7" y="1" width="2" height="2" fill="#1D2B53" />
      <rect x="3" y="3" width="10" height="10" fill="#1D2B53" />
      <rect x="4" y="4" width="8" height="8" fill="#009EE3" />
      <rect x="5" y="6" width="2" height="2" fill="#FFFDF7" />
      <rect x="9" y="6" width="2" height="2" fill="#FFFDF7" />
      <rect x="6" y="10" width="4" height="1" fill="#FFD400" />
    </g>
  </svg>
</template>
