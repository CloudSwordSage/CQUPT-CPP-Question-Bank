<script setup lang="ts">
import { ref, watch } from 'vue'

const props = defineProps<{ page: number; totalPage: number }>()
const emit = defineEmits<{ (event: 'change', page: number): void }>()
const input = ref(props.page)

watch(
  () => props.page,
  (value) => {
    input.value = value
  },
)

function go(target: number) {
  const max = Math.max(1, props.totalPage)
  emit('change', Math.min(Math.max(1, target), max))
}

function jump() {
  go(Number(input.value) || 1)
}
</script>

<template>
  <div class="pagination">
    <button class="btn btn--ghost" type="button" :disabled="page <= 1" @click="go(page - 1)">上一页</button>
    <span class="pagination__info">第 {{ page }} / {{ Math.max(totalPage, 1) }} 页</span>
    <button class="btn btn--ghost" type="button" :disabled="page >= totalPage" @click="go(page + 1)">下一页</button>
    <span class="pagination__jump">
      跳至
      <input v-model.number="input" class="input input--tiny" type="number" min="1" :max="Math.max(totalPage, 1)" @keyup.enter="jump" />
      页
      <button class="btn btn--ghost btn--small" type="button" @click="jump">跳转</button>
    </span>
  </div>
</template>
