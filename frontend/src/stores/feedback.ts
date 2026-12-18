import { reactive } from 'vue'

export const feedback = reactive({
  stampVisible: false,
  stampKey: 0,
  title: '',
  todayCount: 0,
  stampDate: '',
})

let stampTimer: ReturnType<typeof setTimeout> | null = null

export function celebrateCompletion(title: string, todayCount: number): void {
  feedback.title = title
  feedback.todayCount = todayCount
  feedback.stampKey++
  feedback.stampVisible = true
  const d = new Date()
  feedback.stampDate = `${String(d.getMonth() + 1).padStart(2, '0')}.${String(d.getDate()).padStart(2, '0')}`
  if (stampTimer) clearTimeout(stampTimer)
  stampTimer = setTimeout(() => {
    feedback.stampVisible = false
  }, 1900)
}
