<script setup lang="ts">
import { computed } from 'vue'
import type { Source } from '../types'

const props = defineProps<{ source: Source | null }>()

const text = computed(() => {
  if (!props.source) return '最新数据'
  if (props.source.stale) return '缓存（已过期，平台暂不可达）'
  if (props.source.fromCache) return '缓存数据'
  return '最新数据'
})

const fetched = computed(() => {
  if (!props.source?.fetchedAt) return ''
  const date = new Date(props.source.fetchedAt)
  if (Number.isNaN(date.getTime())) return ''
  return `获取于 ${date.toLocaleString()}`
})
</script>

<template>
  <span class="source-badge">
    <span class="source-badge__text">{{ text }}</span>
    <span v-if="fetched" class="source-badge__time">{{ fetched }}</span>
  </span>
</template>
