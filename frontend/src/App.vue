<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { EventsOn } from '../wailsjs/runtime/runtime'
import { api, type DataInfo, type ImportResult } from '@/api/backend'
import { toast } from '@/stores/ui'
import { animateCardsIn, captureBoardMotion, highlightNewCards, playBoardTransition } from '@/motion/boardMotion'
import {
  activeProjects,
  availableGroups,
  board,
  closeTask,
  filteredTasks,
  flushPending,
  reload,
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

const sidebar = ref<InstanceType<typeof ProjectSidebar> | null>(null)
const dataOpen = ref(false)
const importOpen = ref(false)
const importInitialFiles = ref<File[]>([])
const dataInfo = ref<DataInfo>({ dataDir: '', databasePath: '', backupDir: '', warning: '' })
const dropActive = ref(false)
const closing = ref(false)
const titleSwap = ref(false)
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
  if (event.key !== 'Escape') return
  if (document.querySelector('.modal.confirm')) return
  if (dataOpen.value || importOpen.value) return
  if (board.openTaskId != null) void closeTask()
}

async function boot() {
  try {
    dataInfo.value = await api.DataInfo()
    if (dataInfo.value.warning) toast(dataInfo.value.warning)
  } catch {
    // reload reports fatal database errors.
  }
  await reload()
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
      <ProjectSidebar ref="sidebar" @data="dataOpen = true" @import="openImport()" />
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
                <span class="pdot lg" :style="{ background: currentProject.color }"></span>{{ currentProject.name }}
              </template>
              <template v-else>全部项目</template>
              <span class="tb-counts">
                <span><AnimatedCount :value="scopeCounts.todo" />待办</span>
                <span class="dg"><AnimatedCount :value="scopeCounts.doing" />进行中</span>
                <span><AnimatedCount :value="scopeCounts.done" />已完成</span>
              </span>
            </div>
            <div class="tb-right">
              <div class="search" :class="{ has: !!board.search }">
                <svg aria-hidden="true" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6"><circle cx="7" cy="7" r="4.5" /><path d="M10.5 10.5L14 14" /></svg>
                <input v-model="board.search" placeholder="搜索标题、说明、子步骤" aria-label="搜索任务" />
                <button v-if="board.search" class="clear" title="清除搜索" @click="board.search = ''">✕</button>
              </div>
              <select v-model="board.group" title="按分组筛选" aria-label="按分组筛选">
                <option value="">全部分组</option>
                <option v-for="g in availableGroups" :key="g" :value="g">{{ g }}</option>
              </select>
              <div class="seg" role="group" aria-label="视图切换">
                <button :class="{ on: board.view === 'board' }" @click="board.view = 'board'">看板</button>
                <button :class="{ on: board.view === 'list' }" @click="board.view = 'list'">列表</button>
              </div>
              <button class="btn primary" @click="openImport()">导入 md</button>
            </div>
          </div>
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
    <ConfirmDialog />
    <ToastStack />
    <div id="drop-overlay" :class="{ show: dropActive }">
      <div class="box">松开鼠标，导入 Markdown 文件<small>只支持 .md / .markdown，可以一次拖多个</small></div>
    </div>
  </div>
</template>
