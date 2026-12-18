import { computed, reactive } from 'vue'
import { api, errorText, type FocusSession, type FocusStats, type Task } from '@/api/backend'
import { reportError, toast } from '@/stores/ui'

export const focusState = reactive({
  active: null as FocusSession | null,
  stats: { todaySeconds: 0, weekSeconds: 0, todayCount: 0 } as FocusStats,
  nowMs: Date.now(),
})

let timer: ReturnType<typeof setInterval> | null = null
let finishing = false

export const focusRemaining = computed(() => {
  const active = focusState.active
  if (!active) return 0
  const elapsed = Math.max(0, Math.floor((focusState.nowMs - active.startedAt) / 1000))
  return Math.max(0, active.plannedSeconds - elapsed)
})

export const focusElapsed = computed(() => {
  const active = focusState.active
  if (!active) return 0
  return Math.min(active.plannedSeconds, Math.max(0, Math.floor((focusState.nowMs - active.startedAt) / 1000)))
})

export function formatDuration(seconds: number): string {
  if (seconds < 60) return `${Math.max(0, Math.floor(seconds))} 秒`
  const mins = Math.floor(seconds / 60)
  if (mins < 60) return `${mins} 分钟`
  return `${Math.floor(mins / 60)} 小时 ${mins % 60} 分钟`
}

export function formatClock(seconds: number): string {
  const s = Math.max(0, seconds)
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
}

function stopTicker() {
  if (timer) clearInterval(timer)
  timer = null
}

function startTicker() {
  stopTicker()
  focusState.nowMs = Date.now()
  timer = setInterval(() => {
    focusState.nowMs = Date.now()
    const active = focusState.active
    if (active && !finishing && focusState.nowMs - active.startedAt >= active.plannedSeconds * 1000) {
      void finishFocus(true)
    }
  }, 500)
}

export async function refreshFocusStats(): Promise<void> {
  try {
    focusState.stats = await api.GetFocusStats()
  } catch {
    // Stats are supplementary and should not block the timer.
  }
}

export async function loadFocusState(): Promise<void> {
  try {
    const active = (await api.GetActiveFocus()) as FocusSession | null
    focusState.active = active && active.id ? active : null
    await refreshFocusStats()
    if (focusState.active) {
      const elapsed = Math.floor((Date.now() - focusState.active.startedAt) / 1000)
      if (elapsed >= focusState.active.plannedSeconds) {
        await finishFocus(true)
      } else startTicker()
    }
  } catch (error) {
    reportError(error, '读取专注记录失败')
  }
}

export async function startFocus(task: Task, minutes: number): Promise<boolean> {
  if (focusState.active) {
    toast('已有一次专注正在进行，先结束它再开始新的')
    return false
  }
  try {
    const session = await api.StartFocus(task.id, Math.round(minutes * 60))
    focusState.active = session
    focusState.nowMs = Date.now()
    startTicker()
    toast(`开始专注「${task.title.length > 16 ? `${task.title.slice(0, 16)}…` : task.title}」`)
    return true
  } catch (error) {
    toast(errorText(error))
    return false
  }
}

export async function finishFocus(completed = false): Promise<void> {
  const active = focusState.active
  if (!active || finishing) return
  finishing = true
  try {
    const elapsed = completed ? active.plannedSeconds : Math.min(active.plannedSeconds, Math.max(0, Math.floor((Date.now() - active.startedAt) / 1000)))
    await api.FinishFocus(active.id, elapsed, completed)
    focusState.active = null
    stopTicker()
    await refreshFocusStats()
    toast(completed ? `专注完成，记录了 ${formatDuration(elapsed)}` : `已结束专注，记录 ${formatDuration(elapsed)}`)
  } catch (error) {
    reportError(error, '结束专注失败')
  } finally {
    finishing = false
  }
}
