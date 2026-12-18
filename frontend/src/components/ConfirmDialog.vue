<script setup lang="ts">
import { ui, resolveConfirm } from '@/stores/ui'
</script>

<template>
  <div v-if="ui.confirmState" @keydown.esc="resolveConfirm(false)">
    <div class="modal-mask top" @click="resolveConfirm(false)"></div>
    <div class="modal confirm" role="alertdialog" aria-modal="true" :aria-label="ui.confirmState.title">
      <h3>{{ ui.confirmState.title }}</h3>
      <div class="confirm-body">{{ ui.confirmState.body }}</div>
      <div class="confirm-foot">
        <button class="btn" @click="resolveConfirm(false)">取消</button>
        <button class="btn" :class="ui.confirmState.danger ? 'danger' : 'primary'" autofocus @click="resolveConfirm(true)">
          {{ ui.confirmState.okLabel || '确定' }}
        </button>
      </div>
    </div>
  </div>
</template>
