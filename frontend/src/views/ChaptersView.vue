<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { loadChapterOverview, loadChapters, openChapter } from '../actions'
import { store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import SourceBadge from '../components/SourceBadge.vue'

interface ChapterProgress {
  done: number
  total: number
  percent: number
  correctRate: number
}

const chapterProgress = computed(() => {
  const map = new Map<number, ChapterProgress>()
  for (const chapter of store.chapters) {
    const row = store.chapterRows.find((item) => item.CCHAPTERNAME === chapter.name)
    if (!row || row.CQUESTIONSUM <= 0) continue
    const done = Math.min(row.THE_NUMBER_OF, row.CQUESTIONSUM)
    map.set(chapter.id, {
      done,
      total: row.CQUESTIONSUM,
      percent: Math.round((done / row.CQUESTIONSUM) * 100),
      correctRate: row.THE_CORRECTED_RATE,
    })
  }
  return map
})

onMounted(() => {
  if (store.chapters.length === 0) {
    void loadChapters()
  } else {
    void loadChapterOverview()
  }
})

function correctRateText(value: number): string {
  return `${(value * 100).toFixed(1)}%`
}
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>章节</h1>
        <p class="muted">
          选择章节开始浏览程序与题目
          <span v-if="store.chapterOverviewLoaded"> · 完成率来自平台每日更新统计</span>
        </p>
      </div>
      <div class="page-header__actions">
        <SourceBadge :source="store.chapterSource" />
        <button class="btn btn--ghost" type="button" :disabled="store.loading" @click="loadChapters(true)">刷新</button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>

    <div v-if="store.chapters.length === 0 && !store.loading" class="card">
      <EmptyState title="暂无章节" description="请检查服务器地址与登录状态，然后重试。">
        <button class="btn btn--primary" type="button" @click="loadChapters(true)">重试</button>
      </EmptyState>
    </div>

    <div v-else class="chapter-grid">
      <button v-for="chapter in store.chapters" :key="chapter.id" class="chapter-card" type="button" @click="openChapter(chapter)">
        <span class="chapter-card__top">
          <span class="chapter-card__id">ID {{ chapter.id }}</span>
          <span v-if="chapterProgress.get(chapter.id)" class="chapter-card__percent">
            {{ chapterProgress.get(chapter.id)?.percent }}%
          </span>
        </span>
        <span class="chapter-card__name">{{ chapter.name }}</span>

        <template v-if="chapterProgress.get(chapter.id)">
          <span class="progress progress--small">
            <span class="progress__bar" :style="{ width: `${chapterProgress.get(chapter.id)?.percent}%` }"></span>
          </span>
          <span class="chapter-card__meta">
            已做 {{ chapterProgress.get(chapter.id)?.done }} / {{ chapterProgress.get(chapter.id)?.total }} 题
            · 正确率 {{ correctRateText(chapterProgress.get(chapter.id)?.correctRate || 0) }}
          </span>
        </template>
        <span v-else class="chapter-card__meta muted">暂无统计数据</span>
      </button>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载章节…" />
  </section>
</template>
