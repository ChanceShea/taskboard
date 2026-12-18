<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import {
  api,
  defaultFileOptions,
  errorText,
  type FileOptions,
  type FilePreview,
  type ImportFile,
  type ImportResult,
  type ItemPick,
  type ItemPreview,
  type Preview,
} from '@/api/backend'
import { activeProjects, board, reload } from '@/stores/board'
import { reportError } from '@/stores/ui'
import { animateModalOut } from '@/motion/boardMotion'

const props = defineProps<{ initialFiles?: File[] }>()
const emit = defineEmits<{ close: []; applied: [result: ImportResult]; view: [] }>()

interface Entry {
  uid: number
  name: string
  size: number
  data: number[]
  opt: FileOptions
}

const MAX_FILE_BYTES = 2 * 1024 * 1024
const glyph: Record<string, string> = { todo: '[ ]', doing: '[/]', done: '[x]' }
const statuses = ['todo', 'doing', 'done']
const labels: Record<string, string> = { todo: '待办', doing: '进行中', done: '已完成' }
const nextStatus: Record<string, string> = { todo: 'doing', doing: 'done', done: 'todo' }
const kindLabels: Record<string, string> = { auto: '自动', manual: '手动', 'pre-restore': '恢复前自动留存' }

const step = ref<'pick' | 'preview' | 'done'>('pick')
const entries = ref<Entry[]>([])
const invalidFiles = ref<{ uid: number; name: string; message: string }[]>([])
const preview = ref<Preview | null>(null)
const previewError = ref('')
const applying = ref(false)
const closing = ref(false)
const refreshing = ref(false)
const activeUid = ref(0)
const overrides = reactive<Record<string, ItemPick>>({})
const expanded = reactive(new Set<string>())
const unrecOpen = reactive(new Set<number>())
const result = ref<ImportResult | null>(null)
const selected = new Set<number>()
const expandedParents = reactive(new Set<string>())
let uidSeq = 0
let previewSeq = 0
let refreshTimer: ReturnType<typeof setTimeout> | null = null

const activeIndex = computed(() => entries.value.findIndex((e) => e.uid === activeUid.value))
const activeFile = computed<FilePreview | null>(() => {
  const p = preview.value
  const i = activeIndex.value
  return p && i >= 0 ? p.files[i] ?? null : null
})

const doneFiles = computed(() => result.value?.files ?? [])

function picksArray(): ItemPick[] {
  return Object.values(overrides).map((p) => ({ fileIndex: p.fileIndex, line: p.line, include: p.include, status: p.status }))
}

async function refreshNow() {
  if (!entries.value.length) {
    preview.value = null
    previewError.value = ''
    step.value = 'pick'
    return
  }
  const seq = ++previewSeq
  refreshing.value = true
  previewError.value = ''
  try {
    const files = entries.value.map((e) => ({ name: e.name, data: e.data }))
    const options = entries.value.map((e) => ({ ...e.opt }))
    const p = await api.PreviewImport(files as never, options as never, picksArray() as never)
    if (seq !== previewSeq) return
    preview.value = p
    step.value = 'preview'
    for (let i = 0; i < entries.value.length && i < p.files.length; i++) {
      const entry = entries.value[i]
      const fp = p.files[i]
      if (entry.opt.targetProjectId === 0) {
        if (fp.willCreate) {
          if (!entry.opt.newProjectNameSet) entry.opt.newProjectName = fp.defaultProjectName
        } else if (!fp.targetError && fp.targetProjectId > 0) {
          entry.opt.targetProjectId = fp.targetProjectId
          entry.opt.targetProjectName = fp.targetName
          entry.opt.newProjectName = ''
          entry.opt.newProjectNameSet = false
        } else if (!entry.opt.newProjectNameSet) {
          entry.opt.newProjectName = fp.defaultProjectName
        }
      } else {
        entry.opt.targetProjectName = fp.targetName
      }
    }
    if (activeIndex.value < 0 && entries.value.length) activeUid.value = entries.value[0].uid
  } catch (error) {
    if (seq === previewSeq) previewError.value = errorText(error)
  } finally {
    if (seq === previewSeq) refreshing.value = false
  }
}

function scheduleRefresh(delay = 0) {
  if (refreshTimer) clearTimeout(refreshTimer)
  refreshTimer = setTimeout(() => {
    refreshTimer = null
    void refreshNow()
  }, delay)
}

async function addFiles(list: FileList | File[]) {
  const files = Array.from(list)
  let added = 0
  for (const file of files) {
    if (!/\.(md|markdown)$/i.test(file.name)) {
      invalidFiles.value.push({ uid: ++uidSeq, name: file.name, message: '只支持 .md 文件' })
      continue
    }
    if (file.size > MAX_FILE_BYTES) {
      invalidFiles.value.push({ uid: ++uidSeq, name: file.name, message: '文件超过 2 MB，建议拆成几个文件' })
      continue
    }
    const data = Array.from(new Uint8Array(await file.arrayBuffer()))
    entries.value.push({ uid: ++uidSeq, name: file.name, size: file.size, data, opt: defaultFileOptions() })
    added++
  }
  if (added && !activeUid.value) activeUid.value = entries.value[0].uid
  if (files.length) {
    step.value = entries.value.length ? 'preview' : 'pick'
    await refreshNow()
  }
}

function onPick(event: Event) {
  const input = event.target as HTMLInputElement
  const files = input.files ? Array.from(input.files) : []
  input.value = ''
  if (files.length) void addFiles(files)
}

function removeInvalid(uid: number) {
  invalidFiles.value = invalidFiles.value.filter((x) => x.uid !== uid)
}

function removeEntry(uid: number) {
  const index = entries.value.findIndex((e) => e.uid === uid)
  if (index < 0) return
  entries.value.splice(index, 1)
  for (const key of Object.keys(overrides)) delete overrides[key]
  expanded.clear()
  if (activeUid.value === uid) activeUid.value = entries.value[Math.min(index, entries.value.length - 1)]?.uid ?? 0
  void refreshNow()
}

function clearFileOverrides(fileIndex: number) {
  for (const key of Object.keys(overrides)) if (key.startsWith(`${fileIndex}:`)) delete overrides[key]
}

function setInclude(item: ItemPreview, event: Event) {
  const fileIndex = activeIndex.value
  if (fileIndex < 0) return
  overrides[`${fileIndex}:${item.line}`] = {
    fileIndex,
    line: item.line,
    include: (event.target as HTMLInputElement).checked,
    status: item.status,
  }
  void refreshNow()
}

function cycleStatus(item: ItemPreview) {
  const fileIndex = activeIndex.value
  if (fileIndex < 0) return
  overrides[`${fileIndex}:${item.line}`] = {
    fileIndex,
    line: item.line,
    include: item.include,
    status: nextStatus[item.status] ?? 'todo',
  }
  void refreshNow()
}

function selectAll(include: boolean) {
  const fileIndex = activeIndex.value
  if (fileIndex < 0 || !activeFile.value) return
  for (const item of activeFile.value.items) {
    if (item.locked) continue
    overrides[`${fileIndex}:${item.line}`] = { fileIndex, line: item.line, include, status: item.status }
  }
  void refreshNow()
}

function setMode(mode: 'group' | 'parent') {
  const entry = entries.value[activeIndex.value]
  if (!entry || entry.opt.mode === mode) return
  entry.opt.mode = mode
  clearFileOverrides(activeIndex.value)
  expanded.clear()
  void refreshNow()
}

function targetValue(entry: Entry): string {
  return entry.opt.targetProjectId === 0 ? '__new' : String(entry.opt.targetProjectId)
}

function changeTarget(event: Event) {
  const entry = entries.value[activeIndex.value]
  if (!entry || !activeFile.value) return
  const value = (event.target as HTMLSelectElement).value
  if (value === '__new') {
    entry.opt.targetProjectId = 0
    entry.opt.targetProjectName = ''
    const p = activeProjects.value.find((x) => x.name === activeFile.value?.defaultProjectName)
    if (p) {
      // The default name points to an existing project; choosing "+ new"
      // explicitly should still create a new one, so keep ID 0.
      entry.opt.targetProjectId = 0
    }
    entry.opt.newProjectName = activeFile.value.defaultProjectName
    entry.opt.newProjectNameSet = true
  } else {
    const id = Number(value)
    const project = board.projects.find((x) => x.id === id)
    if (!project) return
    entry.opt.targetProjectId = id
    entry.opt.targetProjectName = project.name
    entry.opt.newProjectName = ''
    entry.opt.newProjectNameSet = false
  }
  void refreshNow()
}

function onNewNameInput(event: Event) {
  const entry = entries.value[activeIndex.value]
  if (!entry) return
  entry.opt.newProjectName = (event.target as HTMLInputElement).value
  entry.opt.newProjectNameSet = true
}

function onNewNameChange() {
  void refreshNow()
}

function toggleExpanded(line: number) {
  const key = `${activeIndex.value}:${line}`
  if (expanded.has(key)) expanded.delete(key)
  else expanded.add(key)
}

function toggleUnrec(key: number) {
  if (unrecOpen.has(key)) unrecOpen.delete(key)
  else unrecOpen.add(key)
}

async function confirmImport() {
  const p = preview.value
  if (!p?.canApply || applying.value || refreshing.value) return
  applying.value = true
  previewError.value = ''
  try {
    const files = entries.value.map((e) => ({ name: e.name, data: e.data }))
    const options = entries.value.map((e) => ({ ...e.opt }))
    const res = await api.ApplyImport(files as never, options as never, picksArray() as never)
    result.value = res
    step.value = 'done'
    emit('applied', res)
  } catch (error) {
    previewError.value = errorText(error)
  } finally {
    applying.value = false
  }
}

function resetForMore() {
  closing.value = false
  step.value = 'pick'
  entries.value = []
  invalidFiles.value = []
  preview.value = null
  result.value = null
  previewError.value = ''
  activeUid.value = 0
  for (const key of Object.keys(overrides)) delete overrides[key]
  expanded.clear()
}

async function downloadTemplate() {
  try {
    const path = await api.SaveTemplate()
    if (path) previewError.value = `模板已保存：${path}`
  } catch (error) {
    reportError(error, '保存模板失败')
  }
}

async function requestClose() {
  if (applying.value || closing.value) return
  closing.value = true
  await animateModalOut('#import-modal-root', '#import-modal-root .modal.import')
  emit('close')
}

async function viewBoard() {
  if (closing.value) return
  closing.value = true
  await animateModalOut('#import-modal-root', '#import-modal-root .modal.import')
  emit('view')
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && step.value !== 'done') {
    event.stopPropagation()
    void requestClose()
  }
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown, true)
  if (props.initialFiles?.length) void addFiles(props.initialFiles)
  api.ListProjects().then((list) => {
    if (!list.length) return
    return null
  }).catch(() => undefined)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown, true)
  if (refreshTimer) clearTimeout(refreshTimer)
  previewSeq++
})
</script>

<template>
  <div id="import-modal-root">
    <div class="modal-mask enter"></div>
    <div class="modal import enter" :class="step" role="dialog" aria-modal="true" aria-label="导入 Markdown 任务清单">
      <div class="modal-head">
        <h3>{{ step === 'done' ? '导入完成' : '导入 Markdown 任务清单' }}</h3>
        <button class="icon-btn" title="关闭" :disabled="applying" @click="requestClose">✕</button>
      </div>

      <div v-if="step === 'pick'" class="modal-body pick">
        <label class="dropzone">
          <input type="file" accept=".md,.markdown" multiple hidden @change="onPick" />
          <svg aria-hidden="true" width="30" height="30" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.1"><path d="M8 10V2.5M4.8 5.5L8 2.3l3.2 3.2" /><path d="M2.5 10v3h11v-3" /></svg>
          <div class="dz-main">把 .md 文件拖到这里，或 <span class="link">选择文件</span></div>
          <div class="dz-sub">可以一次选多个；支持 .md、.markdown，单个不超过 2 MB</div>
        </label>
        <div class="samples">
          <span>Markdown 写法：</span>
          <button class="btn sm" @click="downloadTemplate">下载模板</button>
        </div>
        <div class="guide">
          <div>
            <h4>示例写法</h4>
            <pre>## 待办
- [ ] 待办的任务
- [/] 进行中的任务
- [x] 已完成的任务
  - [ ] 子步骤（缩进一层）</pre>
          </div>
          <div>
            <h4>识别规则</h4>
            <p class="help">只导入带勾选框的列表项。标题为待办／进行中／已完成时作为状态；其它标题默认是分组，也可以在预览里把标题作为父任务。缩进的文字会成为任务说明，代码块、表格和普通列表不会被导入。所有内容先预览，确认后才写入。</p>
          </div>
        </div>
        <div v-if="previewError" class="foot-err" style="margin-top: 12px">{{ previewError }}</div>
      </div>

      <template v-else-if="step === 'preview'">
        <div class="modal-body preview">
          <div class="files">
            <div class="files-head">文件（{{ entries.length + invalidFiles.length }}）</div>
            <div
              v-for="(entry, index) in entries"
              :key="entry.uid"
              class="ftab"
              :class="{ active: entry.uid === activeUid }"
              @click="activeUid = entry.uid"
            >
              <div class="fname" :title="entry.name">{{ entry.name }}</div>
              <div class="fstat">
                <template v-if="preview?.files[index]?.error"><span class="err">{{ preview.files[index].error }}</span></template>
                <template v-else>{{ preview?.files[index]?.items.length ?? 0 }} 个任务，<span class="ok">新增 {{ preview?.files[index]?.counts.new ?? 0 }}</span></template>
              </div>
              <button class="fx" title="移除" @click.stop="removeEntry(entry.uid)">✕</button>
            </div>
            <div v-for="bad in invalidFiles" :key="bad.uid" class="ftab local-error">
              <div class="fname" :title="bad.name">{{ bad.name }}</div>
              <small>{{ bad.message }}</small>
              <button class="fx" title="移除" @click.stop="removeInvalid(bad.uid)">✕</button>
            </div>
            <label class="file-add">＋ 添加文件<input type="file" accept=".md,.markdown" multiple hidden @change="onPick" /></label>
          </div>

          <div v-if="activeFile && activeIndex >= 0 && entries[activeIndex]" class="fpanel">
            <div v-if="activeFile.error" class="ferr">
              <div class="ferr-title">⚠ {{ activeFile.error }}：{{ activeFile.name }}</div>
              <p v-if="activeFile.errorKind === 'empty'">文件里没有内容。</p>
              <p v-else-if="activeFile.errorKind === 'none'">只识别带勾选框的列表项，例如 <code>- [ ] 做登录页</code>。请检查内容或下载模板。</p>
              <p v-else>{{ activeFile.note }}</p>
              <div v-if="activeFile.unrecognized.length" class="unrec" style="background: #fff">
                <button class="unrec-head" @click="toggleUnrec(-1)">{{ unrecOpen.has(-1) ? '▾' : '▸' }} 未识别的内容（{{ activeFile.unrecognized.length }} 处）</button>
                <ul v-if="unrecOpen.has(-1)">
                  <li v-for="(u, i) in activeFile.unrecognized" :key="i">
                    <span class="ln">第 {{ u.line }}{{ u.endLine ? `–${u.endLine}` : '' }} 行</span><span class="ut">{{ u.text }}</span><span class="ur">{{ u.reason }}</span>
                  </li>
                </ul>
              </div>
            </div>
            <template v-else>
              <div class="fset">
                <div class="fset-row">
                  <label>导入到</label>
                  <select :value="targetValue(entries[activeIndex])" @change="changeTarget">
                    <option v-for="p in activeProjects" :key="p.id" :value="String(p.id)">{{ p.name }}</option>
                    <option value="__new">＋ 新建项目…</option>
                  </select>
                  <template v-if="entries[activeIndex].opt.targetProjectId === 0">
                    <input
                      :class="{ bad: !!activeFile.targetError }"
                      :value="entries[activeIndex].opt.newProjectName"
                      placeholder="新项目名称"
                      maxlength="40"
                      aria-label="新项目名称"
                      @input="onNewNameInput"
                      @change="onNewNameChange"
                    />
                    <span v-if="activeFile.targetError" class="foot-err">{{ activeFile.targetError }}</span>
                    <span v-else class="help">{{ activeFile.willCreate ? '确认时按这个名称新建项目' : '已有同名项目，会导入到它' }}</span>
                  </template>
                  <span v-else class="help">已有同名项目会直接导入，不会覆盖标题、说明和分组</span>
                </div>
                <div class="fset-row">
                  <label>标题作为</label>
                  <div class="seg">
                    <button :class="{ on: entries[activeIndex].opt.mode === 'group' }" @click="setMode('group')">分组</button>
                    <button :class="{ on: entries[activeIndex].opt.mode === 'parent' }" @click="setMode('parent')">父任务</button>
                  </div>
                  <span class="help">{{ entries[activeIndex].opt.mode === 'group' ? '每个勾选项是一张卡片，所在标题当分组' : '有直接勾选项的标题成为一张卡片，下面勾选项成为子步骤' }}</span>
                </div>
                <div v-if="activeFile.note" class="note">ⓘ {{ activeFile.note }}</div>
                <div v-if="activeFile.hintCount" class="hint">
                  <span>这份文件像「任务 + 步骤」的写法，可以把标题当父任务。</span>
                  <button class="link-btn" @click="setMode('parent')">一键切换</button>
                </div>
              </div>

              <div class="fsum">
                识别到 <b>{{ activeFile.items.length }}</b> 个任务<template v-if="activeFile.subCount">（含 {{ activeFile.subCount }} 个子步骤）</template>
                <span class="tag new">新增 {{ activeFile.counts.new }}</span>
                <span class="tag upd">更新 {{ activeFile.counts.update }}</span>
                <span class="tag same">不变 {{ activeFile.counts.same }}</span>
                <span v-if="activeFile.counts.off" class="muted">未勾选 {{ activeFile.counts.off }}</span>
                <span v-if="activeFile.counts.dup" class="muted">文件内重复 {{ activeFile.counts.dup }}</span>
                <span v-if="activeFile.counts.invalid" class="foot-err">不可导入 {{ activeFile.counts.invalid }}</span>
                <span class="right"><button class="link-btn" @click="selectAll(true)">全选</button><button class="link-btn" @click="selectAll(false)">全不选</button></span>
              </div>

              <div class="items rows-in">
                <div v-for="(item, index) in activeFile.items" :key="item.line" class="irow" :class="{ off: !item.include }" :style="{ '--i': index }">
                  <input type="checkbox" :checked="item.include" :disabled="item.locked" :aria-label="`导入「${item.title}」`" @change="setInclude(item, $event)" />
                  <button class="sbadge" :class="item.status" :disabled="item.locked" title="点击切换状态" @click="cycleStatus(item)">
                    <code>{{ glyph[item.status] }}</code>{{ labels[item.status] }}
                  </button>
                  <div class="ititle">
                    <div class="t">{{ item.title }}</div>
                    <div class="imeta">
                      <span v-if="item.group" class="chip">{{ item.group }}</span>
                      <span v-if="item.isParent" class="tag upd">父任务</span>
                      <button v-if="item.subtasks.length" class="link-btn" @click="toggleExpanded(item.line)">
                        {{ expanded.has(`${activeIndex}:${item.line}`) ? '▾' : '▸' }} {{ item.subtasks.length }} 个子步骤（已完成 {{ item.subtasks.filter((s) => s.done).length }}）
                      </button>
                      <span v-if="item.flattened">多层嵌套已合并为一层</span>
                      <span v-if="item.hasDescription">有说明</span>
                      <span>第 {{ item.line }} 行</span>
                    </div>
                    <ul v-if="expanded.has(`${activeIndex}:${item.line}`)" class="isubs">
                      <li v-for="sub in item.subtasks" :key="sub.line">
                        <span class="bx" :class="{ d: sub.done }">{{ sub.done ? '[x]' : sub.doing ? '[/]' : '[ ]' }}</span>
                        <span>{{ sub.title }}</span><span class="ln">第 {{ sub.line }} 行</span>
                      </li>
                    </ul>
                  </div>
                  <div class="idiff">
                    <template v-if="item.kind === 'dup'"><span class="tag same">文件内重复，跳过</span></template>
                    <template v-else-if="item.kind === 'invalid'"><span class="tag" style="background: var(--red-soft); color: var(--red)">不能导入</span><div class="dnote">{{ item.invalidReason }}</div></template>
                    <template v-else>
                      <span v-if="item.kind === 'new'" class="tag new">新增</span>
                      <span v-else-if="item.kind === 'update'" class="tag upd">更新</span>
                      <span v-else class="tag same">不变</span>
                      <div v-for="(ch, i) in item.changes" :key="i" class="dnote">{{ ch }}</div>
                      <div v-for="(note, i) in item.notes" :key="`n${i}`" class="dnote">{{ note }}</div>
                      <div v-if="item.kind === 'same' && !item.notes.length" class="dnote">系统里已有这个任务</div>
                      <div v-if="item.matchedFound && item.matchedGroup" class="dnote">匹配到系统分组「{{ item.matchedGroup }}」</div>
                      <div v-if="item.matchedFound" class="dnote">按创建最早、ID 最小匹配</div>
                    </template>
                  </div>
                </div>
              </div>

              <div v-if="activeFile.unrecognized.length" class="unrec">
                <button class="unrec-head" @click="toggleUnrec(activeIndex)">{{ unrecOpen.has(activeIndex) ? '▾' : '▸' }} 未识别的内容（{{ activeFile.unrecognized.length }} 处）<span class="muted" style="margin-left: auto">这些不会导入</span></button>
                <ul v-if="unrecOpen.has(activeIndex)">
                  <li v-for="(u, i) in activeFile.unrecognized" :key="i">
                    <span class="ln">第 {{ u.line }}{{ u.endLine ? `–${u.endLine}` : '' }} 行</span><span class="ut" :title="u.text">{{ u.text }}</span><span class="ur">{{ u.reason }}</span>
                  </li>
                </ul>
              </div>
              <div v-if="activeFile.proseLines || activeFile.codeLines" class="fignored">
                另有<span v-if="activeFile.proseLines"> {{ activeFile.proseLines }} 行说明文字</span><span v-if="activeFile.proseLines && activeFile.codeLines">、</span><span v-if="activeFile.codeLines"> {{ activeFile.codeLines }} 行代码块</span>，不会导入。
              </div>
              <div class="fignored">重复判断：同一项目里规范化标题相同，写分组时先同分组再无分组；文件标为已完成会同步，其他状态以系统为准。文件里删掉的任务不会从系统删除。</div>
            </template>
          </div>
          <div v-else class="fpanel help">正在读取预览…</div>
        </div>
        <div class="modal-foot">
          <div class="foot-sum">
            <template v-if="previewError"><span class="foot-err">{{ previewError }}</span></template>
            <template v-else-if="preview">
              <span v-if="refreshing">正在更新预览…</span>
              <template v-else>合计：<span class="tag new">新增 {{ preview.totals.new }}</span><span class="tag upd">更新 {{ preview.totals.update }}</span><span class="tag same">不变 {{ preview.totals.same }}</span><span v-if="preview.totals.off" class="muted">未勾选 {{ preview.totals.off }}</span><span v-if="preview.totals.invalid" class="foot-err">不可导入 {{ preview.totals.invalid }}</span></template>
              <span v-if="preview.blockers.length" class="foot-err">{{ preview.blockers[0] }}</span>
              <span v-else-if="!refreshing && preview.totals.new + preview.totals.update === 0" class="muted">没有需要新增或更新的任务</span>
            </template>
          </div>
          <div class="btns">
            <button class="btn" :disabled="applying" @click="requestClose">取消</button>
            <button class="btn primary" :disabled="!preview?.canApply || refreshing || applying" @click="confirmImport">{{ applying ? '正在导入…' : '确认导入' }}</button>
          </div>
        </div>
      </template>

      <template v-else>
        <div class="modal-body" style="padding: 8px 22px 12px">
          <div v-for="r in doneFiles" :key="r.name" class="res">
            <span class="ri" :class="r.error ? 'bad' : 'ok'">{{ r.error ? '!' : '✓' }}</span>
            <div>
              <b>{{ r.name }}</b>
              <template v-if="r.error"> → <span class="foot-err">未导入：{{ r.error }}</span></template>
              <template v-else> → {{ r.created ? '新建项目' : '项目' }}「{{ r.project }}」<div class="rd">新增 {{ r.new }} 个，更新 {{ r.update }} 个，不变 {{ r.same }} 个<span v-if="r.off">，未勾选 {{ r.off }} 个</span></div></template>
            </div>
          </div>
          <div v-for="bad in invalidFiles" :key="bad.uid" class="res">
            <span class="ri bad">!</span><div><b>{{ bad.name }}</b><div class="rd">未导入：{{ bad.message }}</div></div>
          </div>
        </div>
        <div class="modal-foot">
          <span class="muted">导入的任务带 MD 标记，详情里能看到来源文件和行号。</span>
          <div class="btns">
            <button class="btn" @click="resetForMore">继续导入</button>
            <button class="btn primary" @click="viewBoard">查看看板</button>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>
