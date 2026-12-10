<script setup lang="ts">
import type { Option } from '../types'

defineProps<{ options: Option[]; selected?: string; disabled?: boolean }>()
const emit = defineEmits<{ (event: 'select', key: string): void }>()
</script>

<template>
  <div class="option-list" role="radiogroup" aria-label="答案选项">
    <button
      v-for="option in options"
      :key="option.key"
      type="button"
      role="radio"
      class="option"
      :class="{ 'option--selected': selected === option.key }"
      :aria-checked="selected === option.key"
      :disabled="disabled"
      @click="emit('select', option.key)"
    >
      <span class="option__key">{{ option.key }}</span>
      <span class="option__text">{{ option.text }}</span>
    </button>
  </div>
</template>
