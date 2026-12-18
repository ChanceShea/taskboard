<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Project } from '@/api/backend'
import AnimatedCount from './AnimatedCount.vue'
import { motionOK } from '@/motion/boardMotion'
import {
  activeProjects,
  archiveProject,
  archivedProjects,
  board,
  createProject,
  deleteProject,
  restoreProject,
  localDayBounds,
  selectTodayView,
  selectProject,
  updateProject,
  updateProjectIcon,
} from '@/stores/board'

defineEmits<{ data: []; import: []; appearance: []; recap: []; trash: [] }>()

const adding = ref(false)
const newName = ref('')
const newInput = ref<HTMLInputElement | null>(null)
const editingId = ref<number | null>(null)
const renameName = ref('')
const menuId = ref<number | null>(null)
const archivedOpen = ref(false)
const savingProject = ref(false)
const plist = ref<HTMLElement | null>(null)
const indicator = ref<HTMLElement | null>(null)
let lastIndicatorTop: number | null = null

const palette = ['#3B5BA9', '#7A5BA6', '#2A7F9E', '#B0702E', '#B4466A', '#6E7B2F']
const icons = ['🧭', '🌐', '🌿', '📋', '🚀', '💡', '🎯', '🛠️', '📚', '🎨', '🏠', '✈️', '💼', '📊', '🎵', '☕']
const todayDueCount = computed(() => {
  const end = localDayBounds(Date.now()).end
  return board.tasks.filter((t) => t.status !== 'done' && t.dueAt > 0 && t.dueAt < end).length
})

function allCounts() {
  const counts = { todo: 0, doing: 0, done: 0 }
  for (const p of activeProjects.value) {
    counts.todo += p.counts.todo
    counts.doing += p.counts.doing
    counts.done += p.counts.done
  }
  return counts
}

async function startAdd() {
  menuId.value = null
  adding.value = true
  newName.value = ''
  await nextTick()
  newInput.value?.focus()
}

async function saveNew() {
  if (savingProject.value) return
  const name = newName.value.trim()
  if (!name) {
    adding.value = false
    newName.value = ''
    return
  }
  savingProject.value = true
  const project = await createProject(name)
  savingProject.value = false
  if (project) {
    adding.value = false
    newName.value = ''
    board.currentProjectId = project.id
    board.search = ''
    board.group = ''
    board.openTaskId = null
  } else {
    await nextTick()
    newInput.value?.focus()
  }
}

async function startRename(p: Project) {
  menuId.value = null
  editingId.value = p.id
  renameName.value = p.name
  await nextTick()
  const input = document.getElementById('rename-project-input') as HTMLInputElement | null
  input?.focus()
  input?.select()
}

async function saveRename(p: Project) {
  if (editingId.value !== p.id) return
  const name = renameName.value.trim()
  if (!name || name === p.name) {
    editingId.value = null
    return
  }
  const ok = await updateProject(p.id, name, p.color)
  if (ok) editingId.value = null
  else {
    await nextTick()
    ;(document.getElementById('rename-project-input') as HTMLInputElement | null)?.focus()
  }
}

async function changeColor(p: Project, color: string) {
  menuId.value = null
  if (color !== p.color) await updateProject(p.id, p.name, color)
}

async function changeIcon(p: Project, icon: string) {
  menuId.value = null
  if (icon !== p.icon) await updateProjectIcon(p.id, icon)
}

async function archive(p: Project) {
  menuId.value = null
  if (await archiveProject(p.id)) {
    board.openTaskId = null
  }
}

async function remove(p: Project) {
  menuId.value = null
  const count = p.counts.todo + p.counts.doing + p.counts.done
  const ok = await deleteProject(p.id, p.name, count)
  if (ok && board.currentProjectId === p.id) board.currentProjectId = 0
}

function onDocumentClick() {
  menuId.value = null
}
function placeIndicator(animate = true) {
  const nav = plist.value
  const ind = indicator.value
  if (!nav || !ind) return
  const active = nav.querySelector<HTMLElement>('.pitem.active')
  if (!active) {
    ind.style.display = 'none'
    lastIndicatorTop = null
    return
  }
  const top = active.offsetTop
  const previous = lastIndicatorTop
  ind.style.display = 'block'
  ind.style.height = `${active.offsetHeight}px`
  ind.style.transform = `translateY(${top}px)`
  if (animate && previous != null && previous !== top && motionOK()) {
    ind.animate([{ transform: `translateY(${previous}px)` }, { transform: `translateY(${top}px)` }], {
      duration: 280,
      easing: 'cubic-bezier(.2,.8,.2,1)',
    })
  }
  lastIndicatorTop = top
}

watch(
  () => board.currentProjectId,
  async () => {
    await nextTick()
    placeIndicator(true)
  },
)
watch(
  () => [board.projects.length, adding.value, editingId.value],
  async () => {
    await nextTick()
    placeIndicator(false)
  },
)
onMounted(() => {
  document.addEventListener('click', onDocumentClick)
  void nextTick(() => placeIndicator(false))
})
onBeforeUnmount(() => document.removeEventListener('click', onDocumentClick))
defineExpose({ startAdd })
</script>

<template>
  <aside id="sidebar">
    <div class="side-head">项目</div>
    <nav ref="plist" class="plist" aria-label="项目列表" data-tour="projects">
      <div ref="indicator" class="side-ind" aria-hidden="true"></div>
      <div class="pitem today-item" :class="{ active: board.currentProjectId === 0 && board.dueFilter === 'today' }" @click="selectTodayView">
        <span class="today-sun" aria-hidden="true">☀</span>
        <span class="pname">今天要做</span>
        <AnimatedCount v-if="todayDueCount" class="cnt doing" title="今天到期和已逾期" :value="todayDueCount" />
      </div>
      <div class="pitem" :class="{ active: board.currentProjectId === 0 && board.dueFilter === 'all' }" @click="selectProject(0)">
        <svg aria-hidden="true" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="2" y="2" width="5" height="5" rx="1.2" /><rect x="9" y="2" width="5" height="5" rx="1.2" /><rect x="2" y="9" width="5" height="5" rx="1.2" /><rect x="9" y="9" width="5" height="5" rx="1.2" /></svg>
        <span class="pname">全部项目</span>
        <span class="pcount">
          <AnimatedCount v-if="allCounts().todo" class="cnt todo" title="待办" :value="allCounts().todo" />
          <AnimatedCount v-if="allCounts().doing" class="cnt doing" title="进行中" :value="allCounts().doing" />
        </span>
      </div>
      <template v-for="p in activeProjects" :key="p.id">
        <div
          v-if="editingId === p.id"
          class="pitem editing"
          @click.stop
        >
          <span v-if="p.icon" class="picon" :style="{ background: `${p.color}24` }">{{ p.icon }}</span>
          <span v-else class="pdot" :style="{ background: p.color }"></span>
          <input
            id="rename-project-input"
            v-model="renameName"
            class="inline-input"
            maxlength="40"
            aria-label="项目名称"
            @keydown.enter.prevent="saveRename(p)"
            @keydown.esc.prevent="editingId = null"
            @blur="saveRename(p)"
          />
        </div>
        <div
          v-else
          class="pitem"
          :class="{ active: board.currentProjectId === p.id, 'menu-open': menuId === p.id }"
          @click="selectProject(p.id)"
        >
          <span v-if="p.icon" class="picon" :style="{ background: `${p.color}24` }">{{ p.icon }}</span>
          <span v-else class="pdot" :style="{ background: p.color }"></span>
          <span class="pname" :title="p.name">{{ p.name }}</span>
          <span class="pcount">
            <AnimatedCount v-if="p.counts.todo" class="cnt todo" title="待办" :value="p.counts.todo" />
            <AnimatedCount v-if="p.counts.doing" class="cnt doing" title="进行中" :value="p.counts.doing" />
          </span>
          <button class="pmore" title="项目菜单" aria-label="项目菜单" @click.stop="menuId = menuId === p.id ? null : p.id">
            <svg aria-hidden="true" width="14" height="14" viewBox="0 0 16 16" fill="currentColor"><circle cx="3.5" cy="8" r="1.3" /><circle cx="8" cy="8" r="1.3" /><circle cx="12.5" cy="8" r="1.3" /></svg>
          </button>
          <div v-if="menuId === p.id" class="pop project-menu" @click.stop>
            <button class="mi" @click="startRename(p)">重命名</button>
            <div class="pop-title">颜色</div>
            <div class="swatches">
              <button
                v-for="c in palette"
                :key="c"
                :class="{ on: p.color === c }"
                :style="{ background: c }"
                :aria-label="`颜色 ${c}`"
                @click="changeColor(p, c)"
              ></button>
            </div>
            <div class="pop-title">图标</div>
            <div class="swatches icon-swatches">
              <button
                v-for="icon in icons"
                :key="icon"
                class="emoji-choice"
                :class="{ on: p.icon === icon }"
                :title="icon"
                @click="changeIcon(p, icon)"
              >{{ icon }}</button>
              <button class="emoji-clear" title="恢复彩色方块" @click="changeIcon(p, '')">无</button>
            </div>
            <div class="pop-sep"></div>
            <button class="mi" @click="archive(p)">归档</button>
            <button class="mi danger" @click="remove(p)">删除项目…</button>
          </div>
        </div>
      </template>
      <div v-if="adding" class="pitem editing">
        <span class="pdot" :style="{ background: palette[board.projects.length % palette.length] }"></span>
        <input
          ref="newInput"
          v-model="newName"
          class="inline-input"
          maxlength="40"
          placeholder="项目名称，回车确认"
          aria-label="新项目名称"
          @keydown.enter.prevent="saveNew"
          @keydown.esc.prevent="adding = false; newName = ''"
          @blur="saveNew"
        />
      </div>
      <button v-else class="side-add" @click="startAdd">＋ 新建项目</button>
    </nav>

    <div v-if="archivedProjects.length" class="archived">
      <button class="archived-toggle" @click="archivedOpen = !archivedOpen">{{ archivedOpen ? '▾' : '▸' }} 已归档（{{ archivedProjects.length }}）</button>
      <template v-if="archivedOpen">
        <div v-for="p in archivedProjects" :key="p.id" class="pitem archived-item">
          <span v-if="p.icon" class="picon archived-icon" :style="{ background: `${p.color}24` }">{{ p.icon }}</span>
          <span v-else class="pdot" :style="{ background: p.color, opacity: 0.45 }"></span>
          <span class="pname" :title="p.name">{{ p.name }}</span>
          <button class="link-btn" @click="restoreProject(p.id)">恢复</button>
        </div>
      </template>
    </div>

    <div class="side-foot">
      <button class="side-data" data-tour="recap" @click="$emit('recap')">
        <svg aria-hidden="true" width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M3 2.5h10v9H3zM5.5 5h5M5.5 7.5h5M5.5 10h3" /><path d="M5 13.8h6" /></svg>
        <span>本周回顾</span>
      </button>
      <button class="side-data" data-tour="appearance" @click="$emit('appearance')">
        <svg aria-hidden="true" width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M8 2a6 6 0 1 0 0 12c1.4 0 1.8-.8 1.8-1.5 0-1.5 1.1-1.7 2.2-1.7 1.1 0 2-.8 2-2.2C14 5 11.4 2 8 2z" /><circle cx="5.2" cy="7" r=".8" fill="currentColor" stroke="none" /><circle cx="7.6" cy="4.8" r=".8" fill="currentColor" stroke="none" /><circle cx="10.6" cy="6.2" r=".8" fill="currentColor" stroke="none" /></svg>
        <span>外观与声音</span>
      </button>
      <button class="side-data" @click="$emit('data')">
        <svg aria-hidden="true" width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><ellipse cx="8" cy="3.5" rx="5" ry="2" /><path d="M3 3.5v9c0 1.1 2.2 2 5 2s5-.9 5-2v-9M3 8c0 1.1 2.2 2 5 2s5-.9 5-2" /></svg>
        <span>数据与备份</span>
      </button>
      <button class="side-data" @click="$emit('trash')">
        <svg aria-hidden="true" width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M2.5 4h11M6 4V2.5h4V4M4 4l.7 9.5h6.6L12 4M6.5 6.5v4.5M9.5 6.5v4.5" /></svg>
        <span>回收站</span>
      </button>
    </div>
  </aside>
</template>
