<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Status, Task } from '@/api/backend'
import TaskCard from './TaskCard.vue'
import AnimatedCount from './AnimatedCount.vue'
import { activeProjects, board, closeTask, createTask, moveTask } from '@/stores/board'

const props = defineProps<{ tasks: Task[]; showProject: boolean; hasFilter: boolean }>()
const emit = defineEmits<{ clearFilter: [] }>()

const STATUSES: { key: Status; label: string; glyph: string }[] = [
  { key: 'todo', label: '待办', glyph: '[ ]' },
  { key: 'doing', label: '进行中', glyph: '[/]' },
  { key: 'done', label: '已完成', glyph: '[x]' },
]

const adding = ref(false)
const title = ref('')
const projectId = ref(0)
const newTaskInput = ref<HTMLTextAreaElement | null>(null)
const showOlder = ref(false)
const dragId = ref<number | null>(null)
const dragOver = ref<Status | null>(null)
const dropHint = ref<{ status: Status; beforeId: number } | null>(null)
let dragOffset = { x: 0, y: 0 }

const columns = computed(() => {
  const now = Date.now()
  const result: Record<Status, { visible: Task[]; older: Task[]; total: number }> = {
    todo: { visible: [], older: [], total: 0 },
    doing: { visible: [], older: [], total: 0 },
    done: { visible: [], older: [], total: 0 },
  }
  for (const task of props.tasks) {
    if (task.status === 'done') {
      if (now - (task.completedAt || 0) > 7 * 86400000) result.done.older.push(task)
      else result.done.visible.push(task)
      result.done.total++
    } else {
      result[task.status].visible.push(task)
      result[task.status].total++
    }
  }
  result.todo.visible.sort((a, b) => a.sort - b.sort || a.id - b.id)
  result.doing.visible.sort((a, b) => a.sort - b.sort || a.id - b.id)
  result.done.visible.sort((a, b) => b.completedAt - a.completedAt || b.id - a.id)
  result.done.older.sort((a, b) => b.completedAt - a.completedAt || b.id - a.id)
  return result
})

watch(
  () => board.addTaskTick,
  async () => {
    if (board.view === 'board') await startAdding()
  },
)

const emptyMessages: Record<Status, string> = {
  todo: '暂无待办。点下方「添加任务」，或把 md 文件拖进窗口导入',
  doing: '把卡片拖到这里，表示开始处理',
  done: '做完的任务拖到这里',
}

async function startAdding() {
  adding.value = true
  if (board.currentProjectId !== 0) projectId.value = board.currentProjectId
  else if (!activeProjects.value.some((p) => p.id === projectId.value)) projectId.value = activeProjects.value[0]?.id ?? 0
  await nextTick()
  newTaskInput.value?.focus()
}

async function submitTask() {
  const value = title.value.trim()
  if (!value) {
    newTaskInput.value?.focus()
    return
  }
  const pid = props.showProject ? projectId.value : board.currentProjectId
  if (!pid) return
  const created = await createTask({ projectId: pid, title: value, group: board.group })
  if (created) {
    title.value = ''
    await nextTick()
    newTaskInput.value?.focus()
  }
}

function onTaskKeydown(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'Enter' && !event.shiftKey) {
    event.preventDefault()
    submitTask()
  } else if (event.key === 'Escape') {
    adding.value = false
    title.value = ''
  }
}

function onDragStart(event: DragEvent, task: Task) {
  if (!event.dataTransfer) return
  dragId.value = task.id
  const el = event.currentTarget as HTMLElement
  const rect = el.getBoundingClientRect()
  dragOffset = { x: event.clientX - rect.left, y: event.clientY - rect.top }
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', String(task.id))
}

function onDragEnd() {
  dragId.value = null
  dragOver.value = null
  dropHint.value = null
}

function onDragOver(event: DragEvent, status: Status) {
  if (dragId.value == null) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
  dragOver.value = status
  dropHint.value = status === 'done' ? null : { status, beforeId: beforeIdAt(event, status) }
}

function onDragLeave(event: DragEvent, status: Status) {
  const column = event.currentTarget as HTMLElement
  if (event.relatedTarget && column.contains(event.relatedTarget as Node)) return
  if (dragOver.value === status) dragOver.value = null
  if (dropHint.value?.status === status) dropHint.value = null
}

function beforeIdAt(event: DragEvent, status: Status): number {
  if (status === 'done') return 0
  const column = event.currentTarget as HTMLElement
  const cards = Array.from(column.querySelectorAll<HTMLElement>('.card[data-task-id]'))
  for (const el of cards) {
    if (Number(el.dataset.taskId) === dragId.value) continue
    const rect = el.getBoundingClientRect()
    if (event.clientY < rect.top + rect.height / 2) return Number(el.dataset.taskId)
  }
  return 0
}

async function onDrop(event: DragEvent, status: Status) {
  if (dragId.value == null) return
  event.preventDefault()
  const id = dragId.value
  const beforeId = beforeIdAt(event, status)
  const releaseRect = { left: event.clientX - dragOffset.x, top: event.clientY - dragOffset.y, width: 0, height: 0 }
  dragId.value = null
  dragOver.value = null
  dropHint.value = null
  await moveTask(id, status, beforeId, releaseRect)
}
</script>

<template>
  <div v-if="hasFilter && !tasks.length" class="empty-filter">
    <span>没有找到{{ board.search.trim() ? `包含「${board.search.trim()}」的` : '' }}任务{{ board.group ? `（分组：${board.group}）` : '' }}。</span>
    <button class="link-btn" @click="emit('clearFilter')">清除筛选</button>
  </div>
  <div class="board" data-tour="board">
    <section
      v-for="s in STATUSES"
      :key="s.key"
      class="col"
      :class="[`col-${s.key}`, { over: dragOver === s.key }]"
      :data-status="s.key"
      @dragover="onDragOver($event, s.key)"
      @dragleave="onDragLeave($event, s.key)"
      @drop="onDrop($event, s.key)"
    >
      <header class="col-head">
        <code class="md-glyph">{{ s.glyph }}</code>
        <span class="col-name">{{ s.label }}</span>
        <AnimatedCount class="col-count" :value="columns[s.key].total" />
      </header>
      <div class="col-body" @click.self="closeTask()">
        <template v-for="task in columns[s.key].visible" :key="task.id">
          <div v-if="dropHint && dropHint.status === s.key && dropHint.beforeId === task.id" class="ph" aria-hidden="true"></div>
          <TaskCard
            :task="task"
            :show-project="showProject"
            @dragstart="onDragStart($event, task)"
            @dragend="onDragEnd"
          />
        </template>
        <div v-if="dropHint && dropHint.status === s.key && dropHint.beforeId === 0" class="ph" aria-hidden="true"></div>
        <div v-if="!columns[s.key].total && !hasFilter" class="col-empty">{{ emptyMessages[s.key] }}</div>
        <template v-if="s.key === 'done'">
          <button v-if="columns.done.older.length" class="older-toggle" @click="showOlder = !showOlder">
            {{ showOlder ? '▾ 收起' : '▸ 显示' }}更早完成的 {{ columns.done.older.length }} 条
          </button>
          <template v-if="showOlder">
            <div class="older-sep">7 天前完成</div>
            <TaskCard
              v-for="task in columns.done.older"
              :key="task.id"
              :task="task"
              :show-project="showProject"
              @dragstart="onDragStart($event, task)"
              @dragend="onDragEnd"
            />
          </template>
          <div v-else-if="columns.done.visible.length" class="older-sep" style="border: 0">只显示最近 7 天完成的</div>
        </template>
        <template v-if="s.key === 'todo'">
          <div v-if="adding" class="add-form">
            <textarea
              ref="newTaskInput"
              v-model="title"
              rows="2"
              maxlength="200"
              placeholder="任务标题"
              aria-label="任务标题"
              @keydown="onTaskKeydown"
            ></textarea>
            <div class="row">
              <select v-if="showProject" v-model.number="projectId" title="加到哪个项目">
                <option v-for="p in activeProjects" :key="p.id" :value="p.id">{{ p.name }}</option>
              </select>
              <span v-else style="flex: 1"></span>
              <button class="btn sm" @click="adding = false; title = ''">取消</button>
              <button class="btn primary sm" @click="submitTask">添加</button>
            </div>
            <div class="tip">回车添加并继续输入下一条，Esc 取消{{ board.group ? `；将放进分组「${board.group}」` : '' }}</div>
          </div>
          <button v-else class="add-task" title="快捷键 N" @click.stop="startAdding">＋ 添加任务</button>
        </template>
      </div>
    </section>
  </div>
</template>
