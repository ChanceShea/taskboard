<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, errorText, type Task } from '@/api/backend'
import { board, projectName } from '@/stores/board'
import { animateModalOut } from '@/motion/boardMotion'
import { reportError, toast } from '@/stores/ui'
import { renderRecapImage } from '@/utils/recapImage'
import { focusState, formatDuration } from '@/stores/focus'

const emit = defineEmits<{ close: [] }>()
const closing = ref(false)
const saving = ref(false)
const now = new Date()
const monday = new Date(now)
monday.setHours(0, 0, 0, 0)
monday.setDate(monday.getDate() - ((monday.getDay() + 6) % 7))
const nextMonday = new Date(monday)
nextMonday.setDate(nextMonday.getDate() + 7)

const todayKey = `${now.getFullYear()}-${now.getMonth()}-${now.getDate()}`
const dayKeys = Array.from({ length: 7 }, (_, i) => {
  const d = new Date(monday)
  d.setDate(d.getDate() + i)
  return `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
})
const dayLabels = ['一', '二', '三', '四', '五', '六', '日']

const completed = computed<Task[]>(() =>
  board.tasks
    .filter((t) => t.status === 'done' && t.completedAt >= monday.getTime() && t.completedAt < nextMonday.getTime())
    .sort((a, b) => b.completedAt - a.completedAt),
)
const dailyCounts = computed(() => dayKeys.map((key, i) => ({ label: key === todayKey ? '今' : dayLabels[i], count: completed.value.filter((t) => { const d = new Date(t.completedAt); return `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}` === key }).length })))
const dailyMax = computed(() => Math.max(1, ...dailyCounts.value.map((d) => d.count)))
const projectStats = computed(() => {
  const map = new Map<string, number>()
  for (const t of completed.value) map.set(projectName(t.projectId), (map.get(projectName(t.projectId)) || 0) + 1)
  return [...map.entries()].map(([name, count]) => ({ name, count })).sort((a, b) => b.count - a.count)
})
const topProject = computed(() => projectStats.value[0] ?? { name: '—', count: 0 })
const topDay = computed(() => {
  let best = { label: '—', count: 0 }
  dailyCounts.value.forEach((d, i) => {
    if (d.count > best.count) best = { label: `周${dayLabels[i]}`, count: d.count }
  })
  return best
})
const range = `${monday.getMonth() + 1}月${monday.getDate()}日 — ${new Date(nextMonday.getTime() - 86400000).getMonth() + 1}月${new Date(nextMonday.getTime() - 86400000).getDate()}日`
const todayDone = computed(() => dailyCounts.value.find((d) => d.label === '今')?.count ?? 0)
const dateCode = computed(() => `${monday.getFullYear()}.${String(monday.getMonth() + 1).padStart(2, '0')}.${String(monday.getDate()).padStart(2, '0')}`)

async function requestClose() {
  if (closing.value) return
  closing.value = true
  await animateModalOut('#recap-modal-root', '#recap-modal-root .modal.recap-panel')
  emit('close')
}

async function saveImage() {
  if (saving.value) return
  saving.value = true
  try {
    const dataURL = renderRecapImage({
      range,
      total: completed.value.length,
      todayCount: todayDone.value,
      daily: dailyCounts.value,
      topProject: topProject.value.name,
      topProjectCount: topProject.value.count,
      topDay: topDay.value.count ? `${topDay.value.label} · ${topDay.value.count} 件` : '—',
      topTasks: completed.value.slice(0, 3).map((t) => ({ title: t.title, project: projectName(t.projectId) })),
      dateCode: dateCode.value,
    })
    const path = await api.SaveRecapImage(dataURL)
    if (path) toast('本周回顾图片已保存')
  } catch (error) {
    reportError(error, '保存回顾图片失败')
  } finally {
    saving.value = false
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.stopPropagation()
    void requestClose()
  }
}
onMounted(() => window.addEventListener('keydown', onKeydown, true))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown, true))
</script>

<template>
  <div id="recap-modal-root">
    <div class="modal-mask enter" @click.self="requestClose"></div>
    <div class="modal recap-panel enter" role="dialog" aria-modal="true" aria-label="本周回顾">
      <div class="recap-paper">
        <div class="recap-top">
          <span>WEEKLY RECAP · 任务看板</span>
          <span class="recap-range">{{ range }}</span>
        </div>
        <div class="recap-hero">
          <div>
            <div class="recap-eyebrow">这一周，你完成了</div>
            <div class="recap-total"><b>{{ completed.length }}</b><span>件任务</span></div>
            <div class="recap-today">其中今天完成 {{ todayDone }} 件 · 本周专注 {{ formatDuration(focusState.stats.weekSeconds) }}</div>
          </div>
          <div class="recap-seal"><span>本周完成</span><small>{{ dateCode }}</small></div>
        </div>
        <div class="recap-days">
          <div v-for="(day, i) in dailyCounts" :key="i" class="recap-day" :class="{ today: day.label === '今', zero: day.count === 0 }">
            <span class="recap-count">{{ day.count }}</span>
            <i :style="{ height: `${day.count === 0 ? 4 : Math.max(18, Math.round((day.count / dailyMax) * 120))}px` }"></i>
            <small>{{ day.label }}</small>
          </div>
        </div>
        <div class="recap-insights">
          <div><small>主攻项目</small><b>{{ topProject.name }}</b><span v-if="topProject.count">完成 {{ topProject.count }} 件</span><span v-else>还没有完成记录</span></div>
          <div><small>最专注的一天</small><b>{{ topDay.count ? topDay.label : '—' }}</b><span>{{ topDay.count ? `${topDay.count} 件任务` : '等下一件完成' }}</span></div>
        </div>
        <div class="recap-list-title">本周完成清单</div>
        <div v-if="!completed.length" class="recap-empty">这一周还没有完成任务，完成第一件就会出现在这里。</div>
        <div v-else class="recap-task-list">
          <div v-for="t in completed.slice(0, 5)" :key="t.id" class="recap-task">
            <span class="recap-tick">✓</span>
            <span class="recap-task-title">{{ t.title }}</span>
            <span class="recap-task-project">{{ projectName(t.projectId) }}</span>
          </div>
          <div v-if="completed.length > 5" class="recap-more">还有 {{ completed.length - 5 }} 件也完成了</div>
        </div>
        <div class="recap-footer">把每一件小事，推进成看得见的进度。</div>
      </div>
      <div class="recap-actions">
        <button class="btn" :disabled="saving" @click="requestClose">关闭</button>
        <button class="btn primary" :disabled="saving" @click="saveImage">{{ saving ? '正在生成…' : '保存回顾图片' }}</button>
      </div>
    </div>
  </div>
</template>
