<script setup lang="ts">
import { feedback } from '@/stores/feedback'
</script>

<template>
  <div v-if="feedback.stampVisible" class="completion-celebration" aria-live="polite">
    <div :key="feedback.stampKey" class="completion-stamp">
      <span class="stamp-arc">TASKBOARD · COMPLETED ·</span>
      <span class="stamp-main">已完成</span>
      <span class="stamp-sub">{{ feedback.stampDate }}</span>
    </div>
    <div :key="`note-${feedback.stampKey}`" class="completion-note">
      <span class="completion-check">✓</span>
      今天已完成 <b>{{ feedback.todayCount }}</b> 件
      <small>{{ feedback.title }}</small>
    </div>
  </div>
</template>
