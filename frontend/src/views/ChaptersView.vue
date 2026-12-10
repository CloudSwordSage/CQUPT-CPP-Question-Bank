<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { loadChapters, loadProgressOverview, openChapter } from '../actions'
import { store } from '../store'
import type { ChapterProgress } from '../types'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import SourceBadge from '../components/SourceBadge.vue'

const chapterProgress = computed(() => {
  const map = new Map<number, ChapterProgress>()
  for (const item of store.chapterProgress) {
    if (item.total > 0) {
      map.set(item.chapterId, item)
    }
  }
  return map
})

const progressSummary = computed(() => {
  if (store.progressSource === 'synced') {
    return '已同步提交历史 · 实时聚合'
  }
  return '按本地提交记录实时聚合'
})

const progressUpdated = computed(() => {
  if (!store.progressFetchedAt) return ''
  const date = new Date(store.progressFetchedAt)
  if (Number.isNaN(date.getTime())) return ''
  return `更新于 ${date.toLocaleString()}`
})

onMounted(async () => {
  if (store.chapters.length === 0) {
    await loadChapters()
  }
  await loadProgressOverview()
})

async function refreshAll() {
  await loadChapters(true)
  await loadProgressOverview(true)
}

function percent(value: number): string {
  return `${Math.round(value * 100)}%`
}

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
          <span v-if="store.progressLoaded"> · {{ progressSummary }}</span>
          <span v-if="progressUpdated"> · {{ progressUpdated }}</span>
        </p>
      </div>
      <div class="page-header__actions">
        <SourceBadge :source="store.chapterSource" />
        <button class="btn btn--ghost" type="button" :disabled="store.loading || store.progressLoading" @click="refreshAll">
          {{ store.progressLoading && !store.progressLoaded ? '统计中…' : '刷新' }}
        </button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>
    <p v-if="store.progressPartial" class="notice notice--error">
      部分提交历史页同步失败，进度可能不完整；可再次刷新重试。
    </p>

    <div v-if="store.chapters.length === 0 && !store.loading" class="card">
      <EmptyState title="暂无章节" description="请检查服务器地址与登录状态，然后重试。">
        <button class="btn btn--primary" type="button" @click="refreshAll">重试</button>
      </EmptyState>
    </div>

    <div v-else class="chapter-grid">
      <button v-for="chapter in store.chapters" :key="chapter.id" class="chapter-card" type="button" @click="openChapter(chapter)">
        <span class="chapter-card__top">
          <span class="chapter-card__id">ID {{ chapter.id }}</span>
          <span v-if="chapterProgress.get(chapter.id)" class="chapter-card__percent">
            {{ percent(chapterProgress.get(chapter.id)?.completionRate || 0) }}
          </span>
        </span>
        <span class="chapter-card__name">{{ chapter.name }}</span>

        <template v-if="chapterProgress.get(chapter.id)">
          <span class="progress progress--small">
            <span
              class="progress__bar"
              :style="{ width: `${(chapterProgress.get(chapter.id)?.completionRate || 0) * 100}%` }"
            ></span>
          </span>
          <span class="chapter-card__meta">
            已做 {{ chapterProgress.get(chapter.id)?.done }} / {{ chapterProgress.get(chapter.id)?.total }} 题
            · 已通过 {{ chapterProgress.get(chapter.id)?.passed }} 题
            · 正确率 {{ correctRateText(chapterProgress.get(chapter.id)?.correctRate || 0) }}
          </span>
        </template>
        <span v-else class="chapter-card__meta muted">
          {{ store.progressLoading ? '正在统计进度…' : '暂无题目数据' }}
        </span>
      </button>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载章节…" />
  </section>
</template>
