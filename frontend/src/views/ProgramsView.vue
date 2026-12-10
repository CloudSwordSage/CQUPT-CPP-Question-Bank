<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { loadPrograms, loadProgressOverview, openProgram } from '../actions'
import { setView, store } from '../store'
import type { ProgramProgress } from '../types'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import SourceBadge from '../components/SourceBadge.vue'

const programProgress = computed(() => {
  const map = new Map<number, ProgramProgress>()
  for (const item of store.programProgress) {
    if (item.total > 0) {
      map.set(item.progAutoId, item)
    }
  }
  return map
})

onMounted(async () => {
  if (!store.currentChapter) return
  if (store.programs.length === 0) {
    await loadPrograms(store.currentChapter.id)
  }
  await loadProgressOverview()
})

async function refreshAll() {
  if (!store.currentChapter) return
  await loadPrograms(store.currentChapter.id, true)
  await loadProgressOverview(true)
}

function correctRateText(value: number): string {
  return `${(value * 100).toFixed(1)}%`
}
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <button class="btn btn--ghost btn--small" type="button" @click="setView('chapters')">← 返回章节</button>
        <h1>{{ store.currentChapter?.name || '程序列表' }}</h1>
        <p class="muted">
          选择程序查看对应代码与题目
          <span v-if="store.progressLoaded"> · 完成率与正确率按提交记录实时聚合</span>
        </p>
      </div>
      <div class="page-header__actions">
        <SourceBadge :source="store.programSource" />
        <button class="btn btn--ghost" type="button" :disabled="store.loading || store.progressLoading || !store.currentChapter" @click="refreshAll">
          {{ store.progressLoading && !store.progressLoaded ? '统计中…' : '刷新' }}
        </button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>
    <p v-if="store.progressPartial" class="notice notice--error">
      部分提交历史页同步失败，进度可能不完整；可再次刷新重试。
    </p>

    <div v-if="store.programs.length === 0 && !store.loading" class="card">
      <EmptyState title="暂无程序" description="该章节下没有程序数据，或请求失败。">
        <button class="btn btn--primary" type="button" @click="refreshAll">重试</button>
      </EmptyState>
    </div>

    <div v-else class="list">
      <button v-for="program in store.programs" :key="program.id" class="list-row" type="button" @click="openProgram(program)">
        <span class="list-row__main">
          <span class="list-row__title">{{ program.progId }}</span>
          <span class="muted">程序 ID {{ program.id }}</span>
        </span>

        <span v-if="programProgress.get(program.id)" class="list-row__progress">
          <span class="progress progress--small">
            <span
              class="progress__bar"
              :style="{ width: `${(programProgress.get(program.id)?.completionRate || 0) * 100}%` }"
            ></span>
          </span>
          <span class="muted">
            已做 {{ programProgress.get(program.id)?.done }} / {{ programProgress.get(program.id)?.total }} 题 ·
            已通过 {{ programProgress.get(program.id)?.passed }} 题 ·
            正确率 {{ correctRateText(programProgress.get(program.id)?.correctRate || 0) }}
          </span>
        </span>
        <span v-else class="badge badge--neutral">{{ program.qn }} 题</span>

        <span class="list-row__arrow" aria-hidden="true">→</span>
      </button>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载程序列表…" />
  </section>
</template>
