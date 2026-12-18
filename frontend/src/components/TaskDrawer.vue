<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { errorText, type Status, type Subtask, type Task, type TaskPatch } from '@/api/backend'
import StatusGlyph from './StatusGlyph.vue'
import {
  activeProjects,
  addSubtask,
  applyStatus,
  board,
  closeTask,
  deleteTask,
  formatTime,
  persistTaskPatch,
  registerFlush,
  removeSubtask,
  toggleSubtask,
  unregisterFlush,
  updateSubtask,
} from '@/stores/board'
import { confirmAction, invalidateUndo } from '@/stores/ui'

const props = defineProps<{ task: Task }>()

const STATUSES: { key: Status; label: string }[] = [
  { key: 'todo', label: '待办' },
  { key: 'doing', label: '进行中' },
  { key: 'done', label: '已完成' },
]

const draft = reactive({ title: '', description: '', group: '' })
const newSub = ref('')
const titleInput = ref<HTMLTextAreaElement | null>(null)
const newSubInput = ref<HTMLInputElement | null>(null)
const savedState = ref<'idle' | 'saved' | 'error'>('idle')
const saveError = ref('')
const swapping = ref(false)

let activeId = props.task.id
let dirty: TaskPatch = {}
let debounceTimer: ReturnType<typeof setTimeout> | null = null
let maxTimer: ReturnType<typeof setTimeout> | null = null
let savedTimer: ReturnType<typeof setTimeout> | null = null
let inflight: Promise<boolean> | null = null
let swapTimer: ReturnType<typeof setTimeout> | null = null
let hasLoadedTask = false

const projectGroups = computed(() => {
  const set = new Set<string>()
  for (const t of board.tasks) if (t.projectId === props.task.projectId && t.group) set.add(t.group)
  return [...set]
})

function clearSaveTimers() {
  if (debounceTimer) clearTimeout(debounceTimer)
  if (maxTimer) clearTimeout(maxTimer)
  debounceTimer = maxTimer = null
}

function recordSaved() {
  saveError.value = ''
  savedState.value = 'saved'
  if (savedTimer) clearTimeout(savedTimer)
  savedTimer = setTimeout(() => {
    if (savedState.value === 'saved') savedState.value = 'idle'
  }, 1400)
}

function resizeTitle() {
  const el = titleInput.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${el.scrollHeight}px`
}

function load(task: Task) {
  clearSaveTimers()
  activeId = task.id
  dirty = {}
  saveError.value = ''
  savedState.value = 'idle'
  draft.title = task.title
  draft.description = task.description
  draft.group = task.group
  newSub.value = ''
  nextTick(resizeTitle)
}

watch(
  () => props.task.id,
  () => {
    if (hasLoadedTask) {
      swapping.value = true
      if (swapTimer) clearTimeout(swapTimer)
      swapTimer = setTimeout(() => {
        swapping.value = false
      }, 230)
    }
    hasLoadedTask = true
    load(props.task)
  },
  { immediate: true },
)

async function savePatch(patch: TaskPatch): Promise<boolean> {
  const id = activeId
  try {
    const updated = await persistTaskPatch(id, patch)
    if (updated && activeId === id) recordSaved()
    return !!updated
  } catch (error) {
    for (const key of Object.keys(patch) as (keyof TaskPatch)[]) {
      if (dirty[key] === undefined) (dirty as Record<string, unknown>)[key] = patch[key]
    }
    if (activeId === id) {
      savedState.value = 'error'
      saveError.value = errorText(error)
    }
    return false
  }
}

async function flushPending(): Promise<boolean> {
  clearSaveTimers()
  if (inflight) {
    const ok = await inflight
    inflight = null
    if (!ok) return false
  }
  while (Object.keys(dirty).length > 0) {
    const patch = dirty
    dirty = {}
    inflight = savePatch(patch)
    const ok = await inflight
    inflight = null
    if (!ok) return false
  }
  return true
}

function queueSave(field: 'title' | 'description' | 'group', value: string) {
  invalidateUndo(props.task.id)
  ;(dirty as Record<string, unknown>)[field] = value
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => void flushPending(), 300)
  if (!maxTimer) maxTimer = setTimeout(() => void flushPending(), 1000)
}

function onTitleInput() {
  queueSave('title', draft.title)
  resizeTitle()
}

async function onTitleBlur() {
  if (!draft.title.trim()) {
    draft.title = props.task.title
    delete dirty.title
    if (Object.keys(dirty).length === 0) clearSaveTimers()
    nextTick(resizeTitle)
    return
  }
  await flushPending()
  if (savedState.value !== 'error') draft.title = props.task.title
}

async function onFieldBlur() {
  await flushPending()
  if (draft.group !== props.task.group) draft.group = props.task.group
  if (draft.description !== props.task.description) draft.description = props.task.description
}

async function pickStatus(status: Status) {
  if (status === props.task.status) return
  if (!(await flushPending())) return
  await applyStatus(props.task, status)
}

async function changeProject(event: Event) {
  const id = Number((event.target as HTMLSelectElement).value)
  if (!id || id === props.task.projectId) return
  if (!(await flushPending())) return
  try {
    await persistTaskPatch(props.task.id, { projectId: id })
    const name = activeProjects.value.find((p) => p.id === id)?.name ?? ''
    // A small confirmation is already represented by the drawer staying open.
    void name
  } catch (error) {
    // The bound value reverts because it comes from props.task.projectId.
    savedState.value = 'error'
    saveError.value = errorText(error)
  }
}

function toggleSub(sub: Subtask) {
  toggleSubtask(props.task, sub)
}

async function renameSub(sub: Subtask, event: Event) {
  const input = event.target as HTMLInputElement
  const title = input.value.trim()
  if (!title) {
    input.value = sub.title
    return
  }
  if (title !== sub.title) await updateSubtask(props.task.id, sub.id, title, sub.done)
}

async function removeSub(sub: Subtask) {
  await removeSubtask(props.task.id, sub.id)
}

async function addSub() {
  const title = newSub.value.trim()
  if (!title) {
    newSubInput.value?.focus()
    return
  }
  if (await addSubtask(props.task.id, title)) {
    newSub.value = ''
    await nextTick()
    newSubInput.value?.focus()
  }
}

async function removeTask() {
  const ok = await confirmAction({
    title: '删除任务？',
    body: `「${props.task.title}」会被删除，无法撤销。`,
    okLabel: '删除',
    danger: true,
  })
  if (!ok) return
  clearSaveTimers()
  dirty = {}
  await deleteTask(props.task.id)
}

onMounted(() => registerFlush(flushPending))
onBeforeUnmount(() => {
  unregisterFlush(flushPending)
  clearSaveTimers()
  if (savedTimer) clearTimeout(savedTimer)
  if (swapTimer) clearTimeout(swapTimer)
})

defineExpose({ flushPending })
</script>

<template>
  <aside class="drawer enter" aria-label="任务详情">
    <div class="dr-head">
      <div class="seg status-seg">
        <button
          v-for="s in STATUSES"
          :key="s.key"
          :class="[s.key, { on: task.status === s.key }]"
          :aria-pressed="task.status === s.key"
          @click="pickStatus(s.key)"
        >
          <StatusGlyph :status="s.key" />{{ s.label }}
        </button>
      </div>
      <button
        v-if="savedState !== 'idle'"
        class="saved show"
        :class="{ error: savedState === 'error' }"
        :title="saveError"
        @click="savedState === 'error' && flushPending()"
      >{{ savedState === 'error' ? '保存失败，点击重试' : '已自动保存' }}</button>
      <button class="icon-btn" title="关闭（Esc）" aria-label="关闭" @click="closeTask">✕</button>
    </div>
    <div class="dr-body" :class="{ swap: swapping }">
      <textarea
        ref="titleInput"
        v-model="draft.title"
        class="dr-title"
        rows="1"
        maxlength="200"
        aria-label="任务标题"
        @input="onTitleInput"
        @blur="onTitleBlur"
        @keydown.enter.prevent="($event.target as HTMLTextAreaElement).blur()"
      ></textarea>
      <div class="dr-row">
        <label>项目</label>
        <select :value="task.projectId" @change="changeProject">
          <option v-for="p in activeProjects" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
      </div>
      <div class="dr-row">
        <label>分组</label>
        <input
          v-model="draft.group"
          list="drawer-groups"
          placeholder="不分组"
          maxlength="30"
          @input="queueSave('group', draft.group)"
          @blur="onFieldBlur"
        />
        <datalist id="drawer-groups">
          <option v-for="g in projectGroups" :key="g" :value="g"></option>
        </datalist>
      </div>
      <div class="dr-sec">
        <div class="dr-label">说明</div>
        <textarea
          id="dr-desc"
          v-model="draft.description"
          rows="4"
          placeholder="补充说明（可选）"
          @input="queueSave('description', draft.description)"
          @blur="onFieldBlur"
        ></textarea>
      </div>
      <div class="dr-sec">
        <div class="dr-label">子步骤 <span class="muted" style="font-weight: 400">{{ task.subtasks.length ? `${task.subtasks.filter((s) => s.done).length}/${task.subtasks.length}` : '' }}</span></div>
        <div v-for="sub in task.subtasks" :key="sub.id" class="subrow" :class="{ done: sub.done }">
          <input type="checkbox" :checked="sub.done" :aria-label="`完成「${sub.title}」`" @change="toggleSub(sub)" />
          <input type="text" :value="sub.title" maxlength="200" :aria-label="`子步骤：${sub.title}`" @change="renameSub(sub, $event)" @keydown.enter.prevent="($event.target as HTMLInputElement).blur()" />
          <button class="del" title="删除子步骤" @click="removeSub(sub)">✕</button>
        </div>
        <input
          ref="newSubInput"
          v-model="newSub"
          class="sub-add"
          placeholder="＋ 添加子步骤，回车确认"
          maxlength="200"
          @keydown.enter.prevent="addSub"
        />
      </div>
      <div class="dr-sec meta">
        <div><span>来源</span><div v-if="task.sourceType === 'import'">导入自 <b>{{ task.sourceFile }}</b> 第 {{ task.sourceLine }} 行（{{ formatTime(task.sourceAt) }}）</div><div v-else>手动创建</div></div>
        <div><span>创建</span>{{ formatTime(task.createdAt) }}</div>
        <div><span>开始</span>{{ formatTime(task.startedAt) }}</div>
        <div><span>完成</span>{{ formatTime(task.completedAt) }}</div>
      </div>
      <div v-if="savedState === 'error' && saveError" class="inline-error" role="alert">{{ saveError }}</div>
    </div>
    <div class="dr-foot">
      <button class="btn danger-ghost" @click="removeTask">删除任务</button>
    </div>
  </aside>
</template>
