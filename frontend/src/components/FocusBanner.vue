<script setup lang="ts">
import { computed } from 'vue'
import { board, clearTodayFocus, focusedTask, openTask, projectColor, projectName } from '@/stores/board'
import { focusState, startFocus } from '@/stores/focus'

const done = computed(() => focusedTask.value?.status === 'done')
</script>

<template>
  <div v-if="focusedTask" class="focus-banner" :class="{ done }">
    <span class="focus-kicker">◎ 今日焦点</span>
    <button class="focus-title" title="打开焦点任务" @click="openTask(focusedTask.id)">{{ focusedTask.title }}</button>
    <span class="focus-project"><i :style="{ background: projectColor(focusedTask.projectId) }"></i>{{ projectName(focusedTask.projectId) }}</span>
    <span v-if="done" class="focus-complete">✓ 今天把它完成了</span>
    <template v-else>
      <span v-if="focusedTask.status === 'doing'" class="focus-doing">正在进行</span>
      <button class="btn sm focus-start" :disabled="!!focusState.active" title="开始 25 分钟专注" @click="startFocus(focusedTask, 25)">▶ 专注 25 分钟</button>
      <button class="link-btn focus-clear" title="取消今日焦点" @click="clearTodayFocus">换一个</button>
    </template>
  </div>
  <div v-else-if="!board.loading" class="focus-banner quiet">
    <span class="focus-kicker">◎ 今日焦点</span>
    <span class="focus-empty-text">悬停在待办或进行中的卡片上，点 ☆ 选为今天最重要的一件事</span>
  </div>
</template>
