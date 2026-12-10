<script setup lang="ts">
defineProps<{ visible: boolean; message?: string }>()
</script>

<template>
  <div v-if="visible" class="loading-overlay" role="status" aria-live="polite">
    <div class="spinner" aria-hidden="true"></div>
    <span>{{ message || '加载中…' }}</span>
  </div>
</template>
