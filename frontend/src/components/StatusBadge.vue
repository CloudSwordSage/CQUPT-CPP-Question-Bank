<script setup lang="ts">
import { computed } from 'vue'
import type { Verdict } from '../types'

const props = defineProps<{ verdict: Verdict | string; hint?: string }>()

const label = computed(() => {
  if (props.verdict === 'pass') return '已通过'
  if (props.verdict === 'fail') return '未通过'
  return '待定'
})

const tone = computed(() => {
  if (props.verdict === 'pass') return 'success'
  if (props.verdict === 'fail') return 'danger'
  return 'warning'
})
</script>

<template>
  <span class="badge" :class="`badge--${tone}`" :title="hint">{{ label }}</span>
</template>
