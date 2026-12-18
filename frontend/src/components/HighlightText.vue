<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ text: string; query?: string }>()

const parts = computed(() => {
  const text = props.text || ''
  const query = (props.query || '').trim()
  if (!query) return [{ text, hit: false }]
  const haystack = text.toLocaleLowerCase()
  const needle = query.toLocaleLowerCase()
  const result: { text: string; hit: boolean }[] = []
  let cursor = 0
  while (cursor < text.length) {
    const found = haystack.indexOf(needle, cursor)
    if (found < 0 || !needle) {
      result.push({ text: text.slice(cursor), hit: false })
      break
    }
    if (found > cursor) result.push({ text: text.slice(cursor, found), hit: false })
    result.push({ text: text.slice(found, found + needle.length), hit: true })
    cursor = found + needle.length
  }
  return result.length ? result : [{ text, hit: false }]
})
</script>

<template>
  <template v-for="(part, index) in parts" :key="index">
    <mark v-if="part.hit" class="search-hit">{{ part.text }}</mark>
    <template v-else>{{ part.text }}</template>
  </template>
</template>
