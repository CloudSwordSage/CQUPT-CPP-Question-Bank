<script setup lang="ts">
import { onMounted } from 'vue'
import { loadPrograms, openProgram } from '../actions'
import { setView, store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import SourceBadge from '../components/SourceBadge.vue'

onMounted(() => {
  if (store.currentChapter && store.programs.length === 0) {
    void loadPrograms(store.currentChapter.id)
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
          <span class="list-row__title">{{ program.progId }}</span>
          <span class="muted">程序 ID {{ program.id }}</span>
        </span>
        <span class="badge badge--neutral">{{ program.qn }} 题</span>
        <span class="list-row__arrow" aria-hidden="true">→</span>
      </button>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载程序列表…" />
  </section>
</template>
