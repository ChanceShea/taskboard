<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { board, finishTour } from '@/stores/board'

const steps = [
  {
    selector: '[data-tour="projects"]',
    title: '项目都在这里',
    text: '每个项目有自己的颜色、图标和待办／进行中计数。悬停项目还能改名、换图标或归档。',
    placement: 'right' as const,
  },
  {
    selector: '[data-tour="board"] .col-doing',
    title: '拖一下，事情就向前走',
    text: '把卡片拖到另一列，或者点左边的方框、悬停后的快捷按钮。点卡片还能展开详情和子步骤。',
    placement: 'right' as const,
  },
  {
    selector: '[data-tour="toolbar"]',
    title: '搜索、导入都很快',
    text: '按 N 新建任务，按 / 或 Ctrl+K 搜索。也可以直接把 Markdown 文件拖进窗口导入。',
    placement: 'bottom' as const,
  },
  {
    selector: '[data-tour="appearance"]',
    title: '把它变成你的工位',
    text: '试试薄荷上午或夜班台灯皮肤，也可以开启轻轻的完成提示音。随时能在这里重看引导。',
    placement: 'right' as const,
  },
]

const index = ref(0)
const busy = ref(false)
const rect = reactive({ left: 0, top: 0, width: 0, height: 0 })
const tooltip = reactive({ left: 0, top: 0 })
let raf = 0
const current = computed(() => steps[index.value])

function measure() {
  const el = document.querySelector<HTMLElement>(current.value.selector)
  if (!el) return
  const r = el.getBoundingClientRect()
  rect.left = Math.max(4, r.left - 4)
  rect.top = Math.max(4, r.top - 4)
  rect.width = Math.min(window.innerWidth - 8, r.width + 8)
  rect.height = Math.min(window.innerHeight - 8, r.height + 8)
  const tipW = 336
  const tipH = 178
  if (current.value.placement === 'right') {
    tooltip.left = Math.min(window.innerWidth - tipW - 16, Math.max(16, rect.left + rect.width + 16))
    tooltip.top = Math.min(window.innerHeight - tipH - 16, Math.max(16, rect.top + 12))
  } else {
    tooltip.left = Math.min(window.innerWidth - tipW - 16, Math.max(16, rect.left + rect.width / 2 - tipW / 2))
    tooltip.top = Math.min(window.innerHeight - tipH - 16, Math.max(16, rect.top + rect.height + 16))
  }
  cancelAnimationFrame(raf)
  raf = requestAnimationFrame(measure)
}

function stopMeasure() {
  cancelAnimationFrame(raf)
}

function next() {
  if (busy.value) return
  if (index.value < steps.length - 1) {
    index.value++
    return
  }
  void done(false)
}

function prev() {
  if (index.value > 0) index.value--
}

async function done(skipped: boolean) {
  if (busy.value) return
  busy.value = true
  stopMeasure()
  await finishTour(skipped)
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    void done(true)
  } else if (event.key !== 'Tab') {
    event.stopPropagation()
  }
}

watch(
  () => [index.value, board.loading],
  async () => {
    await nextTick()
    measure()
  },
)

onMounted(() => {
  window.addEventListener('keydown', onKeydown, true)
  window.addEventListener('resize', measure)
  window.addEventListener('scroll', measure, true)
  measure()
})

onBeforeUnmount(() => {
  stopMeasure()
  window.removeEventListener('keydown', onKeydown, true)
  window.removeEventListener('resize', measure)
  window.removeEventListener('scroll', measure, true)
})
</script>

<template>
  <Teleport to="body">
    <div class="tour-root" role="dialog" aria-modal="true" :aria-label="`新手引导：${current.title}`">
      <div class="tour-blocker"></div>
      <div
        class="tour-spotlight"
        :style="{ left: `${rect.left}px`, top: `${rect.top}px`, width: `${rect.width}px`, height: `${rect.height}px` }"
      ></div>
      <div class="tour-card" :style="{ left: `${tooltip.left}px`, top: `${tooltip.top}px` }">
        <div class="tour-step">{{ index + 1 }} / {{ steps.length }}</div>
        <h3>{{ current.title }}</h3>
        <p>{{ current.text }}</p>
        <div class="tour-dots">
          <i v-for="(_, i) in steps" :key="i" :class="{ on: i === index }"></i>
        </div>
        <div class="tour-actions">
          <button class="link-btn" :disabled="busy" @click="done(true)">跳过</button>
          <span style="flex: 1"></span>
          <button v-if="index > 0" class="btn sm" @click="prev">上一步</button>
          <button class="btn primary sm" :disabled="busy" @click="next">{{ index === steps.length - 1 ? '开始整理' : '下一步' }}</button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
