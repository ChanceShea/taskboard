<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import type { Status, Task } from '@/api/backend'
import StatusGlyph from './StatusGlyph.vue'
import HighlightText from './HighlightText.vue'
import { motionOK } from '@/motion/boardMotion'
import {
  applyStatus,
  board,
  nextOf,
  openTask,
  projectColor,
  projectName,
  quickNext,
  relativeCompleted,
  statusLabel,
  toggleTodayFocus,
  toggleSubtask,
} from '@/stores/board'

const props = defineProps<{ task: Task; showProject: boolean }>()

const expanded = ref(false)
const statusMenu = ref(false)
const root = ref<HTMLElement | null>(null)
const glyph: Record<string, string> = { todo: '[ ]', doing: '[/]', done: '[x]' }
const nextLabel = computed(() => ({ todo: '开始', doing: '完成', done: '重新打开' } as Record<string, string>)[nextOf(props.task.status)])
const searchHint = computed(() => {
  const q = board.search.trim().toLocaleLowerCase()
  if (!q) return ''
  if (props.task.description.toLocaleLowerCase().includes(q)) return '命中说明'
  if (props.task.subtasks.some((s) => s.title.toLocaleLowerCase().includes(q))) return '命中子步骤'
  return ''
})
const priorityInfo = computed(() => {
  const map: Record<string, { label: string; cls: string }> = {
    high: { label: '高', cls: 'high' }, medium: { label: '中', cls: 'medium' }, low: { label: '低', cls: 'low' },
  }
  return map[props.task.priority] ?? null
})
const dueInfo = computed(() => {
  const t = props.task
  if (!t.dueAt || t.status === 'done') return null
  const now = Date.now()
  const dueMs = t.dueAt
  const d = new Date(dueMs)
  const pad = (n: number) => String(n).padStart(2, '0')
  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  const today = new Date(now)
  today.setHours(0, 0, 0, 0)
  const tomorrow = new Date(today)
  tomorrow.setDate(tomorrow.getDate() + 1)
  const afterTomorrow = new Date(today)
  afterTomorrow.setDate(afterTomorrow.getDate() + 2)
  if (dueMs < now) {
    const mins = Math.floor((now - dueMs) / 60000)
    const label = mins < 60 ? `已逾期 ${Math.max(1, mins)} 分钟` : mins < 1440 ? `已逾期 ${Math.floor(mins / 60)} 小时` : `已逾期 ${Math.floor(mins / 1440)} 天`
    return { label, tone: 'overdue' }
  }
  if (dueMs < tomorrow.getTime()) return { label: `今天 ${hm} 到期`, tone: 'today' }
  if (dueMs < afterTomorrow.getTime()) return { label: `明天 ${hm} 到期`, tone: 'soon' }
  if (dueMs - now < 7 * 86400000) return { label: `${Math.ceil((dueMs - now) / 86400000)} 天后到期`, tone: 'soon' }
  return { label: `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${hm} 到期`, tone: 'later' }
})

function pickStatus(status: Status) {
  statusMenu.value = false
  applyStatus(props.task, status)
}

function closeMenu() {
  statusMenu.value = false
}

async function toggleExpanded() {
  if (!motionOK()) {
    expanded.value = !expanded.value
    return
  }
  const el = root.value?.querySelector<HTMLElement>('.card-subs')
  if (expanded.value && el) {
    el.style.overflow = 'hidden'
    const animation = el.animate(
      [
        { height: `${el.offsetHeight}px`, opacity: 1 },
        { height: '0px', paddingTop: '0px', marginTop: '0px', opacity: 0 },
      ],
      { duration: 180, easing: 'ease-in', fill: 'forwards' },
    )
    animation.onfinish = () => {
      expanded.value = false
    }
    return
  }
  expanded.value = true
  await nextTick()
  const opened = root.value?.querySelector<HTMLElement>('.card-subs')
  if (opened) {
    opened.style.overflow = 'hidden'
    const animation = opened.animate(
      [
        { height: '0px', paddingTop: '0px', marginTop: '0px', opacity: 0 },
        { height: `${opened.scrollHeight}px`, opacity: 1 },
      ],
      { duration: 240, easing: 'cubic-bezier(.2,.8,.2,1)' },
    )
    animation.onfinish = () => {
      opened.style.overflow = ''
    }
  }
}
onMounted(() => document.addEventListener('click', closeMenu))
onBeforeUnmount(() => document.removeEventListener('click', closeMenu))
</script>

<template>
  <div
    ref="root"
    class="card"
    :class="[task.status, { sel: board.openTaskId === task.id }]"
    :data-task-id="task.id"
    draggable="true"
    @click="openTask(task.id)"
  >
    <div class="card-top">
      <button class="st-btn" :class="task.status" :title="`${statusLabel(task.status)}（点击切换状态）`" @click.stop="statusMenu = !statusMenu">
        <StatusGlyph :status="task.status" />
      </button>
      <div class="card-title"><span><HighlightText :text="task.title" :query="board.search" /></span></div>
      <button
        v-if="task.status !== 'done'"
        class="focus-star"
        :class="{ active: board.prefs.focusTaskId === task.id }"
        :title="board.prefs.focusTaskId === task.id ? '取消今日焦点' : '设为今日焦点'"
        :aria-label="board.prefs.focusTaskId === task.id ? '取消今日焦点' : '设为今日焦点'"
        @click.stop="toggleTodayFocus(task)"
      >{{ board.prefs.focusTaskId === task.id ? '★' : '☆' }}</button>
      <div v-if="statusMenu" class="pop status-menu" role="menu" @click.stop>
        <div class="pop-title">改为</div>
        <button
          v-for="s in (['todo', 'doing', 'done'] as Status[])"
          :key="s"
          class="mi"
          :class="{ cur: task.status === s }"
          role="menuitem"
          @click="pickStatus(s)"
        >
          <span class="st-ic"><StatusGlyph :status="s" /></span>
          {{ statusLabel(s) }}
          <code class="mi-md">{{ glyph[s] }}</code>
        </button>
      </div>
    </div>
    <div class="card-meta">
      <span v-if="showProject" class="chip"><i :style="{ background: projectColor(task.projectId) }"></i>{{ projectName(task.projectId) }}</span>
      <span v-if="priorityInfo" class="priority-flag" :class="priorityInfo.cls" :title="`优先级：${priorityInfo.label}`">⚑ {{ priorityInfo.label }}</span>
      <span v-if="dueInfo" class="due-chip" :class="dueInfo.tone">
        <svg aria-hidden="true" width="11" height="11" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="2" y="3" width="12" height="11" rx="2" /><path d="M5 1.5v3M11 1.5v3M2 6.5h12" /></svg>
        {{ dueInfo.label }}
      </span>
      <span v-if="task.group" class="chip">{{ task.group }}</span>
      <span v-if="searchHint" class="chip hit-chip">{{ searchHint }}</span>
      <button
        v-if="task.subtasks.length"
        class="subp"
        :class="{ all: task.subtasks.every((s) => s.done) }"
        :title="expanded ? '收起' : '展开子步骤，可直接勾选'"
        @click.stop="toggleExpanded"
      >
        <span v-if="task.subtasks.length <= 12" class="ticks">
          <i v-for="s in task.subtasks" :key="s.id" :class="{ on: s.done }"></i>
        </span>
        <span v-else class="bar"><i :style="{ width: `${(task.subtasks.filter((s) => s.done).length / task.subtasks.length) * 100}%` }"></i></span>
        {{ task.subtasks.filter((s) => s.done).length }}/{{ task.subtasks.length }}
        <span class="caret">{{ expanded ? '▲' : '▼' }}</span>
      </button>
      <span v-if="task.description" class="ic" title="有说明" aria-label="有说明">
        <svg aria-hidden="true" width="12" height="12" viewBox="0 0 12 12" stroke="currentColor" stroke-width="1.3"><path d="M1.5 3h9M1.5 6h9M1.5 9h6" /></svg>
      </span>
      <span v-if="task.sourceType === 'import'" class="ic md" :title="`导入自 ${task.sourceFile}`">md</span>
      <span v-if="task.status === 'done'" class="when">{{ relativeCompleted(task.completedAt) }}完成</span>
      <button class="quick" :class="`q-${nextOf(task.status)}`" :title="`改为「${statusLabel(nextOf(task.status))}」`" @click.stop="quickNext(task)">{{ nextLabel }}</button>
    </div>
    <div v-if="expanded && task.subtasks.length" class="card-subs" @click.stop>
      <div
        v-for="sub in task.subtasks"
        :key="sub.id"
        :data-sub-id="sub.id"
        class="csub"
        :class="{ done: sub.done }"
        role="checkbox"
        :aria-checked="sub.done"
        tabindex="0"
        @click="toggleSubtask(task, sub)"
        @keydown.space.prevent="toggleSubtask(task, sub)"
      >
        <span class="cbx">✓</span>
        <span class="ct"><HighlightText :text="sub.title" :query="board.search" /></span>
      </div>
    </div>
  </div>
</template>
