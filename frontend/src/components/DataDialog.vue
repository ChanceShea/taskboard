<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { api, errorText, type Backup, type DataInfo } from '@/api/backend'
import { confirmAction, reportError, toast } from '@/stores/ui'
import { animateModalOut } from '@/motion/boardMotion'
import { activeProjects } from '@/stores/board'

const props = defineProps<{ info: DataInfo }>()
const emit = defineEmits<{ close: []; restored: [] }>()

const backups = ref<Backup[]>([])
const selected = ref('')
const busy = ref(false)
const closing = ref(false)
const exportProjectId = ref(0)
const exporting = ref('')

function format(ts: number): string {
  if (!ts) return '—'
  const d = new Date(ts)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
}

function size(n: number): string {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

function kindLabel(kind: string): string {
  return kind === 'auto' ? '自动' : kind === 'pre-restore' ? '恢复前自动留存' : '手动'
}

async function loadBackups() {
  try {
    backups.value = await api.ListBackups()
    if (selected.value && !backups.value.some((b) => b.name === selected.value)) selected.value = ''
    if (!selected.value && backups.value.length) selected.value = backups.value[0].name
  } catch (error) {
    reportError(error, '读取备份失败')
  }
}

async function requestClose() {
  if (busy.value || closing.value) return
  closing.value = true
  await animateModalOut('#data-modal-root', '#data-modal-root .modal.data-panel')
  emit('close')
}

async function openFolder() {
  try {
    await api.OpenDataFolder()
  } catch (error) {
    reportError(error, '打开数据文件夹失败')
  }
}

async function backupNow() {
  if (busy.value) return
  busy.value = true
  try {
    const made = await api.BackupNow()
    await loadBackups()
    selected.value = made.name
    toast('已创建手动备份')
  } catch (error) {
    reportError(error, '备份失败')
  } finally {
    busy.value = false
  }
}

async function restoreSelected() {
  const target = backups.value.find((b) => b.name === selected.value)
  if (!target || busy.value) return
  const ok = await confirmAction({
    title: '从备份恢复',
    body: `恢复会覆盖当前数据；恢复前会先把当前数据备份一份。\n\n将恢复到：${format(target.createdAt)}（${kindLabel(target.kind)}）`,
    okLabel: '恢复',
    danger: true,
  })
  if (!ok) return
  busy.value = true
  try {
    await api.RestoreBackup(target.name)
    toast('恢复完成，界面已重新加载')
    emit('restored')
    closing.value = true
    await animateModalOut('#data-modal-root', '#data-modal-root .modal.data-panel')
    emit('close')
  } catch (error) {
    toast(errorText(error))
    await loadBackups()
  } finally {
    busy.value = false
  }
}

async function exportData(format: 'md' | 'csv' | 'json') {
  if (exporting.value) return
  exporting.value = format
  try {
    const path = await api.ExportData(format, exportProjectId.value)
    if (path) toast('导出成功，文件已保存')
  } catch (error) {
    reportError(error, '导出失败')
  } finally {
    exporting.value = ''
  }
}

function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  event.stopPropagation()
  void requestClose()
}
onMounted(() => {
  window.addEventListener('keydown', onKeydown, true)
  void loadBackups()
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown, true))
</script>

<template>
  <div id="data-modal-root">
    <div class="modal-mask" @click.self="requestClose"></div>
    <div class="modal data-panel enter" role="dialog" aria-modal="true" aria-label="数据与备份">
      <div class="modal-head">
        <h3>数据与备份</h3>
        <button class="icon-btn" title="关闭" :disabled="busy" @click="requestClose">✕</button>
      </div>
      <div class="data-body">
        <div v-if="props.info.warning" class="data-warning" role="alert">{{ props.info.warning }}</div>
        <div class="dr-label">数据文件位置</div>
        <div class="data-path">{{ props.info.databasePath || '正在读取…' }}</div>
        <div class="data-actions">
          <button class="btn" @click="openFolder">打开数据文件夹</button>
          <button class="btn primary" :disabled="busy" @click="backupNow">立即备份</button>
          <button class="btn" :disabled="busy || !selected" @click="restoreSelected">从备份恢复</button>
        </div>
        <div class="dr-label">备份列表 <span class="muted" style="font-weight: 400">点击一行选择</span></div>
        <div class="backup-list">
          <div v-if="!backups.length" class="backup-empty">还没有备份。点击「立即备份」创建第一份。</div>
          <label v-for="b in backups" :key="b.name" class="bk" :title="b.name">
            <input v-model="selected" type="radio" name="backup-choice" :value="b.name" :disabled="busy" />
            <span>{{ format(b.createdAt) }}</span>
            <span class="muted">{{ kindLabel(b.kind) }}</span>
            <span class="sz">{{ size(b.size) }}</span>
          </label>
        </div>
        <div class="modal-note">每天第一次打开时自动备份，自动备份保留最近 10 份；手动备份与恢复前备份不会自动删除。</div>
        <div class="export-box">
          <div class="export-head">
            <div>
              <b>导出任务</b>
              <small>把数据带走或留档；Markdown 可保留分组、状态、优先级、期限、子步骤和说明。</small>
            </div>
            <select v-model.number="exportProjectId" aria-label="导出范围">
              <option :value="0">全部未归档项目</option>
              <option v-for="p in activeProjects" :key="p.id" :value="p.id">{{ p.name }}</option>
            </select>
          </div>
          <div class="export-buttons">
            <button class="btn sm" :disabled="!!exporting" @click="exportData('md')">Markdown</button>
            <button class="btn sm" :disabled="!!exporting" @click="exportData('csv')">CSV 表格</button>
            <button class="btn sm" :disabled="!!exporting" @click="exportData('json')">JSON 备份</button>
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <span class="foot-sum">{{ busy ? '正在处理，请稍候…' : '恢复前会先校验所选备份并备份当前数据' }}</span>
        <div class="btns"><button class="btn" :disabled="busy" @click="requestClose">关闭</button></div>
      </div>
    </div>
  </div>
</template>
