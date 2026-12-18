<script setup lang="ts">
import { ui, runToastAction } from '@/stores/ui'
</script>

<template>
  <div id="toast-root" aria-live="polite">
    <div v-for="item in ui.toasts" :key="item.id" class="toast" :class="{ 'has-act': !!item.action }">
      <span>{{ item.message }}</span>
      <button v-if="item.action" class="toast-act" @click="runToastAction(item.id)">{{ item.action.label }}</button>
    </div>
  </div>
</template>
