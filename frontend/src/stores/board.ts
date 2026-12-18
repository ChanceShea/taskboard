import { computed, reactive } from 'vue'
import { api, errorText, type Project, type Settings, type Status, type Subtask, type Task, type TaskPatch } from '@/api/backend'
import { invalidateUndo, reportError, showUndo, toast, confirmAction } from './ui'
import { celebrateCompletion } from './feedback'
import { playCompletionSound } from '@/motion/sound'
import {
  animateDrawerOut,
  captureBoardMotion,
  captureExitGhost,
  playBoardTransition,
  pulseSubtask,
  type RectLike,
} from '@/motion/boardMotion'

export interface ToastLike {
  id: number
}

export const board = reactive({
  projects: [] as Project[],
  tasks: [] as Task[],
  currentProjectId: 0,
  view: 'board' as 'board' | 'list',
  dueFilter: 'all' as 'all' | 'today' | 'overdue' | 'upcoming',
  search: '',
  group: '',
  openTaskId: null as number | null,
  loading: true,
  refreshing: false,
  fatalError: '',
  intro: true,
  prefs: {
    theme: 'paper',
    soundEnabled: false,
    onboardingDone: false,
    focusTaskId: 0,
    focusDate: '',
  } as Settings,
  tourActive: false,
  addTaskTick: 0,
})

type FlushHook = () => Promise<boolean>
let flushHook: FlushHook | null = null

export function registerFlush(fn: FlushHook) {
  flushHook = fn
}

export function unregisterFlush(fn: FlushHook) {
  if (flushHook === fn) flushHook = null
}

export async function flushPending(): Promise<boolean> {
  if (!flushHook) return true
  try {
    return await flushHook()
  } catch {
    return false
  }
}

export const activeProjects = computed(() => board.projects.filter((p) => !p.archived))
export const archivedProjects = computed(() => board.projects.filter((p) => p.archived))

export const selectedTask = computed<Task | null>(() =>
  board.openTaskId == null ? null : board.tasks.find((t) => t.id === board.openTaskId) ?? null,
)

export const scopedTasks = computed<Task[]>(() => {
  if (board.currentProjectId === 0) return board.tasks
  return board.tasks.filter((t) => t.projectId === board.currentProjectId)
})

export const dueFilteredTasks = computed<Task[]>(() => {
  const now = Date.now()
  const todayStart = new Date(now)
  todayStart.setHours(0, 0, 0, 0)
  const todayEnd = new Date(todayStart)
  todayEnd.setDate(todayEnd.getDate() + 1)
  return scopedTasks.value.filter((t) => {
    if (board.dueFilter === 'all') return true
    if (!t.dueAt || t.status === 'done') return false
    if (board.dueFilter === 'today') return t.dueAt < todayEnd.getTime()
    if (board.dueFilter === 'overdue') return t.dueAt < now
    return t.dueAt >= now && t.dueAt <= now + 7 * 86400000
  })
})

export const scopeCounts = computed(() => {
  const counts: Record<string, number> = { todo: 0, doing: 0, done: 0 }
  for (const t of dueFilteredTasks.value) counts[t.status]++
  return counts
})

function sameLocalDay(ts: number, now = new Date()): boolean {
  if (!ts) return false
  const d = new Date(ts)
  return d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate()
}

export const todayCompletedCount = computed(() => board.tasks.filter((t) => t.status === 'done' && sameLocalDay(t.completedAt)).length)

export const focusedTask = computed<Task | null>(() => {
  if (!board.prefs.focusTaskId || board.prefs.focusDate !== localDateKey()) return null
  return board.tasks.find((t) => t.id === board.prefs.focusTaskId) ?? null
})

function localDateKey(now = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`
}

export function applyTheme(): void {
  if (typeof document !== 'undefined') document.documentElement.dataset.theme = board.prefs.theme || 'paper'
}

export async function loadSettings(): Promise<void> {
  try {
    const settings = await api.GetSettings()
    Object.assign(board.prefs, settings)
    applyTheme()
    if (!board.prefs.onboardingDone) board.tourActive = true
  } catch (error) {
    reportError(error, '读取外观设置失败')
  }
}

export async function savePreferences(theme: string, soundEnabled: boolean): Promise<void> {
  const previous = { ...board.prefs }
  board.prefs.theme = theme
  board.prefs.soundEnabled = soundEnabled
  applyTheme()
  try {
    const settings = await api.UpdatePreferences(theme, soundEnabled)
    for (const key of ['theme', 'soundEnabled', 'onboardingDone', 'focusTaskId', 'focusDate'] as const) {
      ;(board.prefs as unknown as Record<string, unknown>)[key] = settings[key]
    }
    applyTheme()
  } catch (error) {
    board.prefs.theme = previous.theme
    board.prefs.soundEnabled = previous.soundEnabled
    applyTheme()
    reportError(error)
  }
}

export async function setTheme(theme: string): Promise<void> {
  if (theme === board.prefs.theme) return
  await savePreferences(theme, board.prefs.soundEnabled)
}

export async function setSoundEnabled(enabled: boolean): Promise<void> {
  await savePreferences(board.prefs.theme, enabled)
}

export async function finishTour(skipped = false): Promise<void> {
  board.tourActive = false
  try {
    const settings = await api.SetOnboardingDone(true)
    Object.assign(board.prefs, settings)
    if (!skipped) toast('随时可以在「外观与声音」里重看引导')
  } catch (error) {
    reportError(error)
  }
}

export function replayTour(): void {
  board.tourActive = true
}

export async function toggleTodayFocus(task: Task): Promise<void> {
  if (task.status === 'done') {
    toast('已完成的任务可以好好休息了')
    return
  }
  const target = board.prefs.focusTaskId === task.id ? 0 : task.id
  try {
    const settings = await api.SetTodayFocus(target)
    Object.assign(board.prefs, settings)
    if (target) toast(`已把「${task.title.length > 14 ? `${task.title.slice(0, 14)}…` : task.title}」设为今日焦点`)
    else toast('已取消今日焦点')
  } catch (error) {
    reportError(error)
  }
}

export async function clearTodayFocus(): Promise<void> {
  try {
    const settings = await api.SetTodayFocus(0)
    Object.assign(board.prefs, settings)
  } catch (error) {
    reportError(error)
  }
}

export const filteredTasks = computed<Task[]>(() => {
  const q = board.search.trim().toLowerCase()
  return dueFilteredTasks.value.filter((t) => {
    if (board.group && t.group !== board.group) return false
    if (!q) return true
    return t.title.toLowerCase().includes(q) || t.description.toLowerCase().includes(q) || t.subtasks.some((s) => s.title.toLowerCase().includes(q))
  })
})

export const availableGroups = computed<string[]>(() => {
  const seen = new Set<string>()
  for (const t of dueFilteredTasks.value) if (t.group) seen.add(t.group)
  return [...seen].sort((a, b) => a.localeCompare(b, 'zh-CN'))
})

export async function reload(options: { silent?: boolean } = {}): Promise<void> {
  if (!options.silent) board.refreshing = true
  try {
    const [projects, tasks] = await Promise.all([api.ListProjects(), api.ListTasks(0)])
    board.projects = projects
    board.tasks = tasks
    board.fatalError = ''
    if (board.currentProjectId !== 0) {
      const p = projects.find((x) => x.id === board.currentProjectId && !x.archived)
      if (!p) board.currentProjectId = 0
    }
    if (board.openTaskId != null && !tasks.some((t) => t.id === board.openTaskId)) {
      board.openTaskId = null
    }
    if (board.group && !availableGroups.value.includes(board.group)) board.group = ''
  } catch (error) {
    board.fatalError = errorText(error)
    reportError(error, '刷新数据失败')
  } finally {
    board.loading = false
    board.refreshing = false
  }
}

export function replaceTask(updated: Task) {
  const index = board.tasks.findIndex((t) => t.id === updated.id)
  if (index >= 0) board.tasks[index] = updated
}

export function projectName(id: number): string {
  return board.projects.find((p) => p.id === id)?.name ?? ''
}

export function projectColor(id: number): string {
  return board.projects.find((p) => p.id === id)?.color ?? '#878E97'
}

export async function selectProject(id: number) {
  if (id !== board.currentProjectId || board.dueFilter !== 'all') {
    if (board.openTaskId != null && !(await flushPending())) return
    const before = captureBoardMotion()
    board.currentProjectId = id
    board.dueFilter = 'all'
    board.group = ''
    board.search = ''
    if (board.openTaskId != null) board.openTaskId = null
    await playBoardTransition(before, { mode: 'project' })
  }
}

export async function openTask(id: number) {
  if (board.openTaskId === id) return
  if (board.openTaskId != null && !(await flushPending())) return
  board.openTaskId = id
}

export function requestAddTask() {
  if (!activeProjects.value.length) {
    toast('先新建一个项目，再添加任务')
    return
  }
  board.view = 'board'
  board.search = ''
  board.dueFilter = 'all'
  board.addTaskTick++
}

export async function selectTodayView() {
  if (board.openTaskId != null && !(await flushPending())) return
  const before = captureBoardMotion()
  board.currentProjectId = 0
  board.dueFilter = 'today'
  board.group = ''
  board.search = ''
  board.openTaskId = null
  await playBoardTransition(before, { mode: 'project' })
}

export function localDayBounds(ts: number): { start: number; end: number } {
  const start = new Date(ts)
  start.setHours(0, 0, 0, 0)
  const end = new Date(start)
  end.setDate(end.getDate() + 1)
  return { start: start.getTime(), end: end.getTime() }
}

export async function closeTask() {
  if (board.openTaskId == null) return
  if (!(await flushPending())) return
  await animateDrawerOut()
  board.openTaskId = null
}

export async function createProject(name: string): Promise<Project | null> {
  try {
    const project = await api.CreateProject(name)
    await reload({ silent: true })
    return project
  } catch (error) {
    reportError(error)
    return null
  }
}

export async function updateProject(id: number, name: string, color: string): Promise<boolean> {
  try {
    await api.UpdateProject(id, name, color)
    await reload({ silent: true })
    return true
  } catch (error) {
    reportError(error)
    return false
  }
}

export async function updateProjectIcon(id: number, icon: string): Promise<boolean> {
  try {
    await api.SetProjectIcon(id, icon)
    await reload({ silent: true })
    return true
  } catch (error) {
    reportError(error)
    return false
  }
}

export async function archiveProject(id: number): Promise<boolean> {
  try {
    await api.SetProjectArchived(id, true)
    await reload({ silent: true })
    return true
  } catch (error) {
    reportError(error)
    return false
  }
}

export async function restoreProject(id: number): Promise<void> {
  try {
    await api.SetProjectArchived(id, false)
    await reload({ silent: true })
    toast('项目已恢复')
  } catch (error) {
    reportError(error)
  }
}

export async function deleteProject(id: number, name: string, count: number): Promise<boolean> {
  const ok = await confirmAction({
    title: `删除项目「${name}」？`,
    body: `项目里的 ${count} 个任务会一起删除，无法撤销。\n只是暂时不用的话，建议用「归档」。`,
    okLabel: '删除',
    danger: true,
  })
  if (!ok) return false
  try {
    await api.DeleteProject(id)
    await reload({ silent: true })
    toast(`已删除「${name}」`)
    return true
  } catch (error) {
    reportError(error)
    return false
  }
}

export async function createTask(input: { projectId: number; title: string; group: string }): Promise<Task | null> {
  const before = captureBoardMotion()
  try {
    const task = await api.CreateTask(input as never)
    await reload({ silent: true })
    await playBoardTransition(before, { mode: 'add' })
    return task
  } catch (error) {
    reportError(error)
    return null
  }
}

export async function deleteTask(id: number): Promise<boolean> {
  const before = captureBoardMotion()
  const ghost = captureExitGhost(id)
  try {
    await api.DeleteTask(id)
    board.openTaskId = null
    invalidateUndo(id)
    await reload({ silent: true })
    await playBoardTransition(before, { mode: 'delete', exitGhost: ghost })
    toast('已删除任务')
    return true
  } catch (error) {
    reportError(error)
    return false
  }
}

const nextStatus: Record<Status, Status> = { todo: 'doing', doing: 'done', done: 'todo' }

export function nextOf(status: Status): Status {
  return nextStatus[status]
}

export async function applyStatus(task: Task, status: Status): Promise<boolean> {
  if (task.status === status) return true
  const before = captureBoardMotion()
  try {
    const result = await api.SetStatus(task.id, status)
    invalidateUndo(task.id)
    await reload({ silent: true })
    await playBoardTransition(before, {
      mode: 'status',
      movedId: task.id,
      fromStatus: task.status,
      toStatus: status,
      animateStatus: true,
    })
    if (status === 'done' && task.status !== 'done') {
      celebrateCompletion(task.title, todayCompletedCount.value)
      if (board.prefs.soundEnabled) playCompletionSound()
    }
    if (result.undoToken) {
      const title = task.title.length > 18 ? `${task.title.slice(0, 18)}…` : task.title
      showUndo(`「${title}」改为${statusLabel(status)}`, task.id, async () => {
        try {
          const undoBefore = captureBoardMotion()
          await api.UndoStatus(result.undoToken)
          await reload({ silent: true })
          await playBoardTransition(undoBefore, {
            mode: 'status',
            movedId: task.id,
            fromStatus: status,
            toStatus: task.status,
            animateStatus: true,
          })
          toast('已撤销')
        } catch (error) {
          invalidateUndo(task.id)
          reportError(error)
        }
      })
    }
    return true
  } catch (error) {
    reportError(error)
    return false
  }
}

export async function quickNext(task: Task): Promise<void> {
  await applyStatus(task, nextOf(task.status))
}

export async function moveTask(id: number, status: Status, beforeId: number, releaseRect?: RectLike): Promise<void> {
  const old = board.tasks.find((t) => t.id === id)
  if (!old) return
  if (old.status === 'done' && status === 'done') return
  const before = captureBoardMotion()
  try {
    invalidateUndo(id)
    await api.MoveTask(id, status, beforeId)
    await reload({ silent: true })
    await playBoardTransition(before, {
      mode: 'drag',
      movedId: id,
      fromStatus: old.status,
      toStatus: status,
      animateStatus: old.status !== status,
      releaseRect,
    })
    if (status === 'done' && old.status !== 'done') {
      celebrateCompletion(old.title, todayCompletedCount.value)
      if (board.prefs.soundEnabled) playCompletionSound()
      const title = old.title.length > 20 ? `${old.title.slice(0, 20)}…` : old.title
      toast(`「${title}」已完成`)
    }
  } catch (error) {
    reportError(error)
  }
}

export function statusLabel(status: string): string {
  return status === 'todo' ? '待办' : status === 'doing' ? '进行中' : '已完成'
}

export function formatTime(ts: number): string {
  if (!ts) return '—'
  const d = new Date(ts)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export function relativeCompleted(ts: number): string {
  if (!ts) return ''
  const today = new Date()
  today.setHours(0, 0, 0, 0)
  const that = new Date(ts)
  that.setHours(0, 0, 0, 0)
  const days = Math.round((today.getTime() - that.getTime()) / 86400000)
  if (days <= 0) return '今天'
  if (days === 1) return '昨天'
  if (days < 7) return `${days} 天前`
  return `${String(that.getMonth() + 1).padStart(2, '0')}-${String(that.getDate()).padStart(2, '0')}`
}

export async function persistTaskPatch(id: number, patch: TaskPatch): Promise<Task | null> {
  invalidateUndo(id)
  try {
    const updated = await api.UpdateTask(id, patch as never)
    replaceTask(updated)
    return updated
  } catch (error) {
    throw error
  }
}

export async function toggleSubtask(task: Task, sub: Subtask): Promise<void> {
  const nextDone = !sub.done
  try {
    invalidateUndo(task.id)
    await api.UpdateSubtask(sub.id, sub.title, nextDone)
    await reload({ silent: true })
    pulseSubtask(task.id, sub.id)
    const latest = board.tasks.find((t) => t.id === task.id) ?? task
    if (nextDone && latest.subtasks.length > 0 && latest.subtasks.every((s) => s.done) && latest.status !== 'done') {
      toast('子步骤都做完了', {
        label: '把任务标为已完成',
        run: async () => {
          const current = board.tasks.find((t) => t.id === task.id)
          if (current) await applyStatus(current, 'done')
        },
      })
    }
  } catch (error) {
    reportError(error)
  }
}

export async function addSubtask(taskId: number, title: string): Promise<boolean> {
  try {
    invalidateUndo(taskId)
    await api.AddSubtask(taskId, title)
    await reload({ silent: true })
    return true
  } catch (error) {
    reportError(error)
    return false
  }
}

export async function updateSubtask(taskId: number, subId: number, title: string, done: boolean): Promise<void> {
  try {
    invalidateUndo(taskId)
    await api.UpdateSubtask(subId, title, done)
    await reload({ silent: true })
  } catch (error) {
    reportError(error)
  }
}

export async function removeSubtask(taskId: number, subId: number): Promise<void> {
  try {
    invalidateUndo(taskId)
    await api.DeleteSubtask(subId)
    await reload({ silent: true })
  } catch (error) {
    reportError(error)
  }
}

export async function addTaskProjectGroups(projectId: number): Promise<string[]> {
  const groups = new Set<string>()
  for (const t of board.tasks) if (t.projectId === projectId && t.group) groups.add(t.group)
  return [...groups]
}
