<script setup lang="ts">
import { onMounted } from 'vue'
import { loadChapters, openChapter } from '../actions'
import { store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'
import SourceBadge from '../components/SourceBadge.vue'

onMounted(() => {
  if (store.chapters.length === 0) {
    void loadChapters()
  }
})
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>章节</h1>
        <p class="muted">选择章节开始浏览程序与题目</p>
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
        <span class="chapter-card__id">ID {{ chapter.id }}</span>
        <span class="chapter-card__name">{{ chapter.name }}</span>
        <span class="chapter-card__arrow" aria-hidden="true">→</span>
      </button>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载章节…" />
  </section>
</template>
