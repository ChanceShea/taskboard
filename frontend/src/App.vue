<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { EventsOn } from '../wailsjs/runtime/runtime'
import { api, type DataInfo, type ImportResult } from '@/api/backend'
import { toast, ui } from '@/stores/ui'
import { animateCardsIn, captureBoardMotion, highlightNewCards, playBoardTransition } from '@/motion/boardMotion'
import {
  activeProjects,
  applyStatus,
  availableGroups,
  board,
  closeTask,
  filteredTasks,
  flushPending,
  loadSettings,
  replayTour,
  reload,
  requestAddTask,
  scopeCounts,
  selectedTask,
} from '@/stores/board'
import BoardView from '@/components/BoardView.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import DataDialog from '@/components/DataDialog.vue'
import ImportDialog from '@/components/ImportDialog.vue'
import ListView from '@/components/ListView.vue'
import ProjectSidebar from '@/components/ProjectSidebar.vue'
import TaskDrawer from '@/components/TaskDrawer.vue'
import ToastStack from '@/components/ToastStack.vue'
import AnimatedCount from '@/components/AnimatedCount.vue'
import AppearanceDialog from '@/components/AppearanceDialog.vue'
import CompletionStamp from '@/components/CompletionStamp.vue'
import FocusBanner from '@/components/FocusBanner.vue'
import OnboardingTour from '@/components/OnboardingTour.vue'
import WeeklyRecapDialog from '@/components/WeeklyRecapDialog.vue'
import FocusDock from '@/components/FocusDock.vue'
import ReminderStack from '@/components/ReminderStack.vue'
import TrashDialog from '@/components/TrashDialog.vue'
import { startReminderWatcher, stopReminderWatcher } from '@/stores/reminders'
import { loadFocusState } from '@/stores/focus'

const sidebar = ref<InstanceType<typeof ProjectSidebar> | null>(null)
const dataOpen = ref(false)
const importOpen = ref(false)
const importInitialFiles = ref<File[]>([])
const dataInfo = ref<DataInfo>({ dataDir: '', databasePath: '', backupDir: '', warning: '' })
const dropActive = ref(false)
const closing = ref(false)
const titleSwap = ref(false)
const appearanceOpen = ref(false)
const recapOpen = ref(false)
const trashOpen = ref(false)
const searchInput = ref<HTMLInputElement | null>(null)
let fileDepth = 0
let offClose: (() => void) | null = null
let titleSwapTimer: ReturnType<typeof setTimeout> | null = null

const currentProject = computed(() => board.projects.find((p) => p.id === board.currentProjectId && !p.archived) ?? null)
const hasFilter = computed(() => !!board.search.trim() || !!board.group)

function openImport(files: File[] = []) {
  importInitialFiles.value = files
  importOpen.value = true
}

function closeImport() {
  importOpen.value = false
  importInitialFiles.value = []
}

async function onImportApplied(result: ImportResult) {
  const before = captureBoardMotion()
  const ok = result.files.filter((f) => !f.error && f.project)
  const names = [...new Set(ok.map((f) => f.project))]
  await reload({ silent: true })
  if (names.length === 1) {
    const project = board.projects.find((p) => !p.archived && p.name === names[0])
    board.currentProjectId = project?.id ?? 0
  } else {
    board.currentProjectId = 0
  }
  board.group = ''
  board.search = ''
  board.view = 'board'
  await playBoardTransition(before, { mode: 'import' })
  const ids = new Set(result.touchedTaskIds)
  highlightNewCards([...ids], 2700)
}

function onImportView() {
  closeImport()
  board.view = 'board'
}

async function onDataRestored() {
  await reload({ silent: true })
  try {
    dataInfo.value = await api.DataInfo()
  } catch {
    // Path information is optional after a successful reload.
  }
}

function hasFiles(event: DragEvent): boolean {
  return !!event.dataTransfer && Array.from(event.dataTransfer.types).includes('Files')
}

function onDragEnter(event: DragEvent) {
  if (!hasFiles(event)) return
  fileDepth++
  dropActive.value = true
}

function onDragOver(event: DragEvent) {
  if (!hasFiles(event)) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
}

function onDragLeave(event: DragEvent) {
  if (!hasFiles(event)) return
  fileDepth = Math.max(0, fileDepth - 1)
  if (fileDepth === 0) dropActive.value = false
}

function onDrop(event: DragEvent) {
  if (!hasFiles(event)) return
  event.preventDefault()
  fileDepth = 0
  dropActive.value = false
  const files = event.dataTransfer ? Array.from(event.dataTransfer.files) : []
  if (files.length) openImport(files)
}

function clearFilter() {
  board.search = ''
  board.group = ''
}

function onGlobalKeydown(event: KeyboardEvent) {
  if (board.tourActive) return
  const target = event.target as HTMLElement | null
  const typing = !!target && typeof target.matches === 'function' && target.matches('input,textarea,select,[contenteditable="true"]')
  const overlayOpen = dataOpen.value || importOpen.value || appearanceOpen.value || recapOpen.value || trashOpen.value || !!ui.confirmState || !!document.querySelector('.modal')
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    if (overlayOpen) return
    event.preventDefault()
    focusSearch()
    return
  }
  if (event.ctrlKey || event.metaKey || event.altKey) return
  if (event.key === '/' && !typing && !overlayOpen) {
    event.preventDefault()
    focusSearch()
    return
  }
  if ((event.key === 'n' || event.key === 'N') && !typing && !overlayOpen && board.openTaskId == null) {
    event.preventDefault()
    requestAddTask()
    return
  }
  if (['1', '2', '3'].includes(event.key) && !typing && !overlayOpen && board.openTaskId != null) {
    const task = selectedTask.value
    if (task) {
      event.preventDefault()
      void applyStatus(task, ({ '1': 'todo', '2': 'doing', '3': 'done' } as Record<string, string>)[event.key])
    }
    return
  }
  if (event.key !== 'Escape') return
  if (document.querySelector('.modal.confirm')) return
  if (dataOpen.value || importOpen.value || trashOpen.value) return
  if (board.openTaskId != null) void closeTask()
}

function focusSearch() {
  searchInput.value?.focus()
  searchInput.value?.select()
}

function onSearchEscape() {
  if (board.search) board.search = ''
  else searchInput.value?.blur()
}

async function boot() {
  try {
    dataInfo.value = await api.DataInfo()
    if (dataInfo.value.warning) toast(dataInfo.value.warning)
  } catch {
    // reload reports fatal database errors.
  }
  await Promise.all([loadSettings(), reload(), loadFocusState()])
  startReminderWatcher()
  await animateCardsIn()
  setTimeout(() => {
    board.intro = false
  }, 1800)
}

watch(
  () => board.currentProjectId,
  () => {
    if (board.intro) return
    titleSwap.value = false
    void nextTick(() => {
      titleSwap.value = true
    })
    if (titleSwapTimer) clearTimeout(titleSwapTimer)
    titleSwapTimer = setTimeout(() => {
      titleSwap.value = false
    }, 320)
  },
)

onMounted(() => {
  window.addEventListener('keydown', onGlobalKeydown)
  offClose = EventsOn('app:before-close', async () => {
    if (closing.value) return
    closing.value = true
    const ok = await flushPending()
    if (ok) {
      try {
        await api.CloseWindow()
      } catch {
        closing.value = false
      }
    } else {
      closing.value = false
      toast('还有内容没有保存成功，窗口没有关闭。请重试保存。')
    }
  })
  void boot()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onGlobalKeydown)
  offClose?.()
  if (titleSwapTimer) clearTimeout(titleSwapTimer)
  stopReminderWatcher()
})
</script>

<template>
  <div
    class="app-shell"
    :class="{ intro: board.intro }"
    @dragenter="onDragEnter"
    @dragover="onDragOver"
    @dragleave="onDragLeave"
    @drop="onDrop"
  >
    <div class="body">
      <ProjectSidebar
        ref="sidebar"
        @data="dataOpen = true"
        @import="openImport()"
        @appearance="appearanceOpen = true"
        @recap="recapOpen = true"
        @trash="trashOpen = true"
      />
      <main id="main">
        <div v-if="board.loading" class="app-loading">正在读取任务…</div>
        <div v-else-if="board.fatalError && !board.projects.length" class="app-error">
          <h2>数据暂时无法读取</h2>
          <p>{{ board.fatalError }}</p>
          <button class="btn primary" @click="reload()">重试</button>
        </div>
        <template v-else-if="!activeProjects.length">
          <div class="empty-projects">
            <div class="welcome">
              <h2>还没有项目</h2>
              <div>新建一个项目开始记录任务；也可以直接导入 md 文件，系统会按文件里的标题自动建项目。</div>
              <div class="row">
                <button class="btn" @click="sidebar?.startAdd()">＋ 新建项目</button>
                <button class="btn primary" @click="openImport()">导入 md</button>
              </div>
            </div>
          </div>
        </template>
        <template v-else>
          <div class="toolbar">
            <div class="tb-title" :class="{ swap: titleSwap }">
              <template v-if="currentProject">
                <span v-if="currentProject.icon" class="picon lg" :style="{ background: `${currentProject.color}24` }">{{ currentProject.icon }}</span>
                <span v-else class="pdot lg" :style="{ background: currentProject.color }"></span>{{ currentProject.name }}
              </template>
              <template v-else-if="board.dueFilter === 'today'"><span class="today-sun toolbar-sun">☀</span>今天要做</template>
              <template v-else>全部项目</template>
              <span class="tb-counts">
                <span><AnimatedCount :value="scopeCounts.todo" />待办</span>
                <span class="dg"><AnimatedCount :value="scopeCounts.doing" />进行中</span>
                <span><AnimatedCount :value="scopeCounts.done" />已完成</span>
              </span>
            </div>
            <div class="tb-right" data-tour="toolbar">
              <div class="search" :class="{ has: !!board.search }">
                <svg aria-hidden="true" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6"><circle cx="7" cy="7" r="4.5" /><path d="M10.5 10.5L14 14" /></svg>
                <input ref="searchInput" v-model="board.search" placeholder="搜索 / Ctrl+K" aria-label="搜索任务" @keydown.escape.stop.prevent="onSearchEscape" />
                <button v-if="board.search" class="clear" title="清除搜索" @click="board.search = ''">✕</button>
              </div>
              <select v-model="board.group" title="按分组筛选" aria-label="按分组筛选">
                <option value="">全部分组</option>
                <option v-for="g in availableGroups" :key="g" :value="g">{{ g }}</option>
              </select>
              <select v-model="board.dueFilter" class="due-filter" title="按时间筛选" aria-label="按时间筛选">
                <option value="all">全部时间</option>
                <option value="today">今天要做</option>
                <option value="overdue">已逾期</option>
                <option value="upcoming">未来 7 天</option>
              </select>
              <div class="seg" role="group" aria-label="视图切换">
                <button :class="{ on: board.view === 'board' }" @click="board.view = 'board'">看板</button>
                <button :class="{ on: board.view === 'list' }" @click="board.view = 'list'">列表</button>
              </div>
              <button class="btn primary" @click="openImport()">导入 md</button>
            </div>
          </div>
          <FocusBanner />
          <div id="content" class="content">
            <BoardView
              v-if="board.view === 'board'"
              :tasks="filteredTasks"
              :show-project="board.currentProjectId === 0"
              :has-filter="hasFilter"
              @clear-filter="clearFilter"
            />
            <ListView v-else :tasks="filteredTasks" :show-project="board.currentProjectId === 0" :has-filter="hasFilter" @clear-filter="clearFilter" />
          </div>
        </template>
      </main>
    </div>

    <div id="drawer-root">
      <TaskDrawer v-if="selectedTask" :task="selectedTask" />
    </div>
    <ImportDialog v-if="importOpen" :initial-files="importInitialFiles" @close="closeImport" @applied="onImportApplied" @view="onImportView" />
    <DataDialog v-if="dataOpen" :info="dataInfo" @close="dataOpen = false" @restored="onDataRestored" />
    <AppearanceDialog v-if="appearanceOpen" @close="appearanceOpen = false" @replay="replayTour" />
    <WeeklyRecapDialog v-if="recapOpen" @close="recapOpen = false" />
    <TrashDialog v-if="trashOpen" @close="trashOpen = false" />
    <ConfirmDialog />
    <ToastStack />
    <CompletionStamp />
    <FocusDock />
    <ReminderStack />
    <OnboardingTour v-if="board.tourActive && !board.loading" />
    <div id="drop-overlay" :class="{ show: dropActive }">
      <div class="box">松开鼠标，导入 Markdown 文件<small>只支持 .md / .markdown，可以一次拖多个</small></div>
    </div>
  </div>
</template>
