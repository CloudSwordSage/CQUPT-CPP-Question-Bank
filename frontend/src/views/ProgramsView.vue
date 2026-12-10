<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { loadProgramProgress, loadPrograms, openProgram } from '../actions'
import { setView, store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import SourceBadge from '../components/SourceBadge.vue'

interface ProgramProgress {
  done: number
  total: number
  percent: number
  approximate: boolean
}

const programProgress = computed(() => {
  const map = new Map<number, ProgramProgress>()
  if (!store.programStatsLoaded) return map
  for (const program of store.programs) {
    const total = program.qn
    if (total <= 0) continue
    const unpracticed = store.programUnpracticed[program.id] ?? 0
    const done = Math.max(0, Math.min(total, total - unpracticed))
    map.set(program.id, {
      done,
      total,
      percent: Math.round((done / total) * 100),
      approximate: store.programStatsApproximate,
    })
  }
  return map
})

onMounted(() => {
  if (!store.currentChapter) return
  if (store.programs.length === 0) {
    void loadPrograms(store.currentChapter.id)
  } else if (!store.programStatsLoaded) {
    void loadProgramProgress(store.currentChapter.id)
  }
})
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <button class="btn btn--ghost btn--small" type="button" @click="setView('chapters')">← 返回章节</button>
        <h1>{{ store.currentChapter?.name || '程序列表' }}</h1>
        <p class="muted">选择程序查看对应代码与题目</p>
      </div>
      <div class="page-header__actions">
        <SourceBadge :source="store.programSource" />
        <button
          class="btn btn--ghost"
          type="button"
          :disabled="store.loading || !store.currentChapter"
          @click="store.currentChapter && loadPrograms(store.currentChapter.id, true)"
        >
          刷新
        </button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

    <div v-if="store.programs.length === 0 && !store.loading" class="card">
      <EmptyState title="暂无程序" description="该章节下没有程序数据，或请求失败。">
        <button class="btn btn--primary" type="button" @click="store.currentChapter && loadPrograms(store.currentChapter.id, true)">
          重试
        </button>
      </EmptyState>
    </div>

    <div v-else class="list">
      <button v-for="program in store.programs" :key="program.id" class="list-row" type="button" @click="openProgram(program)">
        <span class="list-row__main">
          <span class="list-row__title">
            {{ program.progId }}
            <span v-if="programProgress.get(program.id)?.approximate" class="muted" title="平台统计未做清单可能不完整">统计可能延迟</span>
          </span>
          <span class="muted">程序 ID {{ program.id }}</span>
        </span>

        <span v-if="programProgress.get(program.id)" class="list-row__progress">
          <span class="progress progress--small">
            <span class="progress__bar" :style="{ width: `${programProgress.get(program.id)?.percent}%` }"></span>
          </span>
          <span class="muted">
            {{ programProgress.get(program.id)?.done }} / {{ programProgress.get(program.id)?.total }} 题 ·
            {{ programProgress.get(program.id)?.percent }}%
          </span>
        </span>
        <span v-else class="badge badge--neutral">{{ program.qn }} 题</span>

        <span class="list-row__arrow" aria-hidden="true">→</span>
      </button>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载程序列表…" />
  </section>
</template>
