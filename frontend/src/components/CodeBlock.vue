<script setup lang="ts">
import { computed, ref } from 'vue'

const props = defineProps<{ code: string; title?: string }>()
const copied = ref(false)

// 平台代码有时自带 "1)" / "2." 形式的行号，有时完全不带。
// 以非空行中带行号的比例判断整体是否已有原始行号：
// - 已有原始行号：显示原始编号，去掉每行前缀；
// - 没有原始行号：显示按当前代码计算的实际行号。
const originalLinePattern = /^\s*(\d+)\s*[)\].:：、]\s?/

interface CodeLine {
  number: string
  text: string
}

const lines = computed<CodeLine[]>(() => {
  const rawLines = props.code.replace(/\r\n/g, '\n').split('\n')
  while (rawLines.length > 0 && rawLines[rawLines.length - 1] === '') {
    rawLines.pop()
  }
  const nonEmpty = rawLines.filter((line) => line.trim().length > 0)
  const numbered = nonEmpty.filter((line) => originalLinePattern.test(line))
  const hasOriginalNumbers = nonEmpty.length > 0 && numbered.length >= Math.ceil(nonEmpty.length / 2)

  return rawLines.map((line, index) => {
    if (hasOriginalNumbers) {
      const match = line.match(originalLinePattern)
      if (match) {
        return { number: match[1], text: line.slice(match[0].length) }
      }
      return { number: String(index + 1), text: line }
    }
    return { number: String(index + 1), text: line }
  })
})

const lineNumberWidth = computed(() => {
  const maxDigits = lines.value.reduce((max, line) => Math.max(max, line.number.length), 2)
  return `${maxDigits + 0.6}ch`
})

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
        {{ copied ? '已复制' : '复制代码' }}
      </button>
    </header>
    <pre class="code-block__pre" :style="{ '--line-number-width': lineNumberWidth }"><code><span
      v-for="(line, index) in lines"
      :key="index"
      class="code-line"
    ><span class="code-line__number" aria-hidden="true">{{ line.number }}</span><span class="code-line__text">{{ line.text || ' ' }}</span></span></code></pre>
  </section>
</template>
