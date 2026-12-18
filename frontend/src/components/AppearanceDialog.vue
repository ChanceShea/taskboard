<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { board, setSoundEnabled, setTheme } from '@/stores/board'
import { animateModalOut } from '@/motion/boardMotion'

const emit = defineEmits<{ close: []; replay: [] }>()
const closing = ref(false)

const themes = [
  { id: 'paper', name: '纸面原稿', desc: '工位看板的原始纸墨与信号黄', swatches: ['#ECEEE9', '#FBFBF9', '#1D2733', '#F2C14E'] },
  { id: 'mint', name: '薄荷上午', desc: '更清爽的浅绿色纸面，适合白天', swatches: ['#E3EFE8', '#F8FCF9', '#20362F', '#2E8B6A'] },
  { id: 'night', name: '夜班台灯', desc: '深蓝工作台与暖光墨色，晚上不刺眼', swatches: ['#18212B', '#253140', '#E8EDF2', '#F2C14E'] },
]

const shortcuts = [
  ['N', '新建一条待办'],
  ['/', '聚焦搜索框'],
  ['Ctrl K', '随时搜索任务'],
  ['1 / 2 / 3', '把当前打开的任务切到待办 / 进行中 / 已完成'],
  ['Esc', '关闭抽屉、弹窗或清除搜索焦点'],
]

async function requestClose() {
  if (closing.value) return
  closing.value = true
  await animateModalOut('#appearance-modal-root', '#appearance-modal-root .modal.appearance-panel')
  emit('close')
}

async function replay() {
  emit('replay')
  await requestClose()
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
  <div id="appearance-modal-root">
    <div class="modal-mask enter" @click.self="requestClose"></div>
    <div class="modal appearance-panel enter" role="dialog" aria-modal="true" aria-label="外观与声音">
      <div class="modal-head">
        <h3>外观与声音</h3>
        <button class="icon-btn" title="关闭" @click="requestClose">✕</button>
      </div>
      <div class="appearance-body">
        <div class="dr-label">选择你的工位皮肤</div>
        <div class="theme-grid">
          <button
            v-for="theme in themes"
            :key="theme.id"
            class="theme-card"
            :class="{ on: board.prefs.theme === theme.id }"
            :aria-pressed="board.prefs.theme === theme.id"
            @click="setTheme(theme.id)"
          >
            <span class="theme-mini" :style="{ background: theme.swatches[0], color: theme.swatches[2] }">
              <i class="mini-side" :style="{ background: theme.swatches[0] }"></i>
              <i class="mini-card" :style="{ background: theme.swatches[1], borderColor: theme.swatches[2] }"></i>
              <i class="mini-card second" :style="{ background: theme.swatches[1], borderColor: theme.swatches[2] }"></i>
              <i class="mini-dot" :style="{ background: theme.swatches[3] }"></i>
            </span>
            <span class="theme-name">{{ theme.name }}<b v-if="board.prefs.theme === theme.id">当前</b></span>
            <small>{{ theme.desc }}</small>
          </button>
        </div>

        <div class="pref-row">
          <div>
            <b>完成提示音</b>
            <small>把任务完成时响起一声轻轻的纸面印章声。默认关闭。</small>
          </div>
          <button
            class="switch"
            :class="{ on: board.prefs.soundEnabled }"
            role="switch"
            :aria-checked="board.prefs.soundEnabled"
            aria-label="完成提示音"
            @click="setSoundEnabled(!board.prefs.soundEnabled)"
          ><i></i></button>
        </div>

        <div class="dr-label" style="margin-top: 20px">键盘快捷键</div>
        <div class="shortcut-list">
          <div v-for="item in shortcuts" :key="item[0]" class="shortcut-row">
            <kbd>{{ item[0] }}</kbd><span>{{ item[1] }}</span>
          </div>
        </div>
      </div>
      <div class="modal-foot">
        <button class="btn" @click="replay">重看新手引导</button>
        <button class="btn primary" @click="requestClose">好了</button>
      </div>
    </div>
  </div>
</template>
