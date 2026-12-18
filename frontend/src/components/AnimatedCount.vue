<script setup lang="ts">
import { ref, watch } from 'vue'
import { motionOK } from '@/motion/boardMotion'

const props = defineProps<{ value: number }>()
const el = ref<HTMLElement | null>(null)

watch(
  () => props.value,
  (value, old) => {
    if (value === old || !el.value || !motionOK()) return
    el.value.animate(
      [{ transform: 'translateY(-4px) scale(1.3)' }, { transform: 'none' }],
      { duration: 420, easing: 'cubic-bezier(.3,1.6,.5,1)' },
    )
  },
)
</script>

<template>
  <b ref="el">{{ value }}</b>
</template>
