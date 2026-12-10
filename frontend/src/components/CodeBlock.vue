<script setup lang="ts">
import { ref } from 'vue'

const props = defineProps<{ code: string; title?: string }>()
const copied = ref(false)

async function copyCode() {
  try {
    await navigator.clipboard.writeText(props.code)
    copied.value = true
    window.setTimeout(() => {
      copied.value = false
    }, 1500)
  } catch {
    // 剪贴板不可用时保持静默，代码仍可选择复制
  }
}
</script>

<template>
  <section class="code-block">
    <header class="code-block__header">
      <span>{{ title || '程序代码' }}</span>
      <button class="btn btn--ghost btn--small" type="button" @click="copyCode">
        {{ copied ? '已复制' : '复制' }}
      </button>
    </header>
    <pre><code>{{ code }}</code></pre>
  </section>
</template>
