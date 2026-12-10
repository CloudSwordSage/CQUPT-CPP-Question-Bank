<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { loadChapters, loadProgressOverview, loadStats, openCachedQuestion } from '../actions'
import { store } from '../store'
import EmptyState from '../components/EmptyState.vue'
import LoadingOverlay from '../components/LoadingOverlay.vue'

const progressUpdated = computed(() => {
  if (!store.progressFetchedAt) return '未知'
  const date = new Date(store.progressFetchedAt)
  if (Number.isNaN(date.getTime())) return '未知'
  return date.toLocaleString()
})

const hasChapterProgress = computed(() => store.chapterProgress.some((item) => item.total > 0))

onMounted(async () => {
  if (store.chapters.length === 0) {
    await loadChapters()
  }
  await Promise.all([
    store.statsPage ? Promise.resolve() : loadStats(store.statsChapterID),
    loadProgressOverview(),
  ])
})

function onChapterChange(event: Event) {
  const value = Number((event.target as HTMLSelectElement).value)
  void loadStats(value)
}

async function refreshAll() {
  await Promise.all([loadStats(store.statsChapterID), loadProgressOverview(true)])
}

function percent(value: number): string {
  return `${(value * 100).toFixed(1)}%`
}

function completionPercent(value: number): number {
  return Math.round(value * 1000) / 10
}
</script>

<template>
  <section class="page">
    <header class="page-header">
      <div>
        <h1>章节统计</h1>
        <p class="muted">完成率与正确率按提交记录实时聚合；未做清单来自平台每日统计</p>
      </div>
      <div class="page-header__actions">
        <select class="select" :value="store.statsChapterID" @change="onChapterChange">
          <option v-for="chapter in store.chapters" :key="chapter.id" :value="chapter.id">{{ chapter.name }}</option>
        </select>
        <button class="btn btn--ghost" type="button" :disabled="store.loading || store.progressLoading" @click="refreshAll">
          刷新
        </button>
      </div>
    </header>

    <p v-if="store.error" class="notice notice--error">{{ store.error }}</p>
    <p v-if="store.progressPartial" class="notice notice--error">
      部分提交历史页同步失败，实时进度可能不完整；可再次刷新重试。
    </p>

    <div class="stats-banner stats-banner--progress">
      <strong>实时进度：{{ store.progressSource === 'synced' ? '已全量同步提交历史' : '基于本地提交索引' }} · 更新于 {{ progressUpdated }}</strong>
      <span>完成率 = 已做 / 总题数；正确率 = 已通过 / 已做题数。总题数由章节的程序列表聚合。</span>
    </div>

    <div v-if="store.statsPage" class="stats-banner stats-banner--muted">
      <strong>平台统计更新时间：{{ store.statsPage.updateTime || '未知' }}</strong>
      <span>未做清单来自平台每日统计，非实时；刚提交的答案可能尚未计入。</span>
    </div>

    <div class="card table-card">
      <table class="table">
        <thead>
          <tr>
            <th>章节</th>
            <th>总题数</th>
            <th>已做</th>
            <th>完成率</th>
            <th>已通过</th>
            <th>正确率</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="chapter in store.chapterProgress" :key="chapter.chapterId">
            <td>{{ chapter.chapterName }}</td>
            <td>{{ chapter.total }}</td>
            <td>{{ chapter.done }}</td>
            <td class="table__progress">
              <span class="progress progress--small">
                <span class="progress__bar" :style="{ width: `${completionPercent(chapter.completionRate)}%` }"></span>
              </span>
              <span class="muted">{{ completionPercent(chapter.completionRate) }}%</span>
            </td>
            <td>{{ chapter.passed }}</td>
            <td>{{ percent(chapter.correctRate) }}</td>
          </tr>
          <tr v-if="!hasChapterProgress">
            <td colspan="6" class="muted">
              {{ store.progressLoading ? '正在统计做题进度…' : '暂无题目进度数据。' }}
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <section v-if="store.statsPage" class="card">
      <header class="card__header">
        <div>
          <h2>未做清单</h2>
          <p class="muted">
            已加载 {{ store.statsPage.unpracticed.length }} / {{ store.statsPage.chapTotal }} 题
            <span v-if="store.statsPage.warning"> · {{ store.statsPage.warning }}</span>
          </p>
        </div>
        <button class="btn btn--ghost" type="button" :disabled="store.loading" @click="loadStats(store.statsChapterID)">重新加载</button>
      </header>

      <div v-if="store.statsPage.unpracticed.length === 0" class="empty-inline">
        当前章节没有未做题目。
      </div>
      <ul v-else class="unpracticed-list">
        <li v-for="item in store.statsPage.unpracticed" :key="item.qid" class="unpracticed-item">
          <div class="unpracticed-item__main">
            <span class="badge badge--neutral">{{ item.progId }}</span>
            <span class="muted">qid {{ item.qid }}</span>
            <p>{{ item.excerpt }}</p>
          </div>
          <button class="btn btn--ghost btn--small" type="button" @click="openCachedQuestion(item.qid)">去练习</button>
        </li>
      </ul>
    </section>

    <div v-if="!store.statsPage && !store.loading" class="card">
      <EmptyState title="暂无平台统计" description="请选择章节后加载未做清单。">
        <button class="btn btn--primary" type="button" @click="loadStats(store.statsChapterID)">加载</button>
      </EmptyState>
    </div>

    <LoadingOverlay :visible="store.loading" message="正在加载统计…" />
  </section>
</template>
