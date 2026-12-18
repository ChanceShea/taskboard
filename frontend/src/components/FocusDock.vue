<script setup lang="ts">
import { computed } from 'vue'
import { board, openTask } from '@/stores/board'
import { finishFocus, focusElapsed, focusRemaining, focusState, formatClock } from '@/stores/focus'

const progress = computed(() => {
  const active = focusState.active
  if (!active) return 0
  return Math.min(1, focusElapsed.value / active.plannedSeconds)
})
const task = computed(() => focusState.active ? board.tasks.find((t) => t.id === focusState.active?.taskId) : undefined)
</script>

<template>
  <div v-if="focusState.active" class="focus-dock" :style="{ '--progress': `${progress * 360}deg` }">
    <div class="focus-ring"><span>{{ formatClock(focusRemaining) }}</span></div>
    <div class="focus-dock-text">
      <small>正在专注</small>
      <button v-if="task" @click="openTask(task.id)">{{ focusState.active.taskTitle }}</button>
      <span v-else>{{ focusState.active.taskTitle }}</span>
    </div>
    <button class="btn sm" @click="finishFocus(false)">结束</button>
  </div>
</template>
