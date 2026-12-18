import { reactive } from 'vue'
import { api, errorText, type Task } from '@/api/backend'
import { applyStatus, board, reload } from '@/stores/board'
import { reportError, toast } from '@/stores/ui'

export interface ReminderItem {
  key: string
  taskId: number
  title: string
  projectName: string
  dueAt: number
  remindAt: number
  overdue: boolean
}

export const reminders = reactive({ items: [] as ReminderItem[] })

const STORAGE_KEY = 'taskboard-reminded-v1'
let fired: Record<string, number> = {}
let timer: ReturnType<typeof setInterval> | null = null

try {
  fired = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}') || {}
} catch {
  fired = {}
}

function persistFired() {
  const keep = Object.keys(fired).filter((k) => Date.now() - fired[k] < 30 * 86400000)
  fired = Object.fromEntries(keep.map((k) => [k, fired[k]]))
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(fired))
  } catch {
    // Reminder de-duplication is best-effort if the webview cache is unavailable.
  }
}

export function dismissReminder(key: string) {
  const idx = reminders.items.findIndex((r) => r.key === key)
  if (idx >= 0) reminders.items.splice(idx, 1)
}

export function checkReminders(): void {
  const now = Date.now()
  for (const item of [...reminders.items]) {
    const task = board.tasks.find((t) => t.id === item.taskId)
    if (!task || task.status === 'done' || task.remindAt !== item.remindAt) dismissReminder(item.key)
  }
  for (const task of board.tasks) {
    if (task.status === 'done' || !task.remindAt || task.remindAt > now) continue
    const key = `${task.id}:${task.remindAt}`
    if (fired[key]) continue
    fired[key] = now
    reminders.items.push({
      key,
      taskId: task.id,
      title: task.title,
      projectName: board.projects.find((p) => p.id === task.projectId)?.name ?? '',
      dueAt: task.dueAt,
      remindAt: task.remindAt,
      overdue: task.dueAt > 0 && task.dueAt < now,
    })
  }
  if (reminders.items.length > 4) reminders.items.splice(0, reminders.items.length - 4)
  persistFired()
}

export function startReminderWatcher(): void {
  if (timer) clearInterval(timer)
  checkReminders()
  timer = setInterval(checkReminders, 15000)
}

export function stopReminderWatcher(): void {
  if (timer) clearInterval(timer)
  timer = null
}

export async function completeReminder(item: ReminderItem): Promise<void> {
  const task = board.tasks.find((t) => t.id === item.taskId)
  dismissReminder(item.key)
  if (task) await applyStatus(task, 'done')
}

export async function snoozeReminder(item: ReminderItem, minutes: number): Promise<void> {
  dismissReminder(item.key)
  try {
    await api.UpdateTask(item.taskId, { remindAt: Date.now() + minutes * 60000 } as never)
    await reload({ silent: true })
    toast(`好，${minutes} 分钟后再提醒你`)
    checkReminders()
  } catch (error) {
    reportError(error, '稍后提醒失败')
  }
}

export function reminderSuffix(item: ReminderItem): string {
  if (!item.dueAt) return '提醒时间到了'
  const diff = item.dueAt - Date.now()
  if (diff < 0) return item.overdue ? '已逾期' : '到期了'
  const mins = Math.max(1, Math.round(diff / 60000))
  if (mins < 60) return `${mins} 分钟后到期`
  return `${Math.floor(mins / 60)} 小时后到期`
}
