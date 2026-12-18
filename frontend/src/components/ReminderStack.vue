<script setup lang="ts">
import { completeReminder, dismissReminder, reminderSuffix, reminders, snoozeReminder } from '@/stores/reminders'
</script>

<template>
  <div v-if="reminders.items.length" class="reminder-stack" aria-live="assertive">
    <div v-for="item in reminders.items" :key="item.key" class="reminder-card">
      <div class="reminder-head">
        <span class="reminder-bell">🔔</span>
        <span>到期提醒</span>
        <button class="icon-btn reminder-x" title="暂时关闭" @click="dismissReminder(item.key)">✕</button>
      </div>
      <b>{{ item.title }}</b>
      <div class="reminder-meta">{{ item.projectName }}<span v-if="item.dueAt"> · {{ reminderSuffix(item) }}</span></div>
      <div class="reminder-actions">
        <button class="btn sm primary" @click="completeReminder(item)">完成</button>
        <button class="btn sm" @click="snoozeReminder(item, 10)">稍后 10 分钟</button>
      </div>
    </div>
  </div>
</template>
