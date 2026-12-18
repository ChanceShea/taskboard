import { reactive } from 'vue'
import { errorText } from '@/api/backend'

export interface ToastAction {
  label: string
  run: () => void | Promise<void>
}

export interface ToastItem {
  id: number
  message: string
  action?: ToastAction
  kind?: 'undo'
  undoTaskId?: number
  timer?: ReturnType<typeof setTimeout>
}

export interface ConfirmOptions {
  title: string
  body: string
  okLabel?: string
  danger?: boolean
}

interface ConfirmState extends ConfirmOptions {
  resolve: (value: boolean) => void
}

export const ui = reactive({
  toasts: [] as ToastItem[],
  confirmState: null as ConfirmState | null,
})

let seq = 0

export function dismissToast(id: number) {
  const index = ui.toasts.findIndex((t) => t.id === id)
  if (index >= 0) {
    const [removed] = ui.toasts.splice(index, 1)
    if (removed?.timer) clearTimeout(removed.timer)
  }
}

export function toast(message: string, action?: ToastAction): number {
  if (action) {
    for (const old of [...ui.toasts]) {
      if (old.action) dismissToast(old.id)
    }
  }
  const id = ++seq
  const item: ToastItem = { id, message, action }
  ui.toasts.push(item)
  const life = action ? 5000 : 2800
  item.timer = setTimeout(() => dismissToast(id), life)
  return id
}

export function showUndo(message: string, taskId: number, run: () => Promise<void>) {
  const id = toast(message, { label: '撤销', run })
  const item = ui.toasts.find((t) => t.id === id)
  if (item) {
    item.kind = 'undo'
    item.undoTaskId = taskId
  }
}

export function invalidateUndo(taskId?: number) {
  for (const item of [...ui.toasts]) {
    if (item.kind === 'undo' && (taskId === undefined || item.undoTaskId === taskId)) {
      dismissToast(item.id)
    }
  }
}

export function runToastAction(id: number) {
  const item = ui.toasts.find((t) => t.id === id)
  if (!item?.action) return
  const action = item.action
  dismissToast(id)
  Promise.resolve(action.run()).catch((error) => toast(errorText(error)))
}

export function reportError(error: unknown, prefix = '') {
  toast(prefix ? `${prefix}：${errorText(error)}` : errorText(error))
}

export function confirmAction(options: ConfirmOptions): Promise<boolean> {
  if (ui.confirmState) ui.confirmState.resolve(false)
  return new Promise((resolve) => {
    ui.confirmState = { ...options, resolve }
  })
}

export function resolveConfirm(value: boolean) {
  const state = ui.confirmState
  ui.confirmState = null
  state?.resolve(value)
}
