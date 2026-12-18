<script setup lang="ts">
import type { Status, Task } from '@/api/backend'
import HighlightText from './HighlightText.vue'
import {
  applyStatus,
  board,
  formatTime,
  openTask,
  projectColor,
  projectName,
  statusLabel,
} from '@/stores/board'

defineProps<{ tasks: Task[]; showProject: boolean; hasFilter: boolean }>()
const emit = defineEmits<{ clearFilter: [] }>()
const statuses: Status[] = ['todo', 'doing', 'done']
const glyph: Record<string, string> = { todo: '[ ]', doing: '[/]', done: '[x]' }

function lastChange(task: Task): number {
  return Math.max(task.createdAt || 0, task.startedAt || 0, task.completedAt || 0, task.updatedAt || 0)
}
function dueText(task: Task): string {
  if (!task.dueAt) return '—'
  const d = new Date(task.dueAt)
  return `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')} ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}
function priorityText(p: string): string {
  return p === 'high' ? '高' : p === 'medium' ? '中' : p === 'low' ? '低' : '—'
}

function changeStatus(task: Task, event: Event) {
  const value = (event.target as HTMLSelectElement).value as Status
  applyStatus(task, value)
}
</script>

<template>
  <div v-if="hasFilter && !tasks.length" class="empty-filter">
    <span>没有找到符合条件的任务。</span>
    <button class="link-btn" @click="emit('clearFilter')">清除筛选</button>
  </div>
  <div v-if="!tasks.length && !hasFilter" class="list-empty">还没有任务。</div>
  <div v-if="tasks.length" class="list-wrap enter">
    <table class="tlist">
      <thead>
        <tr>
          <th style="width: 112px">状态</th>
          <th style="width: 60px">优先级</th>
          <th>标题</th>
          <th v-if="showProject" style="width: 130px">项目</th>
          <th style="width: 115px">分组</th>
          <th style="width: 112px">截止</th>
          <th style="width: 72px">子步骤</th>
          <th style="width: 140px">来源</th>
          <th style="width: 130px">最近变化</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(task, index) in tasks" :key="task.id" :class="{ sel: board.openTaskId === task.id }" :style="{ '--i': index }" @click="openTask(task.id)">
          <td @click.stop>
            <select
              class="list-status-select"
              :class="task.status"
              :value="task.status"
              :aria-label="`修改「${task.title}」的状态`"
              @change="changeStatus(task, $event)"
            >
              <option v-for="s in statuses" :key="s" :value="s">{{ glyph[s] }} {{ statusLabel(s) }}</option>
            </select>
          </td>
          <td><span v-if="task.priority && task.priority !== 'none'" class="priority-text" :class="task.priority">{{ priorityText(task.priority) }}</span><span v-else class="muted">—</span></td>
          <td class="lt"><HighlightText :text="task.title" :query="board.search" /></td>
          <td v-if="showProject">
            <span class="chip"><i :style="{ background: projectColor(task.projectId) }"></i>{{ projectName(task.projectId) }}</span>
          </td>
          <td>
            <span v-if="task.group" class="chip">{{ task.group }}</span>
            <span v-else class="muted">—</span>
          </td>
          <td class="n" :class="{ 'due-overdue': task.dueAt && task.dueAt < Date.now() && task.status !== 'done' }">{{ dueText(task) }}</td>
          <td class="n">{{ task.subtasks.length ? `${task.subtasks.filter((s) => s.done).length}/${task.subtasks.length}` : '—' }}</td>
          <td class="muted">{{ task.sourceType === 'import' ? task.sourceFile : '手动创建' }}</td>
          <td class="muted">{{ formatTime(lastChange(task)).slice(5) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
