<script setup lang="ts">
import type { Status } from '@/api/backend'

defineProps<{ status: Status; size?: number }>()
</script>

<template>
  <svg class="glyph" :class="`g-${status}`" :width="size || 18" :height="size || 18" viewBox="0 0 18 18" aria-hidden="true">
    <rect x="2.25" y="2.25" width="13.5" height="13.5" rx="3" />
    <path v-if="status === 'doing'" d="M6.6 12.2l4.8-6.4" />
    <path v-if="status === 'done'" d="M5.6 9.4l2.3 2.3 4.5-5" />
  </svg>
</template>
