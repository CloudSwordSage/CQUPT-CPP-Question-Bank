<script setup lang="ts">
import { dismissToast, toasts } from '../toast'
</script>

<template>
  <div class="toast-host" aria-live="polite">
    <button
      v-for="toast in toasts"
      :key="toast.id"
      type="button"
      class="toast-item"
      :class="`toast-item--${toast.type}`"
      @click="dismissToast(toast.id)"
    >
      {{ toast.message }}
    </button>
  </div>
</template>
