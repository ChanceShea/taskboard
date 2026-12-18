<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api, errorText, type Task } from '@/api/backend'
import { board, reload } from '@/stores/board'
import { confirmAction, reportError, toast } from '@/stores/ui'
import { animateModalOut } from '@/motion/boardMotion'

const emit = defineEmits<{ close: [] }>()
const items = ref<Task[]>([])
const loading = ref(true)
const closing = ref(false)

async function load() {
  loading.value = true
  try {
    items.value = await api.ListTrash()
  } catch (error) {
    reportError(error, '读取回收站失败')
  } finally {
    loading.value = false
  }
}

function projectName(id: number) {
  return board.projects.find((p) => p.id === id)?.name ?? '已删除的项目'
}
function format(ts: number) {
  if (!ts) return ''
  const d = new Date(ts)
  return `${d.getMonth() + 1}月${d.getDate()}日 ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}
async function restore(task: Task) {
  try {
    await api.RestoreTask(task.id)
    await Promise.all([reload({ silent: true }), load()])
    toast(`已恢复「${task.title}」`)
  } catch (error) {
    toast(errorText(error))
  }
}
async function removeForever(task: Task) {
  const ok = await confirmAction({ title: '彻底删除任务？', body: `「${task.title}」将永久删除，无法恢复。`, okLabel: '彻底删除', danger: true })
  if (!ok) return
  try {
    await api.DeleteTaskPermanently(task.id)
    await load()
    toast('已彻底删除')
  } catch (error) {
    toast(errorText(error))
  }
}
async function emptyAll() {
  if (!items.value.length) return
  const ok = await confirmAction({ title: '清空回收站？', body: `回收站里的 ${items.value.length} 个任务会永久删除，无法恢复。`, okLabel: '清空', danger: true })
  if (!ok) return
  try {
    await api.EmptyTrash()
    await load()
    toast('回收站已清空')
  } catch (error) {
    toast(errorText(error))
  }
}
async function requestClose() {
  if (closing.value) return
  closing.value = true
  await animateModalOut('#trash-modal-root', '#trash-modal-root .modal.trash-panel')
  emit('close')
}
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.stopPropagation()
    void requestClose()
  }
}
onMounted(() => {
  window.addEventListener('keydown', onKeydown, true)
  void load()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown, true))
</script>

<template>
  <div id="trash-modal-root">
    <div class="modal-mask enter" @click.self="requestClose"></div>
    <div class="modal trash-panel enter" role="dialog" aria-modal="true" aria-label="回收站">
      <div class="modal-head"><h3>回收站</h3><button class="icon-btn" title="关闭" @click="requestClose">✕</button></div>
      <div class="trash-body">
        <div class="modal-note" style="margin: 0 0 12px">删除的任务会先来到这里，可以恢复；彻底删除后无法找回。</div>
        <div v-if="loading" class="backup-empty">正在读取…</div>
        <div v-else-if="!items.length" class="backup-empty">回收站是空的。删除的任务会暂存在这里。</div>
        <div v-else class="trash-list">
          <div v-for="task in items" :key="task.id" class="trash-row">
            <div class="trash-main"><b>{{ task.title }}</b><small>{{ projectName(task.projectId) }} · 删除于 {{ format(task.deletedAt) }}</small></div>
            <button class="btn sm" @click="restore(task)">恢复</button>
            <button class="btn sm danger-ghost" @click="removeForever(task)">彻底删除</button>
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <span class="foot-sum">共 {{ items.length }} 个任务</span>
        <div class="btns"><button class="btn danger-ghost" :disabled="!items.length" @click="emptyAll">清空回收站</button><button class="btn primary" @click="requestClose">关闭</button></div>
      </div>
    </div>
  </div>
</template>
